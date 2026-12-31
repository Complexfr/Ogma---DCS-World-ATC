package voice

import (
	"sync"
	"testing"
	"time"
)

// Freeing a model waits for the transcription in progress, and a caller that still
// holds the old one hears nothing instead of using freed memory.
func TestRecognizerClose(t *testing.T) {
	c, d, a, e, w, x := sh.createStream, sh.destroyStream, sh.accept, sh.result, sh.decode, sh.destroyRec
	t.Cleanup(func() {
		sh.createStream, sh.destroyStream, sh.accept, sh.result, sh.decode, sh.destroyRec = c, d, a, e, w, x
	})
	started, finish := make(chan bool), make(chan bool)
	var mu sync.Mutex
	decoding, freed, used := false, 0, 0
	sh.createStream = func(uintptr) uintptr { return 1 }
	sh.destroyStream = func(uintptr) {}
	sh.accept = func(uintptr, int32, *float32, int32) {}
	sh.result = func(uintptr) *cResult { return nil }
	sh.decode = func(uintptr, uintptr) {
		mu.Lock()
		decoding, used = true, used+1
		mu.Unlock()
		started <- true
		<-finish
		mu.Lock()
		decoding = false
		mu.Unlock()
	}
	sh.destroyRec = func(uintptr) {
		mu.Lock()
		defer mu.Unlock()
		if freed++; decoding {
			t.Error("freed during a transcription")
		}
	}
	r := &Recognizer{h: 1}
	go r.Raw(make([]float32, 10), 16000)
	<-started
	r.Expect([]string{"Colt"}) // does not wait either
	done := make(chan bool)
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
		t.Error("did not wait for the transcription")
	case <-time.After(50 * time.Millisecond):
	}
	finish <- true
	<-done
	r.Close()
	r.Raw(make([]float32, 10), 16000)
	if freed != 1 || used != 1 {
		t.Errorf("freed %d times, used %d times", freed, used)
	}
}

func TestFrenchVoiceArrives(t *testing.T) {
	s := &Synth{}
	go s.AddFrench(&Synth{})
	for !s.HasFrench() {
		time.Sleep(time.Millisecond)
	}
}
