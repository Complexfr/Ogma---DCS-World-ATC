package desktop

import (
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	if err != nil || time.Since(st.ModTime()) < config.Update.Settled || strings.EqualFold(cur, upd) || !isProgram(upd) {
		return ""
	}
	return upd
}

// isProgram tells whether a file looks like a whole Ogma.
func isProgram(file string) bool {
	f, err := os.Open(file) // refused while the copy is in progress
	if err != nil {
		return false
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() < 1<<20 {
		return false
	}
	b := make([]byte, 2)
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == "MZ"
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
// upd first takes a name that only Ogma uses, so that a file arriving under its former name
// during the check is not installed. After a failure the files go back; what cannot is said,
// and RestoreUpdate tries again at the next start.
func swap(cur, old, upd string, sure func(string) bool) error {
	next, err := stage(cur, upd)
	if err != nil {
		return err
	}
	if !sure(next) {
		return errors.Join(errors.New("fichier non conforme, rien n'a été installé"), move(next, upd))
	}
	os.Remove(old)
	if err := os.Rename(cur, old); err != nil {
		return errors.Join(err, move(next, upd))
	}
	if err := move(next, cur); err != nil {
		return errors.Join(err, move(old, cur), move(next, upd))
	}
	return nil
}

// staged ends the name of an update being installed, before a number.
const staged = ".ogma-next"

// stage gives upd the first free name of an update being installed.
func stage(cur, upd string) (string, error) {
	for i := 1; ; i++ {
		next := cur + staged + strconv.Itoa(i)
		if err := move(upd, next); !errors.Is(err, os.ErrExist) {
			return next, err
		}
	}
}

// move renames a file but, unlike os.Rename, never replaces another one.
func move(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(a, b, 0); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// RestoreUpdate gives its name back to an update whose installation was cut short, by a power
// cut or an antivirus: the one that first accepts, or else any. If another update is there, it
// waits for its turn. Only the Ogma that holds the port may call it: the update of another one
// may be in progress.
func RestoreUpdate(first func(string) bool) {
	cur, upd := updatePath()
	if err := restore(cur, upd, first); err != nil && !errors.Is(err, os.ErrExist) {
		log.Print("update: ", err)
	}
}

func restore(cur, upd string, first func(string) bool) error {
	if store.Exists(upd) { // do not read the folder for nothing: the downloads one can be long
		return nil
	}
	l := stranded(cur)
	if len(l) == 0 {
		return nil
	}
	return move(l[max(0, slices.IndexFunc(l, first))], upd)
}

// stranded lists the programs that stage renamed and that are still there.
func stranded(cur string) (files []string) {
	l, _ := os.ReadDir(filepath.Dir(cur))
	prefix := filepath.Base(cur) + staged
	for _, e := range l {
		n, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok {
			continue
		}
		i, err := strconv.Atoi(n)
		if f := filepath.Join(filepath.Dir(cur), e.Name()); err == nil && strconv.Itoa(i) == n && i > 0 && e.Type().IsRegular() && isProgram(f) {
			files = append(files, f)
		}
	}
	return files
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
