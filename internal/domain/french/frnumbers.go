package french

import (
	"strconv"
	"strings"

	"ogma/internal/domain/phrase"
)

// numberReader reads the numbers in the words of a French phrase.
type numberReader struct{ t []string }

// frNumbers writes numbers spoken in French as digits.
func frNumbers(t []string) []string {
	var out []string
	r := numberReader{t}
	for i := 0; i < len(t); {
		if r.article(i) {
			i++
			continue
		}
		n, next, ok := r.number(i)
		if !ok {
			out, i = append(out, t[i]), i+1
			continue
		}
		out, i = append(out, strconv.Itoa(n)), next
	}
	return out
}

// digit reads the number word i.
func (r numberReader) digit(i int) (int, bool) {
	if i < 0 || i >= len(r.t) {
		return 0, false
	}
	n, ok := frNumWords[r.t[i]]
	return n, ok
}

func (r numberReader) cent(i int) bool {
	return i < len(r.t) && strings.TrimSuffix(r.t[i], "s") == "cent"
}

// partOfNumber tells whether word i belongs to a number.
func (r numberReader) partOfNumber(i int) bool {
	if i < 0 || i >= len(r.t) {
		return false
	}
	switch r.t[i] {
	case "cent", "mille", "decimale", "virgule":
		return true
	}
	_, ok := frNumWords[r.t[i]]
	return ok || phrase.ReNumTk.MatchString(r.t[i])
}

// article tells whether word i is "un" or "une" used as an article, not as a number.
func (r numberReader) article(i int) bool {
	if r.t[i] != "un" && r.t[i] != "une" || r.partOfNumber(i+1) || r.partOfNumber(i-1) {
		return false
	}
	return i == 0 || !phrase.RegexpMust(`^(piste|numero|base|unite|niveau|cap|indicatif|\w*lt|leader|equipier)$`).MatchString(r.t[i-1])
}

// number reads the number that starts at word i, and returns the word after it.
func (r numberReader) number(i int) (n, next int, ok bool) {
	if r.t[i] == "mille" && (i == 0 || !phrase.ReNumTk.MatchString(r.t[i-1])) {
		n, next = r.plus(1000, i+1)
		return n, next, true
	}
	n, next, ok = r.hundred(i)
	if ok && n > 0 && n < 100 && r.thousands(next) {
		n, next = r.plus(n*1000, next+1)
	}
	return
}

// thousands: « cinq mille pieds » is an altitude; « cinq milles nord », a distance.
func (r numberReader) thousands(i int) bool {
	return i+1 < len(r.t) && r.t[i] == "mille" && !phrase.RegexpMust(`^(nord|sud|est|ouest|en|de|du|dans|nautiques?|a|finale)$`).MatchString(r.t[i+1])
}

// plus adds to n the number under 1000 that starts at word i, if there is one.
func (r numberReader) plus(n, i int) (sum, next int) {
	if x, y, ok := r.hundred(i); ok {
		return n + x, y
	}
	return n, i
}

// hundred reads a number under 1000 that starts at word i.
func (r numberReader) hundred(i int) (n, next int, ok bool) {
	n, next, ok = r.under100(i)
	if ok && r.cent(next) && n > 0 && n < 10 {
		n, next = n*100, next+1
	} else if !ok && r.cent(i) {
		n, next, ok = 100, i+1, true
	} else {
		return
	}
	if x, y, z := r.under100(next); z {
		n, next = n+x, y
	}
	return
}

// under100 reads a number from 0 to 99 starting at i.
func (r numberReader) under100(i int) (n, next int, ok bool) {
	n, ok = r.digit(i)
	if !ok {
		return 0, i, false
	}
	i++
	if x, y := r.digit(i); n == 4 && y && x == 20 {
		n, i = 80, i+1
	}
	if n < 20 || n%10 != 0 {
		if x := r.afterTen(i); n == 10 && x > 0 {
			return 10 + x, i + 1, true
		}
		return n, i, true
	}
	n, next = r.afterTens(n, i)
	return n, next, true
}

// afterTen reads what follows « dix »: 7, 8 or 9, otherwise 0.
func (r numberReader) afterTen(i int) int {
	if x, ok := r.digit(i); ok && x >= 7 && x <= 9 {
		return x
	}
	return 0
}

// afterTens adds to the tens n what follows them: « vingt et un », « soixante dix sept ».
func (r numberReader) afterTens(n, i int) (sum, next int) {
	j := i
	if j < len(r.t) && r.t[j] == "et" {
		j++
	}
	x, ok := r.digit(j)
	if !ok || x <= 0 || j != i && x != 1 && x != 11 {
		return n, i
	}
	if x < 10 {
		return n + x, j + 1
	}
	if x < 17 && (n == 60 || n == 80) {
		if z := r.afterTen(j + 1); x == 10 && z > 0 {
			return n + 10 + z, j + 2
		}
		return n + x, j + 1
	}
	return n, i
}
