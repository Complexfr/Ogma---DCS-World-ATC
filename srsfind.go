package main

import (
	"context"
	"encoding/binary"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Mode Partagé : Ogma rejoint le serveur où le client SRS de ce PC est connecté.
// SRS n'annonce pas ce serveur. Windows, lui, tient la liste des connexions de
// chaque programme : on y lit celle de SRS, sans rien lui demander.

const srsPort = 5002

// tcpRemotes lit une table de Windows (TCP_TABLE_OWNER_PID_CONNECTIONS) et rend
// les adresses jointes par les programmes donnés.
func tcpRemotes(b []byte, v6 bool, pids map[uint32]bool) (l []netip.AddrPort) {
	size, state, port, pid := 24, 0, 16, 20
	if v6 {
		size, state, port, pid = 56, 48, 44, 52
	}
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	for b = b[4:]; n > 0 && len(b) >= size; n, b = n-1, b[size:] {
		const established = 5
		if binary.LittleEndian.Uint32(b[state:]) != established || !pids[binary.LittleEndian.Uint32(b[pid:])] {
			continue
		}
		var ip netip.Addr
		if v6 {
			ip = netip.AddrFrom16([16]byte(b[24:40])).Unmap()
		} else {
			ip = netip.AddrFrom4([4]byte(b[12:16]))
		}
		l = append(l, netip.AddrPortFrom(ip, binary.BigEndian.Uint16(b[port:])))
	}
	return l
}

// lastServer lit la dernière adresse saisie dans SRS : nom et port.
func lastServer(dir string) (host string, port int) {
	b, err := os.ReadFile(filepath.Join(dir, "global.cfg"))
	if err != nil {
		return "", srsPort
	}
	s := sections(b)["Client Settings"]["lastserver"]
	if h, p, err := net.SplitHostPort(s); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			return h, n
		}
	}
	return strings.Trim(s, "[]"), srsPort
}

// pickServer choisit la connexion au serveur parmi celles de SRS, qui peut aussi
// consulter un site web.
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
		if a.Port() == srsPort {
			return a, true
		}
	}
	if len(rest) == 1 {
		return rest[0], true
	}
	return netip.AddrPort{}, false
}

// srsServer donne l'adresse du serveur où SRS est connecté, "" s'il ne l'est pas.
func srsServer(dir string) string {
	host, port := lastServer(dir)
	a, ok := pickServer(srsRemotes(), port)
	if !ok {
		return ""
	}
	if host != "" && net.ParseIP(host) == nil { // le nom, s'il mène bien à cette adresse
		ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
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

// joinSRS se connecte au serveur de SRS dès qu'il est connu (verrou tenu). Une
// adresse écrite à la main sert si SRS n'est connecté à rien.
func (a *App) joinSRS() {
	a.srsJoin = a.cfg.Shared
	if a.sh != nil {
		a.sh.net.Close()
		a.sh = nil
	}
	if a.cfg.Group && (a.cfg.GroupAddr != "" || !groupReady(a.cfg.GroupCode)) {
		a.srsJoin = false
		a.setShared()
		return
	}
	select {
	case a.srsKick <- struct{}{}:
	default:
	}
}

func (a *App) followSRS() {
	for {
		a.mu.Lock()
		on, dir := a.cfg.Shared, a.srsDir
		a.mu.Unlock()
		if on {
			a.srsFound(srsServer(dir))
		}
		select {
		case <-a.srsKick:
		case <-time.After(2 * time.Second):
		}
	}
}

// srsFound suit le serveur trouvé, seulement si on vient de le demander : Ogma ne
// change jamais seul de serveur, il parlerait à d'autres joueurs.
func (a *App) srsFound(at string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.srsAt = at
	if !a.srsJoin || !a.cfg.Shared || at == "" && !a.cfg.SrsManual {
		return
	}
	a.srsJoin = false
	if at != "" {
		a.cfg.SrsAddr, a.cfg.SrsManual = at, false
		a.save()
		log.Print("Partagé : serveur de SRS trouvé")
	}
	a.setShared()
}
