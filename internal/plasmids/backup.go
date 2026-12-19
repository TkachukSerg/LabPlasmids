package plasmids

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"modernc.org/sqlite"
)

// SnapshotPublishedError means the destination is complete and published, but
// durability confirmation or cleanup failed. Callers must not retry by replacing
// or removing that destination blindly.
type SnapshotPublishedError struct {
	Path string
	Err  error
}

func (e *SnapshotPublishedError) Error() string {
	return fmt.Sprintf("snapshot published at %s; warning: %v", e.Path, e.Err)
}
func (e *SnapshotPublishedError) Unwrap() error { return e.Err }

// BackupContext creates a consistent, standalone SQLite snapshot, including
// committed data still in WAL. It never overwrites an existing destination.
func (s *Store) BackupContext(ctx context.Context, destination string) error {
	return createSnapshot(ctx, s.db, destination)
}

// RestoreBackupContext validates a backup and restores it into a NEW database.
// It never replaces the database currently opened by the application. The caller
// must restart with the returned destination path to use the restored database.
func RestoreBackupContext(ctx context.Context, source, destination string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	sourcePath, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+escapeSQLiteURIPath(sourcePath)+"?mode=ro")
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			if err == nil {
				err = &SnapshotPublishedError{Path: destination, Err: closeErr}
			} else {
				err = errors.Join(err, closeErr)
			}
		}
	}()
	// Validate the staged snapshot, not a pre-copy view of a potentially changing
	// source: the exact bytes being published must pass all checks.
	return createSnapshot(ctx, db, destination)
}

func createSnapshot(ctx context.Context, source *sql.DB, destination string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	if err := requireNewDatabasePath(path); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(path), ".lab-plasmids-backup-*")
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if cleanupErr := os.RemoveAll(stage); cleanupErr != nil {
			if published {
				err = &SnapshotPublishedError{Path: path, Err: errors.Join(err, cleanupErr)}
			} else {
				err = errors.Join(err, cleanupErr)
			}
		}
	}()
	snapshot := filepath.Join(stage, "snapshot.db")
	if err := copySQLiteSnapshot(ctx, source, snapshot); err != nil {
		return err
	}
	if err := os.Chmod(snapshot, 0o600); err != nil {
		return err
	}
	if err := checkSnapshot(ctx, snapshot); err != nil {
		return err
	}
	file, err := os.OpenFile(snapshot, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(syncErr, closeErr); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := requireNewDatabasePath(path); err != nil {
		return err
	}
	// Link publishes a complete file without a check-then-rename overwrite race.
	// Staging is on the same filesystem. Unsupported hard links fail safely.
	if err := os.Link(snapshot, path); err != nil {
		return fmt.Errorf("publish database snapshot: %w", err)
	}
	published = true
	if err := syncSnapshotDirectory(filepath.Dir(path)); err != nil {
		return &SnapshotPublishedError{Path: path, Err: err}
	}
	return nil
}

// syncSnapshotDirectory flushes the directory entry that names a published
// file, so the publication survives a crash. Windows has no supported way
// to flush a directory: FlushFileBuffers on a directory handle fails, so on
// Windows this step is a deliberate, documented no-op and durability rests
// on the file-level Sync performed before publication. On every other
// platform the directory is opened, synced, and closed, and genuine errors
// are reported.
func syncSnapshotDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func checkSnapshotColumns(ctx context.Context, db *sql.DB, table string, expected []string) (err error) {
	var kind string
	if err := db.QueryRowContext(ctx, `SELECT type FROM sqlite_schema WHERE name=?`, table).Scan(&kind); err != nil {
		return fmt.Errorf("incompatible database schema: table %s: %w", table, err)
	}
	if kind != "table" {
		return fmt.Errorf("incompatible database schema: %s is not a table", table)
	}
	rows, err := db.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, column := range expected {
		if !columns[column] {
			return fmt.Errorf("incompatible database schema: missing %s.%s", table, column)
		}
	}
	return nil
}

func requireNewDatabasePath(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			return fmt.Errorf("destination or SQLite sidecar already exists: %s", path+suffix)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// The driver exposes online backup on its connection without exporting the
// concrete connection type. sql.Conn.Raw pins it for the entire backup lifetime.
func copySQLiteSnapshot(ctx context.Context, source *sql.DB, destination string) (err error) {
	conn, err := source.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	return conn.Raw(func(raw any) (err error) {
		driver, ok := raw.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("SQLite driver does not support online backup")
		}
		backup, err := driver.NewBackup("file:" + escapeSQLiteURIPath(destination) + "?mode=rwc")
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, backup.Finish()) }()
		busyRetries := 0
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			more, err := backup.Step(128)
			if err != nil {
				var sqliteErr *sqlite.Error
				if !errors.As(err, &sqliteErr) || (sqliteErr.Code()&255 != 5 && sqliteErr.Code()&255 != 6) || busyRetries >= 50 {
					return err
				}
				busyRetries++
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(20 * time.Millisecond):
				}
				continue
			}
			busyRetries = 0
			if !more {
				return nil
			}
		}
	})
}

func checkSnapshot(ctx context.Context, path string) (err error) {
	db, err := sql.Open("sqlite", "file:"+escapeSQLiteURIPath(path)+"?mode=rw")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer func() { err = errors.Join(err, db.Close()) }()
	// Materialize any WAL and leave a standalone file before publication.
	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode=DELETE`).Scan(&mode); err != nil {
		return err
	}
	if mode != "delete" {
		return fmt.Errorf("snapshot journal mode is %q, want delete", mode)
	}
	var integrity string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return fmt.Errorf("check database integrity: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("database integrity check failed: %s", integrity)
	}
	// Inspect metadata: SQLite may otherwise interpret a missing double-quoted
	// column as a string literal and let SELECT ... LIMIT 0 succeed.
	for _, table := range []struct {
		name    string
		columns []string
	}{
		{"plasmids", PlasmidCSVHeader},
		{"ledger", []string{"id", "plasmid_id", "ts", "actor", "action", "delta", "stock_after", "note"}},
		{"eln_links", []string{"id", "plasmid_id", "ts", "kind", "title", "url", "note"}},
	} {
		if err := checkSnapshotColumns(ctx, db, table.name, table.columns); err != nil {
			return err
		}
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	if rows.Next() {
		return errors.New("database foreign key check failed")
	}
	return rows.Err()
}
