package main

import "golang.org/x/sys/windows"

func openLib(p string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(p, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	return uintptr(h), err
}
