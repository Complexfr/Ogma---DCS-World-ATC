package store

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Protect encrypts a secret so that only this Windows account, on this PC, can read it.
func Protect(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(b), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return taken(out), nil
}

// Unprotect reads what Protect wrote.
func Unprotect(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(b), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return taken(out), nil
}

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

// taken copies what Windows allocated, and frees it.
func taken(o windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(o.Data)))
	return append([]byte{}, unsafe.Slice(o.Data, o.Size)...)
}
