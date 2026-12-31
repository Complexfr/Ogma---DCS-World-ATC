//go:build !windows

package app

import (
	"errors"
)

func runTray(*App) error { return errors.New("absent") }
func showUI(string)      {}
func showRadios(string)  {}
