package desktop

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestTCPRemotes(t *testing.T) {
	row := func(state, pid uint32, ip [4]byte, port uint16) []byte {
		b := make([]byte, 24)
		binary.LittleEndian.PutUint32(b, state)
		copy(b[12:], ip[:])
		binary.BigEndian.PutUint16(b[16:], port)
		binary.LittleEndian.PutUint32(b[20:], pid)
		return b
	}
	b := []byte{3, 0, 0, 0}
	b = append(b, row(5, 7, [4]byte{192, 0, 2, 1}, 5002)...)
	b = append(b, row(5, 8, [4]byte{192, 0, 2, 2}, 5002)...)
	b = append(b, row(8, 7, [4]byte{192, 0, 2, 3}, 5002)...)
	if l := tcpRemotes(b, false, map[uint32]bool{7: true}); len(l) != 1 || l[0].String() != "192.0.2.1:5002" {
		t.Error(l)
	}
	six := make([]byte, 60)
	six[0] = 1
	ip := netip.MustParseAddr("::ffff:192.0.2.9").As16()
	copy(six[4+24:], ip[:])
	binary.BigEndian.PutUint16(six[4+44:], 5004)
	six[4+48], six[4+52] = 5, 7
	if l := tcpRemotes(six, true, map[uint32]bool{7: true}); len(l) != 1 || l[0].String() != "192.0.2.9:5004" {
		t.Error(l)
	}
	if tcpRemotes([]byte{9, 0, 0, 0, 1}, false, nil) != nil || tcpRemotes(nil, true, nil) != nil {
		t.Error("truncated table")
	}
}
