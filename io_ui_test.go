package labplasmids

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

// remoteAuthorityURI stands in for a file URI implementation that carries a
// non-local authority; the concrete Fyne file URIs never do.
type remoteAuthorityURI struct {
	fyne.URI
}

func (remoteAuthorityURI) Authority() string { return "share.example.com" }

func TestLocalFilePathFromURIPreservesSpaces(t *testing.T) {
	// URIs built from native paths (what the desktop file dialog returns).
	got, err := localFilePathFromURI(storage.NewFileURI("/tmp/with space.gb"))
	if err != nil {
		t.Fatalf("localFilePathFromURI() error = %v", err)
	}
	if got != "/tmp/with space.gb" {
		t.Fatalf("localFilePathFromURI() = %q, want the path unchanged", got)
	}

	// Parsed escaped URIs decode to the same usable path.
	parsed, err := storage.ParseURI("file:///tmp/with%20space.gb")
	if err != nil {
		t.Fatalf("ParseURI() error = %v", err)
	}
	got, err = localFilePathFromURI(parsed)
	if err != nil {
		t.Fatalf("localFilePathFromURI(parsed) error = %v", err)
	}
	if got != "/tmp/with space.gb" {
		t.Fatalf("localFilePathFromURI(parsed) = %q, want decoded path", got)
	}
}

func TestLocalFilePathFromURIRejectsNonLocal(t *testing.T) {
	remote := remoteAuthorityURI{URI: storage.NewFileURI("/tmp/x.gb")}
	_, err := localFilePathFromURI(remote)
	if err == nil || !strings.Contains(err.Error(), "local file") {
		t.Fatalf("localFilePathFromURI(remote authority) error = %v, want local-file complaint", err)
	}

	web, err := storage.ParseURI("https://example.org/x.gb")
	if err != nil {
		t.Fatalf("ParseURI() error = %v", err)
	}
	if _, err := localFilePathFromURI(web); err == nil {
		t.Fatal("localFilePathFromURI accepted a non-file scheme")
	}

	if _, err := localFilePathFromURI(nil); err == nil {
		t.Fatal("localFilePathFromURI accepted a nil URI")
	}
}
