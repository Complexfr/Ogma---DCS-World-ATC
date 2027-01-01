package app

import (
	"errors"
	"log"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/app/update"
	"ogma/internal/config"
)

type tray struct {
	a       *App
	hwnd    uintptr
	icon    uintptr
	ok      bool
	restart uintptr // message of Explorer when it starts again
}

func (t *tray) send(op uintptr, tip, title, text string) bool {
	d := desktop.NotifyData{Hwnd: t.hwnd, ID: 1, Flags: desktop.NifMsg | desktop.NifIcon | desktop.NifTip, Cb: desktop.WmTray, Icon: t.icon}
	d.Size = uint32(unsafe.Sizeof(d))
	put := func(dst []uint16, s string) { u, _ := windows.UTF16FromString(s); copy(dst[:len(dst)-1], u) }
	put(d.Tip[:], tip)
	if text != "" {
		d.Flags |= desktop.NifInfo
		d.InfoFlags = 1
		put(d.InfoTitle[:], title)
		put(d.Info[:], text)
	}
	r, _, _ := desktop.NotifyIcon.Call(op, uintptr(unsafe.Pointer(&d)))
	return r != 0
}

func (t *tray) tip() string {
	t.a.Mu.Lock()
	defer t.a.Mu.Unlock()
	_, s, _ := t.a.Rights.DcsState()
	return "Ogma " + online.Version + "\n" + t.a.Tr(s)
}

func (t *tray) tr(s string) string {
	t.a.Mu.Lock()
	defer t.a.Mu.Unlock()
	return t.a.Tr(s)
}

func (t *tray) notify(title, text string) {
	title, text = t.tr(title), t.tr(text)
	log.Printf("message: %s (shown: %v)", title, t.send(desktop.NimMod, t.tip(), title, text))
}

// leave closes the windows and removes the icon.
func (t *tray) leave() {
	for _, h := range []uintptr{desktop.UiWindow(), desktop.WindowNamed(desktop.RadiosTitle)} {
		if h != 0 {
			desktop.PostMsg.Call(h, desktop.WmClose, 0, 0)
		}
	}
	t.send(desktop.NimDel, "", "", "")
}

func (t *tray) menu() {
	m, _, _ := desktop.CreateMenu.Call()
	add := func(f, id uintptr, s string) {
		desktop.AppendMenu.Call(m, f, id, uintptr(unsafe.Pointer(desktop.W16(s))))
	}
	add(0, desktop.MOpen, t.tr("Ouvrir Ogma"))
	add(0, desktop.MRadios, t.tr("Radios de l'avion"))
	add(desktop.MfGrey, 0, strings.ReplaceAll(t.tip(), "\n", " : "))
	file := desktop.UpdateReady()
	genuine := file != "" && update.Genuine(t.a.Dir, file)
	if genuine {
		add(0, desktop.MUpdate, t.tr("Installer la mise à jour et relancer"))
	} else if file != "" {
		add(0, desktop.MUpdate, t.tr("Installer la mise à jour non vérifiée et relancer"))
	}
	add(desktop.MfSep, 0, "")
	add(0, desktop.MQuit, t.tr("Quitter Ogma"))
	var p struct{ x, y int32 }
	desktop.CursorPos.Call(uintptr(unsafe.Pointer(&p)))
	desktop.SetFore.Call(t.hwnd) // without this, the menu does not close when clicking elsewhere
	r, _, _ := desktop.TrackMenu.Call(m, 0x100|0x20, uintptr(p.x), uintptr(p.y), 0, t.hwnd, 0)
	desktop.PostMsg.Call(t.hwnd, 0, 0, 0)
	desktop.DestroyMenu.Call(m)
	switch r {
	case desktop.MOpen:
		go showUI(t.a.Dir)
	case desktop.MRadios:
		go showRadios(t.a.Dir)
	case desktop.MUpdate:
		if err := update.Install(t.a.Dir, file, genuine); err != nil {
			log.Print("update: ", err)
			t.notify("Mise à jour impossible", err.Error())
			return
		}
		core.Exit()
	case desktop.MQuit:
		core.Exit()
	}
}

// showRadios opens the radios page, kept above the other windows.
func showRadios(dir string) {
	if desktop.WindowNamed(desktop.RadiosTitle) == 0 {
		desktop.OpenWindow("http://"+core.UiAddr+"/radios", dir, "620,360")
	}
	for i := 0; i < 60; i++ {
		if h := desktop.WindowNamed(desktop.RadiosTitle); h != 0 {
			if r, _, _ := desktop.IsIconic.Call(h); r != 0 {
				desktop.ShowWin.Call(h, 9)
			}
			desktop.SetPos.Call(h, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x40) // always visible, same place, same size
			return
		}
		time.Sleep(config.Window.StartRetry)
	}
}

func showUI(dir string) {
	if h := desktop.UiWindow(); h != 0 {
		if r, _, _ := desktop.IsIconic.Call(h); r != 0 {
			desktop.ShowWin.Call(h, 9)
		}
		desktop.SetFore.Call(h)
		return
	}
	desktop.OpenWindow("http://"+core.UiAddr+"/", dir, "1180,820")
}

// runTray shows the icon and only returns on failure.
func runTray(a *App) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t := &tray{a: a}
	var inst windows.Handle
	windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &inst)
	cx, _, _ := desktop.SysMetrics.Call(49)
	// Resource number 1: the program's icon, the one Explorer shows.
	if t.icon, _, _ = desktop.LoadImage.Call(uintptr(inst), 1, 1, cx, cx, 0); t.icon == 0 {
		log.Print("program icon not found, using the Windows icon")
		t.icon, _, _ = desktop.LoadImage.Call(0, 32512, 1, 0, 0, 0x8000) // IDI_APPLICATION, shared
	}
	t.restart, _, _ = desktop.RegMsg.Call(uintptr(unsafe.Pointer(desktop.W16("TaskbarCreated"))))
	c := desktop.WndClass{Proc: windows.NewCallback(t.message), Inst: uintptr(inst), Name: desktop.W16("OgmaNotification")}
	c.Size = uint32(unsafe.Sizeof(c))
	desktop.RegisterCls.Call(uintptr(unsafe.Pointer(&c)))
	t.hwnd, _, _ = desktop.CreateWin.Call(0, uintptr(unsafe.Pointer(c.Name)), uintptr(unsafe.Pointer(desktop.W16("Ogma notification"))), 0, 0, 0, 0, 0, 0, 0, uintptr(inst), 0)
	if t.hwnd == 0 {
		return errors.New("fenêtre de notification refusée")
	}
	for i := 0; i < 10 && !t.ok; i++ { // Explorer may be slow at startup
		if t.ok = t.send(desktop.NimAdd, t.tip(), "", ""); !t.ok {
			time.Sleep(config.Window.RestartWait)
		}
	}
	if !t.ok {
		return errors.New("icône refusée par Windows")
	}
	log.Print("notification icon shown")
	leave := t.leave
	a.farewell.Store(&leave)
	go t.watch()
	var m desktop.WinMsg
	for {
		if r, _, _ := desktop.GetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return errors.New("boucle de messages terminée")
		}
		desktop.TranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		desktop.DispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// message handles what Windows sends to the hidden window of the icon.
func (t *tray) message(h, m, wp, lp uintptr) uintptr {
	switch {
	case m == desktop.WmTray && (lp&0xFFFF == 0x202 || lp&0xFFFF == 0x405): // left click, or click on the message
		go showUI(t.a.Dir)
	case m == desktop.WmTray && lp&0xFFFF == 0x205: // right click
		t.menu()
	case m == desktop.WmEndSession && wp != 0: // Windows is closing: it kills Ogma right after
		t.a.close()
	case m == t.restart && t.restart != 0: // Explorer has restarted
		t.send(desktop.NimAdd, t.tip(), "", "")
	default:
		r, _, _ := desktop.DefWin.Call(h, m, wp, lp)
		return r
	}
	return 0
}

// offer says that an update is waiting. Ogma cannot vouch for one dropped by hand: only the
// player knows where it comes from.
func (t *tray) offer(file string) {
	if update.Genuine(t.a.Dir, file) {
		t.notify("Mise à jour d'Ogma prête", "Clic droit sur l'icône, puis « Installer la mise à jour et relancer ».")
		return
	}
	t.notify("Mise à jour d'Ogma non vérifiée", "Ogma n'a pas pu vérifier ce fichier. Installe-le seulement si tu sais d'où il vient : clic droit sur l'icône.")
}

// watch warns when the window closes and keeps the tooltip up to date.
func (t *tray) watch() {
	seen, gone, last, told := false, 0, "", false
	for range time.Tick(time.Second) {
		if desktop.UiWindow() != 0 {
			seen, gone = true, 0
		} else if seen {
			if gone++; gone == 2 {
				seen = false
				t.notify("Ogma est toujours ouvert", "L'ATC continue de fonctionner. Clic sur l'icône pour rouvrir la fenêtre, clic droit pour quitter.")
			}
		}
		if s := t.tip(); s != last {
			last = s
			t.send(desktop.NimMod, s, "", "")
		}
		if u := desktop.UpdateReady(); u != "" && !told {
			told = true
			t.offer(u)
		} else if u == "" {
			told = false
		}
	}
}
