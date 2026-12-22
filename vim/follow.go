package vim

import (
	"regexp"
	"slices"
	"strings"
)

// Follow says where a position in old is in text, another version of it: on
// the same words, whatever was written or taken away above. sure is false when
// that is a guess: its line is gone, or several could be it.
func Follow(old, text string) func(Pos) (at Pos, sure bool) {
	return follow(splitLines(old), splitLines(text))
}

func follow(old, now [][]rune) func(Pos) (Pos, bool) {
	top, end := 0, 0 // equal lines on both ends
	for top < len(old) && top < len(now) && slices.Equal(old[top], now[top]) {
		top++
	}
	for end < len(old)-top && end < len(now)-top && slices.Equal(old[len(old)-1-end], now[len(now)-1-end]) {
		end++
	}
	c := changed{old[top : len(old)-end], now[top : len(now)-end], map[int]became{}}
	return func(p Pos) (Pos, bool) {
		switch {
		case p.Line < top:
			return p, true
		case p.Line >= top+len(c.was):
			p.Line += len(c.is) - len(c.was)
			return p, true
		case len(c.is) == 0: // its line is gone
			return clampPos(now, Pos{Line: top}), false
		}
		i := p.Line - top
		b := c.line(i)
		return Pos{Line: top + b.line, Col: followCol(c.was[i], c.is[b.line], p.Col)}, b.sure
	}
}

// changed is the block of lines that differs.
type changed struct {
	was, is [][]rune
	known   map[int]became
}

type became struct {
	line int
	sure bool
}

// line is the line of is that was[i] became: the most similar one, the nearest
// of equals.
func (c changed) line(i int) became {
	if b, ok := c.known[i]; ok {
		return b
	}
	b := c.find(i)
	c.known[i] = b
	return b
}

func (c changed) find(i int) became {
	l, near := c.was[i], i
	if blank(l) { // it looks like any other: count from the last line with text
		q := i - 1
		for q >= 0 && blank(c.was[q]) {
			q--
		}
		if q >= 0 {
			near = c.line(q).line + i - q
		}
	}
	best, dist, equals := -1, 0, 0
	for j, to := range c.is {
		if best >= 0 && (abs(len(l)-len(to)) > dist || dist == 0 && !slices.Equal(l, to)) {
			continue
		}
		d, like := distance(l, to)
		switch {
		case !like:
		case best < 0 || d < dist:
			best, dist, equals = j, d, 1
		case d == dist:
			equals++
			if abs(j-near) < abs(best-near) {
				best = j
			}
		}
	}
	if best < 0 {
		return became{line: max(0, min(near, len(c.is)-1))}
	}
	sure := equals == 1 && halfShared(l, c.is[best])
	for k := 0; sure && k < len(c.was); k++ { // or another line became it
		if k != i && abs(len(c.was[k])-len(c.is[best])) <= dist && (dist > 0 || slices.Equal(c.was[k], c.is[best])) {
			d, like := distance(c.was[k], c.is[best])
			sure = !like || d > dist
		}
	}
	return became{best, sure}
}

func blank(l []rune) bool { return strings.TrimSpace(string(l)) == "" }

// distance is how much a and b differ, by what is not in their common start or
// end. like: they have something in common.
func distance(a, b []rune) (d int, like bool) {
	pre, suf := common(a, b)
	return len(a) + len(b) - 2*(pre+suf), pre+suf > 0 || len(a)+len(b) == 0
}

var reMarker = regexp.MustCompile(`^\s*(?:>\s*)*(?:#{1,6}(?:\s+|$)|(?:[-*+]|\d+[.)])(?:\s+|$)(?:\[[^\]]{1,2}\](?:\s+|$))?)?`)

// halfShared: a and b have at least half of the longer one in common, the
// markers of lists, tasks, quotes and headings apart (every task has those).
func halfShared(a, b []rune) bool {
	words := func(l []rune) []rune {
		s := string(l)
		return []rune(strings.TrimRight(s[len(reMarker.FindString(s)):], " \t\r"))
	}
	a, b = words(a), words(b)
	pre, suf := common(a, b)
	n := max(len(a), len(b))
	return n > 0 && 2*(pre+suf) >= n
}

func followCol(was, is []rune, col int) int {
	pre, suf := common(was, is)
	switch {
	case suf > 0 && col >= len(was)-suf:
		return col + len(is) - len(was)
	case col <= pre:
		return col
	}
	return min(col, len(is)-suf)
}

// common is the length of the start and of the end that a and b share.
func common(a, b []rune) (pre, suf int) {
	n := min(len(a), len(b))
	for pre < n && a[pre] == b[pre] {
		pre++
	}
	for suf < n-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	return pre, suf
}

func abs(n int) int { return max(n, -n) }
