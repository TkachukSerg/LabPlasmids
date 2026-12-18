package labplasmids

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

func showHistoryDialog(w fyne.Window, store *plasmids.Store, p plasmids.Plasmid) {
	entries, err := store.LedgerByPlasmid(p.ID, 200)
	if err != nil {
		errDlg(w, err)
		return
	}
	var b strings.Builder
	b.WriteString("Date/Time\tAction\tDelta\tAfter\tNote\n")
	for _, le := range entries {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", le.TS, le.Action, trimFloat(le.Delta), trimFloat(le.StockAfter), le.Note)
	}
	rt := widget.NewRichText(&widget.TextSegment{Text: b.String(), Style: widget.RichTextStyle{TextStyle: fyne.TextStyle{Monospace: true}}})
	rt.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom("History — "+p.Name, "Close", container.NewVScroll(rt), w)
	d.Resize(fyne.NewSize(780, 460))
	d.Show()
}

func showConsumeDialog(w fyne.Window, store *plasmids.Store, p plasmids.Plasmid, onDone func()) {
	in := widget.NewEntry()
	in.SetPlaceHolder("amount to consume (" + p.Unit + ")")
	form := &widget.Form{Items: []*widget.FormItem{widget.NewFormItem(fmt.Sprintf("Consume from “%s” (%s)", p.Name, p.Unit), in)}}
	d := dialog.NewCustomConfirm("Consume", "OK", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		val := strings.ReplaceAll(strings.TrimSpace(in.Text), ",", ".")
		x, err := strconv.ParseFloat(val, 64)
		if err != nil || x <= 0 {
			errDlg(w, errors.New("enter a positive number"))
			return
		}
		if err := store.Consume(p.ID, x); err != nil {
			errDlg(w, err)
			return
		}
		info(w, "Consumed: "+trimFloat(x)+" "+p.Unit)
		if onDone != nil {
			onDone()
		}
	}, w)
	d.Resize(fyne.NewSize(600, 200))
	d.Show()
}
