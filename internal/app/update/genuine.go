package update

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/store"
)

// sumFile keeps the checksum of the last version Ogma downloaded. It is in the data folder,
// not beside the program: a web page can drop files in the downloads folder, where many
// players leave Ogma.exe.
const sumFile = "update.sha256"

// expect notes the checksum of the version about to be downloaded.
func expect(dir, sum string) error {
	return store.ReplaceFile(store.DataPath(dir, sumFile), []byte(sum))
}

// Genuine tells whether a program is the one Ogma downloaded, unchanged. One dropped by hand
// is not: it is only installed if the player asks for it.
func Genuine(dir, file string) bool {
	want, err := os.ReadFile(store.DataPath(dir, sumFile))
	if err != nil {
		return false
	}
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == string(want)
}

// Waiting tells whether an update downloaded earlier can be installed without asking: the
// player already clicked for it.
func Waiting(dir string) bool {
	return desktop.UpdateReady() && Genuine(dir, desktop.UpdateFile())
}
