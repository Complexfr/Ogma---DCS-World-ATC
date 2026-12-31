package srs

import (
	"net/netip"
	"testing"
)

func TestPickServer(t *testing.T) {
	p := func(s ...string) (l []netip.AddrPort) {
		for _, x := range s {
			l = append(l, netip.MustParseAddrPort(x))
		}
		return
	}
	for _, c := range []struct {
		l    []netip.AddrPort
		port int
		want string
	}{{p("192.0.2.1:443", "192.0.2.2:5002"), 5002, "192.0.2.2:5002"}, {p("192.0.2.1:443", "192.0.2.2:6000"), 6000, "192.0.2.2:6000"}, {p("192.0.2.2:6001"), 5002, "192.0.2.2:6001"}, {p("192.0.2.1:443"), 5002, ""}, {nil, 5002, ""}} {
		a, ok := pickServer(c.l, c.port)
		if ok != (c.want != "") || ok && a.String() != c.want {
			t.Error(c, a)
		}
	}
}
