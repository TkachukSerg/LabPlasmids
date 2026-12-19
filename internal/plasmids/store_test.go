package plasmids

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewStoreSupportsRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	st, err := NewStore("plasmids.db")
	if err != nil {
		t.Fatalf("NewStore(relative path) error = %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Store.Close() error = %v", err)
	}
}

func TestNewStoreSupportsSpecialCharactersInPath(t *testing.T) {
	// '?' is not representable in Windows file names, so the path uses the
	// other URI-hostile characters; '?' escaping is covered by the
	// escapeSQLiteURIPath tests.
	path := filepath.Join(t.TempDir(), "plasmids with # and space.db")
	st, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore(%q) error = %v", path, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Store.Close() error = %v", err)
	}
}

func TestStoreContextCancellation(t *testing.T) {
	st := newTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, err := st.UpsertContext(ctx, &Plasmid{Name: "ctx", Stock: 1, Unit: "µl"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("UpsertContext() error = %v, want context.Canceled", err)
	}
	if _, err := st.ListContext(ctx, ListOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("ListContext() error = %v, want context.Canceled", err)
	}
}

func TestStoreUpsertUpdateListSearchCount(t *testing.T) {
	st := newTestStore(t)

	id1 := mustUpsert(t, st, Plasmid{Name: "pLVTHM STAT1 v2", Vector: "pLVTHM", Insert: "STAT1 si", Owner: "Sergey", Stock: 12.5, Unit: "µl", Location: "box A"})
	_ = mustUpsert(t, st, Plasmid{Name: "pEGFP N1", Vector: "pEGFP", Insert: "GFP", Owner: "Ivan", Stock: 5, Unit: "µl", Location: "box B"})

	items, err := st.List(ListOptions{SortBy: "name", Asc: true})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("List() returned %d items, want 2", len(items))
	}

	found, err := st.List(ListOptions{Search: SearchOptions{Criteria: []SearchCriterion{{Field: "insert", Text: "STAT1"}}}})
	if err != nil {
		t.Fatalf("List(search) error = %v", err)
	}
	if len(found) != 1 || found[0].ID != id1 {
		t.Fatalf("List(search) = %+v, want only id %d", found, id1)
	}

	count, err := st.Count(ListOptions{Search: SearchOptions{Criteria: []SearchCriterion{{Field: "owner", Text: "Sergey"}}}})
	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("Count() = %d, want 1", count)
	}

	p := loadOne(t, st, id1)
	p.Stock = 20
	if _, err := st.UpdateByID(&p); err != nil {
		t.Fatalf("UpdateByID() error = %v", err)
	}
	updated := loadOne(t, st, id1)
	if updated.Stock != 20 {
		t.Fatalf("updated stock = %v, want 20", updated.Stock)
	}

	ledger, err := st.LedgerByPlasmid(id1, 10)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	if len(ledger) < 2 {
		t.Fatalf("ledger has %d rows, want at least create+update", len(ledger))
	}
}

func TestStoreConsumeClampsToZeroAndLogs(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i", Stock: 10, Unit: "µl"})

	if err := st.Consume(id, 12); err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	p := loadOne(t, st, id)
	if p.Stock != 0 {
		t.Fatalf("Stock after consume = %v, want 0", p.Stock)
	}

	ledger, err := st.LedgerByPlasmid(id, 5)
	if err != nil {
		t.Fatalf("LedgerByPlasmid() error = %v", err)
	}
	if len(ledger) == 0 || ledger[0].Action != "consume" || math.Abs(ledger[0].Delta-(-10)) > 1e-9 {
		t.Fatalf("latest ledger entry = %+v, want consume delta -10", ledger)
	}
}

func TestStoreDuplicateAndRenamedImportCopy(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i", Stock: 1, Unit: "µl"})

	dupID, err := st.DuplicatePlasmid(id)
	if err != nil {
		t.Fatalf("DuplicatePlasmid() error = %v", err)
	}
	dup := loadOne(t, st, dupID)
	if !strings.HasPrefix(dup.Name, "p1 (copy)") {
		t.Fatalf("duplicate name = %q", dup.Name)
	}

	stats, err := st.ImportPlasmids([]Plasmid{{Name: "p1", Vector: "v", Insert: "i", Stock: 2, Unit: "µl"}}, ImportInsertRenamedCopies)
	if err != nil {
		t.Fatalf("ImportPlasmids() error = %v", err)
	}
	if stats.Created != 1 || stats.Updated != 0 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v, want 1 created", stats)
	}

	items, err := st.List(ListOptions{SortBy: "id", Asc: true})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}
}

func TestStoreElnLinksCRUD(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p1", Unit: "µl"})

	linkID, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "protocol", Title: "Transfection", URL: "https://example.org/p", Note: "v1"})
	if err != nil {
		t.Fatalf("UpsertElnLink() error = %v", err)
	}
	links, err := st.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() error = %v", err)
	}
	if len(links) != 1 || links[0].Title != "Transfection" {
		t.Fatalf("links = %+v", links)
	}

	updatedID, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "result", Title: "Transfection", URL: "https://example.org/p", Note: "upserted"})
	if err != nil {
		t.Fatalf("UpsertElnLink(update) error = %v", err)
	}
	if updatedID != linkID {
		t.Fatalf("UpsertElnLink(update) ID = %d, want %d", updatedID, linkID)
	}
	links, err = st.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() after upsert error = %v", err)
	}
	if len(links) != 1 || links[0].Kind != "result" || links[0].Note != "upserted" {
		t.Fatalf("links after upsert = %+v", links)
	}

	links[0].Note = "v2"
	if err := st.UpdateElnLink(&links[0]); err != nil {
		t.Fatalf("UpdateElnLink() error = %v", err)
	}
	links, _ = st.ListElnLinks(id)
	if links[0].Note != "v2" {
		t.Fatalf("updated note = %q, want v2", links[0].Note)
	}

	if linkID == 0 {
		linkID = links[0].ID
	}
	if err := st.DeleteElnLink(linkID); err != nil {
		t.Fatalf("DeleteElnLink() error = %v", err)
	}
	links, _ = st.ListElnLinks(id)
	if len(links) != 0 {
		t.Fatalf("links after delete = %+v, want empty", links)
	}
}

func mustCreateManyPlasmids(t *testing.T, st *Store, n int, prefix string) []int64 {
	t.Helper()
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		id := mustUpsert(t, st, Plasmid{
			Name:   strings.Join([]string{prefix, "name", trimFloat(float64(i))}, "-"),
			Vector: "v",
			Insert: strings.Join([]string{prefix, "insert", trimFloat(float64(i % 17))}, "-"),
			Stock:  float64(i),
			Unit:   "µl",
		})
		ids = append(ids, id)
	}
	return ids
}

func assertUniqueIDs(t *testing.T, items []Plasmid) {
	t.Helper()
	seen := make(map[int64]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item.ID]; ok {
			t.Fatalf("duplicate id in result: %d", item.ID)
		}
		seen[item.ID] = struct{}{}
	}
}

func TestLoadByIDsEmptyReturnsEmpty(t *testing.T) {
	st := newTestStore(t)
	for _, ids := range [][]int64{nil, {}} {
		items, err := st.LoadByIDs(ids)
		if err != nil {
			t.Fatalf("LoadByIDs(%v) error = %v", ids, err)
		}
		if len(items) != 0 {
			t.Fatalf("LoadByIDs(%v) returned %d items, want 0", ids, len(items))
		}
	}
}

func TestLoadByIDsMissingIDsReturnEmpty(t *testing.T) {
	st := newTestStore(t)
	items, err := st.LoadByIDs([]int64{999999, 1000000})
	if err != nil {
		t.Fatalf("LoadByIDs(missing ids) error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("LoadByIDs(missing ids) returned %d items, want 0", len(items))
	}
}

func TestLoadByIDsMixedExistingAndMissing(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i1", Unit: "µl"})
	id2 := mustUpsert(t, st, Plasmid{Name: "p2", Vector: "v", Insert: "i2", Unit: "µl"})

	items, err := st.LoadByIDs([]int64{id2, 999999, id1, 1000000})
	if err != nil {
		t.Fatalf("LoadByIDs(mixed) error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("LoadByIDs(mixed) returned %d items, want 2", len(items))
	}
	assertUniqueIDs(t, items)
	if items[0].ID != id1 || items[1].ID != id2 {
		t.Fatalf("LoadByIDs(mixed) ids = [%d %d], want [%d %d] sorted by id", items[0].ID, items[1].ID, id1, id2)
	}
}

func TestLoadByIDsDuplicateIDsDoNotDuplicateRows(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i1", Unit: "µl"})
	id2 := mustUpsert(t, st, Plasmid{Name: "p2", Vector: "v", Insert: "i2", Unit: "µl"})

	items, err := st.LoadByIDs([]int64{id1, id1, id2, id2})
	if err != nil {
		t.Fatalf("LoadByIDs(duplicate ids) error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("LoadByIDs(duplicate ids) returned %d items, want 2", len(items))
	}
	assertUniqueIDs(t, items)
}

func TestLoadByIDsReturnsRowsInAscendingIDOrder(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i1", Unit: "µl"})
	id2 := mustUpsert(t, st, Plasmid{Name: "p2", Vector: "v", Insert: "i2", Unit: "µl"})

	items, err := st.LoadByIDs([]int64{id2, id1})
	if err != nil {
		t.Fatalf("LoadByIDs(reverse order) error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("LoadByIDs(reverse order) returned %d items, want 2", len(items))
	}
	if items[0].ID != id1 || items[1].ID != id2 {
		t.Fatalf("LoadByIDs(reverse order) ids = [%d %d], want ascending [%d %d]", items[0].ID, items[1].ID, id1, id2)
	}
}

func TestLoadByIDsChunksLargeInput(t *testing.T) {
	st := newTestStore(t)
	ids := mustCreateManyPlasmids(t, st, maxSQLVars+25, "chunk")

	items, err := st.LoadByIDs(ids)
	if err != nil {
		t.Fatalf("LoadByIDs(large input) error = %v", err)
	}
	if len(items) != len(ids) {
		t.Fatalf("LoadByIDs(large input) returned %d items, want %d", len(items), len(ids))
	}
	assertUniqueIDs(t, items)
	for i := 1; i < len(items); i++ {
		if items[i-1].ID > items[i].ID {
			t.Fatalf("LoadByIDs(large input) not sorted ascending at index %d: %d > %d", i, items[i-1].ID, items[i].ID)
		}
	}
}

func TestLoadByIDsChunksLargeInputWithDuplicates(t *testing.T) {
	st := newTestStore(t)
	unique := mustCreateManyPlasmids(t, st, maxSQLVars+25, "dupchunk")
	var ids []int64
	for i, id := range unique {
		ids = append(ids, id)
		if i%3 == 0 {
			ids = append(ids, id)
		}
		if i%10 == 0 {
			ids = append(ids, 999999+int64(i))
		}
	}

	items, err := st.LoadByIDs(ids)
	if err != nil {
		t.Fatalf("LoadByIDs(large input with duplicates) error = %v", err)
	}
	if len(items) != len(unique) {
		t.Fatalf("LoadByIDs(large input with duplicates) returned %d items, want %d", len(items), len(unique))
	}
	assertUniqueIDs(t, items)
}

func TestLoadByIDsContextCancelled(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i1", Unit: "µl"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	items, err := st.LoadByIDsContext(ctx, []int64{id})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("LoadByIDsContext() error = %v, want context.Canceled", err)
	}
	if len(items) != 0 {
		t.Fatalf("LoadByIDsContext() returned %d items, want 0", len(items))
	}
}

func TestStoreSearchByNotesLocationAndComment(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "p1", Vector: "v", Insert: "i1", Notes: "alpha note", Location: "freezer A1", Comment: "control sample", Unit: "µl"})
	id2 := mustUpsert(t, st, Plasmid{Name: "p2", Vector: "v", Insert: "i2", Notes: "beta note", Location: "freezer B2", Comment: "treated sample", Unit: "µl"})

	for _, tc := range []struct {
		field string
		text  string
		want  int64
	}{
		{field: "notes", text: "alpha", want: id1},
		{field: "location", text: "B2", want: id2},
		{field: "comment", text: "control", want: id1},
	} {
		items, err := st.List(ListOptions{Search: SearchOptions{Criteria: []SearchCriterion{{Field: tc.field, Text: tc.text}}}})
		if err != nil {
			t.Fatalf("List(search %s) error = %v", tc.field, err)
		}
		if len(items) != 1 || items[0].ID != tc.want {
			t.Fatalf("List(search %s=%q) = %+v, want only id %d", tc.field, tc.text, items, tc.want)
		}
		count, err := st.Count(ListOptions{Search: SearchOptions{Criteria: []SearchCriterion{{Field: tc.field, Text: tc.text}}}})
		if err != nil {
			t.Fatalf("Count(search %s) error = %v", tc.field, err)
		}
		if count != 1 {
			t.Fatalf("Count(search %s=%q) = %d, want 1", tc.field, tc.text, count)
		}
	}
}

func TestStoreSearchOrWithNot(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "GFP vector", Owner: "Sergey", Unit: "µl"})
	_ = mustUpsert(t, st, Plasmid{Name: "mCherry vector", Owner: "Ivanov", Unit: "µl"})
	id3 := mustUpsert(t, st, Plasmid{Name: "plain vector", Owner: "Petrov", Unit: "µl"})

	items, err := st.List(ListOptions{Search: SearchOptions{
		Criteria: []SearchCriterion{
			{Field: "name", Text: "GFP"},
			{Field: "owner", Text: "Ivanov", Not: true},
		},
		Combine: "OR",
	}})
	if err != nil {
		t.Fatalf("List(OR+NOT search) error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("List(OR+NOT search) returned %d items, want 2", len(items))
	}
	if items[0].ID != id3 || items[1].ID != id1 {
		t.Fatalf("List(OR+NOT search) ids = [%d %d], want ascending ID order [%d %d]", items[0].ID, items[1].ID, id3, id1)
	}
}

func TestStoreSearchUnknownFieldFallsBackToAnyField(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "STAT1 plasmid", Vector: "v", Insert: "i", Unit: "µl"})

	items, err := st.List(ListOptions{Search: SearchOptions{Criteria: []SearchCriterion{{Field: "weird-field", Text: "STAT1"}}}})
	if err != nil {
		t.Fatalf("List(unknown field search) error = %v", err)
	}
	if len(items) != 1 || items[0].ID != id {
		t.Fatalf("List(unknown field search) = %+v, want only id %d", items, id)
	}
}

func TestStoreFilterBackwardCompatibility(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "STAT1 plasmid", Vector: "v", Insert: "i", Unit: "µl"})

	items, err := st.List(ListOptions{Filter: "STAT1"})
	if err != nil {
		t.Fatalf("List(Filter) error = %v", err)
	}
	if len(items) != 1 || items[0].ID != id {
		t.Fatalf("List(Filter) = %+v, want only id %d", items, id)
	}
}

func TestListUnknownSortByFallsBackToID(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "zeta", Vector: "v", Insert: "i1", Unit: "µl"})
	id2 := mustUpsert(t, st, Plasmid{Name: "alpha", Vector: "v", Insert: "i2", Unit: "µl"})

	items, err := st.List(ListOptions{SortBy: "not-a-real-column", Asc: true})
	if err != nil {
		t.Fatalf("List(unknown sort) error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("List(unknown sort) returned %d items, want 2", len(items))
	}
	if items[0].ID != id1 || items[1].ID != id2 {
		t.Fatalf("List(unknown sort) ids = [%d %d], want ID order [%d %d]", items[0].ID, items[1].ID, id1, id2)
	}
}

func TestUpsertElnLinkSameTitleURLUpdatesExisting(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p-eln", Unit: "µl"})

	firstID, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "protocol", Title: "Shared", URL: "https://example.org/shared", Note: "v1"})
	if err != nil {
		t.Fatalf("UpsertElnLink(first) error = %v", err)
	}
	secondID, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "result", Title: "Shared", URL: "https://example.org/shared", Note: "v2"})
	if err != nil {
		t.Fatalf("UpsertElnLink(second) error = %v", err)
	}

	links, err := st.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() error = %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("len(links) = %d, want 1", len(links))
	}
	if firstID != 0 && secondID != 0 && firstID != secondID {
		t.Fatalf("upsert IDs differ: first=%d second=%d", firstID, secondID)
	}
	if links[0].Kind != "result" || links[0].Note != "v2" {
		t.Fatalf("updated link = %+v, want kind=result note=v2", links[0])
	}
}

func TestUpsertElnLinkSameTitleURLDifferentPlasmidsAllowed(t *testing.T) {
	st := newTestStore(t)
	id1 := mustUpsert(t, st, Plasmid{Name: "p-eln-1", Unit: "µl"})
	id2 := mustUpsert(t, st, Plasmid{Name: "p-eln-2", Unit: "µl"})

	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id1, Kind: "protocol", Title: "Shared", URL: "https://example.org/shared", Note: "p1"}); err != nil {
		t.Fatalf("UpsertElnLink(p1) error = %v", err)
	}
	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id2, Kind: "protocol", Title: "Shared", URL: "https://example.org/shared", Note: "p2"}); err != nil {
		t.Fatalf("UpsertElnLink(p2) error = %v", err)
	}

	links1, err := st.ListElnLinks(id1)
	if err != nil {
		t.Fatalf("ListElnLinks(id1) error = %v", err)
	}
	links2, err := st.ListElnLinks(id2)
	if err != nil {
		t.Fatalf("ListElnLinks(id2) error = %v", err)
	}
	if len(links1) != 1 || len(links2) != 1 {
		t.Fatalf("len(links1)=%d len(links2)=%d, want 1 and 1", len(links1), len(links2))
	}
}

func TestUpdateElnLinkConflictReturnsError(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p-eln-conflict", Unit: "µl"})

	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "protocol", Title: "One", URL: "https://example.org/one", Note: "n1"}); err != nil {
		t.Fatalf("UpsertElnLink(one) error = %v", err)
	}
	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "result", Title: "Two", URL: "https://example.org/two", Note: "n2"}); err != nil {
		t.Fatalf("UpsertElnLink(two) error = %v", err)
	}

	links, err := st.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() error = %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("len(links) = %d, want 2", len(links))
	}

	var target ElnLink
	for _, l := range links {
		if l.Title == "Two" {
			target = l
			break
		}
	}
	target.Title = "One"
	target.URL = "https://example.org/one"
	if err := st.UpdateElnLink(&target); err == nil {
		t.Fatal("UpdateElnLink(conflict) error = nil, want unique constraint error")
	}
}

func TestDeletePlasmidCascadesElnLinks(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "p-eln-cascade", Unit: "µl"})

	if _, err := st.UpsertElnLink(&ElnLink{PlasmidID: id, Kind: "protocol", Title: "Link", URL: "https://example.org/link", Note: "n"}); err != nil {
		t.Fatalf("UpsertElnLink() error = %v", err)
	}
	if _, err := st.Delete(id); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	links, err := st.ListElnLinks(id)
	if err != nil {
		t.Fatalf("ListElnLinks() error = %v", err)
	}
	if len(links) != 0 {
		t.Fatalf("links after plasmid delete = %+v, want empty", links)
	}
}
