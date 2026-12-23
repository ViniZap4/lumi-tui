package feed

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Merge3 merges ours and theirs (both edited from base) when their changed
// regions (common prefix/suffix against base) neither overlap nor touch.
// A region takes whole words, numbers and dates: 1000 made 2000 here and 1005
// there is a conflict, not 2005, which nobody typed.
func Merge3(base, ours, theirs string) (string, bool) {
	if ours == base {
		return theirs, true
	}
	if theirs == base || theirs == ours {
		return ours, true
	}
	oa, ob := changedRange(base, ours)
	ta, tb := changedRange(base, theirs)
	if oa <= tb && ta <= ob {
		return "", false
	}
	oIns := ours[oa : len(ours)-(len(base)-ob)]
	tIns := theirs[ta : len(theirs)-(len(base)-tb)]
	if oa >= tb {
		r := base[:oa] + oIns + base[ob:]
		return r[:ta] + tIns + r[tb:], true
	}
	r := base[:ta] + tIns + base[tb:]
	return r[:oa] + oIns + r[ob:], true
}

// changedRange is [a, b) in base that differs from s, widened over the word
// a change is part of (not over one that only stands beside it).
func changedRange(base, s string) (int, int) {
	a := 0
	for a < len(base) && a < len(s) && base[a] == s[a] {
		a++
	}
	bb, sb := len(base), len(s)
	for bb > a && sb > a && base[bb-1] == s[sb-1] {
		bb--
		sb--
	}
	for a > 0 && (a < len(base) && !utf8.RuneStart(base[a]) || a < len(s) && !utf8.RuneStart(s[a])) {
		a--
	}
	for bb < len(base) && !utf8.RuneStart(base[bb]) {
		bb++
		sb++
	}
	first := func(s string) bool { c, n := utf8.DecodeRuneInString(s); return n > 0 && inWord(c) }
	last := func(s string) bool { c, n := utf8.DecodeLastRuneInString(s); return n > 0 && inWord(c) }
	left, right := first(base[a:]) || first(s[a:]), last(base[:bb]) || last(s[:sb])
	for left && last(base[:a]) {
		_, n := utf8.DecodeLastRuneInString(base[:a])
		a -= n
	}
	for right && first(base[bb:]) {
		_, n := utf8.DecodeRuneInString(base[bb:])
		bb += n
	}
	return a, bb
}

// inWord: letters and digits, and what joins them in amounts, dates, times
// and paths.
func inWord(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsMark(c) || strings.ContainsRune("_.,:/-+%", c)
}
