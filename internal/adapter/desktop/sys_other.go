//go:build !windows

package desktop

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
)

func SavedGamesDirs() []string         { return nil }
func AudioDevices() (in, out []string) { return nil, nil }
func OpenMic(string) (*Mic, error)     { return nil, errors.New("audio disponible sous Windows seulement") }
func (m *Mic) Close()                  {}
func PlayPCM(string, []float32, int, func() bool) error {
	return errors.New("audio disponible sous Windows seulement")
}
func Pressed(PTT) bool                { return false }
func ScanKey(func() bool) (PTT, bool) { return PTT{}, false }
func ScanJoy(func() bool) (PTT, bool) { return PTT{}, false }
func RunJoysticks()                   {}
func KeyName(p PTT) string            { return "" }
func DataDir() string                 { return "/tmp/ogma-data" }
func FatalBox(string)                 {}
func SrsDirs() []string               { return []string{os.Getenv("OGMA_SRS")} } // tests
func DikToVK(int) int                 { return 0 }
func ControllerModel(string) string   { return "" }

func SysLang() string { return os.Getenv("OGMA_LANG") } // tests

func DcsRunning() bool                            { return false }
func RestoreUpdate(func(string) bool)             {}
func CleanUpdate()                                {}
func UpdateReady() string                         { return "" }
func ApplyUpdate(string, func(string) bool) error { return nil }
func UpdateFile() string                          { return "" }

func SrsRemotes() []netip.AddrPort { // tests
	a, err := netip.ParseAddrPort(os.Getenv("OGMA_SRS_AT"))
	if err != nil {
		return nil
	}
	return []netip.AddrPort{a}
}

// RunSelf starts this program again and waits for it to end, or stops it with ctx.
func RunSelf(ctx context.Context, args ...string) error {
	p, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.CommandContext(ctx, p, args...).Run()
}

func PlainPath(p string) string { return p }
