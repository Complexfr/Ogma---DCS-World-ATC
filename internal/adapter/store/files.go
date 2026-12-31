// Package store reads and writes the files of the data folder.
package store

import (
	"os"
)

func FlightDir(dir string) string { return DataPath(dir, "flights") }

// tmpExt marks a file being written.
const tmpExt = ".ogma-tmp"

// ReplaceFile writes a file in one go. After a failure the previous content stays, and
// nothing else.
func ReplaceFile(f string, b []byte) error {
	tmp := f + tmpExt
	err := os.WriteFile(tmp, b, 0o644)
	if err == nil {
		err = os.Rename(tmp, f)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
