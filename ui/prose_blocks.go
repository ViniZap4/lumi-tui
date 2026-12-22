package ui

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
	extast "github.com/yuin/goldmark/extension/ast"
)

// --- code blocks -------------------------------------------------------------

// highlight splits code into lines of cells, coloured by chroma when the
// output has colours and the language is known.
func (r *mdr) highlight(code, lang string, base pstyle) [][]cell {
	code = strings.ReplaceAll(code, "\t", "    ")
	var toks []chroma.Token
	if lang != "" && r.pal.colours {
		if lx := lexers.Get(lang); lx != nil {
			if it, err := chroma.Coalesce(lx).Tokenise(nil, code); err == nil {
				toks = it.Tokens()
			}
		}
	}
	if toks == nil {
		toks = []chroma.Token{{Type: chroma.Text, Value: code}}
	}
	var sty *chroma.Style
	if len(toks) > 1 {
		sty = chromastyles.Get(chromaStyleFor(r.pal.theme))
	}
	lines := [][]cell{nil}
	for _, tk := range toks {
		st := base
		if sty != nil && !plainToken(tk.Type) {
			e := sty.Get(tk.Type)
			if e.Colour.IsSet() {
				st.fg = lipgloss.Color(e.Colour.String())
			}
			st.bold = st.bold || e.Bold == chroma.Yes
			st.italic = st.italic || e.Italic == chroma.Yes
		}
		for i, part := range strings.Split(tk.Value, "\n") {
			if i > 0 {
				lines = append(lines, nil)
			}
			for _, c := range part {
				if c == '\r' {
					continue
				}
				lines[len(lines)-1] = append(lines[len(lines)-1], cell{c, st, runeW(c)})
			}
		}
	}
	for len(lines) > 1 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// plainToken: text, whitespace, punctuation and plain names keep the
// terminal's own foreground (chroma's text colour is tuned for its own
// background, and maps to a loud colour on 16-colour terminals).
func plainToken(t chroma.TokenType) bool {
	switch t {
	case chroma.Text, chroma.TextWhitespace, chroma.Punctuation, chroma.Name, chroma.NameOther:
		return true
	}
	return false
}

// codeBlock draws a fenced/indented code block across the measure: a
// tinted box (256 colours and up) or a gutter, the language on the
// first row's right, long lines wrapped with a continuation mark.
func (r *mdr) codeBlock(code, lang string, width int) []string {
	p := r.pal
	box := p.codeBlock
	base := pstyle{fg: p.theme.Text, bg: box.bg}
	if box.bg != "" {
		base.fg = p.theme.Ink // on the box, not on the terminal's background
	}
	src := r.highlight(code, lang, base)
	inner := width - 2
	var lead, cont string
	if p.bgBlocks {
		lead = box.render(" ")
		cont = pstyle{fg: p.theme.TextDim, bg: box.bg}.render(r.gl.codeCont)
	} else {
		lead = p.codeGutter.render(r.gl.codeBar) + " "
		cont = p.codeGutter.render(r.gl.codeContBar) + " "
	}
	label := ""
	labelW := 0
	if lang != "" {
		label = lang
		labelW = strW(label)
	}
	var out []string
	emit := func(prefix string, cs []cell, labelHere bool) {
		w := sumW(cs)
		line := prefix + paintCells(cs)
		if labelHere {
			gap := inner - w - labelW
			ls := p.codeLabel
			ls.bg = box.bg
			line += box.render(strings.Repeat(" ", max(1, gap))) + ls.render(label)
			w += max(1, gap) + labelW
		}
		if p.bgBlocks {
			line = padTo(line, w, inner, box) + box.render(" ")
		}
		out = append(out, line)
	}
	for i, cs := range src {
		labelHere := false
		if i == 0 && label != "" {
			if sumW(cs)+1+labelW <= inner {
				labelHere = true
			} else {
				emit(lead, nil, true)
			}
		}
		prefix := lead
		for {
			if sumW(cs) <= inner {
				emit(prefix, cs, labelHere)
				break
			}
			n, w := 0, 0
			for n < len(cs) && w+cs[n].w <= inner {
				w += cs[n].w
				n++
			}
			// break after a space or separator in the last third
			for k, kw := n, w; k > n*2/3; k-- {
				if c := cs[k-1].r; c == ' ' || strings.ContainsRune(breakAfter, c) {
					n, w = k, kw
					break
				}
				kw -= cs[k-1].w
			}
			n = max(1, n)
			emit(prefix, cs[:n], false)
			cs = cs[n:]
			for len(cs) > 1 && cs[0].r == ' ' {
				cs = cs[1:] // the continuation starts at its text
			}
			prefix = cont
			labelHere = false
		}
	}
	if len(out) == 0 {
		emit(lead, nil, label != "")
	}
	return out
}

// --- tables ------------------------------------------------------------------

type tcell struct {
	runs  []prun
	align extast.Alignment
}

func (r *mdr) table(n *extast.Table, width int, base pstyle) []string {
	var rows [][]tcell
	head := 0
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []tcell
		hdr := false
		if _, ok := row.(*extast.TableHeader); ok {
			hdr = true
		}
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			st := base
			if hdr {
				st = st.merge(r.pal.tableHead)
			}
			tc := tcell{runs: r.inlines(c, st, nil)}
			if cc, ok := c.(*extast.TableCell); ok {
				tc.align = cc.Alignment
			}
			cells = append(cells, tc)
		}
		if hdr {
			head++
		}
		rows = append(rows, cells)
	}
	ncol := 0
	for _, rw := range rows {
		ncol = max(ncol, len(rw))
	}
	if ncol == 0 {
		return nil
	}
	sepW := 3 // " │ "
	avail := max(ncol, width-sepW*(ncol-1))
	nat := make([]int, ncol)
	minW := make([]int, ncol)
	for _, rw := range rows {
		for i, c := range rw {
			nat[i] = max(nat[i], runsWidth(c.runs))
			minW[i] = max(minW[i], longestWord(c.runs))
		}
	}
	cols := tableColumns(nat, minW, avail)
	g := r.gl
	sep := r.pal.tableRule.render(" " + g.tblV + " ")
	var out []string
	for ri, rw := range rows {
		cellLines := make([][]string, ncol)
		cellWs := make([][]int, ncol)
		h := 1
		for i := 0; i < ncol; i++ {
			if i < len(rw) && len(rw[i].runs) > 0 {
				cellLines[i], cellWs[i] = wrapRuns(rw[i].runs, cols[i])
			}
			h = max(h, len(cellLines[i]))
		}
		for li := 0; li < h; li++ {
			var b strings.Builder
			for i := 0; i < ncol; i++ {
				if i > 0 {
					b.WriteString(sep)
				}
				text, w := "", 0
				if li < len(cellLines[i]) {
					text, w = cellLines[i][li], cellWs[i][li]
				}
				al := extast.AlignNone
				if i < len(rw) {
					al = rw[i].align
				} else if i < len(n.Alignments) {
					al = n.Alignments[i]
				}
				free := max(0, cols[i]-w)
				left := 0
				switch al {
				case extast.AlignRight:
					left = free
				case extast.AlignCenter:
					left = free / 2
				}
				b.WriteString(strings.Repeat(" ", left))
				b.WriteString(text)
				if i < ncol-1 {
					b.WriteString(strings.Repeat(" ", free-left))
				}
			}
			out = append(out, strings.TrimRight(b.String(), " "))
		}
		if ri == head-1 {
			var b strings.Builder
			for i := 0; i < ncol; i++ {
				if i > 0 {
					b.WriteString(g.tblH + g.tblX + g.tblH)
				}
				b.WriteString(strings.Repeat(g.tblH, cols[i]))
			}
			out = append(out, r.pal.tableRule.render(b.String()))
		}
	}
	return out
}

// tableColumns sizes columns to their content within avail columns: the
// natural widths when they fit; else every column gets its longest word
// (so words do not break) and the room left goes to the columns with
// the most text left to wrap; when even the words do not fit, the
// widest column gives way first.
func tableColumns(nat, minW []int, avail int) []int {
	n := len(nat)
	cols := make([]int, n)
	total := 0
	for i := range cols {
		cols[i] = max(1, nat[i])
		total += cols[i]
	}
	if total <= avail {
		return cols
	}
	base, sum := make([]int, n), 0
	for i := range base {
		base[i] = max(1, min(nat[i], minW[i]))
		sum += base[i]
	}
	if sum <= avail {
		extra, want := avail-sum, 0
		for i := range base {
			want += nat[i] - base[i]
		}
		given := 0
		for i := range cols {
			cols[i] = base[i]
			if want > 0 {
				add := (nat[i] - base[i]) * extra / want
				cols[i] += add
				given += add
			}
		}
		// rounding leftovers, one column at a time
		for i := 0; given < extra && i < 4*n; i++ {
			if k := i % n; cols[k] < nat[k] {
				cols[k]++
				given++
			}
		}
		return cols
	}
	copy(cols, base)
	for total = sum; total > avail; total-- {
		wi := 0
		for i := range cols {
			if cols[i] > cols[wi] {
				wi = i
			}
		}
		if cols[wi] <= 1 {
			break
		}
		cols[wi]--
	}
	return cols
}
