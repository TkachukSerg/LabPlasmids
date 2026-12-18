package labplasmids

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
	plasmids "lab-plasmids/internal/plasmids"
)

func TestExtraImportXLSXWithMode(t *testing.T) {
	st := newTestStore(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "plasmids.xlsx")

	f := excelize.NewFile()
	sheet := f.GetSheetName(0)

	headers := []string{"name", "vector", "insert", "stock", "unit", "owner"}
	for i, h := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			t.Fatal(err)
		}
	}

	values := []string{"pXLSX", "pUC", "GFP", "12,5", "µl", "Sergey"}
	for i, v := range values {
		cell, err := excelize.CoordinatesToCellName(i+1, 2)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetCellValue(sheet, cell, v); err != nil {
			t.Fatal(err)
		}
	}

	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	stats, err := st.ImportXLSXWithMode(path, plasmids.ImportUpsert)
	if err != nil {
		t.Fatal(err)
	}

	if stats.Created != 1 || stats.Updated != 0 || stats.Skipped != 0 {
		t.Fatalf("unexpected import stats: created=%d updated=%d skipped=%d", stats.Created, stats.Updated, stats.Skipped)
	}

	items, err := st.List(plasmids.ListOptions{Filter: "pXLSX", SortBy: "id", Asc: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Stock != 12.5 {
		t.Fatalf("stock = %v, want 12.5", items[0].Stock)
	}
	if items[0].Owner != "Sergey" {
		t.Fatalf("owner = %q, want Sergey", items[0].Owner)
	}
}

func TestExtraStoreDelete(t *testing.T) {
	st := newTestStore(t)

	id, _, err := st.Upsert(&plasmids.Plasmid{
		Name:   "to-delete",
		Vector: "v1",
		Insert: "ins1",
		Stock:  5,
		Unit:   "µl",
	})
	if err != nil {
		t.Fatal(err)
	}

	ra, err := st.Delete(id)
	if err != nil {
		t.Fatal(err)
	}
	if ra != 1 {
		t.Fatalf("rows affected = %d, want 1", ra)
	}

	items, err := st.LoadByIDs([]int64{id})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected deleted item not to load, got %d", len(items))
	}
}

func TestExtraStoreCountFiltered(t *testing.T) {
	st := newTestStore(t)

	_, _, err := st.Upsert(&plasmids.Plasmid{
		Name:   "alpha GFP",
		Vector: "v1",
		Insert: "GFP",
		Stock:  1,
		Unit:   "µl",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = st.Upsert(&plasmids.Plasmid{
		Name:   "beta RFP",
		Vector: "v2",
		Insert: "RFP",
		Stock:  1,
		Unit:   "µl",
	})
	if err != nil {
		t.Fatal(err)
	}

	n, err := st.CountFiltered("GFP")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("CountFiltered(GFP) = %d, want 1", n)
	}

	n, err = st.CountFiltered("")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("CountFiltered(empty) = %d, want 2", n)
	}
}

func TestExtraExportCSVAll(t *testing.T) {
	st := newTestStore(t)

	_, _, err := st.Upsert(&plasmids.Plasmid{
		Name:   "csv-full-export",
		Vector: "v1",
		Insert: "GFP",
		Stock:  3.5,
		Unit:   "µl",
	})
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "all.csv")
	n, err := st.ExportCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("ExportCSV exported %d records, want 1", n)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("CSV file is empty")
	}
}

func TestExtraUtilityHelpers(t *testing.T) {
	if got := firstNonEmpty("", "  ", "abc", "def"); got != "abc" {
		t.Fatalf("firstNonEmpty returned %q, want abc", got)
	}

	if got := firstNonEmpty("", " "); got != "" {
		t.Fatalf("firstNonEmpty returned %q, want empty string", got)
	}

	if tern(true, "yes", "no") != "yes" {
		t.Fatal("tern(true) failed")
	}

	if tern(false, "yes", "no") != "no" {
		t.Fatal("tern(false) failed")
	}

	if !allEmpty([]string{"", " ", "\t"}) {
		t.Fatal("expected allEmpty to return true")
	}

	if allEmpty([]string{"", "x"}) {
		t.Fatal("expected allEmpty to return false")
	}
}

func TestExtraMakeLabelPDFAndStripCtl(t *testing.T) {
	got := stripCtl("abc\x00\x01\n\rdef")
	want := "abc\n\rdef"
	if got != want {
		t.Fatalf("stripCtl returned %q, want %q", got, want)
	}

	path := filepath.Join(t.TempDir(), "labels.pdf")

	err := makeLabelPDF(plasmids.Plasmid{
		ID:         1,
		Name:       "pTest-GFP",
		Vector:     "pUC",
		Insert:     "GFP",
		BactSel:    "Amp",
		Location:   "Box A1",
		AcquiredOn: "2026-04-24",
		Stock:      10,
		Unit:       "µl",
	}, 2, path)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("PDF file is empty")
	}
}
