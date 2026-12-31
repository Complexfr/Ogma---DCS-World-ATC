package desktop

import (
	"log"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Raw Input: receives every button (beyond 32), even when DCS is in the
// foreground, without taking the controller away from the game.

var (
	hid        = windows.NewLazySystemDLL("hid.dll")
	getUsages  = hid.NewProc("HidP_GetUsages")
	maxUsages  = hid.NewProc("HidP_MaxUsageListLength")
	product    = hid.NewProc("HidD_GetProductString")
	regRaw     = user32.NewProc("RegisterRawInputDevices")
	getRaw     = user32.NewProc("GetRawInputData")
	getRawInfo = user32.NewProc("GetRawInputDeviceInfoW")
)

type rawDevice struct {
	page, usage uint16
	flags       uint32
	hwnd        uintptr
}

type rawPad struct {
	path string
	pre  []uint64 // preparsed data, aligned
	max  uint32
}

func loadPad(h uintptr) *rawPad {
	var n uint32
	getRawInfo.Call(h, 0x20000007, 0, uintptr(unsafe.Pointer(&n)))
	if n == 0 || n > 4096 {
		return nil
	}
	name := make([]uint16, n+1)
	if r, _, _ := getRawInfo.Call(h, 0x20000007, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n))); int32(r) <= 0 {
		return nil
	}
	p := &rawPad{path: windows.UTF16ToString(name)}
	n = 0
	getRawInfo.Call(h, 0x20000005, 0, uintptr(unsafe.Pointer(&n)))
	if n == 0 || n > 1<<20 {
		return nil
	}
	p.pre = make([]uint64, n/8+1)
	if r, _, _ := getRawInfo.Call(h, 0x20000005, uintptr(unsafe.Pointer(&p.pre[0])), uintptr(unsafe.Pointer(&n))); int32(r) <= 0 {
		return nil
	}
	m, _, _ := maxUsages.Call(0, 9, uintptr(unsafe.Pointer(&p.pre[0])))
	if p.max = uint32(m); p.max == 0 {
		return nil // no button
	}
	Joys.Add(p.path, padName(p.path))
	return p
}

func padName(path string) string {
	h, err := windows.CreateFile(W16(path), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err == nil {
		defer windows.CloseHandle(h)
		var b [127]uint16
		if r, _, _ := product.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), 254); r&0xFF != 0 {
			if s := strings.TrimSpace(windows.UTF16ToString(b[:])); s != "" {
				return s
			}
		}
	}
	return "Joystick"
}

func (p *rawPad) read(rep []byte) {
	if len(rep) == 0 {
		return
	}
	l := make([]uint16, p.max)
	n := p.max
	r, _, _ := getUsages.Call(0, 9, 0, uintptr(unsafe.Pointer(&l[0])), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&p.pre[0])), uintptr(unsafe.Pointer(&rep[0])), uintptr(len(rep)))
	if uint32(r) != 0x00110000 { // report without buttons
		return
	}
	b := make([]int, 0, n)
	for _, u := range l[:min(n, p.max)] {
		b = append(b, int(u))
	}
	Joys.Report(p.path, rep[0], b)
}

func RunJoysticks() {
	runtime.LockOSThread()
	pads := map[uintptr]*rawPad{}
	pad := func(h uintptr) *rawPad {
		p, ok := pads[h]
		if !ok {
			p = loadPad(h)
			pads[h] = p
			if p != nil {
				log.Print("controller: ", padName(p.path), ", ", p.max, " buttons")
			}
		}
		return p
	}
	proc := windows.NewCallback(func(h, m, wp, lp uintptr) uintptr {
		switch m {
		case 0xFF: // WM_INPUT
			var n uint32
			getRaw.Call(lp, 0x10000003, 0, uintptr(unsafe.Pointer(&n)), 24)
			if n > 32 && n < 1<<16 {
				b := make([]uint64, n/8+1)
				if r, _, _ := getRaw.Call(lp, 0x10000003, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 24); int32(r) > 32 {
					raw := unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), r)
					kind, dev := uint32(b[0]), uintptr(b[1])
					size, count := int(uint32(b[3])), int(b[3]>>32)
					if p := pad(dev); kind == 2 && p != nil {
						for i := 0; i < count && 32+(i+1)*size <= len(raw); i++ {
							p.read(raw[32+i*size : 32+(i+1)*size])
						}
					}
				}
			}
		case 0xFE: // plugged in or unplugged
			if wp == 1 {
				delete(pads, lp)
				pad(lp)
			} else if p := pads[lp]; p != nil {
				Joys.Remove(p.path)
				delete(pads, lp)
			}
			return 0
		}
		r, _, _ := DefWin.Call(h, m, wp, lp)
		return r
	})
	var inst windows.Handle
	windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &inst)
	c := WndClass{Proc: proc, Inst: uintptr(inst), Name: W16("OgmaJoystick")}
	c.Size = uint32(unsafe.Sizeof(c))
	RegisterCls.Call(uintptr(unsafe.Pointer(&c)))
	hwnd, _, _ := CreateWin.Call(0, uintptr(unsafe.Pointer(c.Name)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, uintptr(inst), 0) // HWND_MESSAGE
	const flags = 0x100 | 0x2000                                                                                         // even in the background; report devices being plugged in
	d := []rawDevice{{1, 4, flags, hwnd}, {1, 5, flags, hwnd}, {1, 8, flags, hwnd}}
	if r, _, err := regRaw.Call(uintptr(unsafe.Pointer(&d[0])), 3, unsafe.Sizeof(d[0])); r == 0 {
		log.Print("joystick: ", err)
		return
	}
	log.Print("listening to joysticks")
	var m WinMsg
	for {
		if r, _, _ := GetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		DispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}
