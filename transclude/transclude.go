// Package transclude extracts the fragment a heading or block link
// points at (LFM 1.2 §3.16, note transclusion): `![[nota#Título]]`,
// `![[nota#A#B]]`, `![[nota#^id]]`. It is pure: a note body (the
// frontmatter already split off) in, markdown out, no I/O. Every client
// implements the same function against spec/vectors/transclusion.
package transclude

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// SplitTarget cuts a link target into the note part and the subpath
// after the first `#` ("nota#A#B" → "nota", "A#B"; "#^id" → "", "^id").
func SplitTarget(target string) (note, sub string) {
	if i := strings.IndexByte(target, '#'); i >= 0 {
		return strings.TrimSpace(target[:i]), strings.TrimSpace(target[i+1:])
	}
	return strings.TrimSpace(target), ""
}

var (
	reATX      = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	reFence    = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	reBlockID  = regexp.MustCompile(`(?:^|[ \t])\^([A-Za-z0-9-]+)[ \t]*$`)
	reLoneID   = regexp.MustCompile(`^[ \t]*\^([A-Za-z0-9-]+)[ \t]*$`)
	reListItem = regexp.MustCompile(`^([ \t]*)(?:[-*+]|\d{1,9}[.)])(?:[ \t]|$)`)
	reQuote    = regexp.MustCompile(`^ {0,3}>`)
	reTableRow = regexp.MustCompile(`^[ \t]*\|`)
)

// Fragment returns the part of body that sub points at: "" (or only
// `#`s) → the whole body, "^id" → the block ending in ` ^id`, "A" or
// "A#B" → the section of heading A (B searched inside A). Leading blank
// lines and trailing whitespace are dropped; `^id` markers stay (the
// renderer hides them). ok is false when the heading / block does not
// exist.
func Fragment(body, sub string) (string, bool) {
	lines := splitLines(body)
	sp, ok := span(lines, sub)
	if !ok {
		return "", false
	}
	out := append([]string{}, lines[sp.start:sp.end]...)
	if sp.dedent > 0 {
		for i, l := range out {
			out[i] = dedent(l, sp.dedent)
		}
	}
	for len(out) > 0 && blank(out[0]) {
		out = out[1:]
	}
	return strings.TrimRight(strings.Join(out, "\n"), " \t\n"), true
}

// Locate is the 0-based line of body where the heading / block sub
// starts.
func Locate(body, sub string) (int, bool) {
	lines := splitLines(body)
	sp, ok := span(lines, sub)
	if !ok {
		return 0, false
	}
	for sp.start < sp.end-1 && blank(lines[sp.start]) {
		sp.start++
	}
	return sp.start, true
}

func splitLines(body string) []string {
	return strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
}

type fragSpan struct {
	start, end int
	dedent     int // a nested list item's indent, removed from its lines
}

func span(lines []string, sub string) (fragSpan, bool) {
	sub = strings.TrimSpace(sub)
	if strings.Trim(sub, "# \t") == "" {
		return fragSpan{0, len(lines), 0}, true
	}
	sub = strings.TrimLeft(sub, "#")
	if strings.HasPrefix(sub, "^") {
		return blockSpan(lines, sub[1:])
	}
	lo, hi, from := 0, len(lines), 0
	for _, part := range strings.Split(sub, "#") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		h, e, ok := sectionIn(lines, from, hi, part)
		if !ok {
			return fragSpan{}, false
		}
		lo, hi, from = h.Line, e, h.Line+1
	}
	return fragSpan{lo, hi, 0}, true
}

// --- headings ---------------------------------------------------------

// Heading is one ATX heading of a body (setext headings are not section
// boundaries for transclusion).
type Heading struct {
	Line  int
	Level int
	Text  string // as written, closing #s dropped
}

// fenced reports, per line, whether it is inside (or delimits) fenced code.
func fenced(lines []string) []bool {
	out := make([]bool, len(lines))
	marker := ""
	for i, l := range lines {
		if marker != "" {
			out[i] = true
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, marker[:1]) && strings.Trim(t, marker[:1]) == "" && len(t) >= len(marker) {
				marker = ""
			}
			continue
		}
		if m := reFence.FindStringSubmatch(l); m != nil {
			out[i] = true
			marker = m[1]
		}
	}
	return out
}

// Headings lists the ATX headings of body outside fenced code, in order.
func Headings(body string) []Heading { return headings(splitLines(body)) }

func headings(lines []string) []Heading {
	fe := fenced(lines)
	var hs []Heading
	for i, l := range lines {
		if fe[i] {
			continue
		}
		if m := reATX.FindStringSubmatch(l); m != nil {
			hs = append(hs, Heading{Line: i, Level: len(m[1]), Text: strings.TrimSpace(m[2])})
		}
	}
	return hs
}

// sectionIn finds the heading named name among the headings that start
// in [from, hi): exact text, then case/accent-folded, then slug (the
// first match of the first tier that matches wins). Its section runs to
// the next heading of the same or a higher level, or hi.
func sectionIn(lines []string, from, hi int, name string) (Heading, int, bool) {
	var hs []Heading
	for _, h := range headings(lines[:hi]) {
		if h.Line >= from {
			hs = append(hs, h)
		}
	}
	idx := -1
	for pass := 0; pass < 3 && idx < 0; pass++ {
		for k, h := range hs {
			if headingMatches(h.Text, name, pass) {
				idx = k
				break
			}
		}
	}
	if idx < 0 {
		return Heading{}, 0, false
	}
	h := hs[idx]
	end := hi
	for _, n := range hs[idx+1:] {
		if n.Level <= h.Level {
			end = n.Line
			break
		}
	}
	return h, end, true
}

func headingMatches(text, name string, pass int) bool {
	switch pass {
	case 0:
		return text == name
	case 1:
		return Fold(text) == Fold(name)
	default:
		return Slug(text) == name || Slug(Fold(text)) == Fold(name)
	}
}

// Fold lowercases s and drops its combining marks (NFD), so "Ação"
// and "acao" match.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.IsMark(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// Slug is the GitHub-style anchor of a heading: lowercase; every
// character that is not a letter, mark, number, `_`, `-` or space
// dropped; each space becomes `-` (no trimming or collapsing).
func Slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// --- blocks -----------------------------------------------------------

// BlockID returns the `^id` that ends line, if any (the caller skips
// code and headings).
func BlockID(line string) (string, bool) {
	if m := reBlockID.FindStringSubmatch(line); m != nil {
		return m[1], true
	}
	return "", false
}

// StripBlockID removes a trailing ` ^id` marker from line.
func StripBlockID(line string) string {
	if m := reBlockID.FindStringSubmatchIndex(line); m != nil {
		if m[0] == 0 {
			return ""
		}
		return strings.TrimRight(line[:m[0]], " \t")
	}
	return line
}

// IsBlockIDLine reports whether line is only a `^id` marker (the id of
// the block before it: tables, fences, whole lists or quotes).
func IsBlockIDLine(line string) bool { return reLoneID.MatchString(line) }

// IsHeading reports whether line is an ATX heading.
func IsHeading(line string) bool { return reATX.MatchString(line) }

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func blockSpan(lines []string, id string) (fragSpan, bool) {
	fe := fenced(lines)
	for i, l := range lines {
		if fe[i] || IsHeading(l) {
			continue
		}
		m := reBlockID.FindStringSubmatch(l)
		if m == nil || m[1] != id {
			continue
		}
		if reLoneID.MatchString(l) {
			// the id on its own line names the block before it
			j := i - 1
			if j >= 0 && blank(lines[j]) {
				j--
			}
			if j < 0 || blank(lines[j]) {
				continue
			}
			return fragSpan{blockAround(lines, fe, j), j + 1, 0}, true
		}
		return blockAt(lines, fe, i), true
	}
	return fragSpan{}, false
}

// blockAround is the first line of the block whose last line is j: a
// closing fence → its opening fence, else the run of non-blank lines
// (a paragraph, a table, a whole list or quote).
func blockAround(lines []string, fe []bool, j int) int {
	if fe[j] {
		s := j
		for s > 0 && fe[s-1] {
			s--
			if reFence.MatchString(lines[s]) && (s == 0 || !fe[s-1]) {
				break
			}
		}
		return s
	}
	s := j
	for s > 0 && !blank(lines[s-1]) && !fe[s-1] && !IsHeading(lines[s-1]) {
		s--
	}
	return s
}

// blockAt is the block holding line i, which ends in a `^id`: a
// quote/callout run, a table, a list item with its children (dedented
// by its indent) or a paragraph.
func blockAt(lines []string, fe []bool, i int) fragSpan {
	l := lines[i]
	switch {
	case reQuote.MatchString(l):
		s, e := i, i+1
		for s > 0 && reQuote.MatchString(lines[s-1]) {
			s--
		}
		for e < len(lines) && reQuote.MatchString(lines[e]) {
			e++
		}
		return fragSpan{s, e, 0}
	case reTableRow.MatchString(l):
		s, e := i, i+1
		for s > 0 && reTableRow.MatchString(lines[s-1]) {
			s--
		}
		for e < len(lines) && reTableRow.MatchString(lines[e]) {
			e++
		}
		return fragSpan{s, e, 0}
	}
	if s := itemStart(lines, fe, i); s >= 0 {
		ind := indentOf(reListItem.FindStringSubmatch(lines[s])[1])
		e := s + 1
		for e < len(lines) {
			n := lines[e]
			if blank(n) {
				// a blank line continues the item only when more indented
				// content follows
				k := e
				for k < len(lines) && blank(lines[k]) {
					k++
				}
				if k < len(lines) && indentOf(leading(lines[k])) > ind {
					e = k
					continue
				}
				break
			}
			if indentOf(leading(n)) <= ind && (reListItem.MatchString(n) || IsHeading(n) ||
				reQuote.MatchString(n) || reFence.MatchString(n) || reLoneID.MatchString(n)) {
				break
			}
			e++ // a child, or a lazy continuation line
		}
		return fragSpan{s, e, ind}
	}
	// paragraph
	s, e := i, i+1
	for s > 0 && !blank(lines[s-1]) && !fe[s-1] && !IsHeading(lines[s-1]) {
		s--
	}
	for e < len(lines) && !blank(lines[e]) && !fe[e] && !IsHeading(lines[e]) {
		e++
	}
	return fragSpan{s, e, 0}
}

// itemStart is the list item line holding line i, or -1.
func itemStart(lines []string, fe []bool, i int) int {
	for k := i; k >= 0; k-- {
		if fe[k] {
			continue
		}
		if blank(lines[k]) || IsHeading(lines[k]) {
			return -1
		}
		if reListItem.MatchString(lines[k]) {
			return k
		}
	}
	return -1
}

func leading(s string) string { return s[:len(s)-len(strings.TrimLeft(s, " \t"))] }

func indentOf(ws string) int {
	n := 0
	for _, r := range ws {
		if r == '\t' {
			n += 4 - n%4
		} else {
			n++
		}
	}
	return n
}

// dedent removes up to n columns of leading whitespace from l.
func dedent(l string, n int) string {
	col := 0
	for i, r := range l {
		if col >= n || (r != ' ' && r != '\t') {
			return l[i:]
		}
		if r == '\t' {
			col += 4 - col%4
		} else {
			col++
		}
	}
	return ""
}
