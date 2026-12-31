package store

import (
	"os"
)

// savedFile is one file of the data folder.
type savedFile string

func DataFile(dir, name string) savedFile { return savedFile(DataPath(dir, name)) }

func (f savedFile) Load() ([]byte, error) { return os.ReadFile(string(f)) }

func (f savedFile) Save(b []byte) error { return ReplaceFile(string(f), b) }
