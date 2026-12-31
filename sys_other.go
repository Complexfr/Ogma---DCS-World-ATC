//go:build !windows

package main

import (
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"time"
)

func savedGamesDirs() []string         { return nil }
func audioDevices() (in, out []string) { return nil, nil }
func openMic(string) (*Mic, error)     { return nil, errors.New("audio disponible sous Windows seulement") }
func (m *Mic) Close()                  {}
func playPCM(string, []float32, int, func() bool) error {
	return errors.New("audio disponible sous Windows seulement")
}
func pressed(PTT) bool              { return false }
func scanKey(time.Time) (PTT, bool) { return PTT{}, false }
func scanJoy(time.Time) (PTT, bool) { return PTT{}, false }
func runJoysticks()                 {}
func keyName(p PTT) string          { return "" }
func dataDir() string               { return "/tmp/ogma-data" }
func fatalBox(string)               {}
func srsDirs() []string             { return []string{os.Getenv("OGMA_SRS")} } // tests
func dikToVK(int) int               { return 0 }
func controllerModel(string) string { return "" }

func sysLang() string { return os.Getenv("OGMA_LANG") } // tests

func dcsRunning() bool { return false }

func runTray(*App) error { return errors.New("absent") }
func showUI(string)      {}
func showRadios(string)  {}
func cleanUpdate()       {}
func updateReady() bool  { return false }
func applyUpdate() error { return nil }
func updateFile() string { return "" }

func srsRemotes() []netip.AddrPort { // tests
	a, err := netip.ParseAddrPort(os.Getenv("OGMA_SRS_AT"))
	if err != nil {
		return nil
	}
	return []netip.AddrPort{a}
}

// runSelf restarts this program and waits for it to end.
func runSelf(args ...string) error {
	p, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.Command(p, args...).Run()
}

func plainPath(p string) string { return p }
