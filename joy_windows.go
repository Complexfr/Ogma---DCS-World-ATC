package main

import (
	"log"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Raw Input : reçoit tous les boutons (au-delà de 32), même quand DCS est au
// premier plan, sans prendre le contrôleur au jeu.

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
	pre  []uint64 // données préanalysées, alignées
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
		return nil // aucun bouton
	}
	joys.add(p.path, padName(p.path))
	return p
}

func padName(path string) string {
	h, err := windows.CreateFile(w16(path), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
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
	if uint32(r) != 0x00110000 { // rapport sans boutons
		return
	}
	b := make([]int, 0, n)
	for _, u := range l[:min(n, p.max)] {
		b = append(b, int(u))
	}
	joys.report(p.path, rep[0], b)
}

func runJoysticks() {
	runtime.LockOSThread()
	pads := map[uintptr]*rawPad{}
	pad := func(h uintptr) *rawPad {
		p, ok := pads[h]
		if !ok {
			p = loadPad(h)
			pads[h] = p
			if p != nil {
				log.Print("contrôleur : ", padName(p.path), ", ", p.max, " boutons")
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
		case 0xFE: // branchement ou débranchement
			if wp == 1 {
				delete(pads, lp)
				pad(lp)
			} else if p := pads[lp]; p != nil {
				joys.remove(p.path)
				delete(pads, lp)
			}
			return 0
		}
		r, _, _ := defWin.Call(h, m, wp, lp)
		return r
	})
	var inst windows.Handle
	windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &inst)
	c := wndClass{proc: proc, inst: uintptr(inst), name: w16("OgmaJoystick")}
	c.size = uint32(unsafe.Sizeof(c))
	registerCls.Call(uintptr(unsafe.Pointer(&c)))
	hwnd, _, _ := createWin.Call(0, uintptr(unsafe.Pointer(c.name)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, uintptr(inst), 0) // HWND_MESSAGE
	const flags = 0x100 | 0x2000                                                                                         // même en arrière-plan ; signaler les branchements
	d := []rawDevice{{1, 4, flags, hwnd}, {1, 5, flags, hwnd}, {1, 8, flags, hwnd}}
	if r, _, err := regRaw.Call(uintptr(unsafe.Pointer(&d[0])), 3, unsafe.Sizeof(d[0])); r == 0 {
		log.Print("joystick : ", err)
		return
	}
	log.Print("écoute des joysticks active")
	var m winMsg
	for {
		if r, _, _ := getMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		dispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}
