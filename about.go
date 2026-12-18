package labplasmids

// The «About» modal dialog (Help → About in the window menu): a Fyne custom
// dialog parented to the main window, opened over the table UI and dismissed
// by its Close button, which only closes the dialog. The dialog carries the
// embedded decorative artwork above the author/license and toolkit
// acknowledgement lines, matching the English UI of the rest of the app.
//
// The artwork is embedded at build time from the repository root so the
// packaged binary shows the dialog without any runtime working-directory
// dependency; it is drawn with canvas.ImageFillContain, which keeps the
// 3:2 image aspect inside whatever space the dialog gives it. The credit
// lines are word-wrapping labels and the body scrolls inside the dialog,
// sized to fit a standard 800×600 window together with its title and
// dismiss button.

import (
	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// aboutArtPNG is the user-supplied decorative artwork shown in the dialog.
// It is embedded byte-for-byte from the repository root under its original
// filename; the file is a required build input and must stay committed.
//
//go:embed "Glowing DNA Treasure Chest.png"
var aboutArtPNG []byte

const (
	// aboutDialogTitle is the dialog window title and the Help menu item label.
	aboutDialogTitle = "About"
	// aboutDialogDismiss is the text of the button that only closes the dialog.
	aboutDialogDismiss = "Close"
	// aboutDevelopedText is the author and license credit line.
	aboutDevelopedText = "Developed by Sergey Tkachuk. The application code is released under the MIT License."
	// aboutThanksText acknowledges the GUI toolkit and the SQLite driver used
	// by this application; it deliberately does not mention libraries this
	// application does not use.
	aboutThanksText = "Thanks to the Fyne team for the GUI toolkit and to the modernc.org/sqlite authors for the pure-Go SQLite driver."
)

// aboutDialogImageHeight is the logical height the embedded image reserves
// inside the dialog; the contained drawing keeps the 3:2 image aspect inside
// it, so this height also caps the drawn width the dialog needs.
const aboutDialogImageHeight = 180.0

// aboutScrollMinSize is the minimum body size: wide enough for the wrapped
// credit lines, tall enough for the image plus both lines, and small enough
// that the dialog stays comfortably inside an 800×600 window together with
// the dialog title and the dismiss button. Content beyond it scrolls inside
// the dialog instead of growing it.
var aboutScrollMinSize = fyne.NewSize(480, 300)

// aboutContent is the dialog body: the embedded image above the two credit
// paragraphs, inside one vertical scroller. The widgets are built per open
// (newAboutContent).
type aboutContent struct {
	image  *canvas.Image
	para1  *widget.Label
	para2  *widget.Label
	scroll *container.Scroll
	root   fyne.CanvasObject
}

// newAboutContent builds the dialog body: the embedded artwork with the
// aspect-preserving contain fill, the two credit paragraphs as
// word-wrapping labels, all inside one vertical scroller sized within the
// dialog bounds.
func newAboutContent() *aboutContent {
	c := &aboutContent{
		image: canvas.NewImageFromResource(fyne.NewStaticResource("glowing-dna-treasure-chest.png", aboutArtPNG)),
		para1: widget.NewLabel(aboutDevelopedText),
		para2: widget.NewLabel(aboutThanksText),
	}
	c.image.FillMode = canvas.ImageFillContain
	// The width stays free: the dialog gives the image the full body width
	// and the contained drawing centres the aspect-correct bitmap in it.
	c.image.SetMinSize(fyne.NewSize(0, aboutDialogImageHeight))
	c.para1.Wrapping = fyne.TextWrapWord
	c.para2.Wrapping = fyne.TextWrapWord

	box := container.NewVBox(c.image, c.para1, c.para2)
	c.scroll = container.NewVScroll(box)
	c.scroll.SetMinSize(aboutScrollMinSize)
	c.root = c.scroll
	return c
}

// showAboutDialog builds and shows the «About» modal dialog parented to w:
// the embedded artwork and the two credit paragraphs, dismissed by the
// Close button, which closes only the dialog.
func showAboutDialog(w fyne.Window) dialog.Dialog {
	d := dialog.NewCustom(aboutDialogTitle, aboutDialogDismiss, newAboutContent().root, w)
	d.Show()
	return d
}

// buildHelpMenu assembles the window menu bar: a conventional Help menu whose
// About item opens the «About» dialog. Keeping it window-level (not in the
// toolbar) leaves the main table UI layout untouched.
func buildHelpMenu(onAbout func()) *fyne.MainMenu {
	return fyne.NewMainMenu(fyne.NewMenu("Help",
		fyne.NewMenuItem(aboutDialogTitle, onAbout)))
}
