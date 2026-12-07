package ui

import (
	"fmt"
	"strings"
	"time"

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

// p2TypeMark is the type's icon (2 cells) when icons are explicit, else
// nothing: the type name column already says it.
func p2TypeMark(t string) string {
	if iconsExplicit() {
		return iconCells(typeIconID(t))
	}
	return ""
}

func p2Display(i int) string {
	return i18n.T([]i18n.Key{i18n.P2DisplayList, i18n.P2DisplayBoard, i18n.P2DisplayTree}[i])
}

// renderP2 paints the screen in w×h.
func (m Model) renderP2(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	on := lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true)
	// title line: project · counts
	name := v.title
	if v.overview {
		name = i18n.T(i18n.P2Overview)
	}
	count := ""
	if v.loaded && v.tab == p2TabIssues {
		count = " · " + i18n.N(i18n.P2Count, countOpen(v.shown()), countOpen(v.shown()))
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(t.Primary).Render(" "+name) + dim.Render(count)
	// tabs, displays and the filter
	tab := func(label string, active bool) string {
		if active {
			return on.Render(" " + label + " ")
		}
		return dim.Render(" " + label + " ")
	}
	head := tab(i18n.T(i18n.P2TabIssues), v.tab == p2TabIssues) + tab(i18n.T(i18n.P2TabRoadmap), v.tab == p2TabRoadmap)
	if v.tab == p2TabIssues {
		var ds []string
		for i := 0; i < p2DisplayCount; i++ {
			if i == v.display {
				ds = append(ds, lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Underline(true).Render(p2Display(i)))
			} else {
				ds = append(ds, dim.Render(p2Display(i)))
			}
		}
		head += "  " + strings.Join(ds, dim.Render("·"))
	}
	if q := v.effQuery(); q != "" {
		head += dim.Render("  / ") + lipgloss.NewStyle().Foreground(t.Text).Render(q)
	}
	if v.visual {
		head += dim.Render("  " + i18n.T(i18n.P2Visual))
	}
	lines := []string{truncateToVisualWidth(title, w), truncateToVisualWidth(head, w)}
	body := max(1, h-len(lines))
	switch {
	case v.err != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Warning).Render(" "+truncate(v.err, w-2)))
	case !v.loaded:
		lines = append(lines, dim.Render(" "+i18n.T(i18n.P2Loading)))
	case v.tab == p2TabRoadmap:
		lines = append(lines, m.renderP2Roadmap(v, w, body)...)
	default:
		if v.drawer {
			dr := p2Drawer(v, w)
			lines = append(lines, dr...)
			body = max(1, body-len(dr))
		}
		switch v.display {
		case p2Board:
			lines = append(lines, m.renderP2Board(v, w, body)...)
		default:
			lines = append(lines, m.renderP2Rows(v, w, body)...)
		}
	}
	return fitBlock(lines, w, h)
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

// p2Drawer is the reports drawer (R): counts by category.
func p2Drawer(v *p2View, w int) []string {
	t := theme.Current
	var open, done, canceled int
	var est float64
	for _, r := range v.shown() {
		if r.Ghost {
			continue
		}
		switch r.Category {
		case "done":
			done++
		case "canceled":
			canceled++
		default:
			open++
			if r.Est != nil {
				est += *r.Est
			}
		}
	}
	s := fmt.Sprintf(" %s %d · %s %d · %s %d · %s %s", i18n.T(i18n.P2DrawerOpen), open, i18n.T(i18n.P2DrawerDone), done,
		i18n.T(i18n.P2DrawerCanceled), canceled, i18n.T(i18n.P2DrawerEst), numStr(est))
	return []string{lipgloss.NewStyle().Foreground(t.Accent).Render(truncate(s, w))}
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
		tail = append(tail, p2TypeMark(r.Type)+padRight(truncate(r.Type, 8), 8))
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
			out = append(out, lipgloss.NewStyle().Foreground(t.Secondary).Bold(true).Render(" "+truncate(ln.header, w-2)))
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
		}
		out = append(out, line)
	}
	return scrollTo(out, cursorLine, h)
}

// renderP2Board paints the Quadro: one column per status, two lines per
// card, each column windowed so the focused card is always inside it
// (scrollTop), and the columns windowed sideways around the focused one.
func (m Model) renderP2Board(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	l := v.layout()
	rows := v.shown()
	if len(l.cols) == 0 {
		return []string{dim.Render(" " + i18n.T(i18n.P2Empty))}
	}
	const minW = 22
	fc, fi := v.focusColumn(l)
	// the columns that fit, around the focused one
	n := len(l.cols)
	fit := max(1, w/minW)
	first := 0
	if fc >= 0 && n > fit {
		first = clamp(fc-fit/2, 0, n-fit)
	}
	last := min(n, first+fit)
	cols := l.cols[first:last]
	cw := (w - (len(cols) - 1)) / len(cols)
	vis := max(1, (h-1)/2) // cards a column shows
	var colLines [][]string
	for ci, c := range cols {
		abs := first + ci
		top := v.colTop[abs]
		if abs == fc {
			top = scrollTop(top, fi, vis, len(c.rows))
		} else {
			top = clamp(top, 0, max(0, len(c.rows)-vis))
		}
		v.colTop[abs] = top
		head := fmt.Sprintf("%s (%d)", c.name, len(c.rows))
		hs := lipgloss.NewStyle().Foreground(t.Secondary).Bold(true)
		if abs == fc {
			hs = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Underline(true)
		}
		if top > 0 {
			head = "▲ " + head
		}
		lines := []string{hs.Render(padRight(truncate(head, cw), cw))}
		end := min(len(c.rows), top+vis)
		for k := top; k < end; k++ {
			r := rows[c.rows[k]]
			l1 := p2StatusGlyph(r.Category) + r.Key
			if r.Priority != "" {
				l1 += " " + r.Priority
			}
			if r.Est != nil {
				l1 += " ~" + numStr(*r.Est)
			}
			l2 := "  " + p2TypeMark(r.Type) + r.Title
			if tag := v.hintTag(c.rows[k]); tag != "" {
				l1 = tag + truncate(l1, cw-4)
			}
			s1, s2 := padRight(truncate(l1, cw), cw), padRight(truncate(l2, cw), cw)
			switch {
			case r.Path == v.focus:
				st := lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true)
				s1, s2 = st.Render(s1), st.Render(s2)
			case v.visual && containsPath(v.selection(), r.Path):
				st := lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text)
				s1, s2 = st.Render(s1), st.Render(s2)
			case r.Category == "done" || r.Category == "canceled":
				s1, s2 = dim.Render(s1), dim.Render(s2)
			}
			lines = append(lines, s1, s2)
		}
		if end < len(c.rows) {
			lines = append(lines, dim.Render(padRight("▼ +"+itoa(len(c.rows)-end), cw)))
		}
		colLines = append(colLines, lines)
	}
	out := make([]string, 0, h)
	for y := 0; y < h; y++ {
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
	return out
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

// p2Legend is the command legend of the screen.
func p2Legend(v *p2View) []LegendItem {
	if v.tab == p2TabRoadmap {
		return []LegendItem{{"j k", i18n.LgRow}, {"h l", i18n.LgMoveDates}, {"H L", i18n.LgMoveEnd}, {"+ -", i18n.LgZoom}, {"t", i18n.LgToday},
			{"1–4", i18n.LgTabs}, {"]v [v", i18n.LgTab}, {"⏎ o", i18n.LgOpen}, {"/", i18n.LgFilter}, {"q", i18n.LgNote}, {"?", i18n.LgKeys}}
	}
	first := []LegendItem{{"j k", i18n.LgMove}, {"⏎ o", i18n.LgOpen}, {"v", i18n.P2LgDisplay}, {"/", i18n.LgFilter}, {"a", i18n.P2LgCapture}, {"x", i18n.LgDone}, {"H L", i18n.P2LgStatusStep}}
	switch v.display {
	case p2Board:
		first = append([]LegendItem{{"h l", i18n.P2LgColumn}}, first...)
	case p2Tree:
		first = append([]LegendItem{{"h l z", i18n.P2LgFold}}, first...)
	}
	return append(first, LegendItem{"J K", i18n.P2LgRank}, LegendItem{"m", i18n.LgStatus}, LegendItem{"t p > < c r", i18n.P2LgHands},
		LegendItem{"s", i18n.P2LgLens}, LegendItem{"V", i18n.LgSelect}, LegendItem{"dd", i18n.LgArchive}, LegendItem{"u ⌃r", i18n.LgUndoRedoRepeat},
		LegendItem{"R", i18n.P2LgReports}, LegendItem{"f F", i18n.LgHints}, LegendItem{"q", i18n.LgNote}, LegendItem{"?", i18n.LgKeys})
}
