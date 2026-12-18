package labplasmids

import (
	"context"
	"sync"
	"time"

	"fyne.io/fyne/v2"
)

// backgroundTasks belongs to one window. Admission and shutdown share a lock,
// so Wait cannot race with an Add after shutdown has begun.
type backgroundTasks struct {
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	closing bool
	workers sync.WaitGroup
	pending []func()
	pump    *fyne.Animation
}

func newBackgroundTasks() *backgroundTasks {
	ctx, cancel := context.WithCancel(context.Background())
	return &backgroundTasks{ctx: ctx, cancel: cancel}
}

func (t *backgroundTasks) begin() (context.Context, func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closing {
		return t.ctx, func() {}, false
	}
	t.workers.Add(1)
	return t.ctx, t.workers.Done, true
}

func (t *backgroundTasks) stop() {
	t.mu.Lock()
	t.closing = true
	t.pending = nil
	t.cancel()
	t.mu.Unlock()
}

// Fyne 2.8's desktop animation ticks run in the UI event loop. Workers enqueue
// plain callbacks instead of calling fyne.Do during driver teardown. When the
// event loop stops, callbacks stop too; shutdown then cancels and joins workers.
func (t *backgroundTasks) startUI() {
	t.pump = fyne.NewAnimation(time.Second, func(float32) { t.drain() })
	t.pump.RepeatCount = fyne.AnimationRepeatForever
	t.pump.Start()
}

func (t *backgroundTasks) post(fn func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.closing {
		t.pending = append(t.pending, fn)
	}
}

// drain is only called by the UI event loop (or directly by unit tests).
func (t *backgroundTasks) drain() {
	t.mu.Lock()
	callbacks := t.pending
	t.pending = nil
	t.mu.Unlock()
	for _, fn := range callbacks {
		if t.stopped() {
			return
		}
		fn()
	}
}

func (t *backgroundTasks) stopUI() {
	t.stop()
	if t.pump != nil {
		t.pump.Stop()
	}
}

func (t *backgroundTasks) wait()         { t.workers.Wait() }
func (t *backgroundTasks) stopped() bool { return t.ctx.Err() != nil }

// Scoped window forwards the Fyne API while carrying its task lifetime without
// global state. All dialogs opened by mainWindow receive this window.
type taskWindow struct {
	fyne.Window
	tasks *backgroundTasks
}

func tasksForWindow(w fyne.Window) *backgroundTasks {
	if scoped, ok := w.(*taskWindow); ok {
		return scoped.tasks
	}
	return nil
}
