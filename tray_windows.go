package main

import (
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Icône dans la zone de notification, à côté de l'horloge.

var (
	shell32      = windows.NewLazySystemDLL("shell32.dll")
	notifyIcon   = shell32.NewProc("Shell_NotifyIconW")
	registerCls  = user32.NewProc("RegisterClassExW")
	createWin    = user32.NewProc("CreateWindowExW")
	defWin       = user32.NewProc("DefWindowProcW")
	getMsg       = user32.NewProc("GetMessageW")
	translateMsg = user32.NewProc("TranslateMessage")
	dispatchMsg  = user32.NewProc("DispatchMessageW")
	postMsg      = user32.NewProc("PostMessageW")
	loadImage    = user32.NewProc("LoadImageW")
	regMsg       = user32.NewProc("RegisterWindowMessageW")
	createMenu   = user32.NewProc("CreatePopupMenu")
	appendMenu   = user32.NewProc("AppendMenuW")
	destroyMenu  = user32.NewProc("DestroyMenu")
	trackMenu    = user32.NewProc("TrackPopupMenu")
	cursorPos    = user32.NewProc("GetCursorPos")
	setFore      = user32.NewProc("SetForegroundWindow")
	showWin      = user32.NewProc("ShowWindow")
	isIconic     = user32.NewProc("IsIconic")
	findWin      = user32.NewProc("FindWindowW")
	setPos       = user32.NewProc("SetWindowPos")
	sysMetrics   = user32.NewProc("GetSystemMetrics")
)

const (
	wmTray      = 0x8001 // WM_APP + 1
	mOpen       = 1
	mUpdate     = 2
	mQuit       = 3
	mRadios     = 4
	nimAdd      = 0
	nimMod      = 1
	nimDel      = 2
	nifMsg      = 1
	nifIcon     = 2
	nifTip      = 4
	nifInfo     = 0x10
	mfGrey      = 1
	mfSep       = 0x800
	wmClose     = 0x10
	uiClass     = "Chrome_WidgetWin_1"
	uiTitle     = winTitle
	radiosTitle = "Ogma radios"
	newExe      = "Ogma-maj.exe"
	afterArg    = "-apres-maj"
)

type notifyData struct {
	size             uint32
	hwnd             uintptr
	id, flags, cb    uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             [16]byte
	balloonIcon      uintptr
}

type wndClass struct {
	size, style           uint32
	proc                  uintptr
	clsExtra, winExtra    int32
	inst, icon, cur, back uintptr
	menu, name            *uint16
	small                 uintptr
}

type winMsg struct {
	hwnd   uintptr
	msg    uint32
	wp, lp uintptr
	time   uint32
	x, y   int32
	priv   uint32
}

type tray struct {
	a    *App
	hwnd uintptr
	icon uintptr
	ok   bool
}

func w16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func (t *tray) send(op uintptr, tip, title, text string) bool {
	d := notifyData{hwnd: t.hwnd, id: 1, flags: nifMsg | nifIcon | nifTip, cb: wmTray, icon: t.icon}
	d.size = uint32(unsafe.Sizeof(d))
	put := func(dst []uint16, s string) { u, _ := windows.UTF16FromString(s); copy(dst[:len(dst)-1], u) }
	put(d.tip[:], tip)
	if text != "" {
		d.flags |= nifInfo
		d.infoFlags = 1
		put(d.infoTitle[:], title)
		put(d.info[:], text)
	}
	r, _, _ := notifyIcon.Call(op, uintptr(unsafe.Pointer(&d)))
	return r != 0
}

func (t *tray) tip() string {
	t.a.mu.Lock()
	defer t.a.mu.Unlock()
	_, s, _ := t.a.dcsState()
	return "Ogma " + version + "\n" + t.a.tr(s)
}

func (t *tray) tr(s string) string {
	t.a.mu.Lock()
	defer t.a.mu.Unlock()
	return t.a.tr(s)
}

func (t *tray) notify(title, text string) {
	title, text = t.tr(title), t.tr(text)
	log.Printf("message : %s (affiché : %v)", title, t.send(nimMod, t.tip(), title, text))
}

func (t *tray) quit() {
	for _, h := range []uintptr{uiWindow(), windowNamed(radiosTitle)} {
		if h != 0 {
			postMsg.Call(h, wmClose, 0, 0)
		}
	}
	t.send(nimDel, "", "", "")
	os.Exit(0)
}

func (t *tray) menu() {
	m, _, _ := createMenu.Call()
	add := func(f, id uintptr, s string) { appendMenu.Call(m, f, id, uintptr(unsafe.Pointer(w16(s)))) }
	add(0, mOpen, t.tr("Ouvrir Ogma"))
	add(0, mRadios, t.tr("Radios de l'avion"))
	add(mfGrey, 0, strings.ReplaceAll(t.tip(), "\n", " : "))
	if updateReady() {
		add(0, mUpdate, t.tr("Installer la mise à jour et relancer"))
	}
	add(mfSep, 0, "")
	add(0, mQuit, t.tr("Quitter Ogma"))
	var p struct{ x, y int32 }
	cursorPos.Call(uintptr(unsafe.Pointer(&p)))
	setFore.Call(t.hwnd) // sans cela, le menu ne se ferme pas au clic ailleurs
	r, _, _ := trackMenu.Call(m, 0x100|0x20, uintptr(p.x), uintptr(p.y), 0, t.hwnd, 0)
	postMsg.Call(t.hwnd, 0, 0, 0)
	destroyMenu.Call(m)
	switch r {
	case mOpen:
		go showUI(t.a.dir)
	case mRadios:
		go showRadios(t.a.dir)
	case mUpdate:
		if err := applyUpdate(); err != nil {
			log.Print("mise à jour : ", err)
			t.notify("Mise à jour impossible", err.Error())
			return
		}
		t.quit()
	case mQuit:
		t.quit()
	}
}

// uiWindow retrouve la fenêtre d'Ogma ouverte par Edge ou Chrome.
func uiWindow() uintptr {
	return windowNamed(uiTitle)
}

func windowNamed(title string) uintptr {
	h, _, _ := findWin.Call(uintptr(unsafe.Pointer(w16(uiClass))), uintptr(unsafe.Pointer(w16(title))))
	return h
}

// showRadios ouvre la page des radios, gardée au-dessus des autres fenêtres.
func showRadios(dir string) {
	if windowNamed(radiosTitle) == 0 {
		openWindow("http://"+uiAddr+"/radios", dir, "620,360")
	}
	for i := 0; i < 60; i++ {
		if h := windowNamed(radiosTitle); h != 0 {
			if r, _, _ := isIconic.Call(h); r != 0 {
				showWin.Call(h, 9)
			}
			setPos.Call(h, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x40) // toujours visible, même place, même taille
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func showUI(dir string) {
	if h := uiWindow(); h != 0 {
		if r, _, _ := isIconic.Call(h); r != 0 {
			showWin.Call(h, 9)
		}
		setFore.Call(h)
		return
	}
	openWindow("http://"+uiAddr+"/", dir, "1180,820")
}

// runTray affiche l'icône et ne rend la main qu'en cas d'échec.
func runTray(a *App) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t := &tray{a: a}
	var inst windows.Handle
	windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &inst)
	cx, _, _ := sysMetrics.Call(49)
	// Ressource numéro 1 : l'icône du programme, celle que montre l'Explorateur.
	if t.icon, _, _ = loadImage.Call(uintptr(inst), 1, 1, cx, cx, 0); t.icon == 0 {
		log.Print("icône du programme introuvable, icône Windows utilisée")
		t.icon, _, _ = loadImage.Call(0, 32512, 1, 0, 0, 0x8000) // IDI_APPLICATION, partagée
	}
	restart, _, _ := regMsg.Call(uintptr(unsafe.Pointer(w16("TaskbarCreated"))))
	proc := windows.NewCallback(func(h, m, wp, lp uintptr) uintptr {
		switch {
		case m == wmTray && (lp&0xFFFF == 0x202 || lp&0xFFFF == 0x405): // clic gauche, ou clic sur le message
			go showUI(a.dir)
		case m == wmTray && lp&0xFFFF == 0x205: // clic droit
			t.menu()
		case m == restart && restart != 0: // l'Explorateur a redémarré
			t.send(nimAdd, t.tip(), "", "")
		default:
			r, _, _ := defWin.Call(h, m, wp, lp)
			return r
		}
		return 0
	})
	c := wndClass{proc: proc, inst: uintptr(inst), name: w16("OgmaNotification")}
	c.size = uint32(unsafe.Sizeof(c))
	registerCls.Call(uintptr(unsafe.Pointer(&c)))
	t.hwnd, _, _ = createWin.Call(0, uintptr(unsafe.Pointer(c.name)), uintptr(unsafe.Pointer(w16("Ogma notification"))), 0, 0, 0, 0, 0, 0, 0, uintptr(inst), 0)
	if t.hwnd == 0 {
		return errors.New("fenêtre de notification refusée")
	}
	for i := 0; i < 10 && !t.ok; i++ { // l'Explorateur peut tarder au démarrage
		if t.ok = t.send(nimAdd, t.tip(), "", ""); !t.ok {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if !t.ok {
		return errors.New("icône refusée par Windows")
	}
	log.Print("icône de notification affichée")
	exit = t.quit
	go t.watch()
	var m winMsg
	for {
		if r, _, _ := getMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return errors.New("boucle de messages terminée")
		}
		translateMsg.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// watch prévient quand la fenêtre se ferme et tient l'info-bulle à jour.
func (t *tray) watch() {
	seen, gone, last, told := false, 0, "", false
	for range time.Tick(time.Second) {
		if uiWindow() != 0 {
			seen, gone = true, 0
		} else if seen {
			if gone++; gone == 2 {
				seen = false
				t.notify("Ogma est toujours ouvert", "L'ATC continue de fonctionner. Clic sur l'icône pour rouvrir la fenêtre, clic droit pour quitter.")
			}
		}
		if s := t.tip(); s != last {
			last = s
			t.send(nimMod, s, "", "")
		}
		if u := updateReady(); u && !told {
			told = true
			t.notify("Mise à jour d'Ogma prête", "Clic droit sur l'icône, puis « Installer la mise à jour et relancer ».")
		} else if !u {
			told = false
		}
	}
}

// ---- Mise à jour : Ogma-maj.exe déposé à côté d'Ogma.exe ----------------------

func updatePath() (cur, upd string) {
	cur, err := os.Executable()
	if err != nil {
		return "", ""
	}
	return cur, filepath.Join(filepath.Dir(cur), newExe)
}

func updateFile() string { _, upd := updatePath(); return upd }

func updateReady() bool {
	cur, upd := updatePath()
	st, err := os.Stat(upd)
	if err != nil || st.Size() < 1<<20 || time.Since(st.ModTime()) < 5*time.Second || strings.EqualFold(cur, upd) {
		return false
	}
	f, err := os.Open(upd) // refusé tant que la copie est en cours
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 2)
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == "MZ"
}

func oldExe() string { cur, _ := updatePath(); return cur + ".ancien" }

// applyUpdate échange les fichiers : Windows permet de renommer un programme ouvert.
func applyUpdate() error {
	cur, upd := updatePath()
	os.Remove(oldExe())
	if err := os.Rename(cur, oldExe()); err != nil {
		return err
	}
	if err := os.Rename(upd, cur); err != nil {
		os.Rename(oldExe(), cur)
		return err
	}
	return exec.Command(cur, append(os.Args[1:], afterArg)...).Start()
}

// cleanUpdate supprime l'ancienne version après une mise à jour.
func cleanUpdate() {
	for i := 0; i < 20; i++ {
		if err := os.Remove(oldExe()); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
