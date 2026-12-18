package plasmids

import "testing"

func TestNormDate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"iso unchanged", "2026-04-24", "2026-04-24"},
		{"slashes ymd", "2026/4/5", "2026-04-05"},
		{"dots dmy", "5.4.2026", "2026-04-05"},
		{"empty", "  ", ""},
		{"invalid preserved", "32.13.2026", "32-13-2026"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normDate(tt.in); got != tt.want {
				t.Fatalf("normDate(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEscapeLike(t *testing.T) {
	got := escapeLike(`a%b_c\d`)
	want := `a\%b\_c\\d`
	if got != want {
		t.Fatalf("escapeLike() = %q, want %q", got, want)
	}
}

func TestEllipsisRunes(t *testing.T) {
	if got := ellipsisRunes("abcdef", 4); got != "abc…" {
		t.Fatalf("ellipsisRunes ASCII = %q", got)
	}
	if got := ellipsisRunes("абвгд", 4); got != "абв…" {
		t.Fatalf("ellipsisRunes Unicode = %q", got)
	}
	if got := ellipsisRunes("abc", 10); got != "abc" {
		t.Fatalf("ellipsisRunes short = %q", got)
	}
}

func TestMdFieldEscapesMarkdown(t *testing.T) {
	got := mdField("Name", "A_B *x* [link]")
	want := "**Name:** A\\_B \\*x\\* \\[link\\]\n\n"
	if got != want {
		t.Fatalf("mdField() = %q, want %q", got, want)
	}
}
