package plasmids

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtomicWritePreservesDestination(t *testing.T) {
	failure := errors.New("forced failure")
	for _, mode := range []string{"error", "cancel", "success"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "output")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err := WriteFileAtomically(ctx, path, func(w io.Writer) error {
				if _, err := io.WriteString(w, "replacement"); err != nil {
					return err
				}
				switch mode {
				case "error":
					return failure
				case "cancel":
					cancel()
				}
				return nil
			})
			want := "original"
			switch mode {
			case "success":
				if err != nil {
					t.Fatal(err)
				}
				want = "replacement"
			case "error":
				if !errors.Is(err, failure) {
					t.Fatalf("error = %v", err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("error = %v", err)
				}
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != want {
				t.Fatalf("content=%q err=%v want=%q", got, err, want)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("temporary files leaked: entries=%v err=%v", entries, err)
			}
		})
	}
}

func TestContextWriterRejectsCancelledWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := &contextWriter{ctx: ctx, dst: io.Discard}
	if _, err := w.Write([]byte("data")); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

type failingExportWriter struct{ err error }

func (w failingExportWriter) Write([]byte) (int, error) { return 0, w.err }

func TestJSONYAMLExportWriterErrors(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "writer failure"})
	failure := errors.New("forced writer error")
	for _, export := range []func(context.Context, io.Writer, []int64) (int, error){st.ExportJSONToContext, st.ExportYAMLToContext} {
		if n, err := export(context.Background(), failingExportWriter{failure}, []int64{id}); n != 0 || err == nil || !strings.Contains(err.Error(), failure.Error()) {
			t.Fatalf("export writer error = %d, %v", n, err)
		}
	}
}

type cancelAfterWrite struct {
	dst     io.Writer
	cancel  context.CancelFunc
	written int
}

func (w *cancelAfterWrite) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	w.written += n
	w.cancel()
	return n, err
}

func TestExportCancellationAfterWritingPreservesDestination(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "cancel during writing"})
	for _, format := range []string{"json", "yaml", "csv"} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "output")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var written int
			err := WriteFileAtomically(ctx, path, func(dst io.Writer) error {
				writer := &cancelAfterWrite{dst: dst, cancel: cancel}
				var err error
				switch format {
				case "json":
					_, err = st.ExportJSONToContext(ctx, writer, []int64{id})
				case "yaml":
					_, err = st.ExportYAMLToContext(ctx, writer, []int64{id})
				case "csv":
					err = writePlasmidsCSVTo(ctx, writer, []Plasmid{{Name: "test"}})
				}
				written = writer.written
				return err
			})
			if written == 0 || !errors.Is(err, context.Canceled) {
				t.Fatalf("written=%d error=%v", written, err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != "original" {
				t.Fatalf("destination=%q error=%v", got, err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("temporary files leaked: %v, %v", entries, err)
			}
		})
	}
}

func TestJSONYAMLAtomicExports(t *testing.T) {
	st := newTestStore(t)
	id := mustUpsert(t, st, Plasmid{Name: "exported", Stock: 3})
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "export."+format)
			export := func(ctx context.Context, ids []int64) (int, error) {
				if format == "json" {
					return st.ExportJSONContext(ctx, ids, path)
				}
				return st.ExportYAMLContext(ctx, path, ids)
			}
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := export(ctx, []int64{id}); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel error = %v", err)
			}
			if _, err := export(context.Background(), nil); err == nil {
				t.Fatal("expected empty IDs error")
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != "original" {
				t.Fatalf("destination changed: %q, %v", got, err)
			}
			if n, err := export(context.Background(), []int64{id}); n != 1 || err != nil {
				t.Fatalf("export = %d, %v", n, err)
			}
			restored := newTestStore(t)
			var stats ImportStats
			if format == "json" {
				stats, err = restored.ImportJSONWithStats(path)
			} else {
				stats, err = restored.ImportYAMLWithStats(path)
			}
			if err != nil || stats.Created != 1 {
				t.Fatalf("roundtrip = %+v, %v", stats, err)
			}
		})
	}
}
