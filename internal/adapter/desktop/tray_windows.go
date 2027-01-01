package desktop

import (
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"ogma/internal/adapter/store"
	"ogma/internal/config"
)

// Icon in the notification area, next to the clock.

var (
	shell32      = windows.NewLazySystemDLL("shell32.dll")
	NotifyIcon   = shell32.NewProc("Shell_NotifyIconW")
	RegisterCls  = user32.NewProc("RegisterClassExW")
	CreateWin    = user32.NewProc("CreateWindowExW")
	DefWin       = user32.NewProc("DefWindowProcW")
	GetMsg       = user32.NewProc("GetMessageW")
	TranslateMsg = user32.NewProc("TranslateMessage")
	DispatchMsg  = user32.NewProc("DispatchMessageW")
	PostMsg      = user32.NewProc("PostMessageW")
	LoadImage    = user32.NewProc("LoadImageW")
	RegMsg       = user32.NewProc("RegisterWindowMessageW")
	CreateMenu   = user32.NewProc("CreatePopupMenu")
	AppendMenu   = user32.NewProc("AppendMenuW")
	DestroyMenu  = user32.NewProc("DestroyMenu")
	TrackMenu    = user32.NewProc("TrackPopupMenu")
	CursorPos    = user32.NewProc("GetCursorPos")
	SetFore      = user32.NewProc("SetForegroundWindow")
	ShowWin      = user32.NewProc("ShowWindow")
	IsIconic     = user32.NewProc("IsIconic")
	findWin      = user32.NewProc("FindWindowW")
	SetPos       = user32.NewProc("SetWindowPos")
	SysMetrics   = user32.NewProc("GetSystemMetrics")
)

const (
	WmTray       = 0x8001 // WM_APP + 1
	MOpen        = 1
	MUpdate      = 2
	MQuit        = 3
	MRadios      = 4
	NimAdd       = 0
	NimMod       = 1
	NimDel       = 2
	NifMsg       = 1
	NifIcon      = 2
	NifTip       = 4
	NifInfo      = 0x10
	MfGrey       = 1
	MfSep        = 0x800
	WmClose      = 0x10
	WmEndSession = 0x16
	uiClass      = "Chrome_WidgetWin_1"
	RadiosTitle  = "Ogma radios"
	newExe       = "Ogma-update.exe"
	oldNewExe    = "Ogma-maj.exe" // its name up to 0.47.1, still accepted
	afterArg     = "-apres-maj"
)

type NotifyData struct {
	Size             uint32
	Hwnd             uintptr
	ID, Flags, Cb    uint32
	Icon             uintptr
	Tip              [128]uint16
	state, stateMask uint32
	Info             [256]uint16
	version          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	guid             [16]byte
	balloonIcon      uintptr
}

type WndClass struct {
	Size, style           uint32
	Proc                  uintptr
	clsExtra, winExtra    int32
	Inst, icon, cur, back uintptr
	menu, Name            *uint16
	small                 uintptr
}

type WinMsg struct {
	hwnd   uintptr
	msg    uint32
	wp, lp uintptr
	time   uint32
	x, y   int32
	priv   uint32
}

func W16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// UiWindow finds the Ogma window opened by Edge or Chrome.
func UiWindow() uintptr {
	return WindowNamed(WinTitle())
}

func WindowNamed(title string) uintptr {
	h, _, _ := findWin.Call(uintptr(unsafe.Pointer(W16(uiClass))), uintptr(unsafe.Pointer(W16(title))))
	return h
}

// ---- Update: Ogma-update.exe dropped next to Ogma.exe ----------------------------

func updatePath() (cur, upd string) {
	cur, err := os.Executable()
	if err != nil {
		return "", ""
	}
	upd = filepath.Join(filepath.Dir(cur), newExe)
	if old := filepath.Join(filepath.Dir(cur), oldNewExe); !store.Exists(upd) && store.Exists(old) {
		upd = old
	}
	return cur, upd
}

func UpdateFile() string { _, upd := updatePath(); return upd }

// UpdateReady gives the update that can be installed, or "".
func UpdateReady() string {
	cur, upd := updatePath()
	st, err := os.Stat(upd)
	if err != nil || st.Size() < 1<<20 || time.Since(st.ModTime()) < config.Update.Settled || strings.EqualFold(cur, upd) {
		return ""
	}
	f, err := os.Open(upd) // refused while the copy is in progress
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 2)
	if _, err = io.ReadFull(f, b); err != nil || string(b) != "MZ" {
		return ""
	}
	return upd
}

// oldExe is only ever written by the update: a copy kept by the player under another name,
// such as Ogma.exe.old, is not ours to delete.
func oldExe() string { cur, _ := updatePath(); return cur + ".ogma-previous" }

// ApplyUpdate replaces Ogma with the program upd, if sure accepts it, and starts it.
func ApplyUpdate(upd string, sure func(string) bool) error {
	cur, _ := updatePath()
	if err := swap(cur, oldExe(), upd, sure); err != nil {
		return err
	}
	return exec.Command(cur, append(os.Args[1:], afterArg)...).Start()
}

// swap puts upd in the place of cur, kept as old: Windows allows renaming a running program.
// upd first takes a name that nothing else writes, so that what sure checks is what is
// installed. After a failure the files go back; what cannot is said, and put back by
// RestoreUpdate at the next start.
func swap(cur, old, upd string, sure func(string) bool) error {
	next := freeName(cur + staged)
	if err := os.Rename(upd, next); err != nil {
		return err
	}
	if !sure(next) {
		return errors.Join(errors.New("fichier non conforme, rien n'a été installé"), putBack(next, upd))
	}
	os.Remove(old)
	if err := os.Rename(cur, old); err != nil {
		return errors.Join(err, putBack(next, upd))
	}
	if err := os.Rename(next, cur); err != nil {
		return errors.Join(err, putBack(old, cur), putBack(next, upd))
	}
	return nil
}

// staged ends the name of an update being installed, before a number.
const staged = ".ogma-next"

// freeName adds the first number that gives a name not in use.
func freeName(f string) string {
	for i := 1; ; i++ {
		if n := f + strconv.Itoa(i); !store.Exists(n) {
			return n
		}
	}
}

// putBack renames a file without ever replacing another one.
func putBack(from, to string) error {
	if store.Exists(to) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: os.ErrExist}
	}
	return os.Rename(from, to)
}

// RestoreUpdate gives its name back to an update whose installation was cut short, by a power
// cut or an antivirus. If another update is there, it waits for its turn.
func RestoreUpdate() {
	if err := restore(updatePath()); err != nil {
		log.Print("update: ", err)
	}
}

func restore(cur, upd string) error {
	l, err := os.ReadDir(filepath.Dir(cur))
	if err != nil {
		return err
	}
	for _, e := range l {
		if strings.HasPrefix(e.Name(), filepath.Base(cur)+staged) && !store.Exists(upd) {
			return putBack(filepath.Join(filepath.Dir(cur), e.Name()), upd)
		}
	}
	return nil
}

// CleanUpdate deletes the old version after an update.
func CleanUpdate() {
	cur, _ := updatePath()
	for i := 0; i < 20; i++ {
		os.Remove(cur + ".ancien") // left by versions up to 0.47.1
		os.Remove(oldExe())
		if !store.Exists(cur+".ancien") && !store.Exists(oldExe()) {
			return
		}
		time.Sleep(config.Window.RestartWait)
	}
}
