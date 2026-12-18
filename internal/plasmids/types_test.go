package plasmids

import (
	"strings"
	"testing"
)

func TestPlasmidValidateBasicNormalizes(t *testing.T) {
	p := Plasmid{
		Name:       "  pLVTHM  ",
		Vector:     " pLVTHM ",
		Insert:     " STAT1 si ",
		Unit:       " ",
		Stock:      10,
		AcquiredOn: "24.04.2026",
	}
	if err := p.ValidateBasic(); err != nil {
		t.Fatalf("ValidateBasic() error = %v", err)
	}
	if p.Name != "pLVTHM" || p.Vector != "pLVTHM" || p.Insert != "STAT1 si" {
		t.Fatalf("fields were not trimmed: %+v", p)
	}
	if p.Unit != "µl" {
		t.Fatalf("Unit = %q, want µl", p.Unit)
	}
	if p.AcquiredOn != "2026-04-24" {
		t.Fatalf("AcquiredOn = %q, want 2026-04-24", p.AcquiredOn)
	}
}

func TestPlasmidValidateBasicErrors(t *testing.T) {
	tests := []struct {
		name string
		p    Plasmid
		want string
	}{
		{"empty name", Plasmid{Name: " ", Unit: "µl"}, "name is empty"},
		{"negative stock", Plasmid{Name: "p1", Unit: "µl", Stock: -1}, "stock must be >= 0"},
		{"bad date", Plasmid{Name: "p1", Unit: "µl", AcquiredOn: "2026-99-99"}, "bad acquired_on date"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.p.ValidateBasic()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateBasic() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestSearchOptionsSummary(t *testing.T) {
	s := SearchOptions{
		Criteria: []SearchCriterion{
			{Field: "name", Text: "GFP"},
			{Field: "notes", Text: "deprecated", Not: true},
		},
		Combine: "and",
	}
	got := s.Summary()
	want := `name contains "GFP" AND NOT notes contains "deprecated"`
	if got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
}
