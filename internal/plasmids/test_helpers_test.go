package plasmids

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := NewStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Fatalf("Store.Close() error = %v", err)
		}
	})
	return st
}

func mustUpsert(t *testing.T, st *Store, p Plasmid) int64 {
	t.Helper()
	id, _, err := st.Upsert(&p)
	if err != nil {
		t.Fatalf("Upsert(%+v) error = %v", p, err)
	}
	return id
}

func loadOne(t *testing.T, st *Store, id int64) Plasmid {
	t.Helper()
	items, err := st.LoadByIDs([]int64{id})
	if err != nil {
		t.Fatalf("LoadByIDs(%d) error = %v", id, err)
	}
	if len(items) != 1 {
		t.Fatalf("LoadByIDs(%d) returned %d items, want 1", id, len(items))
	}
	return items[0]
}
