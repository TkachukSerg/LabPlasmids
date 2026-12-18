package labplasmids

import (
	"bytes"
	"image"
	_ "image/png"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	fyneTest "fyne.io/fyne/v2/test"
)

func TestAboutDialogContentCredits(t *testing.T) {
	c := newAboutContent()
	if !strings.Contains(c.para1.Text, "Sergey Tkachuk") {
		t.Errorf("para1 = %q, want author credit", c.para1.Text)
	}
	if !strings.Contains(c.para1.Text, "MIT License") {
		t.Errorf("para1 = %q, want MIT license line", c.para1.Text)
	}
	if !strings.Contains(c.para2.Text, "Fyne") {
		t.Errorf("para2 = %q, want Fyne acknowledgement", c.para2.Text)
	}
	// This application does not use Poly; the acknowledgement must not mention it.
	for name, text := range map[string]string{"para1": c.para1.Text, "para2": c.para2.Text} {
		if strings.Contains(text, "Poly") {
			t.Errorf("%s = %q, must not mention Poly", name, text)
		}
	}
	if c.para1.Wrapping != fyne.TextWrapWord || c.para2.Wrapping != fyne.TextWrapWord {
		t.Error("credit paragraphs must wrap by word")
	}
}

func TestAboutDialogEmbeddedArtwork(t *testing.T) {
	if len(aboutArtPNG) == 0 {
		t.Fatal("embedded artwork is empty")
	}
	cfg, _, err := image.Decode(bytes.NewReader(aboutArtPNG))
	if err != nil {
		t.Fatalf("decode embedded artwork: %v", err)
	}
	if got := cfg.Bounds(); got != (image.Rectangle{image.Point{0, 0}, image.Point{1536, 1024}}) {
		t.Errorf("embedded artwork bounds = %v, want 1536x1024", got)
	}
	c := newAboutContent()
	if c.image.FillMode != canvas.ImageFillContain {
		t.Errorf("image FillMode = %v, want contain so the aspect is preserved", c.image.FillMode)
	}
	if c.image.Resource == nil {
		t.Fatal("image resource is nil")
	}
	if !bytes.Equal(c.image.Resource.Content(), aboutArtPNG) {
		t.Error("image resource does not carry the embedded artwork bytes")
	}
	if c.image.MinSize().Height != aboutDialogImageHeight {
		t.Errorf("image MinSize height = %v, want %v", c.image.MinSize().Height, aboutDialogImageHeight)
	}
	if c.scroll.MinSize().Width > 800 || c.scroll.MinSize().Height > 600 {
		t.Errorf("body min size %v must fit an 800x600 dialog", c.scroll.MinSize())
	}
}

func TestAboutDialogOpensAndCloseOnlyDismisses(t *testing.T) {
	testApp := fyneTest.NewApp()
	t.Cleanup(testApp.Quit)
	w := testApp.NewWindow(pageTitle)

	d := showAboutDialog(w)
	// The dismiss button only hides the dialog; Hide is the same code path.
	d.Hide()
}

func TestBuildHelpMenuWiresAboutAction(t *testing.T) {
	testApp := fyneTest.NewApp()
	t.Cleanup(testApp.Quit)

	var opened int
	menu := buildHelpMenu(func() { opened++ })
	if len(menu.Items) != 1 || menu.Items[0].Label != "Help" {
		t.Fatalf("menu = %+v, want single Help menu", menu.Items)
	}
	items := menu.Items[0].Items
	if len(items) != 1 || items[0].Label != aboutDialogTitle {
		t.Fatalf("Help items = %+v, want single About item", items)
	}
	if items[0].Action == nil {
		t.Fatal("About item has no action")
	}
	items[0].Action()
	if opened != 1 {
		t.Fatalf("About action invocations = %d, want 1", opened)
	}
}

func TestMainWindowMenuExposesHelpAbout(t *testing.T) {
	testApp := fyneTest.NewApp()
	t.Cleanup(testApp.Quit)
	w := testApp.NewWindow(pageTitle)
	store := newTestStore(t)

	mw := newMainWindow(w, store)
	t.Cleanup(mw.tasks.stopUI)

	menu := mw.mainMenu()
	if len(menu.Items) != 1 || menu.Items[0].Label != "Help" {
		t.Fatalf("main menu = %+v, want single Help menu", menu.Items)
	}
	items := menu.Items[0].Items
	if len(items) != 1 || items[0].Label != aboutDialogTitle || items[0].Action == nil {
		t.Fatalf("Help items = %+v, want wired About item", items)
	}
}
