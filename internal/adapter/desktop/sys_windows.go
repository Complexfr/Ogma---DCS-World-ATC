package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"ogma/internal/adapter/store"
	"ogma/internal/config"
)

var (
	winmm    = windows.NewLazySystemDLL("winmm.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	inNum, inCaps, inOpen, inPrep, inUnprep, inAdd, inStart, inReset, inClose = winmm.NewProc("waveInGetNumDevs"), winmm.NewProc("waveInGetDevCapsW"), winmm.NewProc("waveInOpen"),
		winmm.NewProc("waveInPrepareHeader"), winmm.NewProc("waveInUnprepareHeader"), winmm.NewProc("waveInAddBuffer"), winmm.NewProc("waveInStart"), winmm.NewProc("waveInReset"), winmm.NewProc("waveInClose")
	outNum, outCaps, outOpen, outPrep, outUnprep, outWrite, outReset, outClose = winmm.NewProc("waveOutGetNumDevs"), winmm.NewProc("waveOutGetDevCapsW"), winmm.NewProc("waveOutOpen"),
		winmm.NewProc("waveOutPrepareHeader"), winmm.NewProc("waveOutUnprepareHeader"), winmm.NewProc("waveOutWrite"), winmm.NewProc("waveOutReset"), winmm.NewProc("waveOutClose")
	joyPos      = winmm.NewProc("joyGetPosEx")
	keyState    = user32.NewProc("GetAsyncKeyState")
	keyNameText = user32.NewProc("GetKeyNameTextW")
	mapKey      = user32.NewProc("MapVirtualKeyW")
	globalAlloc = kernel32.NewProc("GlobalAlloc")
	globalFree  = kernel32.NewProc("GlobalFree")
)

type waveFormat struct {
	tag, channels uint16
	rate, bytes   uint32
	align, bits   uint16
	extra         uint16
}
type waveHdr struct {
	data          uintptr
	len, recorded uint32
	user          uintptr
	flags, loops  uint32
	next, res     uintptr
}

const hdrSize = unsafe.Sizeof(waveHdr{})

func devName(c []uint16) string { return windows.UTF16ToString(c) }

func AudioDevices() (in, out []string) {
	n, _, _ := inNum.Call()
	for i := uintptr(0); i < n; i++ {
		var c struct {
			mid, pid uint16
			ver      uint32
			name     [32]uint16
			rest     [16]byte
		}
		inCaps.Call(i, uintptr(unsafe.Pointer(&c)), 80)
		in = append(in, devName(c.name[:]))
	}
	n, _, _ = outNum.Call()
	for i := uintptr(0); i < n; i++ {
		var c struct {
			mid, pid uint16
			ver      uint32
			name     [32]uint16
			rest     [16]byte
		}
		outCaps.Call(i, uintptr(unsafe.Pointer(&c)), 84)
		out = append(out, devName(c.name[:]))
	}
	return
}

func devIndex(l []string, name string) uintptr {
	for i, n := range l {
		if n == name && name != "" {
			return uintptr(i)
		}
	}
	return uintptr(0xFFFFFFFF) // default Windows device
}

// block allocates memory that Go's garbage collector neither moves nor frees.
func block(n uintptr) uintptr { p, _, _ := globalAlloc.Call(0x40, n); return p }

func ptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func OpenMic(name string) (*Mic, error) {
	in, _ := AudioDevices()
	if len(in) == 0 {
		return nil, errors.New("aucun micro détecté")
	}
	f := waveFormat{1, 1, MicRate, MicRate * 2, 2, 16, 0}
	var h uintptr
	if r, _, _ := inOpen.Call(uintptr(unsafe.Pointer(&h)), devIndex(in, name), uintptr(unsafe.Pointer(&f)), 0, 0, 0); r != 0 {
		return nil, fmt.Errorf("micro indisponible (code %d) : vérifie l'autorisation du micro dans Windows", r)
	}
	const nb, sz = 8, MicRate / 20 * 2
	m := &Mic{quit: make(chan struct{}), done: make(chan struct{})}
	mem := block(nb * (hdrSize + sz))
	var hd [nb]*waveHdr
	for i := range hd {
		hd[i] = (*waveHdr)(ptr(mem + uintptr(i)*hdrSize))
		hd[i].data, hd[i].len = mem+nb*hdrSize+uintptr(i)*sz, sz
		inPrep.Call(h, uintptr(unsafe.Pointer(hd[i])), hdrSize)
		inAdd.Call(h, uintptr(unsafe.Pointer(hd[i])), hdrSize)
	}
	inStart.Call(h)
	go func() {
		defer close(m.done)
		for i := 0; ; {
			select {
			case <-m.quit:
				inReset.Call(h)
				for _, x := range hd {
					inUnprep.Call(h, uintptr(unsafe.Pointer(x)), hdrSize)
				}
				inClose.Call(h)
				globalFree.Call(mem)
				return
			case <-time.After(config.Sound.MicPoll):
			}
			for hd[i].flags&1 != 0 { // WHDR_DONE
				m.push(unsafe.Slice((*int16)(ptr(hd[i].data)), hd[i].recorded/2))
				hd[i].flags &^= 1
				hd[i].recorded = 0
				inAdd.Call(h, uintptr(unsafe.Pointer(hd[i])), hdrSize)
				i = (i + 1) % nb
			}
		}
	}()
	return m, nil
}

func (m *Mic) Close() { close(m.quit); <-m.done }

func PlayPCM(name string, x []float32, rate int, stop func() bool) error {
	if len(x) == 0 {
		return nil
	}
	_, out := AudioDevices()
	if len(out) == 0 {
		return errors.New("aucune sortie audio détectée")
	}
	f := waveFormat{1, 1, uint32(rate), uint32(rate * 2), 2, 16, 0}
	var h uintptr
	if r, _, _ := outOpen.Call(uintptr(unsafe.Pointer(&h)), devIndex(out, name), uintptr(unsafe.Pointer(&f)), 0, 0, 0); r != 0 {
		return fmt.Errorf("sortie audio indisponible (code %d)", r)
	}
	mem := block(hdrSize + uintptr(len(x)*2))
	hd := (*waveHdr)(ptr(mem))
	hd.data, hd.len = mem+hdrSize, uint32(len(x)*2)
	pcm := unsafe.Slice((*int16)(ptr(hd.data)), len(x))
	for i, v := range x {
		pcm[i] = int16(v * 32000)
	}
	outPrep.Call(h, uintptr(unsafe.Pointer(hd)), hdrSize)
	r, _, _ := outWrite.Call(h, uintptr(unsafe.Pointer(hd)), hdrSize)
	end := time.Now().Add(time.Duration(len(x))*time.Second/time.Duration(rate) + config.Sound.PlayMargin)
	for r == 0 && hd.flags&1 == 0 && time.Now().Before(end) && !stop() {
		time.Sleep(config.Sound.Poll)
	}
	outReset.Call(h)
	outUnprep.Call(h, uintptr(unsafe.Pointer(hd)), hdrSize)
	outClose.Call(h)
	globalFree.Call(mem)
	if r != 0 {
		return fmt.Errorf("lecture audio refusée (code %d)", r)
	}
	return nil
}

type joyInfo struct {
	size, flags             uint32
	x, y, z, r, u, v        uint32
	buttons, num, pov, a, b uint32
}

func joyButtons(id int) uint32 {
	j := joyInfo{flags: 0x80} // JOY_RETURNBUTTONS
	j.size = uint32(unsafe.Sizeof(j))
	if r, _, _ := joyPos.Call(uintptr(id), uintptr(unsafe.Pointer(&j))); r != 0 {
		return 0
	}
	return j.buttons
}

func keyDown(k int) bool { r, _, _ := keyState.Call(uintptr(k)); return r&0x8000 != 0 }

func Pressed(p PTT) bool {
	if p.Dev != "" {
		return Joys.down(p)
	}
	if p.Joy > 0 {
		return joyButtons(p.Joy-1)&(1<<(p.Btn-1)) != 0
	}
	return p.Key > 0 && keyDown(p.Key)
}

func keysDown() map[int]bool {
	m := map[int]bool{}
	for k := 5; k < 255; k++ {
		if (k < 0x10 || k > 0x12) && keyDown(k) { // Shift, Ctrl, Alt: prefer left or right
			m[k] = true
		}
	}
	return m
}

// ScanKey waits for a new keyboard key or mouse button, while on.
func ScanKey(on func() bool) (PTT, bool) {
	was := keysDown()
	for ; on(); time.Sleep(config.Sound.Poll) {
		now := keysDown()
		for k := range now {
			if !was[k] {
				return PTT{Key: k}, k != 0x1B // Esc cancels
			}
		}
		was = now
	}
	return PTT{}, false
}

// ScanJoy waits for a joystick button to be pressed then released, while on.
func ScanJoy(on func() bool) (PTT, bool) {
	Joys.capture(true)
	defer Joys.capture(false)
	var was, seen [16]uint32
	for i := range was {
		was[i] = joyButtons(i)
	}
	for ; on(); time.Sleep(config.Sound.Poll) {
		if p, ok := Joys.picked(); ok {
			return p, true
		}
		if keyDown(0x1B) {
			return PTT{}, false
		}
		for i := range was {
			b := joyButtons(i)
			seen[i] |= b &^ was[i]
			if off := seen[i] & was[i] &^ b; off != 0 {
				// Fallback if Raw Input does not see the controller.
				time.Sleep(config.Sound.JoySettle)
				if p, ok := Joys.picked(); ok {
					return p, true
				}
				return PTT{Joy: i + 1, Btn: bits.TrailingZeros32(off) + 1}, true
			}
			was[i] = b
		}
	}
	return PTT{}, false
}

func KeyName(p PTT) string {
	if p.Dev != "" {
		return fmt.Sprintf("%s, bouton %d", p.Name, p.Btn)
	}
	if p.Joy > 0 {
		return fmt.Sprintf("Contrôleur %d, bouton %d", p.Joy, p.Btn)
	}
	switch p.Key {
	case 0:
		return "aucune"
	case 5, 6:
		return fmt.Sprintf("Souris, bouton %d", p.Key-1)
	case 0x13:
		return "Pause"
	}
	sc, _, _ := mapKey.Call(uintptr(p.Key), 4)
	l := (sc & 0xFF) << 16
	if sc&0xFF00 != 0 || p.Key >= 0x21 && p.Key <= 0x2E || p.Key == 0xA3 || p.Key == 0xA5 {
		l |= 1 << 24
	}
	var b [64]uint16
	if n, _, _ := keyNameText.Call(l, uintptr(unsafe.Pointer(&b[0])), 64); n > 0 {
		return windows.UTF16ToString(b[:])
	}
	return fmt.Sprintf("touche %d", p.Key)
}

func SavedGamesDirs() []string {
	var l []string
	if p, err := windows.KnownFolderPath(windows.FOLDERID_SavedGames, 0); err == nil {
		l = append(l, p)
	}
	if h, err := os.UserHomeDir(); err == nil {
		if p := filepath.Join(h, "Saved Games"); len(l) == 0 || !strings.EqualFold(l[0], p) {
			l = append(l, p)
		}
	}
	return l
}

func DataDir() string {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		d, _ = os.UserConfigDir()
	}
	return filepath.Join(d, "Ogma")
}

// OpenWindow opens the interface in an Edge window without an address bar.
func OpenWindow(url, dir, size string) {
	edge := ""
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE); err == nil {
			edge, _, _ = k.GetStringValue("")
			k.Close()
			if edge != "" {
				break
			}
		}
	}
	if edge != "" {
		c := exec.Command(edge, "--app="+url, "--user-data-dir="+store.DataPath(dir, "window"), "--no-first-run", "--window-size="+size)
		if c.Start() == nil {
			go c.Wait()
			return
		}
	}
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Start()
}

// RunSelf starts this program again without a window, at low priority, and waits for it to
// end, or stops it with ctx: left alone, it would keep Ogma.exe in use.
func RunSelf(ctx context.Context, args ...string) error {
	p, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.CommandContext(ctx, p, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.BELOW_NORMAL_PRIORITY_CLASS}
	return c.Run()
}

func FatalBox(s string) {
	t, _ := windows.UTF16PtrFromString(s)
	c, _ := windows.UTF16PtrFromString("Ogma")
	windows.MessageBox(0, t, c, 0x10)
}

// DcsRunning looks for the game in the process list, without touching it.
func DcsRunning() bool {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(h, &e); err == nil; err = windows.Process32Next(h, &e) {
		if strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "DCS.exe") {
			return true
		}
	}
	return false
}

// SrsDirs gives the possible folders of the SRS client, most reliable first.
func SrsDirs() []string {
	var l []string
	if k, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\DCS-SR-Standalone`, registry.QUERY_VALUE); err == nil {
		if s, _, err := k.GetStringValue("SRPathStandalone"); err == nil && s != "" {
			l = append(l, filepath.Join(s, "Client"), s)
		}
		k.Close()
	}
	return append(l, filepath.Join(os.Getenv("ProgramFiles"), "DCS-SimpleRadio-Standalone", "Client"))
}

// DikToVK translates a DirectInput code into a Windows key.
func DikToVK(d int) int {
	switch {
	case d <= 0:
		return 0
	case d == 0x45:
		return 0x90 // Num Lock
	case d == 0xC5:
		return 0x13 // Pause
	case d >= 0x80:
		d = 0xE000 | d&0x7F
	}
	v, _, _ := mapKey.Call(uintptr(d), 3)
	return int(v)
}

// ControllerModel finds the USB model of a DirectInput controller.
func ControllerModel(guid string) string {
	g, err := windows.GUIDFromString("{" + guid + "}")
	if err != nil {
		return ""
	}
	want := (*[16]byte)(unsafe.Pointer(&g))[:]
	const base = `System\CurrentControlSet\Control\MediaProperties\PrivateProperties\DirectInput`
	sub := func(p string) []string {
		k, err := registry.OpenKey(registry.CURRENT_USER, p, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			return nil
		}
		defer k.Close()
		l, _ := k.ReadSubKeyNames(-1)
		return l
	}
	for _, m := range sub(base) {
		for _, n := range sub(base + `\` + m + `\Calibration`) {
			k, err := registry.OpenKey(registry.CURRENT_USER, base+`\`+m+`\Calibration\`+n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			b, _, err := k.GetBinaryValue("GUID")
			k.Close()
			if err == nil && bytes.Equal(b, want) {
				return m
			}
		}
	}
	return ""
}

// SysLang: Windows display language, for example "fr-FR".
var SysLang = sync.OnceValue(func() string {
	l, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(l) == 0 {
		return ""
	}
	return l[0]
})

// PlainPath returns the short name of a path that has accents, if Windows has one.
func PlainPath(p string) string {
	if StartPath.MatchString(p) {
		return p
	}
	l, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	b := make([]uint16, 1024)
	if n, err := windows.GetShortPathName(l, &b[0], uint32(len(b))); err == nil && n > 0 && int(n) < len(b) {
		return windows.UTF16ToString(b[:n])
	}
	return p
}
