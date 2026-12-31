package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
)

// Crashes: Ogma has no console, so Go writes its trace to the log. At the next
// startup it is kept aside, because the log starts from scratch.

const crashLines = 200

var reCrash = regexp.MustCompile(`(?m)^(?:panic: |fatal error: |Exception 0x|runtime: )`)

func crashFile(dir string) string { return filepath.Join(dir, "crash.txt") }

// crashOf extracts from a log its first line, which gives the date and version,
// and the crash trace; "" if there is none.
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

// openLog opens a new log, which also receives a crash trace.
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
