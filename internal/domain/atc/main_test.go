package atc_test

import (
	"os"
	"testing"

	"ogma/internal/testkit/simkit"
)

func TestMain(m *testing.M) { os.Exit(simkit.ReportMissing(m.Run())) }
