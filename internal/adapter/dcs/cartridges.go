package dcs

import (
	"archive/zip"
	"io"
	"iter"
	"strings"
)

// Cartridges reads the data cartridges stored in a mission file, one at a time, with
// their name.
func Cartridges(file string) iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		z, err := zip.OpenReader(file)
		if err != nil {
			return
		}
		defer z.Close()
		for _, f := range z.File {
			if !strings.HasPrefix(f.Name, "DTC/") || f.UncompressedSize64 > 20<<20 {
				continue
			}
			r, err := f.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(r, 20<<20))
			r.Close()
			if err == nil && !yield(f.Name, b) {
				return
			}
		}
	}
}
