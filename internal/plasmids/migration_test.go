package plasmids

import (
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// userVersion reads PRAGMA user_version from the store's database. Every
// database predating any migration machinery carries 0; the value is the
// policy anchor described in MIGRATIONS.md.
func userVersion(t *testing.T, st *Store) int {
	t.Helper()
	var v int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("PRAGMA user_version error = %v", err)
	}
	return v
}

// TestReopenVersionZeroDatabasePreservesData pins the compatibility baseline
// for existing databases (see MIGRATIONS.md): a database created before any
// migration machinery exists has PRAGMA user_version = 0, and reopening it
// must not modify it in any way — the stored record, the complete stock
// ledger, the complete ELN records, the schema objects, and the untouched
// user_version all survive a restart. This is a roundtrip regression for
// "opening does not modify an existing database"; migration fixtures must be
// built from frozen prior-version SQL instead (see MIGRATIONS.md). A future
// user_version bootstrap has to keep this contract: it may only tag a
// version-zero database after verifying the stored schema is compatible.
func TestReopenVersionZeroDatabasePreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")

	// Phase 1: an "old" application version creates the database and stores data.
	st, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	id := mustUpsert(t, st, Plasmid{Name: "legacy", Vector: "v", Insert: "i", Stock: 6, Comment: "before-upgrade", Unit: "µl"})
	if err := st.Consume(id, 2); err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "protocol", Title: "Legacy link", URL: "https://example.org/legacy", Note: "n"}); err != nil {
		t.Fatalf("UpsertElnLink() error = %v", err)
	}
	if v := userVersion(t, st); v != 0 {
		t.Fatalf("user_version = %d, want 0 for a database without migration machinery", v)
	}
	before := loadOne(t, st, id)
	beforeLedger, err := st.LedgerByPlasmid(id, 100)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	sortLedgerEntriesByID(beforeLedger)
	beforeLinks, err := st.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() error = %v", err)
	}
	sortElnLinksByID(beforeLinks)
	if err := st.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Phase 2: the "new" application version reopens the existing file.
	st2, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore(existing) error = %v", err)
	}
	t.Cleanup(func() {
		if err := st2.Close(); err != nil {
			t.Fatalf("Store.Close() error = %v", err)
		}
	})

	if after := loadOne(t, st2, id); !reflect.DeepEqual(after, before) {
		t.Fatalf("stored record changed after reopen:\nbefore = %+v\nafter  = %+v", before, after)
	}
	afterLedger, err := st2.LedgerByPlasmid(id, 100)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	sortLedgerEntriesByID(afterLedger)
	if !reflect.DeepEqual(afterLedger, beforeLedger) {
		t.Fatalf("stock ledger changed after reopen:\nbefore = %+v\nafter  = %+v", beforeLedger, afterLedger)
	}
	afterLinks, err := st2.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() error = %v", err)
	}
	sortElnLinksByID(afterLinks)
	if !reflect.DeepEqual(afterLinks, beforeLinks) {
		t.Fatalf("ELN records changed after reopen:\nbefore = %+v\nafter  = %+v", beforeLinks, afterLinks)
	}
	var indexes int
	if err := st2.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='uq_plasmid_key'`).Scan(&indexes); err != nil {
		t.Fatalf("sqlite_master query error = %v", err)
	}
	if indexes != 1 {
		t.Fatalf("uq_plasmid_key count = %d, want 1 (schema objects must survive reopen)", indexes)
	}
	if v := userVersion(t, st2); v != 0 {
		t.Fatalf("user_version = %d after reopen, want 0 (existing databases must not be silently tagged)", v)
	}
}

// sortLedgerEntriesByID makes ledger comparisons deterministic: the query
// orders by ts DESC, which is not total when entries share a timestamp.
func sortLedgerEntriesByID(entries []LedgerEntry) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
}

// sortElnLinksByID mirrors the ledger ordering for stable comparisons.
func sortElnLinksByID(links []ElnLink) {
	sort.Slice(links, func(i, j int) bool { return links[i].ID < links[j].ID })
}
