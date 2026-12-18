package plasmids

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

// TestInsertPlasmidCopyOnceConflictDoesNotMutate pins the insert-only copy
// contract: a colliding unique key is reported as a conflict and the existing
// record and its ledger stay untouched. This is the state a concurrent copy
// that won the same candidate name leaves behind for the loser.
func TestInsertPlasmidCopyOnceConflictDoesNotMutate(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "collide", Vector: "v", Insert: "i", Stock: 7, Comment: "original", Owner: "keeper", Unit: "µl"})
	before := loadOne(t, st, id)
	beforeLedger := ledgerCount(t, st, id)

	invader := Plasmid{Name: "collide", Vector: "v", Insert: "i", Stock: 99, Comment: "invader", Owner: "loser", Unit: "µl"}
	newID, conflict, err := st.insertPlasmidCopyOnce(context.Background(), &invader)
	if err != nil {
		t.Fatalf("insertPlasmidCopyOnce() error = %v", err)
	}
	if !conflict {
		t.Fatal("insertPlasmidCopyOnce() conflict = false, want true for a taken key")
	}
	if newID != 0 {
		t.Fatalf("insertPlasmidCopyOnce() id = %d, want 0 on conflict", newID)
	}
	if after := loadOne(t, st, id); !reflect.DeepEqual(after, before) {
		t.Fatalf("existing record mutated by a conflicting copy:\nbefore = %+v\nafter  = %+v", before, after)
	}
	if got := ledgerCount(t, st, id); got != beforeLedger {
		t.Fatalf("ledger count = %d, want %d (a rejected copy must not log)", got, beforeLedger)
	}
	if n, err := st.Count(ListOptions{}); err != nil {
		t.Fatalf("Count() error = %v", err)
	} else if n != 1 {
		t.Fatalf("plasmid count = %d, want 1 (no extra row)", n)
	}
}

// TestDuplicatePlasmidSkipsTakenCandidateWithoutMutation covers the duplicate
// entry path: with "p1 (copy)" already stored (as a concurrent duplicate that
// won the same candidate would leave it), DuplicatePlasmid must create
// "p1 (copy) 2" and leave the taken record, the source record, and both ledgers
// untouched.
func TestDuplicatePlasmidSkipsTakenCandidateWithoutMutation(t *testing.T) {
	st := newTestStore(t)
	srcID := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i", Stock: 5, Comment: "source", Owner: "src-owner", Unit: "µl"})
	takenID := mustUpsert(t, st, Plasmid{Name: "p1 (copy)", Vector: "v", Insert: "i", Stock: 9, Comment: "taken", Owner: "keeper", Unit: "µl"})

	beforeSrc := loadOne(t, st, srcID)
	beforeTaken := loadOne(t, st, takenID)
	beforeTakenLedger := ledgerCount(t, st, takenID)

	dupID, err := st.DuplicatePlasmid(srcID)
	if err != nil {
		t.Fatalf("DuplicatePlasmid() error = %v", err)
	}
	dup := loadOne(t, st, dupID)
	if dup.Name != "p1 (copy) 2" {
		t.Fatalf("duplicate name = %q, want %q", dup.Name, "p1 (copy) 2")
	}
	if dup.Stock != 5 || dup.Comment != "source" || dup.Owner != "src-owner" || dup.Vector != "v" || dup.Insert != "i" {
		t.Fatalf("duplicate = %+v, want a copy of the source record", dup)
	}
	if after := loadOne(t, st, takenID); !reflect.DeepEqual(after, beforeTaken) {
		t.Fatalf("taken record mutated:\nbefore = %+v\nafter  = %+v", beforeTaken, after)
	}
	if got := ledgerCount(t, st, takenID); got != beforeTakenLedger {
		t.Fatalf("taken ledger count = %d, want %d", got, beforeTakenLedger)
	}
	if after := loadOne(t, st, srcID); !reflect.DeepEqual(after, beforeSrc) {
		t.Fatalf("source record mutated:\nbefore = %+v\nafter  = %+v", beforeSrc, after)
	}
	entries, err := st.LedgerByPlasmid(dupID, 10)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	if len(entries) != 1 || entries[0].Action != "create" || entries[0].Delta != 5 || entries[0].StockAfter != 5 {
		t.Fatalf("duplicate ledger = %+v, want one create entry with stock_after 5", entries)
	}
	if n, err := st.Count(ListOptions{}); err != nil {
		t.Fatalf("Count() error = %v", err)
	} else if n != 3 {
		t.Fatalf("plasmid count = %d, want 3", n)
	}
}

// TestInsertAsRenamedCopySkipsTakenCandidateWithoutMutation covers the
// import-copy entry path with the "(imported copy)" convention: a taken first
// candidate advances to the numbered name instead of updating the record that
// holds it.
func TestInsertAsRenamedCopySkipsTakenCandidateWithoutMutation(t *testing.T) {
	st := newTestStore(t)
	takenID := mustUpsert(t, st, Plasmid{Name: "base (imported copy)", Vector: "v", Insert: "i", Stock: 9, Comment: "taken", Owner: "keeper", Unit: "µl"})
	beforeTaken := loadOne(t, st, takenID)
	beforeTakenLedger := ledgerCount(t, st, takenID)

	incoming := Plasmid{Name: "base", Vector: "v", Insert: "i", Stock: 3, Comment: "imported", Unit: "µl"}
	id, name, err := st.InsertAsRenamedCopyContext(context.Background(), &incoming)
	if err != nil {
		t.Fatalf("InsertAsRenamedCopyContext() error = %v", err)
	}
	if name != "base (imported copy) 2" {
		t.Fatalf("name = %q, want %q", name, "base (imported copy) 2")
	}
	created := loadOne(t, st, id)
	if created.Name != "base (imported copy) 2" || created.Stock != 3 || created.Comment != "imported" {
		t.Fatalf("created copy = %+v, want the imported data under the second candidate name", created)
	}
	if after := loadOne(t, st, takenID); !reflect.DeepEqual(after, beforeTaken) {
		t.Fatalf("taken record mutated:\nbefore = %+v\nafter  = %+v", beforeTaken, after)
	}
	if got := ledgerCount(t, st, takenID); got != beforeTakenLedger {
		t.Fatalf("taken ledger count = %d, want %d", got, beforeTakenLedger)
	}
	entries, err := st.LedgerByPlasmid(id, 10)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	if len(entries) != 1 || entries[0].Action != "create" || entries[0].Delta != 3 || entries[0].StockAfter != 3 {
		t.Fatalf("copy ledger = %+v, want one create entry with stock_after 3", entries)
	}
	if n, err := st.Count(ListOptions{}); err != nil {
		t.Fatalf("Count() error = %v", err)
	} else if n != 2 {
		t.Fatalf("plasmid count = %d, want 2", n)
	}
}

// TestInsertAsRenamedCopyRejectsInvalidInputWithoutInsert pins that the
// caller's original input is validated, not just synthetic candidate names:
// a blank or whitespace-only name must be rejected instead of being renamed to
// "Plasmid (imported copy)", and no record may be inserted. Validation runs on
// a private copy, so the caller's struct is not modified either.
func TestInsertAsRenamedCopyRejectsInvalidInputWithoutInsert(t *testing.T) {
	st := newTestStore(t)
	for _, name := range []string{"", "   "} {
		p := Plasmid{Name: name, Vector: "v", Insert: "i", Stock: 1, Unit: "µl"}
		id, copyName, err := st.InsertAsRenamedCopyContext(context.Background(), &p)
		if err == nil {
			t.Fatalf("InsertAsRenamedCopyContext(%q) error = nil, want a validation error", name)
		}
		if id != 0 || copyName != "" {
			t.Fatalf("InsertAsRenamedCopyContext(%q) = (%d, %q), want (0, \"\")", name, id, copyName)
		}
		if p.Name != name {
			t.Fatalf("caller struct mutated: Name = %q, want %q", p.Name, name)
		}
		if n, err := st.Count(ListOptions{}); err != nil {
			t.Fatalf("Count() error = %v", err)
		} else if n != 0 {
			t.Fatalf("plasmid count = %d, want 0 (invalid input must not insert)", n)
		}
	}
}

// TestConcurrentRenamedCopiesDoNotOverwriteConflictingRecords races concurrent
// InsertAsRenamedCopyContext calls for the same candidate names, released from
// a barrier. Two groups store different values, so the old check-then-upsert
// behavior (a racing loser UPDATEing the winner's record) would mix stock and
// comment values or lose rows. Outcomes are deterministic: the unique index
// plus insert-only candidate advancement guarantee exactly one row per
// candidate name, and write-only transactions resolve lock contention through
// busy_timeout rather than failing.
func TestConcurrentRenamedCopiesDoNotOverwriteConflictingRecords(t *testing.T) {
	st := newTestStore(t)
	const perGroup = 3
	type copyResult struct {
		id  int64
		err error
	}
	results := make(chan copyResult, 2*perGroup)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, group := range []struct {
		stock   float64
		comment string
	}{{11, "copy-A"}, {22, "copy-B"}} {
		for i := 0; i < perGroup; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				id, _, err := st.InsertAsRenamedCopyContext(context.Background(), &Plasmid{
					Name: "p1", Vector: "v", Insert: "i", Stock: group.stock, Comment: group.comment, Unit: "µl",
				})
				results <- copyResult{id: id, err: err}
			}()
		}
	}
	close(start)
	wg.Wait()
	close(results)

	seenIDs := map[int64]bool{}
	for res := range results {
		if res.err != nil {
			t.Fatalf("InsertAsRenamedCopyContext() error = %v", res.err)
		}
		if seenIDs[res.id] {
			t.Fatalf("two copies returned the same id %d (a conflict overwrote an existing record)", res.id)
		}
		seenIDs[res.id] = true
	}
	if len(seenIDs) != 2*perGroup {
		t.Fatalf("distinct ids = %d, want %d", len(seenIDs), 2*perGroup)
	}

	items, err := st.List(ListOptions{SortBy: "id", Asc: true})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 2*perGroup {
		t.Fatalf("plasmid count = %d, want %d (no row may be lost or overwritten)", len(items), 2*perGroup)
	}
	wantNames := map[string]bool{}
	for candidate := 1; candidate <= 2*perGroup; candidate++ {
		wantNames[candidateCopyName("p1 (imported copy)", candidate)] = true
	}
	counts := map[string]int{}
	for _, item := range items {
		if !wantNames[item.Name] {
			t.Fatalf("unexpected copy name %q", item.Name)
		}
		counts[item.Name]++
		switch item.Comment {
		case "copy-A":
			if item.Stock != 11 {
				t.Fatalf("record %q has stock %v, want 11 (overwrite mixed values)", item.Name, item.Stock)
			}
		case "copy-B":
			if item.Stock != 22 {
				t.Fatalf("record %q has stock %v, want 22 (overwrite mixed values)", item.Name, item.Stock)
			}
		default:
			t.Fatalf("record %q has unexpected comment %q", item.Name, item.Comment)
		}
		entries, err := st.LedgerByPlasmid(item.ID, 10)
		if err != nil {
			t.Fatalf("LedgerByPlasmid(%d) error = %v", item.ID, err)
		}
		if len(entries) != 1 || entries[0].Action != "create" || entries[0].Delta != item.Stock || entries[0].StockAfter != item.Stock {
			t.Fatalf("record %q ledger = %+v, want one create entry matching its stock", item.Name, entries)
		}
	}
	for name := range wantNames {
		if counts[name] != 1 {
			t.Fatalf("candidate %q was created %d times, want exactly 1", name, counts[name])
		}
	}
}

// TestImportRenamedCopiesModeSkipsTakenCandidateWithoutMutation covers the
// import wiring: ImportInsertRenamedCopies routes through the insert-only copy
// path, so a taken "(imported copy)" candidate advances to the next name
// instead of updating the record that holds it.
func TestImportRenamedCopiesModeSkipsTakenCandidateWithoutMutation(t *testing.T) {
	st := newTestStore(t)
	mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i", Stock: 1, Unit: "µl"})
	takenID := mustUpsert(t, st, Plasmid{Name: "p1 (imported copy)", Vector: "v", Insert: "i", Stock: 8, Comment: "taken", Unit: "µl"})
	beforeTaken := loadOne(t, st, takenID)

	stats, err := st.ImportPlasmids([]Plasmid{{Name: "p1", Vector: "v", Insert: "i", Stock: 4, Comment: "imported", Unit: "µl"}}, ImportInsertRenamedCopies)
	if err != nil {
		t.Fatalf("ImportPlasmids() error = %v", err)
	}
	if stats.Created != 1 || stats.Updated != 0 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v, want 1 created", stats)
	}
	if after := loadOne(t, st, takenID); !reflect.DeepEqual(after, beforeTaken) {
		t.Fatalf("taken record mutated:\nbefore = %+v\nafter  = %+v", beforeTaken, after)
	}
	items, err := st.List(ListOptions{SortBy: "id", Asc: true})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}
	last := items[len(items)-1]
	if last.Name != "p1 (imported copy) 2" || last.Stock != 4 || last.Comment != "imported" {
		t.Fatalf("imported copy = %+v, want imported data under the second candidate name", last)
	}
}
