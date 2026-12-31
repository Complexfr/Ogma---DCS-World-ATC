package desktop

import (
	"net/netip"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var tcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// SrsRemotes lists the addresses the SRS client is connected to.
func SrsRemotes() []netip.AddrPort {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	pids := map[uint32]bool{}
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if n := strings.ToLower(windows.UTF16ToString(e.ExeFile[:])); strings.HasPrefix(n, "sr-client") {
			pids[e.ProcessID] = true
		}
	}
	if len(pids) == 0 {
		return nil
	}
	var l []netip.AddrPort
	for _, af := range []uintptr{windows.AF_INET, windows.AF_INET6} {
		size := uint32(1 << 15)
		for range 4 {
			b := make([]byte, size)
			r, _, _ := tcpTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, af, 4, 0)
			if r == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
				size += 4096
				continue
			}
			if r == 0 {
				l = append(l, tcpRemotes(b, af == windows.AF_INET6, pids)...)
			}
			break
		}
	}
	return l
}
