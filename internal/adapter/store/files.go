// Package store reads and writes the files of the data folder.
package store

import (
	"os"
)

func FlightDir(dir string) string { return DataPath(dir, "flights") }

func ReplaceFile(f string, b []byte) error {
	tmp := f + ".ogma-tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}
