package ui

// The Kanban board view (SPEC-PARTE2 §5, TUI): lanes side by side with
// their titles, card counts and WIP limits; cards as blocks with the
// status glyph, a wrapped title (up to three lines) and dim metadata
// chips; the focused lane underlined in heavy rule and the focused card
// marked by a left bar and a wash (reverse video without colour).
// Lanes that do not fit scroll sideways with ‹ › markers; a lane can be
// folded (za). Drawing never reads the disk: the parsed board is cached
// per buffer generation.

import (
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"path"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/theme"
)

const (
	laneMinW       = 24
	laneMaxW       = 40
	laneCollapsedW = 3
	cardTitleLines = 3
)

// boardState is the board view's per-pane state.
type boardState struct {
	start     int             // first lane drawn
	scroll    int             // the focused lane's first content row
	collapsed map[string]bool // folded lanes (view only; za)
	hits      []boardHit      // last frame's mouse targets
	// the cached parse
	board *kanban.Board
	buf   *noteBuffer
	gen   int
	today string
	// drag: a card picked up by the mouse
	drag *boardDrag
	// blocks caches drawn cards by what shapes them (dropped with the
	// parse)
	blocks map[string][]string
	// fl is the lumi-flow layout and its keys' state (board_flow.go)
	fl boardFlowState
}

// boardHit is a mouse target in body coordinates (row 0 = first body
// row under the pane header): a card (vis ≥ 0), a lane header (vis -1)
// or a lane's empty space (vis -2).
type boardHit struct {
	x0, x1, y0, y1 int
	col, vis       int
}

type boardDrag struct{ col, card int }

// board is the parsed buffer, cached per generation (and per day: due
// chips read "hoje").
func (p *notePane) board() *kanban.Board {
	bs := &p.bv
	g, today := p.buf.eng.Gen(), kanban.Today()
	if bs.board != nil && bs.buf == p.buf && bs.gen == g && bs.today == today {
		return bs.board
	}
	bs.board = kanban.Parse(p.buf.eng.Text(), p.buf.meta)
	bs.buf, bs.gen, bs.today = p.buf, g, today
	bs.blocks = nil
	bs.fl.done = false
	return bs.board
}

func (p *notePane) laneCollapsed(b *kanban.Board, c int) bool {
	return c >= 0 && c < len(b.Columns) && p.bv.collapsed[b.Columns[c].Title]
}

// seg is a styled run of a line.
type seg struct {
	s  string
	st lipgloss.Style
}

// renderSegs joins segs into one line of exactly w columns; wash paints
// the selection background across it (reverse video under NO_COLOR).
func renderSegs(segs []seg, w int, wash bool) string {
	t := theme.Current
	var b strings.Builder
	used := 0
	for _, s := range segs {
		if used >= w {
			break
		}
		txt := s.s
		if sw := runewidth.StringWidth(txt); used+sw > w {
			txt = truncate(txt, w-used)
		}
		st := s.st
		if wash {
			st = st.Background(t.SelectedBg).Reverse(mono)
		}
		b.WriteString(st.Render(txt))
		used += runewidth.StringWidth(txt)
	}
	if used < w {
		st := lipgloss.NewStyle()
		if wash {
			st = st.Background(t.SelectedBg).Reverse(mono)
		}
		b.WriteString(st.Render(strings.Repeat(" ", w-used)))
	}
	return b.String()
}

// laneWindow picks the lanes drawn and their widths: folded lanes are
// a narrow strip; the others share the width (24–40 columns each).
// The window keeps the focused lane in view and moves as little as
// possible.
func (p *notePane) laneWindow(b *kanban.Board, avail int) (start, end int, widths []int) {
	n := len(b.Columns)
	want := func(c int, colW int) int {
		if p.laneCollapsed(b, c) {
			return laneCollapsedW
		}
		return colW
	}
	nExp, nCol := 0, 0
	for c := 0; c < n; c++ {
		if p.laneCollapsed(b, c) {
			nCol++
		} else {
			nExp++
		}
	}
	colW := laneMaxW
	if nExp > 0 {
		colW = clamp((avail-(n-1)-nCol*laneCollapsedW)/nExp, laneMinW, laneMaxW)
	}
	fits := func(s, e int) bool {
		tot := 0
		for c := s; c < e; c++ {
			tot += want(c, colW)
		}
		return tot+(e-s-1) <= avail
	}
	start = clamp(p.bv.start, 0, max(0, n-1))
	if p.bcol < start {
		start = p.bcol
	}
	for start < p.bcol && !fits(start, p.bcol+1) {
		start++
	}
	// pull the window left when there is room (after a lane was removed
	// or the pane grew)
	for start > 0 && fits(start-1, n) {
		start--
	}
	end = start + 1
	for end < n && fits(start, end+1) {
		end++
	}
	// share the slack among the expanded lanes drawn
	exp, used := 0, end-start-1
	for c := start; c < end; c++ {
		if p.laneCollapsed(b, c) {
			used += laneCollapsedW
		} else {
			exp++
		}
	}
	if exp > 0 {
		colW = min(laneMaxW, max(colW, (avail-used)/exp))
	}
	for c := start; c < end; c++ {
		widths = append(widths, min(avail, want(c, colW)))
	}
	p.bv.start = start
	return start, end, widths
}

// renderBoard draws the board body (w × h, under the pane header).
func (m Model) renderBoard(p *notePane, w, h int) []string {
	t := theme.Current
	b := p.board()
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	p.bv.hits = p.bv.hits[:0]
	if len(b.Columns) == 0 {
		msg := i18n.T(i18n.BoardEmptyHintRead)
		if p.bedit {
			msg = i18n.T(i18n.BoardEmptyHintEdit)
		}
		out := []string{"", "  " + lipgloss.NewStyle().Bold(true).Render(i18n.T(i18n.BoardEmpty)), "  " + dim.Render(msg)}
		if p.binput != "" {
			out = append(fitBlock(out, w, max(0, h-1)), m.boardFooter(p, b, w, 0, 0))
		}
		return out
	}
	p.bcol = clamp(p.bcol, 0, len(b.Columns)-1)
	if p.bv.fl.panel.open {
		pw := panelWidth(w)
		left := m.renderBoardBody(p, b, max(laneMinW, w-pw-1), h)
		return sideBySide(left, m.renderBoardPanel(p, b, pw, h), max(laneMinW, w-pw-1))
	}
	return m.renderBoardBody(p, b, w, h)
}

// renderBoardBody is the lanes (or the flow's steps) and the footer.
func (m Model) renderBoardBody(p *notePane, b *kanban.Board, w, h int) []string {
	t := theme.Current
	if l := p.flow(b); l != nil && len(l.steps) > 0 {
		return m.renderFlowBoard(p, b, l, w, h)
	}
	bodyH := max(3, h-1)
	avail := max(laneCollapsedW, w-2)
	start, end, widths := p.laneWindow(b, avail)
	var cols [][]string
	x := 1
	for i, c := 0, start; c < end; i, c = i+1, c+1 {
		cw := widths[i]
		if p.laneCollapsed(b, c) {
			cols = append(cols, m.renderLaneFolded(p, b, c, cw, bodyH))
			p.bv.hits = append(p.bv.hits, boardHit{x0: x, x1: x + cw, y0: 0, y1: bodyH, col: c, vis: -1})
		} else {
			cols = append(cols, m.renderLane(p, b, c, x, cw, bodyH))
		}
		x += cw + 1
	}
	sep := lipgloss.NewStyle().Foreground(t.Separator).Render("│")
	arrow := lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	out := make([]string, 0, bodyH+1)
	for r := 0; r < bodyH; r++ {
		var row strings.Builder
		switch {
		case r == 0 && start > 0:
			row.WriteString(arrow.Render("‹"))
		default:
			row.WriteString(" ")
		}
		lineW := 1
		for i, c := range cols {
			if i > 0 {
				row.WriteString(sep)
				lineW++
			}
			row.WriteString(c[r])
			lineW += widths[i]
		}
		if r == 0 && end < len(b.Columns) {
			row.WriteString(strings.Repeat(" ", max(0, w-1-lineW)))
			row.WriteString(arrow.Render("›"))
		}
		out = append(out, row.String())
	}
	out = append(out, m.boardFooter(p, b, w, start, end))
	return out
}

// renderLaneFolded is a folded lane: a narrow strip with the title
// written downwards and the card count.
func (m Model) renderLaneFolded(p *notePane, b *kanban.Board, c, cw, h int) []string {
	t := theme.Current
	col := b.Columns[c]
	st := lipgloss.NewStyle().Foreground(t.TextDim)
	if c == p.bcol {
		st = lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	}
	out := []string{st.Render(padRight(" ▸", cw)), lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", cw))}
	if c == p.bcol {
		out[1] = lipgloss.NewStyle().Foreground(t.Primary).Render(strings.Repeat("━", cw))
	}
	for _, r := range []rune(col.Title) {
		if len(out) >= h-2 {
			break
		}
		out = append(out, st.Render(padRight(" "+string(r), cw)))
	}
	out = append(out, "", st.Render(padRight(fmt.Sprintf(" %d", len(col.Cards)), cw)))
	return fitBlock(out, cw, h)
}

// laneHeader is " Title  2" (or "2/3" with a WIP limit), the count
// right-aligned.
func (m Model) laneHeader(p *notePane, b *kanban.Board, c, cw int) []string {
	t := theme.Current
	col := b.Columns[c]
	focused := c == p.bcol
	ts := lipgloss.NewStyle().Bold(true).Foreground(t.Secondary)
	rule := lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", cw))
	if focused {
		ts = ts.Foreground(t.Primary)
		rule = lipgloss.NewStyle().Foreground(t.Primary).Render(strings.Repeat("━", cw))
	}
	count := fmt.Sprintf("%d", len(col.Cards))
	cs := lipgloss.NewStyle().Foreground(t.TextDim)
	if col.WIP > 0 {
		count = fmt.Sprintf("%d/%d", len(col.Cards), col.WIP)
		switch {
		case len(col.Cards) > col.WIP:
			cs = lipgloss.NewStyle().Foreground(t.Error).Bold(true)
			count += " !"
		case len(col.Cards) == col.WIP:
			cs = lipgloss.NewStyle().Foreground(t.Warning)
		}
	}
	title := col.Title
	if title == "" {
		title = i18n.T(i18n.BoardUntitled)
	}
	if col.Complete {
		title = "✓ " + title
	}
	room := max(1, cw-runewidth.StringWidth(count)-3)
	title = truncate(title, room)
	gap := max(1, cw-1-runewidth.StringWidth(title)-runewidth.StringWidth(count)-1)
	head := " " + ts.Render(title) + strings.Repeat(" ", gap) + cs.Render(count) + " "
	return []string{padVisual(head, cw), rule}
}

var reSubtask = regexp.MustCompile(`^\s*[-*+] \[(.)\]`)

// chipSegs are a card's chips as styled segments (dim, the due date
// red when overdue and amber when close).
func chipSegs(v kanban.CardView, done bool) []seg {
	t := theme.Current
	ascii := asciiOnly()
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var out []seg
	for _, c := range v.Chips {
		st := dim
		label := c.Label
		switch c.Kind {
		case kanban.ChipDue:
			label = pick(ascii, "due ", "◷ ") + label
			switch c.Tone {
			case kanban.ToneOverdue:
				st = lipgloss.NewStyle().Foreground(t.Error)
			case kanban.ToneSoon:
				st = lipgloss.NewStyle().Foreground(t.Warning)
			}
		case kanban.ChipScheduled:
			label = pick(ascii, "sch ", "⇢ ") + label
		case kanban.ChipStart:
			label = pick(ascii, "start ", "▸ ") + label
		case kanban.ChipRemind:
			label = pick(ascii, "! ", "◔ ") + label
		case kanban.ChipRecur:
			label = pick(ascii, "~ ", "↻ ") + label
		case kanban.ChipPriority:
			switch c.Value {
			case "p1":
				st = lipgloss.NewStyle().Foreground(t.Error).Bold(true)
			case "p2":
				st = lipgloss.NewStyle().Foreground(t.Warning)
			default:
				st = lipgloss.NewStyle().Foreground(t.Info)
			}
		case kanban.ChipTag:
			label = "#" + label
			st = lipgloss.NewStyle().Foreground(t.Secondary)
		case kanban.ChipAssignee:
			label = "@" + label
			st = lipgloss.NewStyle().Foreground(t.Accent)
		}
		if done {
			st = dim
		}
		if len(out) > 0 {
			out = append(out, seg{" ", lipgloss.NewStyle()})
		}
		out = append(out, seg{label, st})
	}
	return out
}

func pick(ascii bool, a, u string) string {
	if ascii {
		return a
	}
	return u
}

// wrapSegs breaks chip segments into lines of at most w columns (a chip
// never splits; one wider than w is cut).
func wrapSegs(segs []seg, w, maxLines int) [][]seg {
	var lines [][]seg
	var cur []seg
	cw := 0
	for i := 0; i < len(segs); i++ {
		s := segs[i]
		if s.s == " " {
			continue
		}
		sw := runewidth.StringWidth(s.s)
		gap := 0
		if cw > 0 {
			gap = 1
		}
		if cw > 0 && cw+gap+sw > w {
			lines = append(lines, cur)
			cur, cw, gap = nil, 0, 0
			if len(lines) == maxLines {
				return lines
			}
		}
		if gap == 1 {
			cur = append(cur, seg{" ", lipgloss.NewStyle()})
		}
		cur = append(cur, s)
		cw += gap + sw
	}
	if len(cur) > 0 && len(lines) < maxLines {
		lines = append(lines, cur)
	}
	return lines
}

// cardMarkFor is the card's leading glyph and its style.
func cardMarkFor(b *kanban.Board, cd kanban.Card) (string, lipgloss.Style, bool) {
	t := theme.Current
	mark, mcol, strike := cardMark(cd.Status, cd.Modifier, cd.Done)
	box := "•"
	st := lipgloss.NewStyle().Foreground(t.TextDim)
	if cd.Status != "" && (cd.Modifier != "" || (cd.Status != " " && cd.Status != "x" && cd.Status != "X")) {
		// a status marker shows even when the checkboxes are hidden
		box, st = mark, lipgloss.NewStyle().Foreground(mcol)
	} else if b.ShowCheckboxes {
		box = "☐"
		if cd.Done {
			box = "☑"
		}
		st = lipgloss.NewStyle().Foreground(mcol)
	}
	if asciiOnly() && box == "•" {
		box = "*"
	}
	return box, st, strike || cd.Done
}

// cachedCardBlock is cardBlock memoised per (card text, status, width,
// focus, look): moving the focus redraws two cards, not the board.
func (m Model) cachedCardBlock(p *notePane, b *kanban.Board, cd kanban.Card, cw int, focused bool) []string {
	bs := &p.bv
	key := fmt.Sprintf("%s\x00%s%s%v%v%d%v%s%v%v", cd.Text, cd.Status, cd.Modifier, cd.Done, b.ShowCheckboxes, cw, focused, theme.Current.Name, mono, asciiOnly())
	if l, ok := bs.blocks[key]; ok {
		return l
	}
	if bs.blocks == nil || len(bs.blocks) > 4096 {
		bs.blocks = map[string][]string{}
	}
	l := m.cardBlock(b, cd, cw, focused)
	bs.blocks[key] = l
	return l
}

// cardBlock draws one card at content width cw: the title (wrapped,
// three lines at most), the chips, and a one-line summary of the
// continuation lines (subtasks n/m, else the first line).
func (m Model) cardBlock(b *kanban.Board, cd kanban.Card, cw int, focused bool) []string {
	t := theme.Current
	box, boxSt, finished := cardMarkFor(b, cd)
	gutter := seg{" ", lipgloss.NewStyle()}
	if focused {
		gutter = seg{pick(asciiOnly(), ">", "▌"), lipgloss.NewStyle().Foreground(t.Accent).Bold(true)}
	}
	ts := lipgloss.NewStyle().Foreground(t.Text)
	if finished {
		ts = lipgloss.NewStyle().Foreground(t.TextDim).Strikethrough(true)
	}
	if focused {
		ts = ts.Bold(true)
	}
	title := cardTitleText(m, cd)
	if strings.TrimSpace(title) == "" {
		title = cd.Title
	}
	inner := max(4, cw-2)
	textW := max(2, inner-runewidth.StringWidth(box)-1)
	wrapped := wrapWords(title, textW)
	if len(wrapped) == 0 {
		wrapped = []string{""}
	}
	if len(wrapped) > cardTitleLines {
		rest := strings.Join(wrapped[cardTitleLines-1:], " ")
		wrapped = append(wrapped[:cardTitleLines-1], runewidth.Truncate(rest, textW-1, "")+"…")
	}
	var out []string
	indent := strings.Repeat(" ", runewidth.StringWidth(box)+1)
	for i, l := range wrapped {
		lead := seg{indent, lipgloss.NewStyle()}
		if i == 0 {
			lead = seg{box + " ", boxSt}
		}
		out = append(out, renderSegs([]seg{gutter, {" ", lipgloss.NewStyle()}, lead, {l, ts}}, cw, focused))
	}
	chips := chipSegs(cd.View, finished)
	for _, cl := range wrapSegs(chips, max(2, inner-len(indent)), 2) {
		out = append(out, renderSegs(append([]seg{gutter, {" " + indent, lipgloss.NewStyle()}}, cl...), cw, focused))
	}
	if sum := restSummary(cd.View.Rest); sum != "" {
		out = append(out, renderSegs([]seg{gutter, {" " + indent, lipgloss.NewStyle()}, {sum, lipgloss.NewStyle().Foreground(t.TextDim).Italic(true)}}, cw, focused))
	}
	return out
}

// cardTitleText is the card's title as it reads: tokens out, wikilinks
// as their names, inline markdown through the prose system.
func cardTitleText(m Model, cd kanban.Card) string {
	title := cd.View.Title
	if strings.TrimSpace(title) != "" {
		title = m.prose.inline(reSnipWiki.ReplaceAllStringFunc(title, func(s string) string {
			sm := reSnipWiki.FindStringSubmatch(s)
			if sm[2] != "" {
				return sm[2]
			}
			return strings.TrimSuffix(path.Base(sm[1]), ".md")
		}))
	}
	if strings.TrimSpace(title) == "" {
		title = cd.Title
	}
	return title
}

// restSummary is "☐ 1/3" for subtasks, else the first continuation line
// (list marker dropped), "" with none.
func restSummary(rest []string) string {
	n, done := 0, 0
	first := ""
	for _, l := range rest {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if mm := reSubtask.FindStringSubmatch(l); mm != nil {
			n++
			if mm[1] != " " {
				done++
			}
			continue
		}
		if first == "" {
			first = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "-*+ "))
		}
	}
	if n > 0 {
		return fmt.Sprintf("%s %d/%d", pick(asciiOnly(), "[x]", "☑"), done, n)
	}
	return first
}

// renderLane draws lane c (x is its first screen column, for the mouse
// targets).
func (m Model) renderLane(p *notePane, b *kanban.Board, c, x, cw, h int) []string {
	t := theme.Current
	col := b.Columns[c]
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	head := m.laneHeader(p, b, c, cw)
	p.bv.hits = append(p.bv.hits, boardHit{x0: x, x1: x + cw, y0: 0, y1: 2, col: c, vis: -1})
	vis := visibleCards(b, c, p.bfilter)
	var lines []string
	type span struct{ y0, y1 int }
	var spans []span
	for vi, idx := range vis {
		if vi > 0 {
			lines = append(lines, "")
		}
		y0 := len(lines)
		lines = append(lines, m.cachedCardBlock(p, b, col.Cards[idx], cw, c == p.bcol && vi == p.bcard)...)
		spans = append(spans, span{y0, len(lines)})
	}
	if len(vis) == 0 {
		hint := i18n.T(i18n.BoardLaneEmptyShort)
		switch {
		case p.bfilter != "" && len(col.Cards) > 0:
			hint = i18n.T(i18n.BoardNoMatch, truncate(p.bfilter, cw-12))
		case p.bedit:
			hint = i18n.T(i18n.BoardLaneEmpty)
		}
		lines = append(lines, dim.Render(" "+strings.Repeat(pick(asciiOnly(), "-", "╌"), max(1, cw-2))), dim.Render(truncate("  "+hint, cw)))
	}
	room := max(1, h-2)
	off, lo, hi := 0, 0, room
	if len(lines) > room {
		inner := max(1, room-2)
		scroll := 0
		if c == p.bcol && p.bcard < len(spans) {
			scroll = clamp(p.bv.scroll, 0, len(lines)-inner)
			sp := spans[p.bcard]
			if sp.y0 < scroll {
				scroll = sp.y0
			}
			if sp.y1 > scroll+inner {
				scroll = max(sp.y0, sp.y1-inner)
			}
			p.bv.scroll = scroll
		}
		above, below := 0, 0
		for _, sp := range spans {
			if sp.y1 <= scroll {
				above++
			}
			if sp.y0 >= scroll+inner {
				below++
			}
		}
		pre, post := "", ""
		if scroll > 0 {
			pre = dim.Render(truncate(i18n.T(i18n.BoardAbove, pick(asciiOnly(), "^", "▴"), above), cw))
		}
		if scroll+inner < len(lines) {
			post = dim.Render(truncate(i18n.T(i18n.BoardBelow, pick(asciiOnly(), "v", "▾"), below), cw))
		}
		win := lines[scroll:min(len(lines), scroll+inner)]
		lines = append(append([]string{pre}, win...), post)
		off, lo, hi = 1-scroll, 1, 1+inner
	} else if c == p.bcol {
		p.bv.scroll = 0
	}
	for vi, sp := range spans {
		y0, y1 := clamp(sp.y0+off, lo, hi), clamp(sp.y1+off, lo, hi)
		if y1 > y0 {
			p.bv.hits = append(p.bv.hits, boardHit{x0: x, x1: x + cw, y0: y0 + 2, y1: y1 + 2, col: c, vis: vi})
		}
	}
	p.bv.hits = append(p.bv.hits, boardHit{x0: x, x1: x + cw, y0: 2, y1: h, col: c, vis: -2})
	return fitBlock(append(head, lines...), cw, h)
}

// boardFooter is the line under the lanes: the prompt, the delete
// confirmation or the filter, else the mode hint; the position on the
// right.
func (m Model) boardFooter(p *notePane, b *kanban.Board, w, start, end int) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	left := ""
	switch {
	case p.binput != "":
		label := i18n.T(map[string]i18n.Key{"card": i18n.BoardInNewCard, "cardafter": i18n.BoardInNewCard, "cardbefore": i18n.BoardInNewCard, "edit": i18n.BoardInEdit, "column": i18n.BoardInNewLane, "rename": i18n.BoardInRenameLane, "filter": i18n.BoardInFilter}[p.binput])
		left = lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(" "+label+" › ") + p.bvalue + lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
		return padVisual(left, w)
	case p.bconfirm:
		left = lipgloss.NewStyle().Foreground(t.Warning).Bold(true).Render(i18n.T(i18n.BoardConfirmDelete))
	case p.bv.fl.confirm != nil:
		c := p.bv.fl.confirm
		if c.lane < len(b.Columns) && c.to < len(b.Columns) {
			left = lipgloss.NewStyle().Foreground(t.Warning).Bold(true).Render(" " + i18n.T(i18n.QvConfirmMove, b.Columns[c.lane].Title, b.Columns[c.to].Title))
		}
	case p.bfilter != "":
		left = lipgloss.NewStyle().Foreground(t.Accent).Render(i18n.T(i18n.BoardFilterOn, p.bfilter))
	case p.bv.drag != nil:
		left = lipgloss.NewStyle().Foreground(t.Accent).Render(i18n.T(i18n.BoardDropHint))
	case !p.bedit:
		left = dim.Render(i18n.T(i18n.BoardFootRead))
	default:
		left = dim.Render(i18n.T(i18n.BoardFootEdit))
	}
	var right []string
	if len(b.Columns) > 0 && p.bcol < len(b.Columns) {
		vis := visibleCards(b, p.bcol, p.bfilter)
		if len(vis) > 0 {
			right = append(right, fmt.Sprintf("%d/%d", min(p.bcard+1, len(vis)), len(vis)))
		}
		total := len(b.Columns)
		if l := p.flow(b); l != nil {
			total = len(l.steps)
		}
		if end-start < total {
			right = append(right, i18n.T(i18n.BoardLanesOf, start+1, end, total))
		}
	}
	if b.Archived > 0 {
		right = append(right, i18n.T(i18n.BoardArchived, b.Archived))
	}
	if warn := p.flowWarn(b); warn != "" {
		left = toned("warning", " "+pick(asciiOnly(), "!", "⚠")+" "+warn) + " " + left
	}
	r := dim.Render(strings.Join(right, " · ") + " ")
	gap := w - lipgloss.Width(left) - lipgloss.Width(r)
	if gap < 1 {
		return padVisual(left, w)
	}
	return left + strings.Repeat(" ", gap) + r
}
