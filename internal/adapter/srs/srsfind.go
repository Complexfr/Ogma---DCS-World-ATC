package srs

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ogma/internal/adapter/desktop"
	"ogma/internal/config"
)

// Shared mode: Ogma joins the server that the SRS client on this PC is connected
// to. SRS does not advertise that server. Windows, however, keeps a list of each
// program's connections: we read the SRS one there, without asking SRS for
// anything.

// LastServer reads the last address entered in SRS: name and port.
func LastServer(dir string) (host string, port int) {
	b, err := os.ReadFile(filepath.Join(dir, "global.cfg"))
	if err != nil {
		return "", config.Ports.Srs
	}
	s := sections(b)["Client Settings"]["lastserver"]
	if h, p, err := net.SplitHostPort(s); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			return h, n
		}
	}
	return strings.Trim(s, "[]"), config.Ports.Srs
}

// pickServer picks the server connection among those of SRS, which may also be
// querying a website.
func pickServer(l []netip.AddrPort, port int) (netip.AddrPort, bool) {
	var rest []netip.AddrPort
	for _, a := range l {
		if int(a.Port()) == port {
			return a, true
		}
		if a.Port() != 80 && a.Port() != 443 {
			rest = append(rest, a)
		}
	}
	for _, a := range rest {
		if int(a.Port()) == config.Ports.Srs {
			return a, true
		}
	}
	if len(rest) == 1 {
		return rest[0], true
	}
	return netip.AddrPort{}, false
}

// Server gives the address of the server SRS is connected to, "" if it is not.
func Server(dir string) string {
	host, port := LastServer(dir)
	a, ok := pickServer(desktop.SrsRemotes(), port)
	if !ok {
		return ""
	}
	if host != "" && net.ParseIP(host) == nil { // the name, if it does resolve to this address
		ctx, stop := context.WithTimeout(context.Background(), config.Srs.Search)
		defer stop()
		ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		for _, ip := range ips {
			if ip.Unmap() == a.Addr() {
				return net.JoinHostPort(host, strconv.Itoa(int(a.Port())))
			}
		}
	}
	return a.String()
}
