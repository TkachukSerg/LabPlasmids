package labplasmids

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

type mainWindow struct {
	window           fyne.Window
	tasks            *backgroundTasks
	store            *plasmids.Store
	viewState        *viewState
	rows             []plasmids.Plasmid
	selectedRow      int
	selectedID       int64
	reloadGeneration uint64
	status           *widget.Label
	details          *detailsView
	tableView        *plasmidTableView
	actions          *appActions
	viewer           *dnaViewer
}

func newMainWindow(w fyne.Window, store *plasmids.Store) *mainWindow {
	tasks := newBackgroundTasks()
	tasks.startUI()
	w.SetOnClosed(tasks.stopUI)
	mw := &mainWindow{
		window:      &taskWindow{Window: w, tasks: tasks},
		tasks:       tasks,
		store:       store,
		viewState:   &viewState{sortBy: "id", asc: true},
		selectedRow: -1,
		status:      widget.NewLabel(""),
		details:     newDetailsView(),
	}
	mw.status.Wrapping = fyne.TextWrapWord
	mw.tableView = newPlasmidTableView(&mw.rows, &mw.selectedRow, mw.updateDetails, func() {
		if mw.actions != nil {
			mw.actions.edit()
		}
	})
	mw.actions = &appActions{owner: mw}
	mw.viewer = newDNAViewer(mw.window, tasks)
	mw.details.setViewDNAHandler(mw.actions.viewDNA)
	return mw
}

func (mw *mainWindow) updateDetails() {
	if p, ok := currentSelection(mw.rows, mw.selectedRow); ok {
		mw.selectedID = p.ID
	} else {
		mw.selectedID = 0
	}
	mw.details.update(mw.rows, mw.selectedRow)
}

func (mw *mainWindow) reload() {
	ctx, done, ok := mw.tasks.begin()
	if !ok {
		return
	}
	mw.reloadGeneration++
	generation := mw.reloadGeneration
	opts := plasmids.ListOptions{Search: mw.viewState.search, SortBy: mw.viewState.sortBy, Asc: mw.viewState.asc}
	selectedID := mw.selectedID
	mw.status.SetText("Loading plasmids…")

	go func() {
		defer done()
		items, err := mw.store.ListContext(ctx, opts)
		if mw.tasks.stopped() {
			return
		}
		mw.tasks.post(func() {
			if mw.tasks.stopped() || generation != mw.reloadGeneration {
				return
			}
			if err != nil {
				errDlg(mw.window, err)
				return
			}
			mw.applyReload(items, selectedID)
		})
	}()
}

func (mw *mainWindow) applyReload(items []plasmids.Plasmid, selectedID int64) {
	mw.rows = items
	mw.selectedRow = plasmidIndexByID(mw.rows, selectedID)
	mw.tableView.table.UnselectAll()
	mw.tableView.refresh()
	if mw.selectedRow >= 0 {
		mw.tableView.table.Select(widget.TableCellID{Row: mw.selectedRow, Col: 1})
	} else if len(mw.rows) > 0 {
		// Fyne Table keeps its scroll offset after the data set is replaced.
		// When a search reduces 1300+ rows to a few records, the old offset can leave
		// a huge blank area and show only a late matching row near the bottom.
		// Resetting to the first data cell makes filtered results appear normally.
		mw.tableView.scrollToFirstDataCell()
	}
	mw.status.SetText(fmt.Sprintf("Total: %d · Search: %s · Sort: %s %s", len(mw.rows), tern(mw.viewState.search.Summary() == "", "—", mw.viewState.search.Summary()), mw.viewState.sortBy, tern(mw.viewState.asc, "ASC", "DESC")))
	mw.updateDetails()
}

func (mw *mainWindow) mainMenu() *fyne.MainMenu {
	return buildHelpMenu(mw.showAbout)
}

func (mw *mainWindow) showAbout() {
	showAboutDialog(mw.window)
}

func (mw *mainWindow) confirmExit() {
	dialog.ShowConfirm("Exit", "Quit the application?", func(yes bool) {
		if yes {
			mw.window.SetCloseIntercept(nil)
			mw.window.Close()
		}
	}, mw.window)
}

func (mw *mainWindow) statusBar() fyne.CanvasObject {
	actionMenu := buildStatusActionSelect(mw.actions.statusActionMap())
	return container.NewBorder(nil, nil, nil, container.NewHBox(widget.NewLabel("Quick action:"), actionMenu), mw.status)
}

func (mw *mainWindow) content() fyne.CanvasObject {
	mainTB := newMainToolbar(mw.actions.toolbarActions())
	center := container.NewBorder(nil, mw.details.panel(), nil, nil, mw.tableView.panel())
	header := container.NewVBox(mainTB, widget.NewSeparator())
	return container.NewBorder(header, mw.statusBar(), nil, nil, center)
}

func (mw *mainWindow) bindShortcuts() {
	mw.window.Canvas().SetOnTypedKey(func(ke *fyne.KeyEvent) {
		switch ke.Name {
		case fyne.KeyF5:
			mw.reload()
		case fyne.KeyDelete:
			mw.actions.delete()
		case fyne.KeyReturn:
			mw.actions.edit()
		}
	})
}
