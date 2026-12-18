package labplasmids

import "strings"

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

var searchFieldOptions = []string{
	"any field",
	"name",
	"vector",
	"insert",
	"owner",
	"source",
	"tag",
	"feature",
	"notes",
	"comment",
	"description",
	"location",
	"bact_sel",
	"plasmid_box",
	"plasmid_fridge",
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
