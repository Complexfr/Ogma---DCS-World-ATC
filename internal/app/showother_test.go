package app

import (
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"ogma/internal/config"
)

// A second Ogma insists while the first one holds the port without answering, because it may be
// installing an update. It stops at the first answer, and after a while if there is none.
func TestShowOther(t *testing.T) {
	defer func(a, b time.Duration) { config.Window.OtherFor, config.Window.StartRetry = a, b }(config.Window.OtherFor, config.Window.StartRetry)
	config.Window.StartRetry = 10 * time.Millisecond
	for _, x := range []struct {
		name   string
		mute   int // connections closed without an answer, as by an Ogma that gives its place
		status int
		want   bool
	}{
		{"Ogma", 0, http.StatusOK, true},
		{"Ogma after an update", 3, http.StatusOK, true},
		{"another program", 0, http.StatusNotFound, false},
		{"another program, after a while", 2, http.StatusNotFound, false},
		{"another program that redirects", 0, http.StatusFound, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			l, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			var asked, other atomic.Int32
			s := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/api/cmd" {
					other.Add(1)
					return
				}
				asked.Add(1)
				w.Header().Set("Location", "/")
				w.WriteHeader(x.status)
			})}
			defer s.Close()
			go func() {
				for range x.mute {
					if c, err := l.Accept(); err == nil {
						c.Close()
					}
				}
				s.Serve(l)
			}()
			if showOther("http://"+l.Addr().String()+"/") != x.want {
				t.Error("wrong answer")
			}
			if asked.Load() != 1 || other.Load() != 0 {
				t.Errorf("%d requests answered, %d others, instead of one", asked.Load(), other.Load())
			}
		})
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0") // takes connections, never answers
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	config.Window.OtherFor = 200 * time.Millisecond
	start := time.Now()
	if showOther("http://" + l.Addr().String() + "/") {
		t.Error("a silent program taken for Ogma")
	}
	if d := time.Since(start); d > config.Window.Other/2 {
		t.Errorf("gave up after %v instead of %v", d, config.Window.OtherFor)
	}
}
