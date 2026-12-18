package plasmids

import (
	"context"
	"errors"
	"math"
	"testing"
)

func mustCreatePlasmidWithStock(t *testing.T, st *Store, stock float64) int64 {
	t.Helper()
	return mustUpsert(t, st, Plasmid{Name: "tx-test", Vector: "v", Insert: "i", Stock: stock, Unit: "µl"})
}

func ledgerCount(t *testing.T, st *Store, plasmidID int64) int {
	t.Helper()
	items, err := st.LedgerByPlasmid(plasmidID, 100)
	if err != nil {
		t.Fatalf("LedgerByPlasmid(%d) error = %v", plasmidID, err)
	}
	return len(items)
}

func latestLedgerEntry(t *testing.T, st *Store, plasmidID int64) LedgerEntry {
	t.Helper()
	items, err := st.LedgerByPlasmid(plasmidID, 1)
	if err != nil {
		t.Fatalf("LedgerByPlasmid(%d) error = %v", plasmidID, err)
	}
	if len(items) != 1 {
		t.Fatalf("LedgerByPlasmid(%d) returned %d items, want 1", plasmidID, len(items))
	}
	return items[0]
}

func TestConsumeCreatesSingleLedgerEntry(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	before := ledgerCount(t, st, id)

	if err := st.Consume(id, 3); err != nil {
		t.Fatalf("Consume() error = %v", err)
	}

	got := loadOne(t, st, id)
	if got.Stock != 7 {
		t.Fatalf("Stock after consume = %v, want 7", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before+1 {
		t.Fatalf("ledger count after consume = %d, want %d", after, before+1)
	}

	entry := latestLedgerEntry(t, st, id)
	if entry.Action != "consume" {
		t.Fatalf("latest action = %q, want consume", entry.Action)
	}
	if math.Abs(entry.Delta-(-3)) > 1e-9 {
		t.Fatalf("latest delta = %v, want -3", entry.Delta)
	}
	if math.Abs(entry.StockAfter-7) > 1e-9 {
		t.Fatalf("latest stock_after = %v, want 7", entry.StockAfter)
	}
}

func TestConsumeRejectsNonPositiveDelta(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	before := ledgerCount(t, st, id)

	for _, delta := range []float64{0, -1} {
		if err := st.Consume(id, delta); err == nil {
			t.Fatalf("Consume(%v) error = nil, want error", delta)
		}
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("Stock after rejected consume = %v, want 10", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after rejected consume = %d, want %d", after, before)
	}
}

func TestConsumeMissingPlasmidReturnsError(t *testing.T) {
	st := newTestStore(t)
	if err := st.Consume(999999, 1); err == nil {
		t.Fatal("Consume(missing id) error = nil, want error")
	}
}

func TestUpdateByIDLogsPositiveStockDelta(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 5)
	before := ledgerCount(t, st, id)

	p := loadOne(t, st, id)
	p.Stock = 9
	if _, err := st.UpdateByID(&p); err != nil {
		t.Fatalf("UpdateByID() error = %v", err)
	}

	got := loadOne(t, st, id)
	if got.Stock != 9 {
		t.Fatalf("updated stock = %v, want 9", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before+1 {
		t.Fatalf("ledger count after update = %d, want %d", after, before+1)
	}

	entry := latestLedgerEntry(t, st, id)
	if entry.Action != "update" {
		t.Fatalf("latest action = %q, want update", entry.Action)
	}
	if math.Abs(entry.Delta-4) > 1e-9 {
		t.Fatalf("latest delta = %v, want 4", entry.Delta)
	}
	if math.Abs(entry.StockAfter-9) > 1e-9 {
		t.Fatalf("latest stock_after = %v, want 9", entry.StockAfter)
	}
}

func TestUpdateByIDNoLedgerWhenStockUnchanged(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 5)
	before := ledgerCount(t, st, id)

	p := loadOne(t, st, id)
	p.Comment = "updated without stock change"
	if _, err := st.UpdateByID(&p); err != nil {
		t.Fatalf("UpdateByID() error = %v", err)
	}

	got := loadOne(t, st, id)
	if got.Comment != "updated without stock change" {
		t.Fatalf("updated comment = %q", got.Comment)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after no-stock update = %d, want %d", after, before)
	}
}

func TestUpdateByIDRejectsNegativeStockBeforeWrite(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 5)
	before := ledgerCount(t, st, id)

	p := loadOne(t, st, id)
	p.Stock = -1
	if _, err := st.UpdateByID(&p); err == nil {
		t.Fatal("UpdateByID(negative stock) error = nil, want error")
	}

	got := loadOne(t, st, id)
	if got.Stock != 5 {
		t.Fatalf("stock after rejected update = %v, want 5", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after rejected update = %d, want %d", after, before)
	}
}

func TestDeleteRemovesPlasmidAndCascadesLedger(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 12)
	if err := st.Consume(id, 1); err != nil {
		t.Fatalf("Consume() error = %v", err)
	}

	removed, err := st.Delete(id)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if removed != 1 {
		t.Fatalf("Delete() rows affected = %d, want 1", removed)
	}

	items, err := st.LoadByIDs([]int64{id})
	if err != nil {
		t.Fatalf("LoadByIDs() error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("LoadByIDs() returned %d items, want 0", len(items))
	}
	if after := ledgerCount(t, st, id); after != 0 {
		t.Fatalf("ledger count after delete = %d, want 0 due to ON DELETE CASCADE", after)
	}
}

func TestDeleteZeroStockStillBehavesConsistently(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 0)

	removed, err := st.Delete(id)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if removed != 1 {
		t.Fatalf("Delete() rows affected = %d, want 1", removed)
	}
	if after := ledgerCount(t, st, id); after != 0 {
		t.Fatalf("ledger count after delete = %d, want 0 due to ON DELETE CASCADE", after)
	}
}

func TestDeleteMissingIDReturnsZeroWithoutError(t *testing.T) {
	st := newTestStore(t)
	removed, err := st.Delete(999999)
	if err != nil {
		t.Fatalf("Delete(missing id) error = %v, want nil", err)
	}
	if removed != 0 {
		t.Fatalf("Delete(missing id) rows affected = %d, want 0", removed)
	}
}

func TestConsumeContextCancelledBeforeBegin(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	before := ledgerCount(t, st, id)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := st.ConsumeContext(ctx, id, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("ConsumeContext() error = %v, want context.Canceled", err)
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("stock after canceled consume = %v, want 10", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after canceled consume = %d, want %d", after, before)
	}
}

func TestDeleteContextCancelledBeforeBegin(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	before := ledgerCount(t, st, id)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	removed, err := st.DeleteContext(ctx, id)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("DeleteContext() error = %v, want context.Canceled", err)
	}
	if removed != 0 {
		t.Fatalf("DeleteContext() rows affected = %d, want 0", removed)
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("stock after canceled delete = %v, want 10", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after canceled delete = %d, want %d", after, before)
	}
}

func TestUpdateByIDContextCancelledBeforeBegin(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	before := ledgerCount(t, st, id)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := loadOne(t, st, id)
	p.Stock = 11
	if _, err := st.UpdateByIDContext(ctx, &p); !errors.Is(err, context.Canceled) {
		t.Fatalf("UpdateByIDContext() error = %v, want context.Canceled", err)
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("stock after canceled update = %v, want 10", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after canceled update = %d, want %d", after, before)
	}
}

func installLedgerInsertFailureTrigger(t *testing.T, st *Store) {
	t.Helper()
	_, err := st.db.Exec(`
CREATE TRIGGER fail_ledger_insert
BEFORE INSERT ON ledger
BEGIN
	SELECT RAISE(ABORT, 'forced ledger failure');
END;
`)
	if err != nil {
		t.Fatalf("create fail_ledger_insert trigger error = %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.db.Exec(`DROP TRIGGER IF EXISTS fail_ledger_insert`)
	})
}

func TestConsumeIsAtomicWhenLedgerWriteFails(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	installLedgerInsertFailureTrigger(t, st)
	before := ledgerCount(t, st, id)

	err := st.Consume(id, 3)
	if err == nil {
		t.Fatal("Consume() error = nil, want forced ledger failure")
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("stock after failed consume = %v, want 10", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after failed consume = %d, want %d", after, before)
	}
}

func TestUpdateByIDIsAtomicWhenLedgerWriteFails(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	installLedgerInsertFailureTrigger(t, st)
	before := ledgerCount(t, st, id)

	p := loadOne(t, st, id)
	p.Stock = 15
	p.Comment = "should rollback"
	if _, err := st.UpdateByID(&p); err == nil {
		t.Fatal("UpdateByID() error = nil, want forced ledger failure")
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("stock after failed update = %v, want 10", got.Stock)
	}
	if got.Comment == "should rollback" {
		t.Fatalf("comment after failed update = %q, want rollback", got.Comment)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after failed update = %d, want %d", after, before)
	}
}

func TestDeleteIsAtomicWhenLedgerWriteFails(t *testing.T) {
	st := newTestStore(t)
	id := mustCreatePlasmidWithStock(t, st, 10)
	installLedgerInsertFailureTrigger(t, st)
	before := ledgerCount(t, st, id)

	removed, err := st.Delete(id)
	if err == nil {
		t.Fatal("Delete() error = nil, want forced ledger failure")
	}
	if removed != 0 {
		t.Fatalf("Delete() rows affected = %d, want 0", removed)
	}

	got := loadOne(t, st, id)
	if got.Stock != 10 {
		t.Fatalf("stock after failed delete = %v, want 10", got.Stock)
	}
	if after := ledgerCount(t, st, id); after != before {
		t.Fatalf("ledger count after failed delete = %d, want %d", after, before)
	}
}
