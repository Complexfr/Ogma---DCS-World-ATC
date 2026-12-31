package logs

import (
	"io"
	"strings"
)

// LineLog writes the log. The lines after the first one of a message are indented:
// a text said or typed by a player cannot pass for a message of Ogma.
type LineLog struct{ io.Writer }

func (l LineLog) Write(b []byte) (int, error) {
	s := strings.ReplaceAll(strings.TrimSuffix(string(b), "\n"), "\n", "\n\t")
	if _, err := l.Writer.Write([]byte(s + "\n")); err != nil {
		return 0, err
	}
	return len(b), nil
}
