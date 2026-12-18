package plasmids

import (
	"fmt"
	"strings"
)

var searchableColumns = map[string][]string{
	"any":            {"name", "vector", `"insert"`, "owner", "source", "tag", "feature", "comment", "notes"},
	"any field":      {"name", "vector", `"insert"`, "owner", "source", "tag", "feature", "comment", "notes"},
	"name":           {"name"},
	"vector":         {"vector"},
	"insert":         {`"insert"`},
	"owner":          {"owner"},
	"source":         {"source"},
	"tag":            {"tag"},
	"feature":        {"feature"},
	"notes":          {"notes"},
	"comment":        {"comment"},
	"description":    {"description"},
	"location":       {"location"},
	"bact_sel":       {"bact_sel"},
	"plasmid_box":    {"plasmid_box"},
	"plasmid_fridge": {"plasmid_fridge"},
}

func normalizeSearchField(field string) string {
	field = strings.ToLower(strings.TrimSpace(field))
	if field == "" {
		return "any field"
	}
	if _, ok := searchableColumns[field]; ok {
		return field
	}
	return "any field"
}

func normalizeSearchCombine(combine string) string {
	combine = strings.ToUpper(strings.TrimSpace(combine))
	if combine == "OR" {
		return "OR"
	}
	return "AND"
}

func buildSearchWhere(opts ListOptions) (string, []any) {
	criteria := opts.Search.ActiveCriteria()
	if len(criteria) == 0 && strings.TrimSpace(opts.Filter) != "" {
		criteria = []SearchCriterion{{Field: "any field", Text: opts.Filter}}
	}
	if len(criteria) == 0 {
		return "", nil
	}
	if len(criteria) > 2 {
		criteria = criteria[:2]
	}

	combine := normalizeSearchCombine(opts.Search.Combine)
	clauses := make([]string, 0, len(criteria))
	args := make([]any, 0, len(criteria)*len(searchableColumns["any field"]))

	for _, c := range criteria {
		clause, cargs := buildCriterionWhere(c)
		if clause == "" {
			continue
		}
		clauses = append(clauses, clause)
		args = append(args, cargs...)
	}
	if len(clauses) == 0 {
		return "", nil
	}
	if len(clauses) == 1 {
		return " WHERE " + clauses[0], args
	}
	return fmt.Sprintf(" WHERE (%s) %s (%s)", clauses[0], combine, clauses[1]), args
}

func buildCriterionWhere(c SearchCriterion) (string, []any) {
	text := strings.TrimSpace(c.Text)
	if text == "" {
		return "", nil
	}
	field := normalizeSearchField(c.Field)
	cols := searchableColumns[field]
	if len(cols) == 0 {
		cols = searchableColumns["any field"]
	}
	pattern := "%" + escapeLike(text) + "%"
	parts := make([]string, 0, len(cols))
	args := make([]any, 0, len(cols))
	for _, col := range cols {
		parts = append(parts, col+` LIKE ? ESCAPE '\' COLLATE NOCASE`)
		args = append(args, pattern)
	}
	clause := "(" + strings.Join(parts, " OR ") + ")"
	if c.Not {
		clause = "NOT " + clause
	}
	return clause, args
}
