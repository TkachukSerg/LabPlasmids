package labplasmids

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

func showEditDialog(w fyne.Window, store *plasmids.Store, initial *plasmids.Plasmid, afterSave func(newID int64)) {
	name, vector, insert, owner := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	generation, mamProm, otherProm := widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	bactSel, otherSel, tag, feature := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	plBox, plFridge, bactBox, bactFridge := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	source, acq, description := widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	experiment, comment := widget.NewMultiLineEntry(), widget.NewMultiLineEntry()
	mapFile, insSeq, extraFile := widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	addedBy, addedOn, modBy, modOn, idUser := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	elnFolder := widget.NewEntry()
	elnFolder.SetPlaceHolder("https://disk.yandex.ru/d/...")
	stock, unit, conc, storage, location, exp := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	unit.SetText("µl")
	notes := widget.NewMultiLineEntry()
	if initial != nil {
		name.SetText(initial.Name)
		vector.SetText(initial.Vector)
		insert.SetText(initial.Insert)
		owner.SetText(initial.Owner)
		generation.SetText(initial.Generation)
		mamProm.SetText(initial.MamProm)
		otherProm.SetText(initial.OtherProm)
		bactSel.SetText(initial.BactSel)
		otherSel.SetText(initial.OtherSel)
		tag.SetText(initial.Tag)
		feature.SetText(initial.Feature)
		plBox.SetText(initial.PlasmidBox)
		plFridge.SetText(initial.PlasmidFridge)
		bactBox.SetText(initial.BactBox)
		bactFridge.SetText(initial.BactFridge)
		source.SetText(initial.Source)
		acq.SetText(initial.AcquiredOn)
		description.SetText(initial.Description)
		experiment.SetText(initial.Experiment)
		comment.SetText(initial.Comment)
		mapFile.SetText(initial.MapFile)
		insSeq.SetText(initial.InsertSeqFile)
		extraFile.SetText(initial.ExtraFile)
		addedBy.SetText(initial.AddedBy)
		addedOn.SetText(initial.AddedOn)
		modBy.SetText(initial.ModifiedBy)
		modOn.SetText(initial.ModifiedOn)
		idUser.SetText(initial.IDUser)
		elnFolder.SetText(initial.ElnFolder)
		stock.SetText(trimFloat(initial.Stock))
		unit.SetText(def(initial.Unit, "µl"))
		conc.SetText(initial.Concentration)
		storage.SetText(initial.Storage)
		location.SetText(initial.Location)
		exp.SetText(initial.Expiration)
		notes.SetText(initial.Notes)
	}
	openBtn := widget.NewButton("Open", func() {
		raw := strings.TrimSpace(elnFolder.Text)
		if raw == "" {
			info(w, "ELN folder URL is empty")
			return
		}
		if u, err := url.ParseRequestURI(raw); err == nil {
			_ = fyne.CurrentApp().OpenURL(u)
		} else {
			info(w, "Bad ELN folder URL")
		}
	})
	// stagedDNA holds the picked source path only until Save; nothing is copied
	// before the user confirms, so Cancel never touches the attachments folder.
	var stagedDNA string
	dnaStatus := widget.NewLabel("")
	dnaStatus.Wrapping = fyne.TextWrapWord
	updateDNAStatus := func() {
		switch {
		case stagedDNA != "":
			dnaStatus.SetText("Staged: " + filepath.Base(stagedDNA) + " (copied into the database attachments folder on Save)")
		case initial != nil && plasmids.IsManagedAttachmentRef(initial.MapFile):
			dnaStatus.SetText("Managed DNA file: " + strings.TrimSpace(initial.MapFile) + " (read-only; replace it with Choose file…)")
		case initial != nil && strings.TrimSpace(initial.MapFile) != "":
			dnaStatus.SetText("Existing reference (not managed, kept as-is): " + strings.TrimSpace(initial.MapFile))
		default:
			dnaStatus.SetText("No DNA file attached")
		}
	}
	updateDNAStatus()
	if initial != nil && plasmids.IsManagedAttachmentRef(initial.MapFile) {
		// A managed ref must not be edited by hand; the Map file field shows
		// it read-only and replacement happens through Choose file… on Save.
		mapFile.Disable()
	}
	pickDNA := widget.NewButton("Choose file…", func() {
		fd := dialog.NewFileOpen(func(ur fyne.URIReadCloser, err error) {
			if err != nil {
				errDlg(w, err)
				return
			}
			if ur == nil {
				return
			}
			uri := ur.URI()
			_ = ur.Close()
			src, err := localFilePathFromURI(uri)
			if err != nil {
				errDlg(w, err)
				return
			}
			if _, err := plasmids.ValidateDNAAttachmentSource(src); err != nil {
				errDlg(w, err)
				return
			}
			stagedDNA = src
			updateDNAStatus()
		}, w)
		fd.SetFilter(&storageMultiExtFilter{exts: plasmids.DNAAttachmentExtensions})
		fd.Show()
	})
	formPlasmid := &widget.Form{Items: []*widget.FormItem{widget.NewFormItem("Name", name), widget.NewFormItem("Vector", vector), widget.NewFormItem("Insert", insert), widget.NewFormItem("Owner", owner), widget.NewFormItem("Generation", generation), widget.NewFormItem("Mamm. promoter", mamProm), widget.NewFormItem("Other promoter", otherProm), widget.NewFormItem("Bacterial selection", bactSel), widget.NewFormItem("Other selection", otherSel), widget.NewFormItem("Tag", tag), widget.NewFormItem("Feature", feature), widget.NewFormItem("Description", description), widget.NewFormItem("Experiment", experiment), widget.NewFormItem("Comment", comment)}}
	formLogistics := &widget.Form{Items: []*widget.FormItem{widget.NewFormItem("Plasmid box", plBox), widget.NewFormItem("Plasmid fridge", plFridge), widget.NewFormItem("Bacteria box", bactBox), widget.NewFormItem("Bacteria fridge", bactFridge), widget.NewFormItem("Stock", stock), widget.NewFormItem("Unit", unit), widget.NewFormItem("Concentration", conc), widget.NewFormItem("Storage", storage), widget.NewFormItem("Location", location), widget.NewFormItem("Expiry (YYYY-MM-DD)", exp)}}
	formMeta := &widget.Form{Items: []*widget.FormItem{widget.NewFormItem("Source", source), widget.NewFormItem("Acquired (YYYY-MM-DD)", acq), widget.NewFormItem("DNA file", container.NewVBox(dnaStatus, pickDNA)), widget.NewFormItem("Map file", mapFile), widget.NewFormItem("Insert seq file", insSeq), widget.NewFormItem("Extra file", extraFile), widget.NewFormItem("ELN folder", container.NewBorder(nil, nil, nil, openBtn, elnFolder)), widget.NewFormItem("Added by", addedBy), widget.NewFormItem("Added on (YYYY-MM-DD)", addedOn), widget.NewFormItem("Modified by", modBy), widget.NewFormItem("Modified on (YYYY-MM-DD)", modOn), widget.NewFormItem("ID user", idUser), widget.NewFormItem("Notes", notes)}}
	tabs := container.NewAppTabs(container.NewTabItem("Plasmid", container.NewVScroll(formPlasmid)), container.NewTabItem("Logistics", container.NewVScroll(formLogistics)), container.NewTabItem("Files & Metadata", container.NewVScroll(formMeta)))
	dlgTitle := "Add plasmid"
	if initial != nil {
		dlgTitle = fmt.Sprintf("Edit ID %d", initial.ID)
	}
	dlg := dialog.NewCustomConfirm(dlgTitle, "Save", "Cancel", tabs, func(ok bool) {
		if !ok {
			return
		}
		if strings.TrimSpace(name.Text) == "" {
			errDlg(w, errors.New("name is required"))
			return
		}
		val := strings.TrimSpace(stock.Text)
		if val == "" {
			val = "0"
		}
		x, err := strconv.ParseFloat(strings.ReplaceAll(val, ",", "."), 64)
		if err != nil || x < 0 {
			errDlg(w, errors.New("invalid stock value"))
			return
		}
		// A staged DNA file is copied only now, at Save. When the record save
		// then fails, the freshly published file is discarded: its random name
		// was generated moments ago, so no stored record can reference it.
		newRef := ""
		if stagedDNA != "" {
			ref, err := store.SaveManagedAttachment(stagedDNA)
			if err != nil {
				errDlg(w, err)
				return
			}
			newRef = ref
		}
		failSave := func(err error) {
			if newRef != "" {
				_ = store.DiscardManagedAttachment(newRef)
			}
			errDlg(w, err)
		}
		p := &plasmids.Plasmid{Name: strings.TrimSpace(name.Text), Vector: strings.TrimSpace(vector.Text), Insert: strings.TrimSpace(insert.Text), Owner: strings.TrimSpace(owner.Text), Generation: strings.TrimSpace(generation.Text), MamProm: strings.TrimSpace(mamProm.Text), OtherProm: strings.TrimSpace(otherProm.Text), BactSel: strings.TrimSpace(bactSel.Text), OtherSel: strings.TrimSpace(otherSel.Text), Tag: strings.TrimSpace(tag.Text), Feature: strings.TrimSpace(feature.Text), PlasmidBox: strings.TrimSpace(plBox.Text), PlasmidFridge: strings.TrimSpace(plFridge.Text), BactBox: strings.TrimSpace(bactBox.Text), BactFridge: strings.TrimSpace(bactFridge.Text), Source: strings.TrimSpace(source.Text), AcquiredOn: normDate(strings.TrimSpace(acq.Text)), Description: strings.TrimSpace(description.Text), Experiment: strings.TrimSpace(experiment.Text), Comment: strings.TrimSpace(comment.Text), MapFile: tern(newRef != "", newRef, strings.TrimSpace(mapFile.Text)), InsertSeqFile: strings.TrimSpace(insSeq.Text), ExtraFile: strings.TrimSpace(extraFile.Text), AddedBy: strings.TrimSpace(addedBy.Text), AddedOn: normDate(strings.TrimSpace(addedOn.Text)), ModifiedBy: strings.TrimSpace(modBy.Text), ModifiedOn: normDate(strings.TrimSpace(modOn.Text)), IDUser: strings.TrimSpace(idUser.Text), ElnFolder: strings.TrimSpace(elnFolder.Text), Stock: x, Unit: def(strings.TrimSpace(unit.Text), "µl"), Concentration: strings.TrimSpace(conc.Text), Storage: strings.TrimSpace(storage.Text), Location: strings.TrimSpace(location.Text), Expiration: normDate(strings.TrimSpace(exp.Text)), Notes: strings.TrimSpace(notes.Text)}
		if initial == nil {
			id, _, err := store.Upsert(p)
			if err != nil {
				failSave(err)
				return
			}
			afterSave(id)
		} else {
			p.ID = initial.ID
			if _, err := store.UpdateByID(p); err != nil {
				failSave(err)
				return
			}
			afterSave(p.ID)
		}
	}, w)
	dlg.Resize(fyne.NewSize(1200, 680))
	dlg.Show()
}
