package labplasmids

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

const (
	noSelectionDetails   = "**Selected record**\n\nNo row selected"
	noSelectionLogistics = "**Logistics**\n\nNo row selected"
)

type detailsView struct {
	details          *widget.RichText
	logisticsDetails *widget.RichText
	viewDNAButton    *widget.Button
	onViewDNA        func(plasmids.Plasmid)
	current          *plasmids.Plasmid
}

func newDetailsView() *detailsView {
	v := &detailsView{
		details:          widget.NewRichText(),
		logisticsDetails: widget.NewRichText(),
	}
	v.details.Wrapping = fyne.TextWrapWord
	v.logisticsDetails.Wrapping = fyne.TextWrapWord
	v.viewDNAButton = widget.NewButton("View DNA", func() {
		if v.current != nil && v.onViewDNA != nil {
			v.onViewDNA(*v.current)
		}
	})
	v.viewDNAButton.Disable()
	v.clear()
	return v
}

// setViewDNAHandler installs the callback used by the "View DNA" button on the
// selected record card. The button stays disabled unless the selected record
// carries a managed attachment reference.
func (v *detailsView) setViewDNAHandler(fn func(plasmids.Plasmid)) {
	v.onViewDNA = fn
}

func (v *detailsView) panel() fyne.CanvasObject {
	return container.NewVBox(
		widget.NewSeparator(),
		container.NewGridWithColumns(2,
			widget.NewCard("", "", container.NewVBox(v.details, v.viewDNAButton)),
			widget.NewCard("", "", v.logisticsDetails),
		),
	)
}

func (v *detailsView) update(rows []plasmids.Plasmid, selectedRow int) {
	cur, ok := currentSelection(rows, selectedRow)
	if !ok {
		v.clear()
		return
	}
	v.current = &cur
	if plasmids.IsManagedAttachmentRef(cur.MapFile) {
		v.viewDNAButton.Enable()
	} else {
		v.viewDNAButton.Disable()
	}

	var left strings.Builder
	left.WriteString("**Selected record**\n\n")
	left.WriteString(mdField("Plasmid", cur.Name))
	left.WriteString(mdField("Insert", cur.Insert))
	left.WriteString(mdField("Vector", cur.Vector))
	left.WriteString(mdField("Description", cur.Description))
	left.WriteString(mdField("Owner", cur.Owner))
	left.WriteString(mdField("Acquired", cur.AcquiredOn))
	left.WriteString(mdField("Source", cur.Source))

	var right strings.Builder
	right.WriteString("**Logistics**\n\n")
	stockText := strings.TrimSpace(trimFloat(cur.Stock) + " " + strings.TrimSpace(cur.Unit))
	if strings.TrimSpace(cur.Unit) == "" {
		stockText = trimFloat(cur.Stock)
	}
	right.WriteString(mdField("Stock", stockText))
	right.WriteString(mdField("Concentration", cur.Concentration))
	right.WriteString(mdField("Storage", cur.Storage))
	right.WriteString(mdField("Location", cur.Location))
	right.WriteString(mdField("Expiration", cur.Expiration))
	right.WriteString(mdField("Plasmid box", cur.PlasmidBox))
	right.WriteString(mdField("Plasmid fridge", cur.PlasmidFridge))
	right.WriteString(mdField("Bacteria box", cur.BactBox))
	right.WriteString(mdField("Bacteria fridge", cur.BactFridge))

	v.details.ParseMarkdown(left.String())
	v.logisticsDetails.ParseMarkdown(right.String())
	v.details.Refresh()
	v.logisticsDetails.Refresh()
}

func (v *detailsView) clear() {
	v.current = nil
	v.viewDNAButton.Disable()
	v.details.ParseMarkdown(noSelectionDetails)
	v.logisticsDetails.ParseMarkdown(noSelectionLogistics)
	v.details.Refresh()
	v.logisticsDetails.Refresh()
}
