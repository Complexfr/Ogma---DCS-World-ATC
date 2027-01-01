package app

import (
	"net"
	"net/http"
	"testing"
	"time"

	"ogma/internal/config"
)

// Ogma is started twice while it installs an update: the port is held but nobody answers, then
// it is free, then the new version answers. The second one waits for it instead of saying that
// another program uses the port.
func TestShowOther(t *testing.T) {
	old, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr, status := old.Addr().String(), http.StatusOK
	asked := make(chan string, 1)
	s := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.Method + " " + r.URL.Path
		w.WriteHeader(status)
	})}
	defer s.Close()
	failed := make(chan error, 1)
	go func() {
		time.Sleep(300 * time.Millisecond)
		old.Close()
		time.Sleep(300 * time.Millisecond)
		l, err := net.Listen("tcp4", addr)
		if failed <- err; err == nil {
			s.Serve(l)
		}
	}()
	shown := showOther("http://" + addr + "/")
	if err := <-failed; err != nil {
		t.Skip("the port was taken by another program: ", err)
	}
	if !shown {
		t.Fatal("the new version was not waited for")
	}
	if x := <-asked; x != "POST /api/cmd" {
		t.Error(x)
	}
	status = http.StatusNotFound
	if showOther("http://" + addr + "/") {
		t.Error("another program taken for Ogma")
	}
	s.Close()
	defer func(d time.Duration) { config.Window.OtherFor = d }(config.Window.OtherFor)
	config.Window.OtherFor = 0
	if showOther("http://" + addr + "/") {
		t.Error("nobody taken for Ogma")
	}
}
