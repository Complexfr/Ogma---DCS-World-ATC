package app

import (
	"errors"
	"net"
	"testing"
)

// Ogma keeps its port while it installs an update: a second one started at that moment would
// put back the file being installed.
func TestResume(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	free := func() bool {
		x, err := net.Listen("tcp4", l.Addr().String())
		if err == nil {
			x.Close()
		}
		return err == nil
	}
	for _, want := range []error{errors.New("refused"), nil} {
		during := true
		if resume(l, func() error { during = free(); return want }) != (want == nil) {
			t.Errorf("wrong result for %v", want)
		}
		if during {
			t.Error("the port is free during the installation")
		}
		if free() != (want == nil) {
			t.Errorf("port after the installation, for %v", want)
		}
	}
}
