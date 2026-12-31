package app

import (
	"os"
	"testing"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/online"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

func TestMain(m *testing.M) {
	dcs.SavedGames = func() []string { return nil } // never this PC's Saved Games
	b, err := os.ReadFile(testkit.Path("CHANGELOG.fr.md"))
	if err != nil {
		panic(err)
	}
	online.Version, changelog = testkit.Version(), string(b)
	os.Exit(simkit.ReportMissing(m.Run()))
}
