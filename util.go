package labplasmids

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func tern[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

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

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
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
