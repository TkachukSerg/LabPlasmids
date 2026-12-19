package plasmids

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func assertNoBackupStaging(t *testing.T, dir string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, ".lab-plasmids-backup-*"))
	if err != nil || len(paths) != 0 {
		t.Fatalf("staging leaked: %v, %v", paths, err)
	}
}

func TestBackupRestoreIncludesWALLedgerAndELN(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "live.db")
	st, err := NewStore(live)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := st.db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
		t.Fatal(err)
	}
	id := mustUpsert(t, st, Plasmid{Name: "WAL data", Stock: 10, Notes: "keep"})
	if err := st.Consume(id, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "protocol", Title: "ELN", URL: "https://example.org"}); err != nil {
		t.Fatal(err)
	}
	wal, err := os.Stat(live + "-wal")
	if err != nil || wal.Size() == 0 {
		t.Fatalf("test requires uncheckpointed WAL: %v", err)
	}
	// '?' is not representable in Windows file names; '#' and the space
	// carry the URI-hostile characters that matter here.
	snapshot := filepath.Join(dir, "backup #1.db")
	if err := st.BackupContext(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	// Backups must be independent of later changes to the working database.
	if err := st.Consume(id, 1); err != nil {
		t.Fatal(err)
	}
	restoredPath := filepath.Join(dir, "restored.db")
	if err := RestoreBackupContext(context.Background(), snapshot, restoredPath); err != nil {
		t.Fatal(err)
	}
	// Check read-only before NewStore can initialize schema or enable WAL.
	db, err := sql.Open("sqlite", "file:"+escapeSQLiteURIPath(restoredPath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if mode != "delete" {
		t.Fatalf("journal mode=%s", mode)
	}
	for _, path := range []string{snapshot, restoredPath} {
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if _, err := os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("snapshot needs sidecar %s: %v", path+suffix, err)
			}
		}
	}
	restored, err := NewStore(restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := restored.Close(); err != nil {
			t.Error(err)
		}
	}()
	p := loadOne(t, restored, id)
	if p.Stock != 8 || p.Notes != "keep" {
		t.Fatalf("restored=%+v", p)
	}
	ledger, err := restored.LedgerByPlasmid(id, 10)
	if err != nil || len(ledger) != 2 {
		t.Fatalf("ledger=%+v error=%v", ledger, err)
	}
	links, err := restored.ListElnLinks(id)
	if err != nil || len(links) != 1 || links[0].Title != "ELN" {
		t.Fatalf("links=%+v error=%v", links, err)
	}
	if got := loadOne(t, st, id); got.Stock != 7 {
		t.Fatalf("live DB changed: %+v", got)
	}
	assertNoBackupStaging(t, dir)
}

func TestRestoreFromLiveWALExcludesUncommittedChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "live.db")
	st, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			t.Error(err)
		}
	}()
	id := mustUpsert(t, st, Plasmid{Name: "committed", Stock: 4})
	tx, err := st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT INTO plasmids(name) VALUES(?)`, "uncommitted"); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "restored.db")
	if err := RestoreBackupContext(context.Background(), path, destination); err != nil {
		t.Fatal(err)
	}
	restored, err := NewStore(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := restored.Close(); err != nil {
			t.Error(err)
		}
	}()
	items, err := restored.List(ListOptions{})
	if err != nil || len(items) != 1 || items[0].ID != id {
		t.Fatalf("restored=%+v err=%v", items, err)
	}
}

func TestBackupWhileStockChangesRemainsConsistent(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "concurrent", Stock: 200, Notes: strings.Repeat("a", 1024*1024)})
	completed := make(chan error, 1)
	go func() {
		for i := 0; i < 100; i++ {
			if err := st.Consume(id, 1); err != nil {
				completed <- err
				return
			}
		}
		completed <- nil
	}()
	destination := filepath.Join(t.TempDir(), "concurrent.db")
	backupErr := st.BackupContext(context.Background(), destination)
	writerErr := <-completed
	if backupErr != nil || writerErr != nil {
		t.Fatalf("backup=%v writer=%v", backupErr, writerErr)
	}
	snapshot, err := NewStore(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := snapshot.Close(); err != nil {
			t.Error(err)
		}
	}()
	p := loadOne(t, snapshot, id)
	var total float64
	if err := snapshot.db.QueryRow(`SELECT SUM(delta) FROM ledger WHERE plasmid_id=?`, id).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if p.Stock != total || p.Stock < 100 || p.Stock > 200 {
		t.Fatalf("inconsistent snapshot: stock=%v ledger sum=%v", p.Stock, total)
	}
}

func TestConcurrentBackupPublicationDoesNotOverwrite(t *testing.T) {
	st := newTestStore(t)
	mustUpsert(t, st, Plasmid{Name: "publication race"})
	dir := t.TempDir()
	path := filepath.Join(dir, "same.db")
	results := make(chan error, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() { <-start; results <- st.BackupContext(context.Background(), path) }()
	}
	close(start)
	successes := 0
	for i := 0; i < 2; i++ {
		if err := <-results; err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful publishers=%d, want exactly one", successes)
	}
	if err := checkSnapshot(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	assertNoBackupStaging(t, dir)
}

func TestBackupNeverOverwritesExistingFilesOrSidecars(t *testing.T) {
	st := newTestStore(t)
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		t.Run(suffix, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "output.db")
			if err := os.WriteFile(destination+suffix, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := st.BackupContext(context.Background(), destination); err == nil {
				t.Fatal("overwrite accepted")
			}
			got, err := os.ReadFile(destination + suffix)
			if err != nil || string(got) != "original" {
				t.Fatalf("existing file changed: %q, %v", got, err)
			}
			assertNoBackupStaging(t, dir)
		})
	}
}

func TestRestoreRejectsCorruptAndIncompatibleFiles(t *testing.T) {
	for _, kind := range []string{"corrupt", "empty", "foreign-key"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source.db")
			destination := filepath.Join(dir, "restored.db")
			if kind == "corrupt" {
				if err := os.WriteFile(source, []byte("not a SQLite database"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				db, err := sql.Open("sqlite", source)
				if err != nil {
					t.Fatal(err)
				}
				if kind == "foreign-key" {
					if _, err := db.Exec(schemaSQL); err != nil {
						t.Fatal(err)
					}
					if _, err := db.Exec(`INSERT INTO ledger(plasmid_id,action,delta,stock_after) VALUES(999,'bad',1,1)`); err != nil {
						t.Fatal(err)
					}
				} else if _, err := db.Exec(`CREATE TABLE unrelated(id INTEGER)`); err != nil {
					t.Fatal(err)
				}
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if err := RestoreBackupContext(context.Background(), source, destination); err == nil {
				t.Fatal("invalid restore accepted")
			}
			if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failed restore published a file: %v", err)
			}
			assertNoBackupStaging(t, dir)
		})
	}
}

func TestRestoreRejectsMissingQuotedColumns(t *testing.T) {
	for _, tc := range []struct{ name, drop string }{
		{"insert", `DROP INDEX uq_plasmid_key; DROP INDEX idx_plasmid_insert; ALTER TABLE plasmids DROP COLUMN "insert"`},
		{"insert_seq_file", `ALTER TABLE plasmids DROP COLUMN "insert_seq_file"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "incompatible.db")
			db, err := sql.Open("sqlite", source)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(schemaSQL); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(tc.drop); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(dir, "restore.db")
			err = RestoreBackupContext(context.Background(), source, destination)
			if err == nil || !strings.Contains(err.Error(), "missing plasmids."+tc.name) {
				t.Fatalf("error=%v", err)
			}
			if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid snapshot published: %v", err)
			}
			assertNoBackupStaging(t, dir)
		})
	}
}

func TestRestoreCancellationAndMissingSource(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	output := filepath.Join(dir, "restore.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RestoreBackupContext(ctx, missing, output); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	if err := RestoreBackupContext(context.Background(), missing, output); err == nil {
		t.Fatal("missing source accepted")
	}
	for _, path := range []string{missing, output} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected file %s: %v", path, err)
		}
	}
	assertNoBackupStaging(t, dir)
}

// Cancel at a backup-step checkpoint; the context is used only synchronously
// here, so the test does not depend on scheduler timing or database size.
type cancelBackupContext struct {
	context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	checks int
}

func (c *cancelBackupContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checks++
	if c.checks == 6 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestBackupCancellationDoesNotPublish(t *testing.T) {
	st := newTestStore(t)
	// More than one Step(128), to exercise cancellation during copying too.
	mustUpsert(t, st, Plasmid{Name: "large", Notes: strings.Repeat("a", 2*1024*1024)})
	dir := t.TempDir()
	path := filepath.Join(dir, "cancel.db")
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelBackupContext{Context: base, cancel: cancel}
	if err := st.BackupContext(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v checks=%d", err, ctx.checks)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled backup published output: %v", err)
	}
	assertNoBackupStaging(t, dir)
	// The source connection remains usable after cancelling the online backup.
	if count, err := st.Count(ListOptions{}); err != nil || count != 1 {
		t.Fatalf("source count=%d error=%v", count, err)
	}
}

func TestBackupAndRestoreRejectCurrentDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.db")
	st, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			t.Error(err)
		}
	}()
	id := mustUpsert(t, st, Plasmid{Name: "safe", Stock: 5})
	if err := st.BackupContext(context.Background(), path); err == nil {
		t.Fatal("backup overwrote source")
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := st.BackupContext(context.Background(), backup); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackupContext(context.Background(), backup, path); err == nil {
		t.Fatal("restore overwrote open DB")
	}
	if p := loadOne(t, st, id); p.Stock != 5 {
		t.Fatalf("working database changed: %+v", p)
	}
}

func TestSyncSnapshotDirectoryPolicy(t *testing.T) {
	// Every backup publishes through this step. On Windows directory
	// flushing is unsupported (FlushFileBuffers fails on a directory
	// handle), so the step is a documented no-op there; elsewhere the
	// directory must really be opened and synced, and a missing directory
	// must be reported.
	if err := syncSnapshotDirectory(t.TempDir()); err != nil {
		t.Fatalf("syncSnapshotDirectory() error = %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := syncSnapshotDirectory(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing directory accepted")
	}
}
