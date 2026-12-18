package plasmids

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func writeWorkbook(t *testing.T, path string, build func(f *excelize.File)) {
	t.Helper()
	f := excelize.NewFile()
	build(f)
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("SaveAs(%q) error = %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestReadPlasmidsXLSXHeaderNotInFirstRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "header-not-first.xlsx")
	writeWorkbook(t, path, func(f *excelize.File) {
		sheet := f.GetSheetName(0)
		_ = f.SetSheetRow(sheet, "A1", &[]string{"notes before header"})
		_ = f.SetSheetRow(sheet, "A2", &[]string{"still not header"})
		_ = f.SetSheetRow(sheet, "A3", &[]string{"name", "vector", "insert", "stock", "unit"})
		_ = f.SetSheetRow(sheet, "A4", &[]string{"p1", "v1", "i1", "2", "µl"})
	})

	st := newTestStore(t)
	stats, err := st.ImportXLSXWithMode(path, ImportUpsert)
	if err != nil {
		t.Fatalf("ImportXLSXWithMode() error = %v", err)
	}
	if stats.Created != 1 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v, want 1 created and 0 skipped", stats)
	}

	items, err := st.List(ListOptions{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 1 || items[0].Name != "p1" {
		t.Fatalf("items = %+v", items)
	}
}

func TestImportXLSXMultiSheetOneValidOneWithWarnings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi-sheet.xlsx")
	writeWorkbook(t, path, func(f *excelize.File) {
		good := f.GetSheetName(0)
		_ = f.SetSheetRow(good, "A1", &[]string{"name", "vector", "insert", "stock", "unit"})
		_ = f.SetSheetRow(good, "A2", &[]string{"good1", "v1", "i1", "1", "µl"})

		bad := "Second"
		_, _ = f.NewSheet(bad)
		_ = f.SetSheetRow(bad, "A1", &[]string{"name", "vector", "insert", "stock", "unit", "acquired_on"})
		_ = f.SetSheetRow(bad, "A2", &[]string{"good2", "v2", "i2", "2", "µl", "2026-03-03"})
		_ = f.SetSheetRow(bad, "A3", &[]string{"bad-date", "v3", "i3", "3", "µl", "2026-13-40"})
	})

	st := newTestStore(t)
	stats, err := st.ImportXLSXWithMode(path, ImportUpsert)
	if err != nil {
		t.Fatalf("ImportXLSXWithMode() error = %v", err)
	}
	if stats.Created != 2 || stats.Skipped != 1 || len(stats.Warnings) != 1 {
		t.Fatalf("stats = %+v, want 2 created, 1 skipped, 1 warning", stats)
	}
	if stats.Warnings[0].Row != 3 || !strings.Contains(stats.Warnings[0].Message, "bad acquired_on date") {
		t.Fatalf("warning = %+v", stats.Warnings[0])
	}
}

func TestImportXLSXNoValidHeaderReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-header.xlsx")
	writeWorkbook(t, path, func(f *excelize.File) {
		sheet := f.GetSheetName(0)
		_ = f.SetSheetRow(sheet, "A1", &[]string{"wrong", "columns"})
		_ = f.SetSheetRow(sheet, "A2", &[]string{"p1", "v1"})
	})

	st := newTestStore(t)
	_, err := st.ImportXLSXWithMode(path, ImportUpsert)
	if err == nil {
		t.Fatal("ImportXLSXWithMode() error = nil, want no valid header row found in workbook")
	}
	if !strings.Contains(err.Error(), "no valid header row found in workbook") {
		t.Fatalf("ImportXLSXWithMode() error = %v", err)
	}
}
