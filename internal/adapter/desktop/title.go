package desktop

import (
	"regexp"

	"ogma/internal/adapter/online"
)

// WinTitle is the window title; tray_windows.go finds the window by it.
func WinTitle() string { return "Ogma " + online.Version }

// StartPath refuses a path the command line could misread. DCS reads files without
// knowing UTF-8: the name must also have no accents.
var StartPath = regexp.MustCompile(`^[A-Za-z]:\\[^"%&^<>|\x00-\x1f\x7f-\x{10FFFF}]+\.[eE][xX][eE]$`)
