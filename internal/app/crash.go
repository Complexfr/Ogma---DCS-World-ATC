package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
)

// Crashes: Ogma has no console, so Go writes its trace to a file of its own, never
// to the log, which quotes players. At the next startup a trace is kept in
// crash.txt, for the report.

const crashLines = 200

func crashFile(dir string) string { return filepath.Join(dir, "crash.txt") }

// traceFile receives the trace of the running program, after a line with the date
// and version.
func traceFile(dir string) string { return filepath.Join(dir, "crash-trace.txt") }

// crashOf returns the content of a trace file, "" if the program did not crash.
func crashOf(s string) string {
	l := strings.Split(strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")), "\n")
	if len(l) < 2 {
		return ""
	}
	return strings.Join(l[:min(len(l), crashLines)], "\n") + "\n"
}

// lineLog writes the log. The lines after the first one of a message are indented:
// a text said or typed by a player cannot pass for a message of Ogma.
type lineLog struct{ io.Writer }

func (l lineLog) Write(b []byte) (int, error) {
	s := strings.ReplaceAll(strings.TrimSuffix(string(b), "\n"), "\n", "\n\t")
	if _, err := l.Writer.Write([]byte(s + "\n")); err != nil {
		return 0, err
	}
	return len(b), nil
}

// openLog opens a new log, and the file that would receive a crash trace.
func openLog(dir string) (*os.File, error) {
	if b, err := os.ReadFile(traceFile(dir)); err == nil {
		if s := crashOf(string(b)); s != "" {
			store.ReplaceFile(crashFile(dir), []byte(s))
		}
	}
	if f, err := os.Create(traceFile(dir)); err == nil {
		fmt.Fprintln(f, time.Now().Format("2006/01/02 15:04:05"), "Ogma", online.Version)
		debug.SetCrashOutput(f, debug.CrashOptions{}) // keeps its own copy of f
		f.Close()
	}
	return os.Create(filepath.Join(dir, "ogma.log"))
}
