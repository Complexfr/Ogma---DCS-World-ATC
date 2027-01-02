//go:build !windows

package store

import "errors"

var errNoVault = errors.New("no protected storage on this system")

// Protect refuses: a secret is never written as it is.
func Protect([]byte) ([]byte, error) { return nil, errNoVault }

// Unprotect has nothing to read.
func Unprotect([]byte) ([]byte, error) { return nil, errNoVault }
