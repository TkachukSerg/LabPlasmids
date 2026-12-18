package labplasmids

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultDBPathCreatesPrivateApplicationDirectory(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "config")
	path, err := defaultDBPath(configDir)
	if err != nil {
		t.Fatalf("defaultDBPath() error = %v", err)
	}
	want := filepath.Join(configDir, "lab-plasmids", defaultDBFileName)
	if path != want {
		t.Fatalf("defaultDBPath() = %q, want %q", path, want)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("Stat(database directory) error = %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("database directory %q is not a directory", info.Name())
	}
}
