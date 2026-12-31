package srs

import (
	"strconv"

	"ogma/internal/adapter/desktop"
)

// Ogma reads the SRS radio keys from its settings files, without ever changing
// them. SRS does not need to be running.

// srsBtn is a key as described by SRS.
type srsBtn struct {
	Dev, Model string // controller name, plus VID/PID if Windows knows it
	Btn        int    // number, starting at 1
	VK         int    // keyboard key or mouse button
	Hat        bool   // hat: not read by Ogma
}

func (b srsBtn) label() string {
	switch {
	case b.Hat:
		return b.Dev + ", chapeau (non lu)"
	case b.Dev == "":
		return desktop.KeyName(desktop.PTT{Key: b.VK})
	}
	return b.Dev + ", bouton " + strconv.Itoa(b.Btn)
}
