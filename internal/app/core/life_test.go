package core

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestLifeEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLife()
		var ticks, over atomic.Int32
		l.Go(func() {
			for range l.Every(time.Second) {
				ticks.Add(1)
			}
			over.Add(1)
		})
		l.Go(func() {
			for l.Pause(24 * time.Hour) {
			}
			over.Add(1)
		})
		time.Sleep(3500 * time.Millisecond)
		start := time.Now()
		if !l.End(time.Minute) || time.Since(start) != 0 {
			t.Errorf("stopped in %s", time.Since(start))
		}
		if ticks.Load() != 3 || over.Load() != 2 {
			t.Errorf("%d ticks, %d jobs over", ticks.Load(), over.Load())
		}
		l.Go(func() { t.Error("started after the end") })
		if l.Pause(time.Hour) || !l.Over() {
			t.Error("still alive")
		}
		for range l.Every(time.Second) {
			t.Error("a tick after the end")
		}
	})
}

// A stuck part does not prevent Ogma from closing.
func TestLifeStuck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, free := newLife(), make(chan struct{})
		l.Go(func() { <-free })
		start := time.Now()
		if l.End(2 * time.Second) {
			t.Error("the stuck part was not seen")
		}
		if d := time.Since(start); d != 2*time.Second {
			t.Errorf("waited %s", d)
		}
		close(free)
	})
}
