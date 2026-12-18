package labplasmids

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	plasmids "lab-plasmids/internal/plasmids"
)

// Cancel at a deterministic checkpoint inside label generation, rather than
// relying on scheduler timing or cancelling before the operation starts.
type cancelOnCheckContext struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *cancelOnCheckContext) Err() error {
	c.checks++
	if c.checks == 10 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestLabelPDFCancellationDuringGeneration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "labels.pdf")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelOnCheckContext{Context: base, cancel: cancel}
	if err := makeLabelPDFContext(ctx, plasmids.Plasmid{Name: "test"}, 100, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if ctx.checks != 10 {
		t.Fatalf("checks=%d, want cancellation during label loop", ctx.checks)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original" {
		t.Fatalf("destination=%q error=%v", got, err)
	}
}

func TestLabelPDFAtomicCancellationAndReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "labels.pdf")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := plasmids.Plasmid{ID: 1, Name: "test", Unit: "ul"}
	if err := makeLabelPDFContext(ctx, p, 100, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if err := makeLabelPDFContext(context.Background(), p, 0, path); err == nil {
		t.Fatal("expected invalid copies error")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original" {
		t.Fatalf("destination changed: %q, %v", got, err)
	}
	if err := makeLabelPDFContext(context.Background(), p, 25, path); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(got, []byte("%PDF-")) {
		t.Fatalf("invalid PDF: err=%v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files leaked: %v, %v", entries, err)
	}
}
