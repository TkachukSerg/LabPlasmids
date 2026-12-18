package plasmids

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadPlasmidsCSVSemicolonAndCommaDecimal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plasmids.csv")
	content := "name;vector;insert;stock;unit;id_user\n" +
		"p1;v1;i1;12,5;µl;user-1\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	items, stats, err := readPlasmidsCSV(path)
	if err != nil {
		t.Fatalf("readPlasmidsCSV() error = %v", err)
	}
	if stats.Skipped != 0 || len(items) != 1 {
		t.Fatalf("items=%+v stats=%+v", items, stats)
	}
	if items[0].Stock != 12.5 || items[0].IDUser != "user-1" {
		t.Fatalf("parsed item = %+v", items[0])
	}
}

func TestImportCSVWithModeAndExportCSVByIDs(t *testing.T) {
	st := newTestStore(t)
	path := filepath.Join(t.TempDir(), "import.csv")
	content := "name,vector,insert,stock,unit\n" +
		"p1,v1,i1,3.5,µl\n" +
		",v2,i2,1,µl\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	stats, err := st.ImportCSVWithMode(path, ImportUpsert)
	if err != nil {
		t.Fatalf("ImportCSVWithMode() error = %v", err)
	}
	if stats.Created != 1 || stats.Skipped != 1 {
		t.Fatalf("stats = %+v, want 1 created and 1 skipped", stats)
	}

	items, err := st.List(ListOptions{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	out := filepath.Join(t.TempDir(), "export.csv")
	n, err := st.ExportCSVByIDs([]int64{items[0].ID}, out)
	if err != nil {
		t.Fatalf("ExportCSVByIDs() error = %v", err)
	}
	if n != 1 {
		t.Fatalf("ExportCSVByIDs() n = %d, want 1", n)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile(export) error = %v", err)
	}
	if len(b) == 0 || !strings.Contains(string(b), "p1") {
		t.Fatalf("exported CSV does not contain p1: %q", string(b))
	}
}

func TestImportCSVUpdatesOnlyFilledFields(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{
		Name: "p1", Vector: "v1", Insert: "i1", Description: "keep", Owner: "old", Stock: 5, Unit: "ng", Notes: "keep note",
	})
	path := filepath.Join(t.TempDir(), "partial.csv")
	content := "name,vector,insert,owner,stock,unit,notes\n" +
		"p1,v1,i1,new owner,0,,\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	stats, err := st.ImportCSVWithMode(path, ImportUpsert)
	if err != nil {
		t.Fatalf("ImportCSVWithMode() error = %v", err)
	}
	if stats.Created != 0 || stats.Updated != 1 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v, want one update", stats)
	}
	got := loadOne(t, st, id)
	if got.Owner != "new owner" || got.Stock != 0 {
		t.Fatalf("updated fields = %+v", got)
	}
	if got.Description != "keep" || got.Unit != "ng" || got.Notes != "keep note" {
		t.Fatalf("blank CSV fields overwrote existing values: %+v", got)
	}
}

func TestReadPlasmidsCSVHeaderCaseAndSpaceNormalization(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plasmids.csv")
	content := " Name , VECTOR , Insert , Stock , Unit , Notes \n" +
		"p1,v1,i1,7.5,µl,normalized header\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	items, stats, err := readPlasmidsCSV(path)
	if err != nil {
		t.Fatalf("readPlasmidsCSV() error = %v", err)
	}
	if stats.Skipped != 0 || len(items) != 1 {
		t.Fatalf("items=%+v stats=%+v", items, stats)
	}
	if items[0].Name != "p1" || items[0].Vector != "v1" || items[0].Insert != "i1" || items[0].Notes != "normalized header" {
		t.Fatalf("parsed item = %+v", items[0])
	}
}

func TestReadPlasmidsCSVMixedValidInvalidRowsWithWarnings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plasmids.csv")
	content := "name,vector,insert,stock,unit,acquired_on\n" +
		"good1,v1,i1,1,µl,2026-01-01\n" +
		"badstock,v2,i2,-1,µl,2026-01-01\n" +
		"baddate,v3,i3,2,µl,2026-13-40\n" +
		"good2,v4,i4,3,µl,2026-02-02\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	items, stats, err := readPlasmidsCSV(path)
	if err != nil {
		t.Fatalf("readPlasmidsCSV() error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if stats.Skipped != 2 || len(stats.Warnings) != 2 {
		t.Fatalf("stats = %+v, want 2 skipped with 2 warnings", stats)
	}
	if stats.Warnings[0].Row != 3 || !strings.Contains(stats.Warnings[0].Message, "invalid stock value") {
		t.Fatalf("warning[0] = %+v", stats.Warnings[0])
	}
	if stats.Warnings[1].Row != 4 || !strings.Contains(stats.Warnings[1].Message, "bad acquired_on date") {
		t.Fatalf("warning[1] = %+v", stats.Warnings[1])
	}
}

func TestReadPlasmidsCSVQuotedFieldsAndUnicode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plasmids.csv")
	content := "name,description,comment,unit\n" +
		"pGFP,\"описание, с запятой\",\"line with, comma\",µl\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	items, stats, err := readPlasmidsCSV(path)
	if err != nil {
		t.Fatalf("readPlasmidsCSV() error = %v", err)
	}
	if stats.Skipped != 0 || len(items) != 1 {
		t.Fatalf("items=%+v stats=%+v", items, stats)
	}
	if items[0].Description != "описание, с запятой" || items[0].Comment != "line with, comma" {
		t.Fatalf("parsed item = %+v", items[0])
	}
}
