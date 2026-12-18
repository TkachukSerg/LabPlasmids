package labplasmids

import (
	"net/url"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

func showElnLinksDialog(w fyne.Window, store *plasmids.Store, p plasmids.Plasmid) {
	links, err := store.ListElnLinks(p.ID)
	if err != nil {
		errDlg(w, err)
		return
	}
	order := map[string]int{"datasheet": 0, "protocol": 1, "result": 2, "other": 3}
	sort.SliceStable(links, func(i, j int) bool {
		ki, kj := order[links[i].Kind], order[links[j].Kind]
		if ki != kj {
			return ki < kj
		}
		return links[i].Title < links[j].Title
	})
	selectedIdx := -1
	list := widget.NewList(func() int { return len(links) }, func() fyne.CanvasObject { return widget.NewLabel("") }, func(i widget.ListItemID, obj fyne.CanvasObject) {
		lnk := links[i]
		obj.(*widget.Label).SetText("[" + lnk.Kind + "] " + lnk.Title)
	})
	list.OnSelected = func(id widget.ListItemID) { selectedIdx = int(id) }
	list.OnUnselected = func(id widget.ListItemID) {
		if selectedIdx == int(id) {
			selectedIdx = -1
		}
	}
	refresh := func() { showElnLinksDialog(w, store, p) }
	addBtn := widget.NewButton("Add", func() { editElnLinkDialog(w, store, p.ID, nil, refresh) })
	editBtn := widget.NewButton("Edit", func() {
		if selectedIdx < 0 || selectedIdx >= len(links) {
			info(w, "Select a link to edit")
			return
		}
		cur := links[selectedIdx]
		editElnLinkDialog(w, store, p.ID, &cur, refresh)
	})
	delBtn := widget.NewButton("Delete", func() {
		if selectedIdx < 0 || selectedIdx >= len(links) {
			info(w, "Select a link to delete")
			return
		}
		cur := links[selectedIdx]
		dialog.ShowConfirm("Delete ELN link", cur.Title, func(yes bool) {
			if !yes {
				return
			}
			if err := store.DeleteElnLink(cur.ID); err != nil {
				errDlg(w, err)
				return
			}
			refresh()
		}, w)
	})
	goBtn := widget.NewButton("Go", func() {
		if selectedIdx < 0 || selectedIdx >= len(links) {
			info(w, "Select a link to open")
			return
		}
		lnk := links[selectedIdx]
		u, err := url.ParseRequestURI(lnk.URL)
		if err != nil {
			info(w, "Bad URL: "+lnk.URL)
			return
		}
		_ = fyne.CurrentApp().OpenURL(u)
	})
	box := container.NewBorder(container.NewHBox(addBtn, editBtn, delBtn, goBtn), nil, nil, nil, list)
	d := dialog.NewCustom("ELN Links — "+p.Name, "Close", box, w)
	d.Resize(fyne.NewSize(800, 520))
	d.Show()
}

func editElnLinkDialog(w fyne.Window, store *plasmids.Store, plasmidID int64, initial *plasmids.ElnLink, onDone func()) {
	kinds := []string{"datasheet", "protocol", "result", "other"}
	kind := widget.NewSelect(kinds, nil)
	title := widget.NewEntry()
	urlEntry := widget.NewEntry()
	note := widget.NewMultiLineEntry()
	if initial != nil {
		kind.SetSelected(initial.Kind)
		title.SetText(initial.Title)
		urlEntry.SetText(initial.URL)
		note.SetText(initial.Note)
	} else {
		kind.SetSelected("datasheet")
	}
	form := &widget.Form{Items: []*widget.FormItem{
		widget.NewFormItem("Kind", kind), widget.NewFormItem("Title", title), widget.NewFormItem("URL", urlEntry), widget.NewFormItem("Note", note),
	}}
	d := dialog.NewCustomConfirm("ELN Link", "Save", "Cancel", container.NewVScroll(form), func(ok bool) {
		if !ok {
			return
		}
		if strings.TrimSpace(title.Text) == "" || strings.TrimSpace(urlEntry.Text) == "" {
			info(w, "Title and URL are required")
			return
		}
		if _, err := url.ParseRequestURI(strings.TrimSpace(urlEntry.Text)); err != nil {
			info(w, "Bad URL")
			return
		}
		l := &plasmids.ElnLink{PlasmidID: plasmidID, Kind: kind.Selected, Title: strings.TrimSpace(title.Text), URL: strings.TrimSpace(urlEntry.Text), Note: strings.TrimSpace(note.Text)}
		if initial != nil {
			l.ID = initial.ID
			if err := store.UpdateElnLink(l); err != nil {
				errDlg(w, err)
				return
			}
		} else if _, err := store.UpsertElnLink(l); err != nil {
			errDlg(w, err)
			return
		}
		if onDone != nil {
			onDone()
		}
	}, w)
	d.Resize(fyne.NewSize(900, 340))
	d.Show()
}
