package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/ViniZap4/lumi-spec/go/projnav"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// p2StatusGlyph is the status mark of a category.
func p2StatusGlyph(cat string) string {
	if asciiOnly() {
		return map[string]string{"backlog": "o", "todo": "o", "active": "~", "done": "x", "canceled": "-"}[cat] + " "
	}
	g, ok := map[string]string{"backlog": "○", "todo": "○", "active": "◐", "done": "●", "canceled": "✕"}[cat]
	if !ok {
		g = "○"
	}
	return g + " "
}

// typeMark is the type's icon (2 cells) when icons are explicit, else
// nothing: the type name column already says it.
func (v *p2View) typeMark(t string) string {
	if iconsExplicit() {
		return iconCells(v.typeStyle(t).Icon)
	}
	return ""
}

// typeCell is the Lista/Árvore type column of t (icon + name, 8 cells).
func (v *p2View) typeCell(t string) string {
	return v.typeMark(t) + padRight(truncate(t, 8), 8)
}

// toneTypeCell colours the type column of a plain row in the type's tone
// (SPEC-CORES-TIPOS §5.3): the icon and the type name, never the title.
func (v *p2View) toneTypeCell(line, t string) string {
	if t == "" {
		return line
	}
	cell := v.typeCell(t)
	i := strings.LastIndex(line, cell)
	if i < 0 {
		return line
	}
	return line[:i] + toned(v.typeStyle(t).Tone, cell) + line[i+len(cell):]
}

// toneTypeMark colours the type icon of a board card's second line.
func (v *p2View) toneTypeMark(line, t string) string {
	mark := v.typeMark(t)
	if mark == "" {
		return line
	}
	i := strings.Index(line, mark)
	if i < 0 {
		return line
	}
	return line[:i] + toned(v.typeStyle(t).Tone, mark) + line[i+len(mark):]
}

// p2Narrow is the pane width under which the six view labels collapse
// into one menu chip (SPEC-NAVEGACAO-PROJETOS §2: TUI < 100 columns).
const p2Narrow = 100

// renderP2Bar is the view bar (§1; never focusable): the project name,
// the six views with their digits (one "▾ Quadro" chip when narrow), one
// quiet count and + Nova.
func (m Model) renderP2Bar(v *p2View, shown []p2Row, w int) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	on := lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true)
	name := v.title
	if v.overview {
		name = i18n.T(i18n.PnavViewOverview)
	}
	left := lipgloss.NewStyle().Bold(true).Foreground(t.Primary).Render(" " + name)
	cur := v.viewID()
	if w < p2Narrow {
		left += "  " + on.Render(" ▾ "+p2ViewLabel(cur)+" ")
	} else {
		left += " "
		for i, id := range projnav.Views {
			label := fmt.Sprintf(" %d %s ", i+1, p2ViewLabel(id))
			if id == cur {
				left += on.Render(label)
			} else {
				left += dim.Render(label)
			}
		}
	}
	right := dim.Render(i18n.T(i18n.PnavNew) + " ")
	if v.loaded {
		n := countOpen(shown)
		right = dim.Render(i18n.N(i18n.P2Count, n, n)+"  ") + right
	}
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return truncateToVisualWidth(left, w)
	}
	return left + strings.Repeat(" ", gap) + right
}

// renderP2Filter is the filter line (§1): one quiet "/ filtrar" while the
// filter, lens and grouping are at their defaults, else the filter text,
// the lens and grouping chips and the hit count.
func (m Model) renderP2Filter(v *p2View, shown []p2Row, w int) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	chip := lipgloss.NewStyle().Foreground(t.Accent)
	line := ""
	if v.query == "" && v.lens == "open" && v.group == p2ByStatus {
		line = dim.Render(" " + i18n.T(i18n.PnavFilterHint))
	} else {
		line = dim.Render(" /")
		if v.query != "" {
			line += " " + lipgloss.NewStyle().Foreground(t.Text).Render(v.query)
		}
		if v.lens != "open" {
			line += "  " + chip.Render(i18n.T(i18n.PnavLensChip, v.lens))
		}
		if v.group != p2ByStatus {
			line += "  " + chip.Render(i18n.T(i18n.PnavGroupChip, v.groupName()))
		}
		if v.loaded {
			n := 0
			for _, r := range shown {
				if !r.Ghost {
					n++
				}
			}
			line += dim.Render("  " + i18n.N(i18n.PnavHits, n, n))
		}
		if v.tab == p2TabReports && v.query != "" {
			line += dim.Render("  " + i18n.T(i18n.PnavFilterNoRep))
		}
	}
	if v.visual {
		line += dim.Render("  " + i18n.T(i18n.P2Visual))
	}
	return truncateToVisualWidth(line, w)
}

// renderP2Soon is the calm body of a view not built yet (§2): one line,
// centred, ink3; never a toast.
func renderP2Soon(id projnav.View, w, h int) []string {
	msg := i18n.T(i18n.PnavSoon, p2ViewLabel(id))
	out := make([]string, max(1, h))
	pad := max(0, (w-lipgloss.Width(msg))/2)
	out[max(0, h/2-1)] = lipgloss.NewStyle().Foreground(theme.Current.TextDim).Render(strings.Repeat(" ", pad) + msg)
	return out
}

// renderP2 paints the screen in w×h: the view bar, the filter line, the
// body (with the panel docked inside this pane, §3.2).
func (m Model) renderP2(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	shown := v.shown() // once per frame
	lines := []string{m.renderP2Bar(v, shown, w), m.renderP2Filter(v, shown, w)}
	body := max(1, h-len(lines))
	switch {
	case v.soon():
		lines = append(lines, renderP2Soon(v.viewID(), w, body)...)
	case v.err != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Warning).Render(" "+truncate(v.err, w-2)))
	case !v.loaded:
		lines = append(lines, dim.Render(" "+i18n.T(i18n.P2Loading)))
	case v.tab == p2TabRoadmap:
		lines = append(lines, m.renderP2Roadmap(v, w, body)...)
	case v.panel.open && v.panel.zoom && v.panel.focus:
		// Ctrl-w z: the panel fills the pane's body
		lines = append(lines, m.renderP2Panel(v, w, body)...)
	default:
		lines = append(lines, m.renderP2Body(v, w, body)...)
	}
	return fitBlock(lines, w, h)
}

// renderP2Body is the issue view with the panel docked in it (§4): in
// every issue view (Quadro, Lista, Árvore) the panel makes room beside
// the body (LUMI-250 generalised), on its docked side; a pane under 100
// columns gets it as a bottom region instead.
func (m Model) renderP2Body(v *p2View, w, body int) []string {
	view := func(bw, bh int) []string {
		if v.display == p2Board {
			return m.renderP2Board(v, bw, bh)
		}
		return m.renderP2Rows(v, bw, bh)
	}
	if !v.panel.open {
		return view(w, body)
	}
	switch dock := v.dockAt(w); dock {
	case "bottom":
		ph := min(max(8, body/2), body-3)
		if ph < 3 {
			ph = max(1, body/2)
		}
		main := fitBlock(view(w, body-ph), w, body-ph)
		return append(main, m.renderP2Panel(v, w, ph)...)
	default:
		pw := panelWidth(w)
		bw := max(20, w-pw-1)
		panel := m.renderP2Panel(v, w-bw-1, body)
		main := fitBlock(view(bw, body), bw, body)
		if dock == "left" {
			return sideBySide(panel, main, w-bw-1)
		}
		return sideBySide(main, panel, bw)
	}
}

func countOpen(rows []p2Row) int {
	n := 0
	for _, r := range rows {
		if !r.Ghost && r.Category != "done" && r.Category != "canceled" {
			n++
		}
	}
	return n
}

func numStr(f float64) string {
	if f == float64(int64(f)) {
		return fmt.Sprintf("%d", int64(f))
	}
	return fmt.Sprintf("%.1f", f)
}

// p2RowText is one issue as a list / tree row: status mark, key, title,
// type, projects, priority and estimate, trimmed to w cells.
func (v *p2View) rowText(r p2Row, w int, indent int) string {
	mark := p2StatusGlyph(r.Category)
	key := r.Key
	if key == "" {
		key = "—"
	}
	pad := strings.Repeat("  ", indent)
	var tail []string
	if r.Type != "" {
		tail = append(tail, v.typeCell(r.Type))
	}
	if len(r.Projects) > 0 {
		var ps []string
		for _, p := range r.Projects {
			ps = append(ps, linkLabel(p))
		}
		tail = append(tail, truncate(strings.Join(ps, " "), 14))
	}
	if r.Priority != "" {
		tail = append(tail, r.Priority)
	}
	if r.Est != nil {
		tail = append(tail, numStr(*r.Est))
	}
	if r.Rollup != nil {
		tail = append(tail, fmt.Sprintf("%d/%d", r.Rollup.Done, r.Rollup.Leaves))
	}
	flags := ""
	if r.Incomplete || r.Broken {
		flags = " ·"
	}
	right := strings.Join(tail, "  ")
	left := mark + padRight(key, 9) + " " + pad + r.Title + flags
	rw := lipgloss.Width(right)
	if rw > 0 && w > 48 {
		avail := w - rw - 2
		if lipgloss.Width(left) > avail {
			left = truncate(left, avail)
		}
		return padRight(left, avail) + "  " + right
	}
	return truncate(left, w)
}

// renderP2Rows paints the list and the tree.
func (m Model) renderP2Rows(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	l := v.layout()
	rows := v.shown()
	if len(l.lines) == 0 {
		return []string{dim.Render(" " + i18n.T(i18n.P2Empty))}
	}
	var out []string
	cursorLine := 0
	sel := map[string]bool{}
	for _, r := range v.selection() {
		sel[r.Path] = true
	}
	for _, ln := range l.lines {
		if ln.row < 0 {
			head := ln.header
			if ln.folded {
				head = "▸ " + head // §7: a folded group, l opens it
			}
			if ln.gkey != "" && ln.gkey == v.focus {
				cursorLine = len(out)
				out = append(out, lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(padRight(" > "+truncate(head, w-4), w-1)))
				continue
			}
			out = append(out, lipgloss.NewStyle().Foreground(t.Secondary).Bold(true).Render(" "+truncate(head, w-2)))
			continue
		}
		r := rows[ln.row]
		indent := 0
		if v.display == p2Tree {
			indent = r.Depth
		}
		text := v.rowText(r, w-4, indent)
		tag := v.hintTag(ln.row)
		prefix := "  "
		if tag != "" {
			prefix = tag
		}
		if ln.shared {
			text += " ⧉"
		}
		line := " " + prefix + text
		isCur := r.Path == v.focus && !r.Ghost
		switch {
		case isCur:
			cursorLine = len(out)
			line = lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(padRight(" > "+text, w-1))
			if tag != "" {
				line = " " + tag + lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(padRight(text, w-4))
			}
		case v.visual && sel[r.Path]:
			line = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Render(padRight(line, w-1))
		case r.Ghost:
			line = dim.Render(truncate(line, w-1))
		case r.Category == "done" || r.Category == "canceled":
			line = dim.Render(truncate(line, w-1))
		default:
			line = v.toneTypeCell(line, r.Type)
		}
		out = append(out, line)
	}
	return scrollTo(out, cursorLine, h)
}

// renderP2Board paints the flow Quadro (SPEC-QUADRO-VIVO §3): one column
// per step, a stacked step's stages separated by a rule `├─ Reprovado ─`
// (a `↓` beside the lower header when a branch arrow enters it), an empty
// stage as a "vazio" slot, cards of two lines (three with chips), each
// column windowed around its cursor stop, the columns windowed sideways,
// and one dim line per return arrow under the board.
func (m Model) renderP2Board(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	l := v.layout()
	rows := v.shown()
	if len(l.cols) == 0 {
		return []string{dim.Render(" " + i18n.T(i18n.P2Empty))}
	}
	// the return arrows, one line each (focus emphasis: the ones leaving
	// the focused card's stage are bright)
	var arrows []ops.FlowArrow
	branchInto := map[string]bool{}
	for _, a := range ops.FlowArrows(v.statuses) {
		if a.Kind == "return" {
			arrows = append(arrows, a)
		} else {
			branchInto[a.To] = true
		}
	}
	focusStage := ""
	if r, ok := v.cur(); ok {
		focusStage = r.Status
	}
	var foot []string
	for _, a := range arrows {
		s := i18n.T(i18n.QvReturnArrow, returnGlyph(), v.statusName(a.From), v.statusName(a.To))
		if a.From == focusStage {
			foot = append(foot, toned("warning", " "+s))
		} else {
			foot = append(foot, dim.Render(" "+s))
		}
	}
	if len(foot) > max(0, h-6) {
		foot = foot[:max(0, h-6)]
	}
	bh := max(3, h-len(foot))
	const minW = 22
	fc, fi := v.boardPos(l)
	n := len(l.cols)
	fit := max(1, w/minW)
	first := 0
	if fc >= 0 && n > fit {
		first = clamp(fc-fit/2, 0, n-fit)
	}
	last := min(n, first+fit)
	cols := l.cols[first:last]
	cw := (w - (len(cols) - 1)) / len(cols)
	var colLines [][]string
	for ci, c := range cols {
		abs := first + ci
		colLines = append(colLines, v.renderFlowColumn(c, abs == fc, fi, abs, cw, bh, branchInto, rows))
	}
	out := make([]string, 0, h)
	for y := 0; y < bh; y++ {
		var parts []string
		for ci := range cols {
			s := strings.Repeat(" ", cw)
			if y < len(colLines[ci]) {
				s = colLines[ci][y]
			}
			parts = append(parts, s)
		}
		out = append(out, strings.Join(parts, dim.Render("│")))
	}
	return append(out, foot...)
}

// p2Item is one drawn piece of a column: a stage header, a card, an
// empty slot; stop is its cursor stop index (-1 for headers).
type p2Item struct {
	lines []string
	stop  int
	head  string // the plain header text of the item's stage
	tone  string
}

// renderFlowColumn draws one step in cw×h.
func (v *p2View) renderFlowColumn(c p2Col, focused bool, fstop, abs, cw, h int, branchInto map[string]bool, rows []p2Row) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var items []p2Item
	stop := 0
	for si, st := range c.stages {
		icon := strings.TrimSpace(p2StatusGlyph(st.cat))
		head := icon + " " + st.name + " (" + itoa(len(st.rows)) + ")"
		if si > 0 {
			arrow := ""
			if branchInto[st.id] {
				arrow = " ↓"
				if asciiOnly() {
					arrow = " v"
				}
			}
			rule := "├─ "
			if asciiOnly() {
				rule = "+- "
			}
			head = rule + head + arrow + " " + strings.Repeat("─", max(0, cw))
		}
		hs := toneStyle(st.tone).Bold(true)
		if focused && hasStage(c, fstop, st.id) {
			hs = hs.Underline(true)
		}
		plain := icon + " " + st.name + " (" + itoa(len(st.rows)) + ")"
		items = append(items, p2Item{lines: []string{hs.Render(padRight(truncate(head, cw), cw))}, stop: -1, head: plain, tone: st.tone})
		if len(st.rows) == 0 {
			s := padRight("  "+i18n.T(i18n.QvEmptyStage), cw)
			if focused && fstop == stop {
				s = lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(s)
			} else {
				s = dim.Render(s)
			}
			items = append(items, p2Item{lines: []string{s}, stop: stop, tone: st.tone})
			stop++
			continue
		}
		for _, i := range st.rows {
			items = append(items, p2Item{lines: v.cardLines(rows[i], i, cw), stop: stop, tone: st.tone})
			stop++
		}
	}
	// the window: from the column's remembered top, moved as little as
	// needed to keep the cursor's card whole and inside
	cur := -1
	for k, it := range items {
		if focused && it.stop == fstop {
			cur = k
		}
	}
	top := clamp(v.colTop[abs], 0, max(0, len(items)-1))
	if cur >= 0 {
		if cur < top {
			top = cur
		}
		// a stage header just above the cursor stays with it
		if cur > 0 && items[cur-1].stop < 0 && cur-1 < top {
			top = cur - 1
		}
		for top < cur && linesOf(items[top:cur+1]) > h-1 {
			top++
		}
	}
	v.colTop[abs] = top
	var out []string
	k := top
	if top > 0 {
		// the stage header stays on top, marked ▲ (more above)
		hdr := ""
		for j := top; j >= 0; j-- {
			if items[j].stop < 0 {
				hdr = items[j].head
				break
			}
		}
		if items[top].stop < 0 {
			k++
		}
		out = append(out, toneStyle(items[top].tone).Bold(true).Render(padRight(truncate("▲ "+hdr, cw), cw)))
	}
	for ; k < len(items); k++ {
		if len(out)+len(items[k].lines) > h-1 && k > top {
			break
		}
		out = append(out, items[k].lines...)
	}
	if k < len(items) {
		more := 0
		for _, it := range items[k:] {
			if it.stop >= 0 {
				more++
			}
		}
		out = append(out, dim.Render(padRight("▼ +"+itoa(more), cw)))
	}
	return out
}

func hasStage(c p2Col, stop int, id string) bool {
	st := c.stops()
	return stop >= 0 && stop < len(st) && st[stop].stage == id
}

func linesOf(items []p2Item) int {
	n := 0
	for _, it := range items {
		n += len(it.lines)
	}
	return n
}

// cardLines are one card: mark, key, priority and estimate; the title;
// then the chips (overdue, returns, comments, progress) when it has any.
func (v *p2View) cardLines(r p2Row, idx, cw int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	l1 := p2StatusGlyph(r.Category) + r.Key
	if r.Priority != "" {
		l1 += " " + r.Priority
	}
	if r.Est != nil {
		l1 += " ~" + numStr(*r.Est)
	}
	l2 := "  " + v.typeMark(r.Type) + r.Title
	if tag := v.hintTag(idx); tag != "" {
		l1 = tag + truncate(l1, cw-4)
	}
	d := v.details[r.Path]
	chips := d.cardChips(true)
	if n := len(chips); n > 0 && lipgloss.Width(chipsText(chips, false)) > cw-2 && d.prog.Total > 0 {
		// narrow: the progress keeps its text, without the doing count
		chips[n-1].text = taskBar(d.prog.TaskCounts, 4) + " " + itoa(d.prog.Done) + "/" + itoa(d.prog.Total)
	}
	s1, s2 := padRight(truncate(l1, cw), cw), padRight(truncate(l2, cw), cw)
	var s3 string
	if len(chips) > 0 {
		s3 = padRight(truncate("  "+chipsText(chips, false), cw), cw)
	}
	switch {
	case r.Path == v.focus && v.slot == "":
		st := lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true)
		s1, s2 = st.Render(s1), st.Render(s2)
		if s3 != "" {
			s3 = st.Render(s3)
		}
	case v.visual && containsPath(v.selection(), r.Path):
		st := lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text)
		s1, s2 = st.Render(s1), st.Render(s2)
	case r.Category == "done" || r.Category == "canceled":
		s1, s2 = dim.Render(s1), dim.Render(s2)
		if s3 != "" {
			s3 = dim.Render(s3)
		}
	default:
		s2 = v.toneTypeMark(s2, r.Type)
		if s3 != "" {
			s3 = padRight("  "+truncateToVisualWidth(chipsText(chips, true), cw-2), cw)
		}
	}
	if s3 == "" {
		return []string{s1, s2}
	}
	return []string{s1, s2, s3}
}

func containsPath(rows []p2Row, p string) bool {
	for _, r := range rows {
		if r.Path == p {
			return true
		}
	}
	return false
}

// renderP2Roadmap paints Roadmap as a text timeline: one row per release,
// cycle and dated issue, a bar between its dates, a mark for today.
func (m Model) renderP2Roadmap(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	items := v.roadItems()
	if len(items) == 0 {
		return []string{dim.Render(" " + i18n.T(i18n.P2RoadEmpty))}
	}
	today, _ := v.roadmap["today"].(string)
	lo, hi := today, today
	for _, it := range items {
		for _, d := range []string{it.start, it.end} {
			if d == "" {
				continue
			}
			if lo == "" || d < lo {
				lo = d
			}
			if hi == "" || d > hi {
				hi = d
			}
		}
	}
	tl, tw := parseDay(lo), parseDay(hi)
	if v.zoom == 1 {
		if td := parseDay(today); !td.IsZero() {
			tl, tw = td.AddDate(0, 0, -14), td.AddDate(0, 0, 42)
		}
	}
	labelW := clamp(w/3, 14, 30)
	barW := max(8, w-labelW-3)
	span := tw.Sub(tl).Hours()/24 + 1
	col := func(d string) int {
		x := parseDay(d)
		if x.IsZero() || span <= 0 {
			return -1
		}
		return clamp(int(x.Sub(tl).Hours()/24/span*float64(barW)), 0, barW-1)
	}
	todayCol := col(today)
	var out []string
	cursor := 0
	for i, it := range items {
		bar := []rune(strings.Repeat("·", barW))
		a, b := col(it.start), col(it.end)
		switch {
		case a >= 0 && b >= 0:
			for x := a; x <= b; x++ {
				bar[x] = '█'
			}
		case b >= 0:
			bar[b] = '◆'
		case a >= 0:
			bar[a] = '◆'
		}
		if todayCol >= 0 && bar[todayCol] == '·' {
			bar[todayCol] = '|'
		}
		mark := map[string]string{"release": "◆", "cycle": "▸", "issue": " "}[it.kind]
		line := " " + padRight(truncate(mark+" "+it.title, labelW), labelW) + " " + string(bar)
		if i == v.rcur {
			cursor = len(out)
			line = lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(padRight(line, w-1))
		}
		out = append(out, line)
	}
	if today != "" {
		out = append(out, dim.Render(" "+i18n.T(i18n.P2RoadToday, today)))
	}
	return scrollTo(out, cursor, h)
}

func parseDay(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

// sideBySide joins two blocks line by line (left padded to lw cells).
func sideBySide(left, right []string, lw int) []string {
	n := max(len(left), len(right))
	out := make([]string, n)
	for i := 0; i < n; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = padRight(truncateToVisualWidth(l, lw), lw) + " " + r
	}
	return out
}

// p2Legend is the command legend of the screen: at most the view's five
// most used keys plus `? teclas` (SPEC-NAVEGACAO-PROJETOS §1); "g42"
// while a cycle number is pending.
func p2Legend(v *p2View) []LegendItem {
	if len(v.gkeys) > 0 {
		return []LegendItem{{v.prefix, i18n.PnavLgCycle}, {"⏎", i18n.LgOpen}, {"Esc", i18n.LgCancel}}
	}
	keys := LegendItem{"?", i18n.LgKeys}
	if v.panel.open && v.panel.focus && v.tab == p2TabIssues {
		if v.sheetOn() {
			return sheetLegend(&v.panel.sheet)
		}
		return []LegendItem{{"j k", i18n.QvLgRow}, {"⏎", i18n.LgOpen}, {"x", i18n.QvLgRowAct}, {"X", i18n.QvLgCancelTask}, {"C", i18n.QvLgComment},
			{"␣vp", i18n.NotaLgProps}, {"␣vc", i18n.NotaLgConv}, {"Tab", i18n.QvLgBoard}, {"u ⌃r", i18n.LgUndoRedoRepeat}, {"q", i18n.LgNote}, keys}
	}
	switch v.tab {
	case p2TabRoadmap:
		return []LegendItem{{"h l", i18n.LgMoveDates}, {"j k", i18n.LgRow}, {"+ -", i18n.LgZoom}, {"/", i18n.LgFilter}, {"v", i18n.PnavLgViews}, keys}
	case p2TabCycle, p2TabReports:
		return []LegendItem{{"1–6 v", i18n.PnavLgViews}, {"q", i18n.LgNote}, keys}
	}
	switch v.display {
	case p2Board:
		return []LegendItem{{"h l", i18n.P2LgColumn}, {"x", i18n.QvLgAdvance}, {"Tab", i18n.QvLgPanel}, {"a", i18n.PnavLgNew}, {"/", i18n.LgFilter}, keys}
	case p2Tree:
		return []LegendItem{{"j k", i18n.LgMove}, {"h l", i18n.PnavLgFolds}, {"Tab", i18n.QvLgPanel}, {"a", i18n.PnavLgNew}, {"/", i18n.LgFilter}, keys}
	}
	return []LegendItem{{"j k", i18n.LgMove}, {"h l", i18n.PnavLgFolds}, {"Tab", i18n.QvLgPanel}, {"a", i18n.PnavLgNew}, {"/", i18n.LgFilter}, keys}
}
