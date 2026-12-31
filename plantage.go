package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
)

// Plantages : Ogma n'a pas de console, Go écrit donc sa trace dans le journal. Au
// lancement suivant, elle est gardée à part, car le journal repart de zéro.

const crashLines = 200

var reCrash = regexp.MustCompile(`(?m)^(?:panic: |fatal error: |Exception 0x|runtime: )`)

func crashFile(dir string) string { return filepath.Join(dir, "plantage.txt") }

// crashOf tire d'un journal sa première ligne, qui donne la date et la version,
// et la trace du plantage ; "" s'il n'y en a pas.
func crashOf(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	at := reCrash.FindStringIndex(s)
	if at == nil {
		return ""
	}
	l := strings.Split(strings.TrimSpace(s[at[0]:]), "\n")
	head, _, _ := strings.Cut(s, "\n")
	if at[0] == 0 {
		head = ""
	}
	return strings.TrimSpace(head+"\n"+strings.Join(l[:min(len(l), crashLines)], "\n")) + "\n"
}

// openLog ouvre un journal neuf, qui reçoit aussi la trace d'un plantage.
func openLog(dir string) (*os.File, error) {
	name := filepath.Join(dir, "ogma.log")
	if b, err := os.ReadFile(name); err == nil {
		if s := crashOf(string(b)); s != "" {
			replaceFile(crashFile(dir), []byte(s))
		}
	}
	f, err := os.Create(name)
	if err != nil {
		return nil, err
	}
	debug.SetCrashOutput(f, debug.CrashOptions{})
	return f, nil
}
