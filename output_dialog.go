package labplasmids

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// chooseOutputPath never opens the destination: FileSave opens/truncates it
// before its callback, which would defeat atomic exports and cancellation.
func chooseOutputPath(w fyne.Window, ext string, onPath func(string)) {
	chooseOutputPathWithPolicy(w, ext, true, onPath)
}

func chooseNewDatabasePath(w fyne.Window, onPath func(string)) {
	chooseOutputPathWithPolicy(w, ".db", false, onPath)
}

func chooseOutputPathWithPolicy(w fyne.Window, ext string, allowReplace bool, onPath func(string)) {
	dialog.NewFolderOpen(func(folder fyne.ListableURI, err error) {
		if err != nil {
			errDlg(w, err)
			return
		}
		if folder == nil {
			return
		}
		if folder.Scheme() != "file" {
			errDlg(w, fmt.Errorf("atomic export requires a local folder"))
			return
		}
		name := widget.NewEntry()
		name.SetText("plasmids" + ext)
		dialog.NewCustomConfirm("Save file", "Save", "Cancel", container.NewVBox(widget.NewLabel("File name:"), name), func(ok bool) {
			if !ok {
				return
			}
			filename := strings.TrimSpace(name.Text)
			if filename == "" || filename == "." || filename == ".." || strings.ContainsAny(filename, `/\`) || filepath.IsAbs(filename) {
				errDlg(w, fmt.Errorf("enter a file name without directory separators"))
				return
			}
			if !strings.HasSuffix(strings.ToLower(filename), ext) {
				filename += ext
			}
			path := filepath.Join(folder.Path(), filename)
			stat, err := os.Stat(path)
			if err == nil {
				if !allowReplace {
					errDlg(w, fmt.Errorf("choose a new file name: database backups never overwrite existing files"))
					return
				}
				if stat.IsDir() {
					errDlg(w, fmt.Errorf("destination is a directory"))
					return
				}
				dialog.ShowConfirm("Replace file?", filename, func(replace bool) {
					if replace {
						onPath(path)
					}
				}, w)
				return
			}
			if !errors.Is(err, os.ErrNotExist) {
				errDlg(w, err)
				return
			}
			onPath(path)
		}, w).Show()
	}, w).Show()
}
