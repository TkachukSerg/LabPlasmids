package labplasmids

import (
	"context"
	"errors"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

func buildStatusActionSelect(actions map[string]func()) *widget.Select {
	items := []string{"— Actions —", "Filter & Sort", "Refresh", "Add plasmid", "Edit selected", "Duplicate selected", "Consume stock", "Delete selected", "Show history", "Print labels", "Open ELN folder", "Manage ELN links", "Export CSV", "Import CSV", "Import Excel", "Export YAML", "Import YAML", "Export JSON", "Import JSON", "Backup database", "Restore database", "Exit"}
	var sel *widget.Select
	sel = widget.NewSelect(items, func(choice string) {
		if choice == "" || choice == "— Actions —" {
			return
		}
		if fn := actions[choice]; fn != nil {
			fn()
		}
		sel.SetSelected("— Actions —")
	})
	sel.SetSelected("— Actions —")
	sel.PlaceHolder = "Actions"
	return sel
}

func currentSelection(rows []plasmids.Plasmid, idx int) (plasmids.Plasmid, bool) {
	if idx < 0 || idx >= len(rows) {
		return plasmids.Plasmid{}, false
	}
	return rows[idx], true
}

func plasmidIndexByID(rows []plasmids.Plasmid, id int64) int {
	for i, p := range rows {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func selectByID(rows *[]plasmids.Plasmid, tbl *widget.Table, selectedRow *int, id int64) {
	for i, p := range *rows {
		if p.ID == id {
			*selectedRow = i
			tbl.Select(widget.TableCellID{Row: i, Col: 1})
			return
		}
	}
}
func runCancellableTask(w fyne.Window, title string, work func(context.Context) (string, error), onDone func()) {
	tasks := tasksForWindow(w)
	if tasks == nil {
		errDlg(w, errors.New("background task requires an application window"))
		return
	}
	parent, done, ok := tasks.begin()
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	progress := widget.NewProgressBarInfinite()
	progress.Start()
	d := dialog.NewCustom(title, "Cancel", progress, w)
	d.SetOnClosed(cancel)
	d.Show()
	go func() {
		defer done()
		defer cancel()
		message, err := work(ctx)
		if tasks.stopped() {
			return
		}
		tasks.post(func() {
			if tasks.stopped() {
				return
			}
			progress.Stop()
			d.Hide()
			// Partial imports may have committed records even on cancellation or
			// failure. Refresh the view for every completed operation.
			if onDone != nil {
				onDone()
			}
			showTaskResult(w, title, taskResultMessage(title, message, err))
		})
	}()
}

func taskResultMessage(title, message string, err error) string {
	if err == nil {
		return message
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return title + " cancelled\n\n" + message
	}
	return fmt.Sprintf("%s failed: %v\n\n%s", title, err, message)
}

func showTaskResult(w fyne.Window, title, message string) {
	text := widget.NewLabel(message)
	text.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom(title, "Close", container.NewVScroll(text), w)
	d.Resize(fyne.NewSize(650, 420))
	d.Show()
}

func info(w fyne.Window, msg string)  { dialog.ShowInformation("Info", msg, w) }
func errDlg(w fyne.Window, err error) { dialog.ShowError(err, w) }
