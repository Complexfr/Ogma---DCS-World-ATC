package dcs

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	SavedGames = func() []string { return nil } // never this PC's Saved Games
	os.Exit(m.Run())
}
