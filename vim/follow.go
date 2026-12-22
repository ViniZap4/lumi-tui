package vim

import (
	"slices"
	"strings"
)

// Follow says where a position in old is in text, another version of it: on
// the same words, whatever was written or taken away above.
func Follow(old, text string) func(Pos) Pos {
	return follow(splitLines(old), splitLines(text))
}

func follow(old, now [][]rune) func(Pos) Pos {
	top, end := 0, 0 // equal lines on both ends
	for top < len(old) && top < len(now) && slices.Equal(old[top], now[top]) {
		top++
	}
	for end < len(old)-top && end < len(now)-top && slices.Equal(old[len(old)-1-end], now[len(now)-1-end]) {
		end++
	}
	was, is := old[top:len(old)-end], now[top:len(now)-end]
	return func(p Pos) Pos {
		switch {
		case p.Line < top:
			return p
		case p.Line >= top+len(was):
			p.Line += len(is) - len(was)
			return p
		case len(is) == 0: // its line is gone
			return clampPos(now, Pos{Line: top})
		}
		i := p.Line - top
		j := alike(was, is, i)
		return Pos{Line: top + j, Col: followCol(was[i], is[j], p.Col)}
	}
}

// alike is the line of is that was[i] became: the most similar one, the
// nearest of equals.
func alike(was, is [][]rune, i int) int {
	near, blank := i, strings.TrimSpace(string(was[i])) == ""
	if blank { // it looks like any other: count from the last line with text
		q := i - 1
		for q >= 0 && strings.TrimSpace(string(was[q])) == "" {
			q--
		}
		if q >= 0 {
			near = alike(was, is, q) + i - q
		}
	}
	best, dist := -1, 0
	for j, l := range is {
		pre, suf := common(was[i], l)
		if pre+suf == 0 && len(was[i])+len(l) > 0 {
			continue
		}
		d := len(was[i]) + len(l) - 2*(pre+suf)
		if best < 0 || d < dist || d == dist && abs(j-near) < abs(best-near) {
			best, dist = j, d
		}
	}
	if best < 0 {
		return max(0, min(near, len(is)-1))
	}
	return best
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
