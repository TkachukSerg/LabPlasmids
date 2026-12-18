package plasmids

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func nz(s string) string { return strings.TrimSpace(s) }

func def(s, d string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return d
	}
	return s
}

func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func normDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if _, err := time.Parse("2006-01-02", s); err == nil {
		return s
	}
	s = strings.NewReplacer("/", "-", ".", "-").Replace(s)
	parts := strings.Split(s, "-")
	if len(parts) != 3 {
		return s
	}
	pad2 := func(x string) string {
		x = strings.TrimSpace(x)
		if len(x) == 1 {
			return "0" + x
		}
		return x
	}
	if len(parts[0]) == 4 {
		cand := fmt.Sprintf("%s-%s-%s", parts[0], pad2(parts[1]), pad2(parts[2]))
		if _, err := time.Parse("2006-01-02", cand); err == nil {
			return cand
		}
		return s
	}
	if len(parts[2]) == 4 {
		cand := fmt.Sprintf("%s-%s-%s", parts[2], pad2(parts[1]), pad2(parts[0]))
		if _, err := time.Parse("2006-01-02", cand); err == nil {
			return cand
		}
	}
	return s
}

func makeColumnIndex(head []string) map[string]int {
	col := make(map[string]int, len(head))
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	return col
}

func providedImportFields(rec []string, col map[string]int) map[string]bool {
	provided := make(map[string]bool)
	for name, idx := range col {
		if idx < len(rec) && strings.TrimSpace(rec[idx]) != "" {
			provided[name] = true
		}
	}
	return provided
}

func mergeImportedFields(existing, imported Plasmid) Plasmid {
	if len(imported.providedFields) == 0 {
		imported.ID = existing.ID
		return imported
	}

	merged := existing
	mergedValue := reflect.ValueOf(&merged).Elem()
	importedValue := reflect.ValueOf(imported)
	plasmidType := mergedValue.Type()
	for i := 0; i < plasmidType.NumField(); i++ {
		field := plasmidType.Field(i)
		if field.PkgPath != "" {
			continue
		}
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name != "" && name != "id" && imported.providedFields[name] {
			mergedValue.Field(i).Set(importedValue.Field(i))
		}
	}
	merged.ID = existing.ID
	return merged
}

func ellipsisRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer(
		`\\`, `\\\\`,
		`*`, `\*`,
		`_`, `\_`,
		"`", "\\`",
		`[`, `\[`,
		`]`, `\]`,
		`#`, `\#`,
	)
	return replacer.Replace(s)
}

func mdField(label, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return fmt.Sprintf("**%s:** %s\n\n", label, escapeMarkdown(value))
}

func allEmpty(rec []string) bool {
	for _, v := range rec {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}
