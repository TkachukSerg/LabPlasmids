package labplasmids

import (
	"path/filepath"
	"testing"

	plasmids "lab-plasmids/internal/plasmids"
)

func newTestStore(t *testing.T) *plasmids.Store {
	t.Helper()
	st, err := plasmids.NewStore(filepath.Join(t.TempDir(), "test.db"))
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

func mustUpsert(t *testing.T, st *plasmids.Store, p plasmids.Plasmid) int64 {
	t.Helper()
	id, _, err := st.Upsert(&p)
	if err != nil {
		t.Fatalf("Upsert(%+v) error = %v", p, err)
	}
	return id
}
