package core

import (
	"context"
	"iter"
	"sync"
	"time"
)

// Life starts what runs in the background, and stops it in order when Ogma closes.
type Life struct {
	ctx  context.Context
	stop context.CancelFunc
	mu   sync.Mutex // a job must not start while End is waiting
	jobs sync.WaitGroup
}

func newLife() *Life {
	ctx, stop := context.WithCancel(context.Background())
	return &Life{ctx: ctx, stop: stop}
}

// Go runs f in the background. End waits for it: f must return soon after Done. It returns
// false, and runs nothing, if Ogma is closing.
func (l *Life) Go(f func()) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Over() {
		return false
	}
	l.jobs.Go(f)
	return true
}

// Context ends when Ogma closes: for what takes one, such as another program.
func (l *Life) Context() context.Context { return l.ctx }

// Done is closed when Ogma closes.
func (l *Life) Done() <-chan struct{} { return l.ctx.Done() }

// Over tells whether Ogma is closing.
func (l *Life) Over() bool { return l.ctx.Err() != nil }

// Pause waits, and returns false as soon as Ogma closes.
func (l *Life) Pause(d time.Duration) bool {
	if l.Over() {
		return false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-l.Done():
		return false
	case <-t.C:
		return true
	}
}

// Every gives the time at regular intervals, until Ogma closes.
func (l *Life) Every(d time.Duration) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-l.Done():
				return
			case now := <-t.C:
				if l.Over() || !yield(now) {
					return
				}
			}
		}
	}
}

// Stop asks everything to stop.
func (l *Life) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stop()
}

// End stops everything and waits for it, no longer than limit: a stuck part must never
// prevent Ogma from closing. It returns false if something was still running.
func (l *Life) End(limit time.Duration) bool {
	l.Stop()
	over := make(chan struct{})
	go func() {
		l.jobs.Wait()
		close(over)
	}()
	select {
	case <-over:
		return true
	case <-time.After(limit):
		return false
	}
}
