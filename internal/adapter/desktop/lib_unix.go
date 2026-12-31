//go:build !windows

package desktop

import (
	"github.com/ebitengine/purego"
)

func OpenLib(p string) (uintptr, error) {
	return purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}
