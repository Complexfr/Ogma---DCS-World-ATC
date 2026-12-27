package main

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var packageFamily = kernel32.NewProc("GetCurrentPackageFamilyName")

// family donne le nom du paquet, ou "" pour le programme téléchargé.
func family() string {
	var b [256]uint16
	n := uint32(len(b))
	if r, _, _ := packageFamily.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&b[0]))); r != 0 {
		return ""
	}
	return windows.UTF16ToString(b[:])
}

func localAppData() string {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		d, _ = os.UserConfigDir()
	}
	return d
}

// dataDir : dans un paquet, Windows détourne les écritures vers AppData et la
// fenêtre Edge ne les verrait pas. Le dossier LocalState échappe à ce détour.
func dataDir() string {
	if f := family(); f != "" {
		return filepath.Join(localAppData(), "Packages", f, "LocalState")
	}
	return filepath.Join(localAppData(), "Ogma")
}

func initStore(dir string) {
	if family() == "" {
		return
	}
	if cur, err := os.Executable(); err == nil {
		setStore(filepath.Dir(cur), filepath.Join(localAppData(), "Ogma"), dir)
	}
}
