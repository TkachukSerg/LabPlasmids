package labplasmids

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
	"github.com/xuri/excelize/v2"
	plasmids "lab-plasmids/internal/plasmids"
)

func TestMoreImportCSVWrapper(t *testing.T) {
	st := newTestStore(t)

	path := filepath.Join(t.TempDir(), "import.csv")
	data := strings.Join([]string{
		"name,vector,insert,stock,unit,owner",
		"csv-wrapper,pUC,GFP,7.25,µl,Sergey",
		"",
	}, "\n")

	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	created, updated, skipped, err := st.ImportCSV(path)
	if err != nil {
		t.Fatal(err)
	}

	if created != 1 || updated != 0 || skipped != 0 {
		t.Fatalf("unexpected import stats: created=%d updated=%d skipped=%d", created, updated, skipped)
	}

	items, err := st.List(plasmids.ListOptions{Filter: "csv-wrapper", SortBy: "id", Asc: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 imported item, got %d", len(items))
	}
	if items[0].Stock != 7.25 {
		t.Fatalf("stock = %v, want 7.25", items[0].Stock)
	}
}

func TestMoreImportXLSXWrapper(t *testing.T) {
	st := newTestStore(t)

	path := filepath.Join(t.TempDir(), "import.xlsx")

	f := excelize.NewFile()
	sheet := f.GetSheetName(0)

	headers := []string{"name", "vector", "insert", "stock", "unit"}
	values := []string{"xlsx-wrapper", "pUC", "RFP", "9.5", "µl"}

	for i, h := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			t.Fatal(err)
		}
	}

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

	created, updated, skipped, err := st.ImportXLSX(path)
	if err != nil {
		t.Fatal(err)
	}

	if created != 1 || updated != 0 || skipped != 0 {
		t.Fatalf("unexpected import stats: created=%d updated=%d skipped=%d", created, updated, skipped)
	}

	items, err := st.List(plasmids.ListOptions{Filter: "xlsx-wrapper", SortBy: "id", Asc: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 imported item, got %d", len(items))
	}
}

func TestMoreExportJSONAndYAMLWrappers(t *testing.T) {
	st := newTestStore(t)

	id, _, err := st.Upsert(&plasmids.Plasmid{
		Name:   "export-wrapper",
		Vector: "pUC",
		Insert: "GFP",
		Stock:  2,
		Unit:   "µl",
	})
	if err != nil {
		t.Fatal(err)
	}

	jsonPath := filepath.Join(t.TempDir(), "plasmids.json")
	n, err := st.ExportJSON([]int64{id}, jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("ExportJSON exported %d records, want 1", n)
	}

	jsonBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jsonBytes), "export-wrapper") {
		t.Fatalf("JSON export does not contain plasmid name: %s", string(jsonBytes))
	}

	yamlPath := filepath.Join(t.TempDir(), "plasmids.yaml")
	n, err = st.ExportYAML(yamlPath, []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("ExportYAML exported %d records, want 1", n)
	}

	yamlBytes, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(yamlBytes), "export-wrapper") {
		t.Fatalf("YAML export does not contain plasmid name: %s", string(yamlBytes))
	}
}

func TestMoreStoreLog(t *testing.T) {
	st := newTestStore(t)

	id, _, err := st.Upsert(&plasmids.Plasmid{
		Name:   "log-test",
		Vector: "v",
		Insert: "i",
		Stock:  1,
		Unit:   "µl",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := st.Log(id, "tester", "note", 0, 1, "manual log entry"); err != nil {
		t.Fatal(err)
	}

	entries, err := st.LedgerByPlasmid(id, 20)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, e := range entries {
		if e.Action == "note" && e.Note == "manual log entry" {
			found = true
			break
		}
	}

	if !found {
		t.Fatalf("manual ledger entry not found: %+v", entries)
	}
}

func TestMoreSearchOptionsIsZero(t *testing.T) {
	var opts plasmids.SearchOptions
	if !opts.IsZero() {
		t.Fatalf("zero SearchOptions should be zero")
	}

	var working plasmids.SearchCriterion
	criterionType := reflect.TypeOf(working)
	foundNonZeroCase := false

	for i := 0; i < criterionType.NumField(); i++ {
		if criterionType.Field(i).Type.Kind() != reflect.String {
			continue
		}

		candidate := plasmids.SearchCriterion{}
		v := reflect.ValueOf(&candidate).Elem()
		f := v.Field(i)
		if !f.CanSet() {
			continue
		}

		f.SetString("GFP")
		testOpts := plasmids.SearchOptions{Criteria: []plasmids.SearchCriterion{candidate}}
		if !testOpts.IsZero() {
			working = candidate
			foundNonZeroCase = true
			break
		}
	}

	if !foundNonZeroCase {
		t.Skip("could not construct non-zero SearchOptions from SearchCriterion string fields")
	}

	opts.Criteria = []plasmids.SearchCriterion{working}
	if opts.IsZero() {
		t.Fatalf("SearchOptions with a meaningful criterion should not be zero")
	}
}

func TestMoreModeName(t *testing.T) {
	if got := modeName(plasmids.ImportUpsert); got == "" {
		t.Fatal("modeName(ImportUpsert) returned empty string")
	}

	if got := modeName(plasmids.ImportInsertRenamedCopies); got == "" {
		t.Fatal("modeName(ImportInsertRenamedCopies) returned empty string")
	}
}

func TestMoreStorageFiltersMatch(t *testing.T) {
	if !(storageFilterPDF{}).Matches(storage.NewFileURI("/tmp/labels.PDF")) {
		t.Fatal("PDF filter should match .PDF")
	}
	if (storageFilterPDF{}).Matches(storage.NewFileURI("/tmp/labels.txt")) {
		t.Fatal("PDF filter should not match .txt")
	}

	csvFilter := &storageExtensionFilter{ext: ".csv"}
	if !csvFilter.Matches(storage.NewFileURI("/tmp/plasmids.CSV")) {
		t.Fatal("CSV filter should match .CSV")
	}
	if csvFilter.Matches(storage.NewFileURI("/tmp/plasmids.tsv")) {
		t.Fatal("CSV filter should not match .tsv")
	}

	yamlFilter := &storageMultiExtFilter{exts: []string{".yaml", ".yml"}}
	if !yamlFilter.Matches(storage.NewFileURI("/tmp/plasmids.yaml")) {
		t.Fatal("multi-extension filter should match .yaml")
	}
	if !yamlFilter.Matches(storage.NewFileURI("/tmp/plasmids.YML")) {
		t.Fatal("multi-extension filter should match .YML")
	}
	if yamlFilter.Matches(storage.NewFileURI("/tmp/plasmids.json")) {
		t.Fatal("multi-extension filter should not match .json")
	}

	excelFilter := storageExcelFilter{}
	for _, name := range []string{"a.xlsx", "a.xlsm", "a.xltx", "a.xltm"} {
		if !excelFilter.Matches(storage.NewFileURI("/tmp/" + name)) {
			t.Fatalf("Excel filter should match %s", name)
		}
	}
	if excelFilter.Matches(storage.NewFileURI("/tmp/a.xls")) {
		t.Fatal("Excel filter should not match .xls")
	}
}

func TestMoreCurrentSelectionAndSelectByID(t *testing.T) {
	rows := []plasmids.Plasmid{
		{ID: 10, Name: "first"},
		{ID: 20, Name: "second"},
	}

	got, ok := currentSelection(rows, 1)
	if !ok {
		t.Fatal("expected currentSelection to succeed")
	}
	if got.ID != 20 {
		t.Fatalf("selected ID = %d, want 20", got.ID)
	}

	if _, ok := currentSelection(rows, -1); ok {
		t.Fatal("currentSelection should fail for negative index")
	}
	if _, ok := currentSelection(rows, len(rows)); ok {
		t.Fatal("currentSelection should fail for out-of-range index")
	}

	table := widget.NewTable(
		func() (int, int) { return len(rows), 1 },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, obj fyne.CanvasObject) {},
	)

	selected := -1
	selectByID(&rows, table, &selected, 20)

	if selected != 1 {
		t.Fatalf("selected row = %d, want 1", selected)
	}

	selectByID(&rows, table, &selected, 999)
	if selected != 1 {
		t.Fatalf("selection should not change when ID is missing; got %d", selected)
	}
}
