package labplasmids

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	plasmids "lab-plasmids/internal/plasmids"
)

func TestExportImportJSON(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, plasmids.Plasmid{Name: "p-json", Vector: "v", Insert: "i", Stock: 7, Unit: "µl"})

	var buf bytes.Buffer
	n, err := st.ExportJSONTo(&buf, []int64{id})
	if err != nil {
		t.Fatalf("ExportJSONTo() error = %v", err)
	}
	if n != 1 || !strings.Contains(buf.String(), "p-json") {
		t.Fatalf("n=%d json=%s", n, buf.String())
	}

	st2 := newTestStore(t)
	path := filepath.Join(t.TempDir(), "plasmids.json")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	created, updated, skipped, err := st2.ImportJSON(path)
	if err != nil {
		t.Fatalf("ImportJSON() error = %v", err)
	}
	if created != 1 || updated != 0 || skipped != 0 {
		t.Fatalf("created=%d updated=%d skipped=%d", created, updated, skipped)
	}
}

func TestExportImportYAML(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, plasmids.Plasmid{Name: "p-yaml", Vector: "v", Insert: "i", Stock: 8, Unit: "µl"})

	var buf bytes.Buffer
	n, err := st.ExportYAMLTo(&buf, []int64{id})
	if err != nil {
		t.Fatalf("ExportYAMLTo() error = %v", err)
	}
	if n != 1 || !strings.Contains(buf.String(), "p-yaml") {
		t.Fatalf("n=%d yaml=%s", n, buf.String())
	}

	st2 := newTestStore(t)
	path := filepath.Join(t.TempDir(), "plasmids.yaml")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	created, updated, skipped, err := st2.ImportYAML(path)
	if err != nil {
		t.Fatalf("ImportYAML() error = %v", err)
	}
	if created != 1 || updated != 0 || skipped != 0 {
		t.Fatalf("created=%d updated=%d skipped=%d", created, updated, skipped)
	}
}

func TestImportJSONEmptyFileReturnsError(t *testing.T) {
	st := newTestStore(t)
	path := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(path, []byte("   \n\t  "), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	_, _, _, err := st.ImportJSON(path)
	if err == nil || !strings.Contains(err.Error(), "file is empty") {
		t.Fatalf("ImportJSON(empty) error = %v, want file is empty", err)
	}
}

func TestImportYAMLEmptyFileReturnsError(t *testing.T) {
	st := newTestStore(t)
	path := filepath.Join(t.TempDir(), "empty.yaml")
	if err := os.WriteFile(path, []byte("  \n  "), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	_, _, _, err := st.ImportYAML(path)
	if err == nil || !strings.Contains(err.Error(), "file is empty") {
		t.Fatalf("ImportYAML(empty) error = %v, want file is empty", err)
	}
}

func TestImportJSONSingleObjectAndArray(t *testing.T) {
	st := newTestStore(t)
	objPath := filepath.Join(t.TempDir(), "one.json")
	arrPath := filepath.Join(t.TempDir(), "many.json")
	obj := `{"name":"json-one","vector":"v1","insert":"i1","stock":1,"unit":"µl"}`
	arr := `[
		{"name":"json-two","vector":"v2","insert":"i2","stock":2,"unit":"µl"},
		{"name":"json-three","vector":"v3","insert":"i3","stock":3,"unit":"µl"}
	]`
	if err := os.WriteFile(objPath, []byte(obj), 0o600); err != nil {
		t.Fatalf("WriteFile(one) error = %v", err)
	}
	if err := os.WriteFile(arrPath, []byte(arr), 0o600); err != nil {
		t.Fatalf("WriteFile(many) error = %v", err)
	}

	c1, u1, s1, err := st.ImportJSON(objPath)
	if err != nil {
		t.Fatalf("ImportJSON(one) error = %v", err)
	}
	if c1 != 1 || u1 != 0 || s1 != 0 {
		t.Fatalf("ImportJSON(one) = created=%d updated=%d skipped=%d", c1, u1, s1)
	}
	c2, u2, s2, err := st.ImportJSON(arrPath)
	if err != nil {
		t.Fatalf("ImportJSON(array) error = %v", err)
	}
	if c2 != 2 || u2 != 0 || s2 != 0 {
		t.Fatalf("ImportJSON(array) = created=%d updated=%d skipped=%d", c2, u2, s2)
	}
}

func TestImportYAMLSingleObjectAndList(t *testing.T) {
	st := newTestStore(t)
	objPath := filepath.Join(t.TempDir(), "one.yaml")
	listPath := filepath.Join(t.TempDir(), "many.yaml")
	obj := "name: yaml-one\nvector: v1\ninsert: i1\nstock: 1\nunit: µl\n"
	list := "- name: yaml-two\n  vector: v2\n  insert: i2\n  stock: 2\n  unit: µl\n- name: yaml-three\n  vector: v3\n  insert: i3\n  stock: 3\n  unit: µl\n"
	if err := os.WriteFile(objPath, []byte(obj), 0o600); err != nil {
		t.Fatalf("WriteFile(one) error = %v", err)
	}
	if err := os.WriteFile(listPath, []byte(list), 0o600); err != nil {
		t.Fatalf("WriteFile(list) error = %v", err)
	}

	c1, u1, s1, err := st.ImportYAML(objPath)
	if err != nil {
		t.Fatalf("ImportYAML(one) error = %v", err)
	}
	if c1 != 1 || u1 != 0 || s1 != 0 {
		t.Fatalf("ImportYAML(one) = created=%d updated=%d skipped=%d", c1, u1, s1)
	}
	c2, u2, s2, err := st.ImportYAML(listPath)
	if err != nil {
		t.Fatalf("ImportYAML(list) error = %v", err)
	}
	if c2 != 2 || u2 != 0 || s2 != 0 {
		t.Fatalf("ImportYAML(list) = created=%d updated=%d skipped=%d", c2, u2, s2)
	}
}

func TestImportJSONAndYAMLUpdateOnlyProvidedFields(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		importf func(*plasmids.Store, string) (int, int, int, error)
	}{
		{
			name: "json", content: `{"name":"partial","vector":"v","insert":"i","owner":"new","stock":0}`,
			importf: func(st *plasmids.Store, path string) (int, int, int, error) { return st.ImportJSON(path) },
		},
		{
			name: "yaml", content: "name: partial\nvector: v\ninsert: i\nowner: new\nstock: 0\n",
			importf: func(st *plasmids.Store, path string) (int, int, int, error) { return st.ImportYAML(path) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newTestStore(t)
			id := mustUpsert(t, st, plasmids.Plasmid{Name: "partial", Vector: "v", Insert: "i", Owner: "old", Description: "keep", Stock: 7, Unit: "ng"})
			path := filepath.Join(t.TempDir(), "partial."+tc.name)
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
			created, updated, skipped, err := tc.importf(st, path)
			if err != nil {
				t.Fatalf("import error = %v", err)
			}
			if created != 0 || updated != 1 || skipped != 0 {
				t.Fatalf("created=%d updated=%d skipped=%d, want 0/1/0", created, updated, skipped)
			}
			items, err := st.LoadByIDs([]int64{id})
			if err != nil || len(items) != 1 {
				t.Fatalf("LoadByIDs() items=%+v err=%v", items, err)
			}
			got := items[0]
			if got.Owner != "new" || got.Stock != 0 || got.Description != "keep" || got.Unit != "ng" {
				t.Fatalf("partial import result = %+v", got)
			}
		})
	}
}

func TestExportImportJSONUnicodeRoundTrip(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, plasmids.Plasmid{
		Name:        "p-json-unicode",
		Vector:      "v",
		Insert:      "i",
		Description: "Описание, с запятой",
		Comment:     "строка с \"кавычками\"",
		Notes:       "µl note",
		Unit:        "µl",
	})

	var buf bytes.Buffer
	if _, err := st.ExportJSONTo(&buf, []int64{id}); err != nil {
		t.Fatalf("ExportJSONTo() error = %v", err)
	}
	st2 := newTestStore(t)
	path := filepath.Join(t.TempDir(), "unicode.json")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, _, _, err := st2.ImportJSON(path); err != nil {
		t.Fatalf("ImportJSON() error = %v", err)
	}
	items, err := st2.List(plasmids.ListOptions{Search: plasmids.SearchOptions{Criteria: []plasmids.SearchCriterion{{Field: "name", Text: "p-json-unicode"}}}})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("List() returned %d items, want 1", len(items))
	}
	if items[0].Description != "Описание, с запятой" || items[0].Comment != "строка с \"кавычками\"" || items[0].Notes != "µl note" {
		t.Fatalf("round-trip item = %+v", items[0])
	}
}

func TestExportImportYAMLUnicodeRoundTrip(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, plasmids.Plasmid{
		Name:        "p-yaml-unicode",
		Vector:      "v",
		Insert:      "i",
		Description: "Описание YAML",
		Comment:     "строка, с запятой",
		Notes:       "µl yaml",
		Unit:        "µl",
	})

	var buf bytes.Buffer
	if _, err := st.ExportYAMLTo(&buf, []int64{id}); err != nil {
		t.Fatalf("ExportYAMLTo() error = %v", err)
	}
	st2 := newTestStore(t)
	path := filepath.Join(t.TempDir(), "unicode.yaml")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, _, _, err := st2.ImportYAML(path); err != nil {
		t.Fatalf("ImportYAML() error = %v", err)
	}
	items, err := st2.List(plasmids.ListOptions{Search: plasmids.SearchOptions{Criteria: []plasmids.SearchCriterion{{Field: "name", Text: "p-yaml-unicode"}}}})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("List() returned %d items, want 1", len(items))
	}
	if items[0].Description != "Описание YAML" || items[0].Comment != "строка, с запятой" || items[0].Notes != "µl yaml" {
		t.Fatalf("round-trip item = %+v", items[0])
	}
}

func TestImportJSONInvalidStockAndDateCases(t *testing.T) {
	st := newTestStore(t)
	badStockPath := filepath.Join(t.TempDir(), "bad-stock.json")
	badDatePath := filepath.Join(t.TempDir(), "bad-date.json")
	badStock := `[{"name":"bad-stock","vector":"v","insert":"i","stock":-1,"unit":"µl"}]`
	badDate := `[{"name":"bad-date","vector":"v","insert":"i","stock":1,"unit":"µl","acquired_on":"2026-13-40"}]`
	if err := os.WriteFile(badStockPath, []byte(badStock), 0o600); err != nil {
		t.Fatalf("WriteFile(bad stock) error = %v", err)
	}
	if err := os.WriteFile(badDatePath, []byte(badDate), 0o600); err != nil {
		t.Fatalf("WriteFile(bad date) error = %v", err)
	}
	c1, u1, s1, err := st.ImportJSON(badStockPath)
	if err != nil {
		t.Fatalf("ImportJSON(bad stock) error = %v", err)
	}
	if c1 != 0 || u1 != 0 || s1 != 1 {
		t.Fatalf("ImportJSON(bad stock) = created=%d updated=%d skipped=%d", c1, u1, s1)
	}
	c2, u2, s2, err := st.ImportJSON(badDatePath)
	if err != nil {
		t.Fatalf("ImportJSON(bad date) error = %v", err)
	}
	if c2 != 0 || u2 != 0 || s2 != 1 {
		t.Fatalf("ImportJSON(bad date) = created=%d updated=%d skipped=%d", c2, u2, s2)
	}
}

func TestImportJSONAndYAMLWithStatsExposeRowWarnings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		importf func(*plasmids.Store, string) (plasmids.ImportStats, error)
	}{
		{
			name: "json", content: `[{"name":"good"},{"name":"bad","stock":-1}]`,
			importf: func(st *plasmids.Store, path string) (plasmids.ImportStats, error) {
				return st.ImportJSONWithStats(path)
			},
		},
		{
			name: "yaml", content: "- name: good\n- name: bad\n  stock: -1\n",
			importf: func(st *plasmids.Store, path string) (plasmids.ImportStats, error) {
				return st.ImportYAMLWithStats(path)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newTestStore(t)
			path := filepath.Join(t.TempDir(), "warnings."+tc.name)
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
			stats, err := tc.importf(st, path)
			if err != nil {
				t.Fatalf("import error = %v", err)
			}
			if stats.Created != 1 || stats.Skipped != 1 || len(stats.Warnings) != 1 {
				t.Fatalf("stats = %+v, want one created and one warning", stats)
			}
			if stats.Warnings[0].Row != 2 || !strings.Contains(stats.Warnings[0].Message, "stock must be >= 0") {
				t.Fatalf("warning = %+v", stats.Warnings[0])
			}
		})
	}
}

func TestImportYAMLInvalidStockAndDateCases(t *testing.T) {
	st := newTestStore(t)
	badStockPath := filepath.Join(t.TempDir(), "bad-stock.yaml")
	badDatePath := filepath.Join(t.TempDir(), "bad-date.yaml")
	badStock := "- name: bad-stock\n  vector: v\n  insert: i\n  stock: -1\n  unit: µl\n"
	badDate := "- name: bad-date\n  vector: v\n  insert: i\n  stock: 1\n  unit: µl\n  acquired_on: 2026-13-40\n"
	if err := os.WriteFile(badStockPath, []byte(badStock), 0o600); err != nil {
		t.Fatalf("WriteFile(bad stock) error = %v", err)
	}
	if err := os.WriteFile(badDatePath, []byte(badDate), 0o600); err != nil {
		t.Fatalf("WriteFile(bad date) error = %v", err)
	}
	c1, u1, s1, err := st.ImportYAML(badStockPath)
	if err != nil {
		t.Fatalf("ImportYAML(bad stock) error = %v", err)
	}
	if c1 != 0 || u1 != 0 || s1 != 1 {
		t.Fatalf("ImportYAML(bad stock) = created=%d updated=%d skipped=%d", c1, u1, s1)
	}
	c2, u2, s2, err := st.ImportYAML(badDatePath)
	if err != nil {
		t.Fatalf("ImportYAML(bad date) error = %v", err)
	}
	if c2 != 0 || u2 != 0 || s2 != 1 {
		t.Fatalf("ImportYAML(bad date) = created=%d updated=%d skipped=%d", c2, u2, s2)
	}
}
