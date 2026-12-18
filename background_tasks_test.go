package labplasmids

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBackgroundTasksShutdownCancelsAndJoins(t *testing.T) {
	tasks := newBackgroundTasks()
	ctx, done, ok := tasks.begin()
	if !ok {
		t.Fatal("task rejected before shutdown")
	}
	observed := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	go func() {
		defer done()
		<-ctx.Done()
		close(observed)
		<-release
		finished.Store(true)
	}()
	tasks.stop()
	<-observed
	if _, _, ok := tasks.begin(); ok {
		t.Fatal("task admitted during shutdown")
	}
	joined := make(chan bool, 1)
	go func() { tasks.wait(); joined <- finished.Load() }()
	close(release)
	if !<-joined {
		t.Fatal("wait returned before task finished")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("context error = %v", ctx.Err())
	}
	tasks.stop() // shutdown is idempotent
}

func TestBackgroundCallbacksAreDiscardedAfterShutdown(t *testing.T) {
	tasks := newBackgroundTasks()
	var called int
	tasks.post(func() { called++ })
	tasks.drain()
	if called != 1 {
		t.Fatalf("called=%d, want 1", called)
	}
	tasks.post(func() { called++ })
	tasks.stop()
	tasks.post(func() { called++ })
	tasks.drain()
	if called != 1 {
		t.Fatal("callback ran after shutdown")
	}
}

func TestBackgroundDrainStopsWhenCallbackClosesWindow(t *testing.T) {
	tasks := newBackgroundTasks()
	tasks.post(tasks.stop)
	called := false
	tasks.post(func() { called = true })
	tasks.drain()
	if called {
		t.Fatal("second callback ran after first stopped the window")
	}
}

func TestCancelledTaskResultRetainsPartialStatistics(t *testing.T) {
	message := taskResultMessage("Import", "new 2, updated 3, skipped 1", context.Canceled)
	for _, want := range []string{"cancelled", "new 2", "updated 3", "skipped 1"} {
		if !strings.Contains(message, want) {
			t.Fatalf("result %q is missing %q", message, want)
		}
	}
	failure := errors.New("disk full")
	if got := taskResultMessage("Import", "new 2", failure); !strings.Contains(got, "disk full") || !strings.Contains(got, "new 2") {
		t.Fatal(got)
	}
}
