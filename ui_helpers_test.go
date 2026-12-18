package labplasmids

import (
	"testing"

	plasmids "lab-plasmids/internal/plasmids"
)

func TestPlasmidIndexByID(t *testing.T) {
	rows := []plasmids.Plasmid{{ID: 11}, {ID: 42}, {ID: 7}}
	if got := plasmidIndexByID(rows, 42); got != 1 {
		t.Fatalf("plasmidIndexByID() = %d, want 1", got)
	}
	if got := plasmidIndexByID(rows, 99); got != -1 {
		t.Fatalf("plasmidIndexByID() = %d, want -1", got)
	}
}
