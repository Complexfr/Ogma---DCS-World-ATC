package model

import (
	"fmt"
	"strings"
)

func FreqWords(f float64) string {
	s := strings.TrimRight(fmt.Sprintf("%.3f", f), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}
