package labplasmids

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

func idsForExport(w fyne.Window, store *plasmids.Store, rows []plasmids.Plasmid, selectedRow int, vs *viewState, choice string) ([]int64, bool) {
	if choice == "Current row" {
		cur, ok := currentSelection(rows, selectedRow)
		if !ok {
			info(w, "No row selected")
			return nil, false
		}
		return []int64{cur.ID}, true
	}
	list, err := store.List(plasmids.ListOptions{Search: vs.search, SortBy: vs.sortBy, Asc: vs.asc})
	if err != nil {
		errDlg(w, err)
		return nil, false
	}
	ids := make([]int64, 0, len(list))
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	if len(ids) == 0 {
		info(w, "No records match current filter")
		return nil, false
	}
	return ids, true
}

func exportJSON(w fyne.Window, store *plasmids.Store, rows []plasmids.Plasmid, selectedRow int, vs *viewState) {
	exportPathDialog(w, "Export JSON", ".json", func(choice string) ([]int64, bool) {
		return idsForExport(w, store, rows, selectedRow, vs, choice)
	}, store.ExportJSONContext)
}

func exportYAML(w fyne.Window, store *plasmids.Store, rows []plasmids.Plasmid, selectedRow int, vs *viewState) {
	exportPathDialog(w, "Export YAML", ".yaml", func(choice string) ([]int64, bool) {
		return idsForExport(w, store, rows, selectedRow, vs, choice)
	}, func(ctx context.Context, ids []int64, path string) (int, error) {
		return store.ExportYAMLContext(ctx, path, ids)
	})
}

func exportPathDialog(w fyne.Window, title, ext string, selectIDs func(string) ([]int64, bool), run func(context.Context, []int64, string) (int, error)) {
	choice := widget.NewSelect([]string{"Current row", "All by filter"}, nil)
	choice.SetSelected("Current row")
	dialog.NewCustomConfirm(title, "Save", "Cancel", choice, func(ok bool) {
		if !ok {
			return
		}
		ids, ok := selectIDs(choice.Selected)
		if !ok {
			return
		}
		chooseOutputPath(w, ext, func(path string) {
			runCancellableTask(w, title, func(ctx context.Context) (string, error) {
				n, err := run(ctx, ids, path)
				return fmt.Sprintf("Exported %d records to %s", n, path), err
			}, nil)
		})
	}, w).Show()
}

func exportCSVAdv(w fyne.Window, store *plasmids.Store, rows []plasmids.Plasmid, selectedRow int, vs *viewState) {
	exportPathDialog(w, "Export CSV", ".csv", func(choice string) ([]int64, bool) {
		return idsForExport(w, store, rows, selectedRow, vs, choice)
	}, store.ExportCSVByIDsContext)
}

func importJSON(w fyne.Window, store *plasmids.Store, onDone func()) {
	openImportFile(w, ".json", func(ctx context.Context, path string) (string, error) {
		stats, err := store.ImportJSONWithStatsContext(ctx, path)
		return importResultMessage(stats, "JSON import"), err
	}, onDone)
}
func importYAML(w fyne.Window, store *plasmids.Store, onDone func()) {
	openImportFileMulti(w, []string{".yaml", ".yml"}, func(ctx context.Context, path string) (string, error) {
		stats, err := store.ImportYAMLWithStatsContext(ctx, path)
		return importResultMessage(stats, "YAML import"), err
	}, onDone)
}

func importCSV(w fyne.Window, store *plasmids.Store, onDone func()) {
	chooseImportMode(w, "Import CSV", func(mode plasmids.ImportMode) {
		openImportFile(w, ".csv", func(ctx context.Context, path string) (string, error) {
			stats, err := store.ImportCSVWithModeContext(ctx, path, mode)
			return importResultMessage(stats, "CSV import ("+modeName(mode)+")"), err
		}, onDone)
	})
}

func importXLSX(w fyne.Window, store *plasmids.Store, onDone func()) {
	chooseImportMode(w, "Import Excel", func(mode plasmids.ImportMode) {
		fd := dialog.NewFileOpen(func(ur fyne.URIReadCloser, err error) {
			if err != nil {
				errDlg(w, err)
				return
			}
			if ur == nil {
				return
			}
			path := ur.URI().Path()
			_ = ur.Close()
			runCancellableTask(w, "Importing Excel", func(ctx context.Context) (string, error) {
				stats, err := store.ImportXLSXWithModeContext(ctx, path, mode)
				return importResultMessage(stats, "Excel import ("+modeName(mode)+")"), err
			}, onDone)
		}, w)
		fd.SetFilter(storageExcelFilter{})
		fd.Show()
	})
}

func chooseImportMode(w fyne.Window, title string, onMode func(plasmids.ImportMode)) {
	updateExisting := widget.NewCheck("Update existing records", nil)
	updateExisting.SetChecked(true)
	note := widget.NewLabel("If unchecked, duplicate plasmids will be inserted as renamed copies.")
	note.Wrapping = fyne.TextWrapWord
	content := container.NewVBox(updateExisting, note)
	dialog.NewCustomConfirm(title, "Choose file", "Cancel", content, func(ok bool) {
		if !ok {
			return
		}
		mode := plasmids.ImportInsertRenamedCopies
		if updateExisting.Checked {
			mode = plasmids.ImportUpsert
		}
		onMode(mode)
	}, w).Show()
}

func openImportFile(w fyne.Window, ext string, run func(context.Context, string) (string, error), onDone func()) {
	fd := dialog.NewFileOpen(func(ur fyne.URIReadCloser, err error) {
		if err != nil {
			errDlg(w, err)
			return
		}
		if ur == nil {
			return
		}
		path := ur.URI().Path()
		_ = ur.Close()
		runCancellableTask(w, "Importing", func(ctx context.Context) (string, error) { return run(ctx, path) }, onDone)
	}, w)
	fd.SetFilter(&storageExtensionFilter{ext: ext})
	fd.Show()
}

func openImportFileMulti(w fyne.Window, exts []string, run func(context.Context, string) (string, error), onDone func()) {
	fd := dialog.NewFileOpen(func(ur fyne.URIReadCloser, err error) {
		if err != nil {
			errDlg(w, err)
			return
		}
		if ur == nil {
			return
		}
		path := ur.URI().Path()
		_ = ur.Close()
		runCancellableTask(w, "Importing", func(ctx context.Context) (string, error) { return run(ctx, path) }, onDone)
	}, w)
	fd.SetFilter(&storageMultiExtFilter{exts: exts})
	fd.Show()
}

func modeName(mode plasmids.ImportMode) string {
	if mode == plasmids.ImportInsertRenamedCopies {
		return "renamed-copies"
	}
	return "update-existing"
}

func importResultMessage(stats plasmids.ImportStats, prefix string) string {
	message := stats.Summary(prefix)
	if len(stats.Warnings) == 0 {
		return message
	}
	var b strings.Builder
	b.WriteString(message)
	b.WriteString("\n\nWarnings:")
	for _, warning := range stats.Warnings {
		fmt.Fprintf(&b, "\nRow %d: %s", warning.Row, warning.Message)
	}
	return b.String()
}

type storageFilterPDF struct{}

func (storageFilterPDF) Matches(u fyne.URI) bool {
	return strings.HasSuffix(strings.ToLower(u.Name()), ".pdf")
}

type storageExtensionFilter struct{ ext string }

func (f *storageExtensionFilter) Matches(u fyne.URI) bool {
	return strings.HasSuffix(strings.ToLower(u.Name()), f.ext)
}

type storageMultiExtFilter struct{ exts []string }

func (f *storageMultiExtFilter) Matches(u fyne.URI) bool {
	name := strings.ToLower(u.Name())
	for _, e := range f.exts {
		if strings.HasSuffix(name, e) {
			return true
		}
	}
	return false
}

// localFilePathFromURI converts a file-selection URI into a local filesystem
// path. Only the file scheme is accepted, and its authority must be empty or
// "localhost", so a remote location can never leak through. URI.Path() is the
// decoded path per Fyne's file-URI handling, so names with spaces work.
func localFilePathFromURI(uri fyne.URI) (string, error) {
	if uri == nil {
		return "", errors.New("no file selected")
	}
	if uri.Scheme() != "file" {
		return "", errors.New("the file must be a local file")
	}
	if authority := uri.Authority(); authority != "" && authority != "localhost" {
		return "", fmt.Errorf("the file must be a local file (remote authority %q is not supported)", authority)
	}
	path := strings.TrimSpace(uri.Path())
	if path == "" {
		return "", errors.New("the selected file has no path")
	}
	return path, nil
}

type storageExcelFilter struct{}

func (storageExcelFilter) Matches(u fyne.URI) bool {
	name := strings.ToLower(u.Name())
	return strings.HasSuffix(name, ".xlsx") || strings.HasSuffix(name, ".xlsm") || strings.HasSuffix(name, ".xltx") || strings.HasSuffix(name, ".xltm")
}
