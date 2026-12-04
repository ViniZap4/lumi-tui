package ui

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// Inline layout: styled runs → wrapped, styled lines.
//
// A paragraph is a list of runs (text in one style). The wrapper breaks
// only at spaces, so punctuation stays with the word it touches
// (`code`, stays one unit) and a background never ends on a stray cell:
// spaces are drawn only between words, never at a line's end or start.
// A code span keeps its inner spaces unbreakable while it fits the
// measure. A word wider than the measure (a URL, a path, a long code
// span) breaks after a natural separator (/ - _ . ? & = | , : ;) when
// one falls in the second half of the line, else at the cell.
//
// Widths are runewidth's per-rune widths, the same measure the reader's
// cursor uses (dispWidth), so wide CJK and emoji line up.

type prun struct {
	text string
	st   pstyle
	glue bool // spaces inside do not break (code spans)
	br   bool // a line break
}

// scell is one cell of a paragraph: a rune and its style's index in the
// paragraph's style table (8 bytes: a 200 KB note lays out without
// pressure on the collector).
type scell struct {
	r  rune
	st uint16
	w  uint16
}

// pword is a word: cells [a, b) of the line buffer.
type pword struct {
	a, b, w int
	sp      uint16 // style of the space before it
	token   bool   // a renderer placeholder (LUMIIMG…X): never split
}

func runeW(r rune) int {
	if r < 0x80 {
		if r < 0x20 {
			return 0
		}
		return 1
	}
	return runewidth.RuneWidth(r)
}

func strW(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			for _, r := range s[i:] {
				w += runeW(r)
			}
			return w
		}
		if s[i] >= 0x20 {
			w++
		}
	}
	return w
}

// runsWidth is the unwrapped width of runs (the widest logical line).
func runsWidth(runs []prun) int {
	best, cur := 0, 0
	for _, r := range runs {
		if r.br {
			best, cur = max(best, cur), 0
			continue
		}
		cur += strW(r.text)
	}
	return max(best, cur)
}

// longestWord is the widest unbreakable unit of runs.
func longestWord(runs []prun) int {
	best, cur := 0, 0
	for _, r := range runs {
		if r.br {
			best, cur = max(best, cur), 0
			continue
		}
		for _, c := range r.text {
			if (c == ' ' || c == '\t') && !r.glue {
				best, cur = max(best, cur), 0
				continue
			}
			cur += runeW(c)
		}
	}
	return max(best, cur)
}

// wrapper lays out one paragraph.
type wrapper struct {
	styles []pstyle
	sgrs   []string
	cells  []scell
	words  []pword
	out    strings.Builder
	cur    int // style index on the output (-1 none)
	open   bool
}

func (z *wrapper) style(st pstyle) uint16 {
	for i := len(z.styles) - 1; i >= 0; i-- {
		if z.styles[i] == st {
			return uint16(i)
		}
	}
	z.styles = append(z.styles, st)
	z.sgrs = append(z.sgrs, st.sgr())
	return uint16(len(z.styles) - 1)
}

// split fills cells/words for one logical line (no breaks).
func (z *wrapper) split(runs []prun, width int) {
	z.cells, z.words = z.cells[:0], z.words[:0]
	var sp uint16
	haveSp := false
	start, w := 0, 0
	flush := func() {
		if len(z.cells) > start {
			wd := pword{a: start, b: len(z.cells), w: w, sp: sp}
			if len(z.cells)-start >= 7 && z.cells[start].r == 'L' {
				var b strings.Builder
				for _, c := range z.cells[start:min(len(z.cells), start+7)] {
					b.WriteRune(c.r)
				}
				wd.token = b.String() == "LUMIIMG" || b.String() == "LUMITRC"
			}
			z.words = append(z.words, wd)
			haveSp = false
		}
		start, w = len(z.cells), 0
	}
	for _, r := range runs {
		glue := r.glue && strW(r.text) <= width
		st := z.style(r.st)
		for _, c := range r.text {
			if c == '\t' {
				c = ' '
			}
			if c == ' ' && !glue {
				flush()
				if !haveSp {
					sp, haveSp = st, true
				}
				continue
			}
			cw := runeW(c)
			z.cells = append(z.cells, scell{c, st, uint16(cw)})
			w += cw
		}
	}
	flush()
}

// put writes a rune in style index st to the output line.
func (z *wrapper) put(r rune, st int) {
	if st != z.cur {
		if z.open {
			z.out.WriteString("\x1b[0m")
			z.open = false
		}
		if q := z.sgrs[st]; q != "" {
			z.out.WriteString(q)
			z.open = true
		}
		z.cur = st
	}
	z.out.WriteRune(r)
}

func (z *wrapper) endLine() string {
	if z.open {
		z.out.WriteString("\x1b[0m")
	}
	s := z.out.String()
	z.out.Reset()
	z.cur, z.open = -1, false
	return s
}

const breakAfter = "/-_.?&=|,:;#+~\\"

// splitAt picks how many cells of cs fit in avail columns: after a
// separator in the second half when there is one, else all that fit.
func splitAt(cs []scell, avail int) (n, w int) {
	fit, fw := 0, 0
	for fit < len(cs) && fw+int(cs[fit].w) <= avail {
		fw += int(cs[fit].w)
		fit++
	}
	if fit == 0 {
		return 1, int(cs[0].w) // a wide rune in a 1-column gap: overflow by one
	}
	if fit == len(cs) {
		return fit, fw
	}
	bw := fw
	for k := fit; k > 0; k-- {
		if k*2 < fit {
			break
		}
		if strings.ContainsRune(breakAfter, cs[k-1].r) {
			return k, bw
		}
		bw -= int(cs[k-1].w)
	}
	return fit, fw
}

// wrapRuns lays runs out in lines of at most width columns and returns
// the styled lines with their widths.
func wrapRuns(runs []prun, width int) ([]string, []int) {
	width = max(1, width)
	z := &wrapper{cur: -1}
	plain := z.style(pstyle{})
	var lines []string
	var widths []int
	lw := 0
	emit := func() {
		lines = append(lines, z.endLine())
		widths = append(widths, lw)
		lw = 0
	}
	start := 0
	for i := 0; i <= len(runs); i++ {
		if i < len(runs) && !runs[i].br {
			continue
		}
		z.split(runs[start:i], width)
		for _, wd := range z.words {
			gap := 0
			if lw > 0 {
				gap = 1
			}
			switch {
			case lw+gap+wd.w <= width:
			case wd.w <= width || wd.token:
				if lw > 0 {
					emit()
				}
				gap = 0
			default:
				// a word wider than the measure: fill the line, then split
				if lw > 0 && width-lw-1 < max(4, width/3) {
					emit()
					gap = 0
				}
			}
			if gap > 0 {
				sp := int(wd.sp)
				if !z.styles[sp].visibleOnBlank() {
					sp = int(plain)
				}
				z.put(' ', sp)
				lw++
			}
			cs := z.cells[wd.a:wd.b]
			rest := wd.w
			for len(cs) > 0 {
				n, w := len(cs), rest
				if !wd.token && rest > width-lw {
					n, w = splitAt(cs, width-lw)
				}
				for _, c := range cs[:n] {
					z.put(c.r, int(c.st))
				}
				lw += w
				rest -= w
				cs = cs[n:]
				if len(cs) > 0 {
					emit()
				}
			}
		}
		emit()
		start = i + 1
	}
	return lines, widths
}

// --- code cells (prose_blocks.go) ----------------------------------------

type cell struct {
	r  rune
	st pstyle
	w  int
}

// paintCells renders cells, one SGR run per style change.
func paintCells(cs []cell) string {
	var b strings.Builder
	i := 0
	var seg strings.Builder
	for i < len(cs) {
		st := cs[i].st
		seg.Reset()
		j := i
		for j < len(cs) && cs[j].st == st {
			seg.WriteRune(cs[j].r)
			j++
		}
		st.paint(&b, seg.String())
		i = j
	}
	return b.String()
}

func sumW(cs []cell) int {
	w := 0
	for _, c := range cs {
		w += c.w
	}
	return w
}

// padTo right-pads a styled line of width w to n columns (plain spaces,
// or in style st when it shows on a blank).
func padTo(line string, w, n int, st pstyle) string {
	if w >= n {
		return line
	}
	return line + st.render(strings.Repeat(" ", n-w))
}
