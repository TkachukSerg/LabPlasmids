package plasmids

import (
	"strings"
	"testing"
)

func TestNormalizeSearchField(t *testing.T) {
	if got := normalizeSearchField(" INSERT "); got != "insert" {
		t.Fatalf("normalizeSearchField() = %q", got)
	}
	if got := normalizeSearchField("unknown"); got != "any field" {
		t.Fatalf("normalizeSearchField(unknown) = %q", got)
	}
}

func TestBuildCriterionWhere(t *testing.T) {
	where, args := buildCriterionWhere(SearchCriterion{Field: "name", Text: "GFP_%", Not: true})
	if !strings.Contains(where, "NOT") || !strings.Contains(where, "name LIKE ?") {
		t.Fatalf("where = %q", where)
	}
	if len(args) != 1 || args[0] != `%GFP\_\%%` {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildSearchWhereTwoCriteria(t *testing.T) {
	where, args := buildSearchWhere(ListOptions{Search: SearchOptions{
		Criteria: []SearchCriterion{
			{Field: "name", Text: "GFP"},
			{Field: "owner", Text: "Sergey", Not: true},
		},
		Combine: "OR",
	}})
	if !strings.HasPrefix(where, " WHERE ") || !strings.Contains(where, " OR ") || !strings.Contains(where, "NOT") {
		t.Fatalf("where = %q", where)
	}
	if len(args) != 2 {
		t.Fatalf("len(args) = %d, want 2: %#v", len(args), args)
	}
}

func TestBuildSearchWhereFallbackFilter(t *testing.T) {
	where, args := buildSearchWhere(ListOptions{Filter: "STAT1"})
	if !strings.Contains(where, " WHERE ") {
		t.Fatalf("where = %q", where)
	}
	if len(args) != len(searchableColumns["any field"]) {
		t.Fatalf("len(args) = %d, want %d", len(args), len(searchableColumns["any field"]))
	}
}

func TestNormalizeSearchFieldEmptyFallsBackToAnyField(t *testing.T) {
	if got := normalizeSearchField("   "); got != "any field" {
		t.Fatalf("normalizeSearchField(empty) = %q, want any field", got)
	}
}

func TestNormalizeSearchCombineFallbacks(t *testing.T) {
	if got := normalizeSearchCombine(""); got != "AND" {
		t.Fatalf("normalizeSearchCombine(empty) = %q, want AND", got)
	}
	if got := normalizeSearchCombine("weird"); got != "AND" {
		t.Fatalf("normalizeSearchCombine(weird) = %q, want AND", got)
	}
	if got := normalizeSearchCombine("or"); got != "OR" {
		t.Fatalf("normalizeSearchCombine(or) = %q, want OR", got)
	}
}

func TestBuildCriterionWhereUnknownFieldFallsBackToAnyField(t *testing.T) {
	where, args := buildCriterionWhere(SearchCriterion{Field: "unknown", Text: "STAT1"})
	if !strings.Contains(where, "name LIKE ?") || !strings.Contains(where, "notes LIKE ?") {
		t.Fatalf("where = %q", where)
	}
	if len(args) != len(searchableColumns["any field"]) {
		t.Fatalf("len(args) = %d, want %d", len(args), len(searchableColumns["any field"]))
	}
}

func TestBuildCriterionWhereEscapesBackslashPercentUnderscore(t *testing.T) {
	where, args := buildCriterionWhere(SearchCriterion{Field: "name", Text: `a\\b%c_d`})
	if !strings.Contains(where, `ESCAPE '\'`) {
		t.Fatalf("where = %q", where)
	}
	if len(args) != 1 || args[0] != `%a\\\\b\%c\_d%` {
		t.Fatalf("args = %#v, want escaped LIKE pattern", args)
	}
}

func TestBuildSearchWhereOrWithNot(t *testing.T) {
	where, args := buildSearchWhere(ListOptions{Search: SearchOptions{
		Criteria: []SearchCriterion{
			{Field: "name", Text: "GFP"},
			{Field: "owner", Text: "Ivanov", Not: true},
		},
		Combine: "OR",
	}})
	if !strings.Contains(where, " OR ") || !strings.Contains(where, "NOT") {
		t.Fatalf("where = %q", where)
	}
	if len(args) != 2 {
		t.Fatalf("len(args) = %d, want 2", len(args))
	}
}

func TestBuildSearchWhereIgnoresEmptySecondCriterion(t *testing.T) {
	where, args := buildSearchWhere(ListOptions{Search: SearchOptions{
		Criteria: []SearchCriterion{
			{Field: "name", Text: "GFP"},
			{Field: "owner", Text: "   "},
		},
		Combine: "OR",
	}})
	if strings.Contains(where, " OR ") {
		t.Fatalf("where = %q, want single-clause WHERE", where)
	}
	if len(args) != 1 {
		t.Fatalf("len(args) = %d, want 1", len(args))
	}
}
