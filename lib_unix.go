//go:build !windows

package main

import "github.com/ebitengine/purego"

func openLib(p string) (uintptr, error) {
	return purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}
