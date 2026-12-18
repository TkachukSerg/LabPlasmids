package labplasmids

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	plasmids "lab-plasmids/internal/plasmids"
)

func showFilterSortDialog(w fyne.Window, vs *viewState, onApply func()) {
	current := vs.search.ActiveCriteria()
	criterion1 := plasmids.SearchCriterion{Field: "any field"}
	criterion2 := plasmids.SearchCriterion{Field: "any field"}
	if len(current) > 0 {
		criterion1 = current[0]
	}
	if len(current) > 1 {
		criterion2 = current[1]
	}

	field1 := widget.NewSelect(searchFieldOptions, nil)
	field1.SetSelected(normalizeSearchField(criterion1.Field))
	term1 := widget.NewEntry()
	term1.SetPlaceHolder("First search text")
	term1.SetText(criterion1.Text)
	not1 := widget.NewCheck("NOT", nil)
	not1.SetChecked(criterion1.Not)

	combineSelect := widget.NewSelect([]string{"AND", "OR"}, nil)
	combineSelect.SetSelected(normalizeSearchCombine(vs.search.Combine))

	field2 := widget.NewSelect(searchFieldOptions, nil)
	field2.SetSelected(normalizeSearchField(criterion2.Field))
	term2 := widget.NewEntry()
	term2.SetPlaceHolder("Second search text (optional)")
	term2.SetText(criterion2.Text)
	not2 := widget.NewCheck("NOT", nil)
	not2.SetChecked(criterion2.Not)

	sortSelect := widget.NewSelect([]string{"id", "name", "vector", "insert", "stock", "acquired_on", "location", "owner", "source"}, nil)
	sortSelect.SetSelected(vs.sortBy)
	ascCheck := widget.NewCheck("ASC (ascending)", nil)
	ascCheck.SetChecked(vs.asc)

	help := widget.NewLabel("Use one or two criteria. NOT excludes records matching that criterion. The second criterion is optional.")
	help.Wrapping = fyne.TextWrapWord

	clearBtn := widget.NewButton("Clear search", func() {
		field1.SetSelected("any field")
		term1.SetText("")
		not1.SetChecked(false)
		combineSelect.SetSelected("AND")
		field2.SetSelected("any field")
		term2.SetText("")
		not2.SetChecked(false)
	})

	form := &widget.Form{Items: []*widget.FormItem{
		widget.NewFormItem("Field 1", field1),
		widget.NewFormItem("Text 1", term1),
		widget.NewFormItem("", not1),
		widget.NewFormItem("Combine", combineSelect),
		widget.NewFormItem("Field 2", field2),
		widget.NewFormItem("Text 2", term2),
		widget.NewFormItem("", not2),
		widget.NewFormItem("Sort by", sortSelect),
		widget.NewFormItem("", ascCheck),
	}}

	content := container.NewVBox(help, form, clearBtn)
	d := dialog.NewCustomConfirm("Filter & Sort", "Apply", "Cancel", container.NewVScroll(content), func(ok bool) {
		if !ok {
			return
		}
		vs.search = plasmids.SearchOptions{
			Combine: normalizeSearchCombine(combineSelect.Selected),
			Criteria: []plasmids.SearchCriterion{
				{Field: normalizeSearchField(field1.Selected), Text: strings.TrimSpace(term1.Text), Not: not1.Checked},
				{Field: normalizeSearchField(field2.Selected), Text: strings.TrimSpace(term2.Text), Not: not2.Checked},
			},
		}
		if sortSelect.Selected != "" {
			vs.sortBy = sortSelect.Selected
		}
		vs.asc = ascCheck.Checked
		onApply()
	}, w)
	d.Resize(fyne.NewSize(900, 620))
	d.Show()
}
