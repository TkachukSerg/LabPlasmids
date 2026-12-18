package plasmids

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// Cancel only after the observer sees committed data, not on an arbitrary timer.
func assertPartialImportCancellation(t *testing.T, st *Store, run func(context.Context) (ImportStats, error)) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		stats ImportStats
		err   error
	}
	completed := make(chan result, 1)
	go func() { stats, err := run(ctx); completed <- result{stats, err} }()
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case r := <-completed:
			t.Fatalf("import finished before cancellation: %+v, %v", r.stats, r.err)
		case <-timer.C:
			cancel()
			<-completed
			t.Fatal("import did not commit its first record")
		case <-ticker.C:
			count, err := st.Count(ListOptions{})
			if err != nil {
				cancel()
				<-completed
				t.Fatal(err)
			}
			if count == 0 {
				continue
			}
			cancel()
			r := <-completed
			if !errors.Is(r.err, context.Canceled) {
				t.Fatalf("error = %v, want cancellation", r.err)
			}
			persisted, err := st.Count(ListOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if r.stats.Created <= 0 || int64(r.stats.Created) != persisted {
				t.Fatalf("stats=%+v persisted=%d", r.stats, persisted)
			}
			if r.stats.Skipped != 0 || len(r.stats.Warnings) != 0 {
				t.Fatalf("cancellation counted as a bad row: %+v", r.stats)
			}
			return
		}
	}
}

func TestImportCancellationKeepsCommittedRecords(t *testing.T) {
	st := newTestStore(t)
	items := make([]Plasmid, 2000)
	for i := range items {
		items[i] = Plasmid{Name: fmt.Sprintf("cancel-%d", i)}
	}
	assertPartialImportCancellation(t, st, func(ctx context.Context) (ImportStats, error) {
		return st.ImportPlasmidsContext(ctx, items, ImportUpsert)
	})
}

func TestXLSXCancellationRetainsCurrentSheetStats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cancel.xlsx")
	writeWorkbook(t, path, func(f *excelize.File) {
		sheet := f.GetSheetName(0)
		if err := f.SetSheetRow(sheet, "A1", &[]string{"name"}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2000; i++ {
			if err := f.SetCellValue(sheet, fmt.Sprintf("A%d", i+2), fmt.Sprintf("cancel-%d", i)); err != nil {
				t.Fatal(err)
			}
		}
	})
	st := newTestStore(t)
	assertPartialImportCancellation(t, st, func(ctx context.Context) (ImportStats, error) {
		return st.ImportXLSXWithModeContext(ctx, path, ImportUpsert)
	})
}

type cancelParsingContext struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *cancelParsingContext) Err() error {
	c.checks++
	// Import start, sheet start, header, invalid row, then next row.
	if c.checks == 5 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestXLSXCancellationRetainsParsingWarnings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parse-cancel.xlsx")
	writeWorkbook(t, path, func(f *excelize.File) {
		sheet := f.GetSheetName(0)
		for i, row := range [][]string{{"name", "stock"}, {"bad", "-1"}, {"good", "2"}} {
			if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+1), &row); err != nil {
				t.Fatal(err)
			}
		}
	})
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelParsingContext{Context: base, cancel: cancel}
	st := newTestStore(t)
	stats, err := st.ImportXLSXWithModeContext(ctx, path, ImportUpsert)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	if stats.Skipped != 1 || len(stats.Warnings) != 1 || stats.Warnings[0].Row != 2 {
		t.Fatalf("parsing warnings lost: %+v", stats)
	}
}

func TestRenamedCopyHonorsCancellation(t *testing.T) {
	st := newTestStore(t)
	mustUpsert(t, st, Plasmid{Name: "original"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := st.InsertAsRenamedCopyContext(ctx, &Plasmid{Name: "original"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}
