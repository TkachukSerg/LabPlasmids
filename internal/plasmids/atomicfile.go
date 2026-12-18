package plasmids

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// WriteFileAtomically writes beside the destination and replaces it only on success.
// The callback must not close the writer. Replacement atomicity follows os.Rename
// semantics on the host filesystem (not guaranteed on non-Unix platforms).
func WriteFileAtomically(ctx context.Context, path string, write func(io.Writer) error) error {
	return writeFileAtomically(ctx, path, func(file *os.File) error {
		return write(&contextWriter{ctx: ctx, dst: file})
	})
}

type contextWriter struct {
	ctx context.Context
	dst io.Writer
}

func (w *contextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.dst.Write(p)
}

func writeFileAtomically(ctx context.Context, path string, write func(*os.File) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".lab-plasmids-*")
	if err != nil {
		return err
	}
	temporaryPath := file.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err = write(file); err != nil {
		_ = file.Close()
		return err
	}
	if err = ctx.Err(); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace output file: %w", err)
	}
	return nil
}
