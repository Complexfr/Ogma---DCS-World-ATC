package desktop

import (
	"encoding/binary"
	"net/netip"
)

// tcpRemotes reads a Windows table (TCP_TABLE_OWNER_PID_CONNECTIONS) and returns
// the addresses the given programs are connected to.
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
