package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"os"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
)

// sumFile describes the last version Ogma downloaded, until it is installed. It is in the
// data folder, not beside the program: a web page can drop files in the downloads folder,
// where many players leave Ogma.exe.
const sumFile = "update.json"

// published is what GitHub says of a version.
type published struct {
	Version string `json:"version"`
	Sum     string `json:"sha256"`
	Size    int64  `json:"size"`
}

func publishedOf(v *online.Release) published {
	return published{Version: v.Version, Sum: v.Sum(), Size: v.Size}
}

// keep notes the version just downloaded.
func keep(dir string, p published) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return store.ReplaceFile(store.DataPath(dir, sumFile), b)
}

// same tells whether a program is the published one, unchanged. The size comes first: it
// avoids reading a huge file.
func same(file string, p published) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() != p.Size {
		return false
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == p.Sum
}

// Genuine tells whether a program is the one Ogma downloaded, unchanged, and newer than this
// version. Any other one is only installed if the player asks for it.
func Genuine(dir, file string) bool {
	b, err := os.ReadFile(store.DataPath(dir, sumFile))
	if err != nil {
		return false
	}
	var p published
	return json.Unmarshal(b, &p) == nil && online.Newer(p.Version, online.Version) && same(file, p)
}

// Restore puts back an update whose installation was cut short, the one Ogma downloaded first.
func Restore(dir string) {
	desktop.RestoreUpdate(func(f string) bool { return Genuine(dir, f) })
}

// Waiting gives the update downloaded earlier that can be installed without asking, because
// the player already clicked for it, or "".
func Waiting(dir string) string {
	if f := desktop.UpdateReady(); f != "" && Genuine(dir, f) {
		return f
	}
	return ""
}

// Install replaces Ogma with this program and starts it. If it was announced as genuine, it
// is checked again once out of reach: the file may have changed since.
func Install(dir, file string, genuine bool) error {
	return install(dir, file, func(f string) bool { return !genuine || Genuine(dir, f) })
}

func install(dir, file string, sure func(string) bool) error {
	if err := desktop.ApplyUpdate(file, sure); err != nil {
		return err
	}
	if err := store.Remove(dir, sumFile); err != nil { // used once: a later copy of this version is not expected
		log.Print("update: ", err)
	}
	return nil
}
