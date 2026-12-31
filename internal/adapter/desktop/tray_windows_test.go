package desktop

import (
	"os"
	"testing"

	"ogma/internal/adapter/store"
)

// Starting Ogma deletes the version the update replaced, never a copy the player kept.
func TestCleanUpdate(t *testing.T) {
	cur, _ := updatePath()
	kept := cur + ".old"
	for _, f := range []string{kept, oldExe(), cur + ".ancien"} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(f)
	}
	CleanUpdate()
	if !store.Exists(kept) || store.Exists(oldExe()) || store.Exists(cur+".ancien") {
		t.Error("wrong files deleted")
	}
}
