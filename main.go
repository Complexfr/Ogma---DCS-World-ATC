// Command Ogma is a voice air traffic controller for DCS World.
//
// This file only holds what must be at the root: the version, read by the release
// workflow, and the changelog. The program starts in internal/app.
package main

import (
	_ "embed"

	"ogma/internal/app"
)

const version = "0.52.0"

//go:embed CHANGELOG.fr.md
var changelog string

func main() { app.Main(version, changelog) }
