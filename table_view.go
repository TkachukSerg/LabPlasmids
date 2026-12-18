package labplasmids

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

const doubleClickWindow = 500 * time.Millisecond

var tableHeaders = []string{"ID", "Plasmid", "Vector", "Insert", "Stock", "Unit", "Acquired", "Location", "Owner"}
var tableWidths = []float32{70, 260, 170, 220, 90, 70, 120, 180, 160}

type plasmidTableView struct {
	header *widget.Table
	table  *widget.Table
}

func newPlasmidTableView(rows *[]plasmids.Plasmid, selectedRow *int, onSelect func(), editCurrent func()) *plasmidTableView {
	var lastClickRow = -1
	var lastClickAt time.Time

	headerTbl := widget.NewTable(
		func() (int, int) { return 1, numColumns },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			l := obj.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: true}
			l.Alignment = fyne.TextAlignCenter
			l.SetText(tableHeaders[id.Col])
		},
	)
	headerTbl.OnSelected = func(id widget.TableCellID) { headerTbl.Unselect(id) }

	tbl := widget.NewTable(
		func() (int, int) { return len(*rows), numColumns },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			l := obj.(*widget.Label)
			l.TextStyle = fyne.TextStyle{}
			if id.Row < 0 || id.Row >= len(*rows) {
				l.SetText("")
				return
			}
			row := (*rows)[id.Row]
			switch id.Col {
			case 0:
				l.SetText(fmt.Sprintf("%d", row.ID))
			case 1:
				l.SetText(ellipsisRunes(row.Name, 34))
			case 2:
				l.SetText(ellipsisRunes(row.Vector, 24))
			case 3:
				l.SetText(ellipsisRunes(row.Insert, 32))
			case 4:
				l.SetText(trimFloat(row.Stock))
			case 5:
				l.SetText(row.Unit)
			case 6:
				l.SetText(row.AcquiredOn)
			case 7:
				l.SetText(ellipsisRunes(row.Location, 24))
			case 8:
				l.SetText(ellipsisRunes(row.Owner, 22))
			}
		},
	)
	for i, width := range tableWidths {
		headerTbl.SetColumnWidth(i, width)
		tbl.SetColumnWidth(i, width)
	}
	tbl.OnSelected = func(id widget.TableCellID) {
		rowIndex := id.Row
		if rowIndex < 0 || rowIndex >= len(*rows) {
			tbl.Unselect(id)
			return
		}
		now := time.Now()
		doubleClicked := rowIndex == lastClickRow && now.Sub(lastClickAt) <= doubleClickWindow
		*selectedRow = rowIndex
		onSelect()
		lastClickRow = rowIndex
		lastClickAt = now
		if doubleClicked && editCurrent != nil {
			editCurrent()
		}
	}

	return &plasmidTableView{header: headerTbl, table: tbl}
}

func (v *plasmidTableView) refresh() {
	v.table.Refresh()
}

func (v *plasmidTableView) scrollToFirstDataCell() {
	v.table.ScrollTo(widget.TableCellID{Row: 0, Col: 0})
}

func (v *plasmidTableView) panel() fyne.CanvasObject {
	return container.NewBorder(v.header, nil, nil, nil, v.table)
}
