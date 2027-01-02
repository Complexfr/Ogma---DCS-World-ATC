package store

import (
	"bytes"
	"runtime"
	"testing"
)

func TestSecret(t *testing.T) {
	secret := []byte("sk-test-not-a-key")
	b, err := Protect(secret)
	if runtime.GOOS != "windows" {
		if err == nil {
			t.Error("a secret is written without protection")
		}
		return
	}
	if err != nil || bytes.Contains(b, secret) {
		t.Fatalf("not protected: %v", err)
	}
	if got, err := Unprotect(b); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("read back %q, %v", got, err)
	}
	b[len(b)/2] ^= 1
	if _, err := Unprotect(b); err == nil {
		t.Error("a damaged secret is accepted")
	}
}
