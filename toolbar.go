package labplasmids

import (
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type mainActions struct {
	filterSort func()
	refresh    func()
	add        func()
	edit       func()
	duplicate  func()
	consume    func()
	delete     func()
	history    func()
	labels     func()
	openELN    func()
	elnLinks   func()
	exit       func()
}

func newMainToolbar(actions mainActions) *widget.Toolbar {
	return widget.NewToolbar(
		widget.NewToolbarAction(theme.SearchIcon(), actions.filterSort),
		widget.NewToolbarAction(theme.ViewRefreshIcon(), actions.refresh),
		widget.NewToolbarSeparator(),
		widget.NewToolbarAction(theme.ContentAddIcon(), actions.add),
		widget.NewToolbarAction(theme.DocumentCreateIcon(), actions.edit),
		widget.NewToolbarAction(theme.ContentCopyIcon(), actions.duplicate),
		widget.NewToolbarAction(theme.ContentRemoveIcon(), actions.consume),
		widget.NewToolbarAction(theme.DeleteIcon(), actions.delete),
		widget.NewToolbarSeparator(),
		widget.NewToolbarAction(theme.HistoryIcon(), actions.history),
		widget.NewToolbarAction(theme.DocumentPrintIcon(), actions.labels),
		widget.NewToolbarSeparator(),
		widget.NewToolbarAction(theme.MailAttachmentIcon(), actions.openELN),
		widget.NewToolbarAction(theme.MenuIcon(), actions.elnLinks),
		widget.NewToolbarSpacer(),
		widget.NewToolbarAction(theme.LogoutIcon(), actions.exit),
	)
}
