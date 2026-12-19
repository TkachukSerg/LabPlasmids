package plasmids

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// unescapePath reverses escapeSQLiteURIPath: it splits on "/" and decodes
// every segment, yielding the slash-normalized original path.
func unescapePath(t *testing.T, escaped string) string {
	t.Helper()
	parts := strings.Split(escaped, "/")
	decoded := make([]string, len(parts))
	for i, part := range parts {
		u, err := url.PathUnescape(part)
		if err != nil {
			t.Fatalf("url.PathUnescape(%q) error = %v", part, err)
		}
		decoded[i] = u
	}
	return strings.Join(decoded, "/")
}

func isHexDigit(b byte) bool {
	return '0' <= b && b <= '9' || 'a' <= b && b <= 'f' || 'A' <= b && b <= 'F'
}

func TestEscapeSQLiteURIPathEscapesURIUnsafeCharacters(t *testing.T) {
	path := "/tmp/лаба dir/база #1 100%.db"
	got := escapeSQLiteURIPath(path)
	if strings.ContainsAny(got, " #?") {
		t.Fatalf("escapeSQLiteURIPath(%q) = %q; want spaces, '#', and '?' escaped", path, got)
	}
	for i := 0; i < len(got); i++ {
		if got[i] != '%' {
			continue
		}
		if i+2 >= len(got) || !isHexDigit(got[i+1]) || !isHexDigit(got[i+2]) {
			t.Fatalf("escapeSQLiteURIPath(%q) = %q; want every '%%' followed by two hex digits", path, got)
		}
	}
	if back := unescapePath(t, got); back != path {
		t.Fatalf("escape/unescape round trip = %q, want %q", back, path)
	}
}

func TestEscapeSQLiteURIPathWindowsDrivePath(t *testing.T) {
	path := `C:\Users\лаба\тест dir\база #1.db`
	got := escapeSQLiteURIPath(path)
	if !strings.HasPrefix(got, "C:") {
		t.Fatalf("escapeSQLiteURIPath(%q) = %q; want the drive letter preserved", path, got)
	}
	if back := unescapePath(t, got); back != filepath.ToSlash(path) {
		t.Fatalf("escape/unescape round trip = %q, want %q", back, filepath.ToSlash(path))
	}
	if runtime.GOOS == "windows" {
		// On Windows the separators become real segments: the drive and the
		// first directory are separate segments joined with "/".
		if !strings.HasPrefix(got, "C:/") {
			t.Fatalf("escapeSQLiteURIPath(%q) = %q; want segment-per-directory form on Windows", path, got)
		}
	}
}

func TestEscapeSQLiteURIPathUNC(t *testing.T) {
	path := `\\server\share\db.plasmids`
	got := escapeSQLiteURIPath(path)
	if runtime.GOOS == "windows" {
		// The leading separator pair must stay out of the URI authority.
		if !strings.HasPrefix(got, "%2F%2F") {
			t.Fatalf("escapeSQLiteURIPath(%q) = %q; want the UNC separator pair escaped", path, got)
		}
	} else if !strings.HasPrefix(got, "%5C%5C") {
		// Elsewhere the backslashes are ordinary filename characters.
		t.Fatalf("escapeSQLiteURIPath(%q) = %q; want backslashes escaped as literal characters", path, got)
	}
	if back := unescapePath(t, got); back != filepath.ToSlash(path) {
		t.Fatalf("escape/unescape round trip = %q, want %q", back, filepath.ToSlash(path))
	}
}

func TestSqliteFileDSNKeepsEscapedPathAndOptions(t *testing.T) {
	dsn := sqliteFileDSN(`C:\Users\лаба\plasmids.db`)
	q := strings.Index(dsn, "?")
	if q < 0 {
		t.Fatalf("DSN %q missing the query separator", dsn)
	}
	if escaped := dsn[:q]; !strings.HasPrefix(escaped, "file:C:") {
		t.Fatalf("DSN path = %q; want the escaped path after the scheme with the drive letter intact", escaped)
	}
	query := dsn[q+1:]
	for _, want := range []string{"_pragma=busy_timeout", "_pragma=foreign_keys", "_pragma=journal_mode", "_txlock=immediate"} {
		if !strings.Contains(query, want) {
			t.Fatalf("DSN query %q missing %q", query, want)
		}
	}
}

// TestStoreBackupRestoreThroughUnicodeSpacePath exercises every DSN caller
// against a path that is hostile to URI parsing: non-ASCII bytes, spaces,
// and '#'. On Windows the temp directory is already drive-qualified
// (C:\...), so this also covers canonical drive handling; '?' escaping is
// covered by the escapeSQLiteURIPath tests because '?' cannot appear in
// Windows file names.
func TestStoreBackupRestoreThroughUnicodeSpacePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "тест dir")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", dir, err)
	}
	dbPath := filepath.Join(dir, "база #1.db")
	st, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore(%q) error = %v", dbPath, err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("Store.Close() error = %v", err)
		}
	})
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("Stat(%q) error = %v", dbPath, err)
	}
	id := mustUpsert(t, st, Plasmid{Name: "юникод", Stock: 5, Notes: "проверка"})

	snapshot := filepath.Join(dir, "снимок #2.db")
	if err := st.BackupContext(context.Background(), snapshot); err != nil {
		t.Fatalf("BackupContext() error = %v", err)
	}
	restoredPath := filepath.Join(dir, "восстановленная.db")
	if err := RestoreBackupContext(context.Background(), snapshot, restoredPath); err != nil {
		t.Fatalf("RestoreBackupContext() error = %v", err)
	}
	restored, err := NewStore(restoredPath)
	if err != nil {
		t.Fatalf("NewStore(%q) error = %v", restoredPath, err)
	}
	t.Cleanup(func() {
		if err := restored.Close(); err != nil {
			t.Errorf("Store.Close() error = %v", err)
		}
	})
	p := loadOne(t, restored, id)
	if p.Name != "юникод" || p.Stock != 5 || p.Notes != "проверка" {
		t.Fatalf("restored=%+v", p)
	}
	assertNoBackupStaging(t, dir)
}
