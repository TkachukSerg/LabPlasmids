package labplasmids

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	plasmids "lab-plasmids/internal/plasmids"
)

type appActions struct {
	owner *mainWindow
}

func (a *appActions) current() (plasmids.Plasmid, bool) {
	return currentSelection(a.owner.rows, a.owner.selectedRow)
}

func (a *appActions) selectSaved(id int64) {
	a.owner.selectedID = id
	a.owner.reload()
}

func (a *appActions) add() {
	showEditDialog(a.owner.window, a.owner.store, nil, a.selectSaved)
}

func (a *appActions) edit() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	showEditDialog(a.owner.window, a.owner.store, &cur, a.selectSaved)
}

func (a *appActions) consume() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	showConsumeDialog(a.owner.window, a.owner.store, cur, a.owner.reload)
}

func (a *appActions) delete() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	dialog.ShowConfirm("Delete", fmt.Sprintf("Delete “%s” (ID %d)?", cur.Name, cur.ID), func(yes bool) {
		if !yes {
			return
		}
		if _, err := a.owner.store.Delete(cur.ID); err != nil {
			errDlg(a.owner.window, err)
			return
		}
		a.owner.selectedRow = -1
		a.owner.selectedID = 0
		a.owner.reload()
	}, a.owner.window)
}

func (a *appActions) history() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	showHistoryDialog(a.owner.window, a.owner.store, cur)
}

func (a *appActions) labels() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	showLabelsDialog(a.owner.window, cur)
}

func (a *appActions) openELN() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	if strings.TrimSpace(cur.ElnFolder) == "" {
		info(a.owner.window, "No ELN folder link set for this plasmid")
		return
	}
	u, err := url.ParseRequestURI(cur.ElnFolder)
	if err != nil {
		info(a.owner.window, "Bad ELN folder URL")
		return
	}
	_ = fyne.CurrentApp().OpenURL(u)
}

func (a *appActions) elnLinks() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	showElnLinksDialog(a.owner.window, a.owner.store, cur)
}

// viewDNA opens the record's managed DNA attachment in the external
// PlasmidViewer_3 app. Legacy MapFile text is never resolved or launched; it
// only ever reaches the database as inert metadata.
func (a *appActions) viewDNA(cur plasmids.Plasmid) {
	ref := strings.TrimSpace(cur.MapFile)
	if !plasmids.IsManagedAttachmentRef(ref) {
		info(a.owner.window, "This record has no managed DNA file. Attach one in Edit → Files & Metadata.")
		return
	}
	path, err := a.owner.store.ResolveManagedAttachment(ref)
	if err != nil {
		errDlg(a.owner.window, err)
		return
	}
	if err := a.owner.viewer.open(path); err != nil {
		if errors.Is(err, errViewerAlreadyRunning) {
			info(a.owner.window, err.Error())
			return
		}
		errDlg(a.owner.window, err)
	}
}

func (a *appActions) duplicate() {
	cur, ok := a.current()
	if !ok {
		info(a.owner.window, "No row selected")
		return
	}
	id, err := a.owner.store.DuplicatePlasmid(cur.ID)
	if err != nil {
		errDlg(a.owner.window, err)
		return
	}
	a.selectSaved(id)
	info(a.owner.window, fmt.Sprintf("Duplicated “%s” → ID %d", cur.Name, id))
}

func (a *appActions) filterSort() {
	showFilterSortDialog(a.owner.window, a.owner.viewState, func() {
		a.owner.selectedRow = -1
		a.owner.selectedID = 0
		a.owner.reload()
	})
}

func (a *appActions) exportCSV() {
	exportCSVAdv(a.owner.window, a.owner.store, a.owner.rows, a.owner.selectedRow, a.owner.viewState)
}

func (a *appActions) importCSV() {
	importCSV(a.owner.window, a.owner.store, a.owner.reload)
}

func (a *appActions) importXLSX() {
	importXLSX(a.owner.window, a.owner.store, a.owner.reload)
}

func (a *appActions) exportYAML() {
	exportYAML(a.owner.window, a.owner.store, a.owner.rows, a.owner.selectedRow, a.owner.viewState)
}

func (a *appActions) importYAML() {
	importYAML(a.owner.window, a.owner.store, a.owner.reload)
}

func (a *appActions) exportJSON() {
	exportJSON(a.owner.window, a.owner.store, a.owner.rows, a.owner.selectedRow, a.owner.viewState)
}

func (a *appActions) importJSON() {
	importJSON(a.owner.window, a.owner.store, a.owner.reload)
}

func (a *appActions) statusActionMap() map[string]func() {
	return map[string]func(){
		"Filter & Sort":      a.filterSort,
		"Refresh":            a.owner.reload,
		"Add plasmid":        a.add,
		"Edit selected":      a.edit,
		"Duplicate selected": a.duplicate,
		"Consume stock":      a.consume,
		"Delete selected":    a.delete,
		"Show history":       a.history,
		"Print labels":       a.labels,
		"Open ELN folder":    a.openELN,
		"Manage ELN links":   a.elnLinks,
		"Export CSV":         a.exportCSV,
		"Import CSV":         a.importCSV,
		"Import Excel":       a.importXLSX,
		"Export YAML":        a.exportYAML,
		"Import YAML":        a.importYAML,
		"Export JSON":        a.exportJSON,
		"Import JSON":        a.importJSON,
		"Backup database":    func() { backupDatabase(a.owner.window, a.owner.store) },
		"Restore database":   func() { restoreDatabase(a.owner.window) },
		"Exit":               a.owner.confirmExit,
	}
}

func (a *appActions) toolbarActions() mainActions {
	return mainActions{
		filterSort: a.filterSort,
		refresh:    a.owner.reload,
		add:        a.add,
		edit:       a.edit,
		duplicate:  a.duplicate,
		consume:    a.consume,
		delete:     a.delete,
		history:    a.history,
		labels:     a.labels,
		openELN:    a.openELN,
		elnLinks:   a.elnLinks,
		exit:       a.owner.confirmExit,
	}
}
