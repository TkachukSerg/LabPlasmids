package labplasmids

import (
	"errors"
	"strings"
	"testing"

	plasmids "lab-plasmids/internal/plasmids"
)

func TestSnapshotResultDistinguishesPublicationWarning(t *testing.T) {
	failure := errors.New("cleanup failed")
	message, err := snapshotResult("Saved", &plasmids.SnapshotPublishedError{Path: "/saved.db", Err: failure})
	if err != nil || !strings.Contains(message, "Saved") || !strings.Contains(message, "/saved.db") || !strings.Contains(message, "cleanup failed") {
		t.Fatalf("message=%q error=%v", message, err)
	}
	message, err = snapshotResult("Saved", failure)
	if message != "" || !errors.Is(err, failure) {
		t.Fatalf("failure reported as saved: %q, %v", message, err)
	}
}
