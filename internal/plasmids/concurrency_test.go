package plasmids

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	sqlite "modernc.org/sqlite"
)

// SQLITE_BUSY (5): a write cannot take the WAL write lock — immediately with
// busy_timeout(0), after the busy handler gives up otherwise. SQLITE_BUSY_SNAPSHOT (517):
// a deferred transaction's read snapshot went stale after a foreign commit;
// busy_timeout does not retry it. It made concurrent Upsert flaky before
// Store transactions became writer-first.
const (
	sqliteBusyCode         = 5
	sqliteBusySnapshotCode = 517
)

func assertSQLiteResultCode(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected SQLite result code %d, got nil error", want)
	}
	var serr *sqlite.Error
	if !errors.As(err, &serr) {
		t.Fatalf("error %v is not *sqlite.Error, want result code %d", err, want)
	}
	if serr.Code() != want {
		t.Fatalf("error %v has SQLite result code %d, want %d", err, serr.Code(), want)
	}
}

// ledgerEntryByAction returns the single ledger entry with the given action.
// LedgerByPlasmid orders only by ts DESC, so rows written in the same
// millisecond have no deterministic order; the expected row must be selected
// by action, not by position or a small LIMIT.
func ledgerEntryByAction(t *testing.T, st *Store, id int64, action string) LedgerEntry {
	t.Helper()
	entries, err := st.LedgerByPlasmid(id, 100)
	if err != nil {
		t.Fatalf("LedgerByPlasmid(%d) error = %v", id, err)
	}
	var matches int
	var found LedgerEntry
	for _, e := range entries {
		if e.Action == action {
			matches++
			found = e
		}
	}
	if matches != 1 {
		t.Fatalf("ledger entries with action %q = %d, want 1", action, matches)
	}
	return found
}

// productionDSNWithOverrides derives a test DSN from the production
// sqliteFileDSN, rewriting only busy_timeout and (when txlock is non-empty)
// _txlock, so contention tests keep the production pragma set — notably
// _txlock=immediate — while controlling the lock-wait budget or mode.
func productionDSNWithOverrides(t *testing.T, dbPath string, busyTimeoutMS int, txlock string) string {
	t.Helper()
	production := sqliteFileDSN(dbPath)
	u, err := url.Parse(production)
	if err != nil {
		t.Fatalf("url.Parse(%q) error = %v", production, err)
	}
	q := u.Query()
	pragmas := q["_pragma"]
	for i, p := range pragmas {
		if strings.HasPrefix(p, "busy_timeout(") {
			pragmas[i] = fmt.Sprintf("busy_timeout(%d)", busyTimeoutMS)
		}
	}
	q["_pragma"] = pragmas
	if txlock != "" {
		q.Set("_txlock", txlock)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// newTestStoreWithBusyTimeout opens a Store on a database file (initializing
// the schema if the file is new) with the production pragmas but a test-only
// busy_timeout, so operations expected to hit a foreign writer's lock fail
// promptly instead of waiting out the production budget.
func newTestStoreWithBusyTimeout(t *testing.T, dbPath string, busyTimeoutMS int) *Store {
	t.Helper()
	db, err := sql.Open("sqlite", productionDSNWithOverrides(t, dbPath, busyTimeoutMS, ""))
	if err != nil {
		t.Fatalf("sql.Open(busy_timeout store) error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("busy_timeout store Close() error = %v", err)
		}
	})
	if _, err := db.Exec(schemaSQL); err != nil {
		t.Fatalf("schema init error = %v", err)
	}
	return &Store{db: db}
}

// openWarmSQLiteDB opens a single-connection SQLite DB, registers its cleanup,
// and pings it so DSN pragma initialization happens before any contention in
// the test — otherwise SQLITE_BUSY from pragma setup could masquerade as
// contention from BeginTx.
func openWarmSQLiteDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	db.SetMaxOpenConns(1)
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
	return db
}

// beginTxWithRollbackCleanup begins a transaction and registers a rollback
// cleanup that runs even if the test fails before an explicit commit, so no
// probe transaction is left open. The error is returned rather than fataled
// so callers can assert on expected failures; a transaction that unexpectedly
// succeeds is still rolled back.
func beginTxWithRollbackCleanup(t *testing.T, db *sql.DB) (*sql.Tx, error) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if tx != nil {
		t.Cleanup(func() {
			if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
				t.Errorf("tx Rollback() error = %v", err)
			}
		})
	}
	return tx, err
}

// foreignWriteLock reproduces contention from another process: a warmed
// single-connection DB on the same file with the production DSN. begin takes
// the WAL write lock (BEGIN IMMEDIATE via the production _txlock), exec
// stages writes inside the open transaction, commit publishes and releases.
// Cleanup always rolls the transaction back, even after a failing test.
type foreignWriteLock struct {
	db *sql.DB
	tx *sql.Tx
}

func newForeignWriteLock(t *testing.T, dbPath string) *foreignWriteLock {
	t.Helper()
	return &foreignWriteLock{db: openWarmSQLiteDB(t, sqliteFileDSN(dbPath))}
}

func (l *foreignWriteLock) begin(t *testing.T) {
	t.Helper()
	if l.tx != nil {
		t.Fatal("foreign write lock already held")
	}
	tx, err := beginTxWithRollbackCleanup(t, l.db)
	if err != nil {
		t.Fatalf("foreign writer BeginTx() error = %v", err)
	}
	l.tx = tx
}

// exec stages a write inside the open transaction; once it returns, the
// foreign write lock is known to be held.
func (l *foreignWriteLock) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if l.tx == nil {
		t.Fatal("foreign write lock not held")
	}
	if _, err := l.tx.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("foreign writer exec %q error = %v", query, err)
	}
}

func (l *foreignWriteLock) commit(t *testing.T) {
	t.Helper()
	if l.tx == nil {
		t.Fatal("foreign write lock not held")
	}
	if err := l.tx.Commit(); err != nil {
		t.Fatalf("foreign writer Commit() error = %v", err)
	}
	l.tx = nil
}

func TestConcurrentUpsertSameKey(t *testing.T) {
	st := newTestStore(t)

	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := st.Upsert(&Plasmid{
				Name:    "same-key",
				Vector:  "v1",
				Insert:  "i1",
				Owner:   fmt.Sprintf("owner-%d", i),
				Stock:   float64(i + 1),
				Unit:    "µl",
				Comment: fmt.Sprintf("comment-%d", i),
			})
			errCh <- err
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent Upsert() error = %v", err)
		}
	}

	items, err := st.List(ListOptions{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0].Name != "same-key" || items[0].Vector != "v1" || items[0].Insert != "i1" {
		t.Fatalf("final item = %+v", items[0])
	}
}

// TestConcurrentConsumeSamePlasmid is simultaneous stress coverage with
// order-independent invariants: stock clamps at zero, every consume delta
// stays within [-2, 0], stock_after never goes negative, and the consume
// deltas sum to the exact 10 -> 0 reduction. The ledger holds one create row
// plus one consume row per worker; rows are classified by action because
// LedgerByPlasmid's ts DESC ordering leaves same-millisecond ties in an
// arbitrary order. Lock-holder contention is covered by
// TestConsumeUnderForeignWriteLock.
func TestConcurrentConsumeSamePlasmid(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "concurrent-consume", Vector: "v", Insert: "i", Stock: 10, Unit: "µl"})

	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- st.Consume(id, 2)
		}()
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent Consume() error = %v", err)
		}
	}

	got := loadOne(t, st, id)
	if got.Stock != 0 {
		t.Fatalf("final stock = %v, want 0 (clamped at zero)", got.Stock)
	}
	entries, err := st.LedgerByPlasmid(id, workers+1)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	if len(entries) != workers+1 {
		t.Fatalf("ledger entries = %d, want %d (one create plus %d consumes)", len(entries), workers+1, workers)
	}
	consumes, creates := 0, 0
	var sum float64
	for _, e := range entries {
		switch e.Action {
		case "create":
			creates++
			if math.Abs(e.Delta-10) > 1e-9 || math.Abs(e.StockAfter-10) > 1e-9 {
				t.Fatalf("create ledger entry = delta %v stock_after %v, want delta 10 stock_after 10", e.Delta, e.StockAfter)
			}
		case "consume":
			consumes++
			if e.Delta > 0 || e.Delta < -2 {
				t.Fatalf("consume delta = %v, want within [-2, 0]", e.Delta)
			}
			if e.StockAfter < 0 {
				t.Fatalf("ledger stock_after = %v, want >= 0", e.StockAfter)
			}
			sum += e.Delta
		default:
			t.Fatalf("unexpected ledger action %q", e.Action)
		}
	}
	if consumes != workers {
		t.Fatalf("consume ledger entries = %d, want %d", consumes, workers)
	}
	if creates != 1 {
		t.Fatalf("create ledger entries = %d, want 1", creates)
	}
	if math.Abs(sum+10) > 1e-9 {
		t.Fatalf("sum of consume deltas = %v, want -10 (the 10 -> 0 reduction)", sum)
	}
}

// TestConcurrentListAndUpdate is simultaneous stress coverage: WAL readers
// always see the committed row, updates serialize through the write lock, and
// the final state is deterministic even though the winning writer is not.
// Lock-holder contention is covered by TestUpdateByIDUnderForeignWriteLock.
func TestConcurrentListAndUpdate(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "concurrent-update", Vector: "v", Insert: "i", Stock: 5, Unit: "µl"})

	const readers = 6
	const writers = 4
	const iterations = 20

	var wg sync.WaitGroup
	errCh := make(chan error, readers+writers)

	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range iterations {
				items, err := st.List(ListOptions{SortBy: "id", Asc: true})
				if err != nil {
					errCh <- err
					return
				}
				if len(items) == 0 {
					errCh <- fmt.Errorf("List() returned no items during concurrent read")
					return
				}
			}
			errCh <- nil
		}()
	}

	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := range iterations {
				items, err := st.LoadByIDs([]int64{id})
				if err != nil {
					errCh <- err
					return
				}
				if len(items) != 1 {
					errCh <- fmt.Errorf("LoadByIDs(%d) returned %d items, want 1", id, len(items))
					return
				}
				p := items[0]
				p.Comment = fmt.Sprintf("writer-%d-step-%d", i, j)
				if _, err := st.UpdateByID(&p); err != nil {
					errCh <- err
					return
				}
			}
			errCh <- nil
		}(i)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent List/Update error = %v", err)
		}
	}

	got := loadOne(t, st, id)
	if got.Name != "concurrent-update" {
		t.Fatalf("final item = %+v", got)
	}
	if got.Stock != 5 {
		t.Fatalf("final stock = %v, want 5 (writers must not change stock)", got.Stock)
	}
	if !regexp.MustCompile(`^writer-\d+-step-\d+$`).MatchString(got.Comment) {
		t.Fatalf("final comment = %q, want a writer-i-step-j value", got.Comment)
	}
}

// TestWriterFirstLockBehaviorPreventsBusySnapshotRace pins, at the connection
// level and without timing assumptions, the locking behavior the production
// writer-first DSN relies on: a deferred transaction that read inside the
// transaction fails with SQLITE_BUSY_SNAPSHOT (517) when a foreign writer
// commits behind its snapshot — the failure mode that made concurrent Upsert
// flaky before _txlock=immediate — while the production DSN's BEGIN IMMEDIATE
// instead contends for the write lock up front (SQLITE_BUSY even at
// busy_timeout(0)), and a deferred BEGIN under the same held lock succeeds.
// Store transactions run through the immediate DSN, so the stale-snapshot
// interleaving is unreachable for them; post-release write behavior is
// covered by the Store-level lock tests below.
func TestWriterFirstLockBehaviorPreventsBusySnapshotRace(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "lockbehavior.db")
	st := newTestStoreWithBusyTimeout(t, dbPath, 0)
	id := mustUpsert(t, st, Plasmid{Name: "lock-behavior", Vector: "v", Insert: "i", Stock: 10, Unit: "µl"})

	// Warm every tested connection before the foreign lock is taken.
	deferDB := openWarmSQLiteDB(t, productionDSNWithOverrides(t, dbPath, 0, "deferred"))
	immediateDB := openWarmSQLiteDB(t, productionDSNWithOverrides(t, dbPath, 0, ""))

	// Deferred leg: snapshot inside the transaction, a foreign commit lands
	// behind it, and the deferred write fails with SQLITE_BUSY_SNAPSHOT.
	deferTx, err := beginTxWithRollbackCleanup(t, deferDB)
	if err != nil {
		t.Fatalf("deferred BeginTx() error = %v", err)
	}
	var snapshot float64
	if err := deferTx.QueryRow(`SELECT stock FROM plasmids WHERE id=?`, id).Scan(&snapshot); err != nil {
		t.Fatalf("deferred snapshot SELECT error = %v", err)
	}
	if snapshot != 10 {
		t.Fatalf("deferred snapshot stock = %v, want 10", snapshot)
	}

	lock := newForeignWriteLock(t, dbPath)
	lock.begin(t)
	lock.exec(t, `UPDATE plasmids SET stock=20 WHERE id=?`, id)
	lock.commit(t)

	_, err = deferTx.Exec(`UPDATE plasmids SET stock=30 WHERE id=?`, id)
	assertSQLiteResultCode(t, err, sqliteBusySnapshotCode)
	// Free the pooled connection for the deferred probe below; the rollback
	// cleanup remains as a safety net if the assertion above failed.
	if err := deferTx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Fatalf("deferred tx Rollback() error = %v", err)
	}

	// Writer-first leg: with the write lock held, the production DSN's
	// BEGIN IMMEDIATE contends for the lock immediately, while a deferred
	// BEGIN under the same conditions still succeeds.
	lock.begin(t)
	lock.exec(t, `UPDATE plasmids SET stock=40 WHERE id=?`, id)

	_, err = beginTxWithRollbackCleanup(t, immediateDB)
	assertSQLiteResultCode(t, err, sqliteBusyCode)

	if _, err := beginTxWithRollbackCleanup(t, deferDB); err != nil {
		t.Fatalf("deferred BEGIN while foreign writer holds lock = %v, want success (deferred BEGIN takes no lock)", err)
	}
}

// TestUpdateByIDUnderForeignWriteLock pins the Store's behavior when a
// foreign writer holds the WAL write lock across an update: reads see only
// committed data, the update surfaces SQLITE_BUSY without touching stock or
// ledger, and after release the update applies to the freshly committed
// state — the ledger delta is measured from the committed stock, not the
// stale one. The deferred-vs-writer-first lock behavior is pinned separately
// in TestWriterFirstLockBehaviorPreventsBusySnapshotRace.
func TestUpdateByIDUnderForeignWriteLock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "update-lock.db")
	st := newTestStoreWithBusyTimeout(t, dbPath, 0)
	id := mustUpsert(t, st, Plasmid{Name: "interleave", Vector: "v", Insert: "i", Stock: 1, Unit: "µl"})

	lock := newForeignWriteLock(t, dbPath)
	lock.begin(t)
	lock.exec(t, `UPDATE plasmids SET stock=2 WHERE id=?`, id)

	// WAL reads are unaffected by the held write lock and see committed data only.
	if got := loadOne(t, st, id); got.Stock != 1 {
		t.Fatalf("stock while foreign writer holds lock = %v, want committed 1", got.Stock)
	}

	// The update cannot take the write lock: it surfaces SQLITE_BUSY and
	// leaves stock and ledger untouched.
	p := loadOne(t, st, id)
	p.Stock = 5
	_, err := st.UpdateByID(&p)
	assertSQLiteResultCode(t, err, sqliteBusyCode)
	if got := loadOne(t, st, id); got.Stock != 1 {
		t.Fatalf("stock after busy UpdateByID() = %v, want 1 (failed update must not write)", got.Stock)
	}
	if n := ledgerCount(t, st, id); n != 1 {
		t.Fatalf("ledger count after busy UpdateByID() = %d, want 1 (only the create entry)", n)
	}

	// Release: the foreign write becomes the committed state. The update now
	// applies to it — stock 2 -> 5, and the ledger delta must be 3 (from the
	// committed stock 2), not 4 (from the stale stock 1).
	lock.commit(t)
	if _, err := st.UpdateByID(&p); err != nil {
		t.Fatalf("UpdateByID() after lock release = %v", err)
	}
	got := loadOne(t, st, id)
	if got.Stock != 5 {
		t.Fatalf("final stock = %v, want 5", got.Stock)
	}
	if n := ledgerCount(t, st, id); n != 2 {
		t.Fatalf("ledger count = %d, want 2 (create + one update)", n)
	}
	entry := ledgerEntryByAction(t, st, id, "update")
	if math.Abs(entry.Delta-3) > 1e-9 || math.Abs(entry.StockAfter-5) > 1e-9 {
		t.Fatalf("update ledger entry = delta %v stock_after %v, want delta 3 stock_after 5", entry.Delta, entry.StockAfter)
	}
	ledgerEntryByAction(t, st, id, "create")
}

// TestConsumeUnderForeignWriteLock pins Consume under a held foreign write
// lock and the insufficient-stock invariant after release: a locked Consume
// surfaces SQLITE_BUSY without writing, and after release Consume applies to
// the committed stock, clamping at zero and ledgering exactly the realized
// reduction — never a negative stock.
func TestConsumeUnderForeignWriteLock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "consume-lock.db")
	st := newTestStoreWithBusyTimeout(t, dbPath, 0)
	id := mustUpsert(t, st, Plasmid{Name: "consume-lock", Vector: "v", Insert: "i", Stock: 1, Unit: "µl"})

	lock := newForeignWriteLock(t, dbPath)
	lock.begin(t)
	lock.exec(t, `UPDATE plasmids SET stock=3 WHERE id=?`, id)

	// WAL reads are unaffected by the held write lock and see committed data only.
	if got := loadOne(t, st, id); got.Stock != 1 {
		t.Fatalf("stock while foreign writer holds lock = %v, want committed 1", got.Stock)
	}

	// The locked Consume surfaces SQLITE_BUSY and writes nothing.
	err := st.Consume(id, 5)
	assertSQLiteResultCode(t, err, sqliteBusyCode)
	if got := loadOne(t, st, id); got.Stock != 1 {
		t.Fatalf("stock after busy Consume() = %v, want 1 (failed consume must not write)", got.Stock)
	}
	if n := ledgerCount(t, st, id); n != 1 {
		t.Fatalf("ledger count after busy Consume() = %d, want 1 (only the create entry)", n)
	}

	// Release: committed stock is 3. Consuming 5 clamps at zero; the ledger
	// records exactly the realized -3 reduction.
	lock.commit(t)
	if err := st.Consume(id, 5); err != nil {
		t.Fatalf("Consume() after lock release = %v", err)
	}
	got := loadOne(t, st, id)
	if got.Stock != 0 {
		t.Fatalf("final stock = %v, want 0 (clamped, never negative)", got.Stock)
	}
	entry := ledgerEntryByAction(t, st, id, "consume")
	if math.Abs(entry.Delta+3) > 1e-9 || math.Abs(entry.StockAfter) > 1e-9 {
		t.Fatalf("consume ledger entry = delta %v stock_after %v, want delta -3 stock_after 0", entry.Delta, entry.StockAfter)
	}
	ledgerEntryByAction(t, st, id, "create")
	if n := ledgerCount(t, st, id); n != 2 {
		t.Fatalf("ledger count = %d, want 2 (create + one consume)", n)
	}
}

// TestUpsertSurfacesBusyWhenForeignWriterHoldsLock pins the behavior under
// remaining legitimate multi-process contention: when a foreign writer holds
// the WAL write lock beyond the Store busy_timeout and the Upsert retry
// budget, Upsert surfaces SQLITE_BUSY instead of hanging or corrupting data.
// Readers are unaffected while the lock is held; after release the write
// succeeds against the committed state.
func TestUpsertSurfacesBusyWhenForeignWriterHoldsLock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "contention.db")
	st := newTestStoreWithBusyTimeout(t, dbPath, 0)
	id := mustUpsert(t, st, Plasmid{Name: "contention", Vector: "v", Insert: "i", Stock: 10, Unit: "µl"})

	lock := newForeignWriteLock(t, dbPath)
	lock.begin(t)
	lock.exec(t, `UPDATE plasmids SET stock=20 WHERE id=?`, id)

	// Readers are not blocked by the held write lock (WAL) and still see the
	// committed state.
	items, err := st.List(ListOptions{})
	if err != nil {
		t.Fatalf("List() while foreign writer holds lock = %v", err)
	}
	if len(items) != 1 || items[0].Stock != 10 {
		t.Fatalf("List() during held lock = %+v, want single item with stock 10", items)
	}

	// The write path exhausts its retry budget while the lock is held and
	// surfaces the busy error to the caller.
	p := loadOne(t, st, id)
	p.Stock = 30
	_, _, err = st.UpsertContext(context.Background(), &p)
	assertSQLiteResultCode(t, err, sqliteBusyCode)

	// After release, the write succeeds against the committed state.
	lock.commit(t)
	if _, _, err := st.UpsertContext(context.Background(), &p); err != nil {
		t.Fatalf("Upsert() after lock release = %v", err)
	}
	got := loadOne(t, st, id)
	if got.Stock != 30 {
		t.Fatalf("final stock = %v, want 30", got.Stock)
	}
}
