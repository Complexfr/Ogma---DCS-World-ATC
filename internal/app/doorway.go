package app

import (
	"net"
	"time"
)

// doorway lets the server of the window stop without giving its port back.
type doorway struct{ net.Listener }

// Close makes Accept return, and leaves the port taken.
func (d doorway) Close() error {
	if l, ok := d.Listener.(*net.TCPListener); ok {
		return l.SetDeadline(time.Now())
	}
	return d.Listener.Close()
}
