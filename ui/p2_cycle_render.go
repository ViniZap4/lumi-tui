package ui

// Ciclo's picture (docs/SPEC-NAVEGACAO-PROJETOS.md §6.1, §6.4): the cycle
// picker, the sprint ruler, the column header with its burndown strip,
// the two columns and the legend. The state and the keys are p2_cycle.go.

import (
	"fmt"
	"math"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/projnav"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// --- the cycle picker (§6.4) ----------------------------------------------------------------

// p2CyclePicker is `c` (and a name that matched nothing): the cycles
// grouped as projnav.PickerRows lays them out, a query over the shared
// haystack, quarters folded with h / l / ⏎.
func (m *Model) p2CyclePicker(v *p2View, query string) {
	if len(v.cycles) == 0 {
		m.p2Refuse(v, i18n.T(i18n.PnavCycNone))
		return
	}
	ordered := cycOrdered(v.cycles)
	byPath := map[string]p2Cycle{}
	for _, c := range v.cycles {
		byPath[c.Path] = c
	}
	folds := map[string]bool{} // the person's folds over the default open state
	viewed := ""
	if i := v.viewedIndex(); i >= 0 {
		viewed = v.cycles[i].Path
	}
	lastQuery := "\x00"
	pop := &popup{title: i18n.T(i18n.PnavCycPickerTitle), picker: true, query: query, foot: i18n.T(i18n.PnavCycPickerFoot)}
	pop.build = func(p *popup) {
		keep := ""
		if p.cur >= 0 && p.cur < len(p.items) {
			keep = p.items[p.cur].value
		}
		if p.query != lastQuery {
			folds = map[string]bool{} // a new query opens every group with a match
		}
		rows := projnav.PickerRows(ordered, p.query, viewed)
		var items []popItem
		for i := 0; i < len(rows); i++ {
			r := rows[i]
			switch r.Kind {
			case "cycle":
				items = append(items, cycleItem(byPath[r.Path]))
			case "label":
				k := map[string]i18n.Key{"planned": i18n.PnavCycPickerPlanned, "closed": i18n.PnavCycPickerClosed}[r.Key]
				items = append(items, popItem{kind: "label", label: i18n.T(k, r.Count)})
			case "group":
				open := r.Open
				if o, ok := folds[r.Key]; ok {
					open = o
				}
				items = append(items, popItem{kind: "group", value: "\x00g:" + r.Key, label: quarterLabel(r.Key, r.Count), open: open})
				// the group's cycles: PickerRows lists them only when open
				for i+1 < len(rows) && rows[i+1].Kind == "cycle" && r.Open {
					i++
					if open {
						items = append(items, cycleItem(byPath[rows[i].Path]))
					}
				}
				if open && !r.Open {
					for _, c := range closedInQuarter(ordered, r.Key, p.query) {
						items = append(items, cycleItem(byPath[c.Path]))
					}
				}
			}
		}
		p.items = items
		p.cur = -1
		target := keep
		if p.query != lastQuery {
			target = projnav.PickerCursor(rows, p.query, viewed)
		}
		lastQuery = p.query
		for i, it := range items {
			if it.value == target && target != "" {
				p.cur = i
			}
		}
		if p.cur < 0 {
			for i, it := range items {
				if it.kind != "label" {
					p.cur = i
					break
				}
			}
		}
		if p.cur < 0 {
			p.cur = 0
		}
	}
	pop.fold = func(p *popup, op string) bool {
		if p.cur < 0 || p.cur >= len(p.items) {
			return false
		}
		it := p.items[p.cur]
		key := ""
		switch {
		case it.kind == "group":
			key = strings.TrimPrefix(it.value, "\x00g:")
		case it.kind == "":
			// a closed cycle's row folds its quarter
			for i := p.cur; i >= 0; i-- {
				if p.items[i].kind == "group" {
					key = strings.TrimPrefix(p.items[i].value, "\x00g:")
					break
				}
				if p.items[i].kind == "label" {
					break
				}
			}
		}
		if key == "" {
			return false
		}
		open := it.open
		if it.kind != "group" {
			open = true
		}
		switch op {
		case "open":
			open = true
		case "close":
			open = false
		default:
			open = !open
		}
		folds[key] = open
		p.cur = -1
		for i, x := range p.items {
			if x.value == "\x00g:"+key {
				p.cur = i
			}
		}
		p.build(p)
		return true
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil || it.value == "" || strings.HasPrefix(it.value, "\x00") {
			return m, nil
		}
		return m.p2ShowCycle(p, it.value)
	}
	pop.build(pop)
	m.popup = pop
}

// closedInQuarter are the closed cycles of a quarter key that match the
// query, in the picker's order (descending; undated in ruler order).
func closedInQuarter(ordered []projnav.Cycle, key, query string) []projnav.Cycle {
	var out []projnav.Cycle
	for _, c := range ordered {
		if c.State() != "closed" || !projnav.Matches(c, query) || projnav.Quarter(c.Start) != key {
			continue
		}
		if key == "none" {
			out = append(out, c)
		} else {
			out = append([]projnav.Cycle{c}, out...)
		}
	}
	return out
}

// quarterLabel is "2026 T4 · 6 ciclos" / "2026 Q4 · 6 cycles", "sem data".
func quarterLabel(key string, n int) string {
	y, q, ok := strings.Cut(key, "-Q")
	if !ok {
		return i18n.N(i18n.PnavCycNoDate, n)
	}
	return i18n.N(i18n.PnavCycQuarter, n, y, q, n)
}

// cycleItem is one picker row: the name, the dates, a mini progress bar
// (done / planned) and the goal; empty parts never show.
func cycleItem(c p2Cycle) popItem {
	parts := []string{padRight(truncate(c.Name(), 14), 14)}
	if d := cycDates(c.Start, c.End); d != "" {
		parts = append(parts, padRight(d, 15))
	}
	if c.Planned > 0 {
		parts = append(parts, miniBar(c.Done, c.Planned, 6))
	}
	if g := strings.TrimSpace(c.Goal); g != "" {
		parts = append(parts, truncate(g, 32))
	}
	return popItem{label: strings.Join(parts, " "), value: c.Path}
}

// cycDates is "07 dez → 18 dez" ("" without dates).
func cycDates(start, end string) string {
	f := func(s string) string {
		if parseDay(s).IsZero() {
			return ""
		}
		return dayMonth(s)
	}
	a, b := f(start), f(end)
	switch {
	case a != "" && b != "":
		return a + " → " + b
	case a != "":
		return a + " →"
	case b != "":
		return "→ " + b
	}
	return ""
}

// miniBar is done over planned in w cells.
func miniBar(done, planned float64, w int) string {
	if planned <= 0 {
		return ""
	}
	n := clamp(int(math.Round(done/planned*float64(w))), 0, w)
	if asciiOnly() {
		return strings.Repeat("#", n) + strings.Repeat("-", w-n)
	}
	return strings.Repeat("▰", n) + strings.Repeat("▱", w-n)
}

// --- rendering ------------------------------------------------------------------------

// stateWord is a cycle state in the UI language.
func stateWord(state string) string {
	switch state {
	case "active":
		return i18n.T(i18n.PnavCycActive)
	case "closed":
		return i18n.T(i18n.PnavCycClosed)
	}
	return i18n.T(i18n.PnavCycPlanned)
}

// tickStyle is a tick tone as a theme colour (tone names only,
// SPEC-CORES-TIPOS).
func tickStyle(tone, style string) lipgloss.Style {
	st := toneStyle(tone)
	if tone == "muted" || tone == "" {
		st = lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	}
	if style == "outline" {
		st = st.Faint(true)
	}
	return st
}

// renderRuler is the sprint ruler (§6.1, TUI): one line, the labelled
// window over the ticks (block characters by height, tone by colour,
// `┊` without a start, merged buckets at their members' mean x), the
// "todos os ciclos (N)" button at the end; under 40 columns the stepper
// `‹ S91 · ativo ›`.
func (v *p2View) renderRuler(w int) string {
	n := len(v.cycles)
	if n == 0 || w < 4 {
		return ""
	}
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	ordered := cycOrdered(v.cycles)
	vi := clamp(v.viewedIndex(), 0, n-1)
	act := projnav.ActiveIndex(ordered)
	labels := projnav.LabelsForCols(w)
	if labels == 1 {
		c := ordered[vi]
		// the name gets what the state word leaves (cols − 12 with "ativo")
		state := stateWord(c.State())
		name := truncate(c.Name(), max(1, w-8-lipgloss.Width(state)))
		step := truncate(" ‹ "+name+" · "+state+" ›", w)
		return lipgloss.NewStyle().Foreground(accentColor).Bold(true).Render(step)
	}
	// the "all cycles" button stays while the labels keep two cells for
	// their names (§6.1's slot); narrower, the track takes its room
	// (c opens the same picker)
	button := i18n.T(i18n.PnavCycAll, n)
	track := w - lipgloss.Width(button) - 4
	if track < 24 || (labels < n && int(projnav.LabelShare/100*float64(track)/float64(labels)) < 4) {
		track, button = w-2, ""
	}
	first, last, centre, _ := projnav.Window(n, vi, labels)
	xs := projnav.Positions(n, labels, float64(centre))
	col := func(x float64) int { return clamp(int(x/100*float64(track)), 0, track-1) }
	cells := make([]string, track)
	for i := range cells {
		cells[i] = " "
	}
	ticks := projnav.Ticks(ordered)
	m := projnav.GroupSize(n, labels, float64(track), projnav.MinPitchCols)
	for _, b := range projnav.Buckets(ticks, first, last, m) {
		x := 0.0
		for k := b.From; k <= b.To; k++ {
			x += xs[k]
		}
		x /= float64(b.To - b.From + 1)
		g := projnav.Glyph(b.Height)
		if b.Style == "dotted" {
			g = "┊"
		}
		cells[col(x)] = tickStyle(b.Tone, b.Style).Render(g)
	}
	// the labels: each gets its slot less a one-column gap, the name
	// fitted (display cells) to that less one column for the active dot
	slot := int(math.Floor(projnav.LabelShare / 100 * float64(track) / float64(labels)))
	if labels >= n {
		slot = track / n
	}
	lw := max(2, slot-1)
	for i := first; i <= last; i++ {
		c := ordered[i]
		lead := " "
		if i == act {
			lead = toneStyle("primary").Render("•")
		}
		name := padRight(truncate(c.Name(), lw-1), lw-1)
		tk := ticks[i]
		st := lipgloss.NewStyle().Underline(!mono)
		switch {
		case i == vi:
			st = lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true)
		case tk.Tone == "primary":
			st = st.Inherit(toneStyle("primary"))
		case tk.Tone == "warning":
			st = st.Inherit(toneStyle("warning"))
		default:
			st = st.Foreground(t.TextDim)
		}
		label := lead + st.Render(name)
		start := clamp(col(xs[i])-lw/2, 0, max(0, track-lw))
		cells[start] = label
		for k := start + 1; k < start+lw && k < track; k++ {
			cells[k] = ""
		}
	}
	line := " " + strings.Join(cells, "")
	if button != "" {
		line += "  " + dim.Render(button)
	}
	return line
}

// cycleHeader is the viewed cycle's column header: the name and state,
// its points (planned for a planned cycle, delivered otherwise), the
// load against its capacity, the issues carried out; empty parts never
// show. Under it the burndown strip when the cycle has dates.
func (v *p2View) cycleHeader(w int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	c, ok := v.viewedCycle()
	if !ok {
		return []string{dim.Render(" " + i18n.T(i18n.PnavCycNoCycle))}
	}
	head := lipgloss.NewStyle().Bold(true).Foreground(t.Secondary).Render(" "+c.Name()) + dim.Render(" · "+stateWord(c.State()))
	var parts []string
	switch {
	case c.State() == "planned" && c.Planned > 0:
		parts = append(parts, i18n.T(i18n.PnavCycPlannedPts, numStr(c.Planned)))
	case c.State() != "planned" && c.Planned > 0:
		parts = append(parts, i18n.T(i18n.PnavCycDelivered, numStr(c.Done), numStr(c.Planned)))
	}
	if c.Capacity != nil && *c.Capacity > 0 {
		load := c.Planned / *c.Capacity
		bar := miniBar(math.Min(load, 1), 1, 8)
		pct := i18n.T(i18n.PnavCycLoad, int(math.Round(load*100)))
		if load > 1 {
			parts = append(parts, toned("warning", bar+" "+pct))
		} else {
			parts = append(parts, bar+" "+pct)
		}
	}
	if c.CarriedOut > 0 {
		parts = append(parts, i18n.N(i18n.PnavCycCarriedOut, c.CarriedOut, c.CarriedOut))
	}
	if len(parts) > 0 {
		head += dim.Render(" · ") + dim.Render(strings.Join(parts, " · "))
	}
	out := []string{truncateToVisualWidth(head, w)}
	if r := v.report; r != nil && r.Cycle.Path == c.Path && len(r.Burndown) > 0 && r.Points.Planned > 0 {
		out = append(out, " "+burnStrip(r, w-2))
	}
	return out
}

// burnStrip is the burndown as one line of blocks: remaining over
// planned per point, nothing after today.
func burnStrip(r *p2Report, w int) string {
	pts := r.Burndown
	if len(pts) == 0 || w < 1 {
		return ""
	}
	n := min(len(pts), w)
	var b strings.Builder
	for i := 0; i < n; i++ {
		p := pts[i*len(pts)/n]
		if p.Remaining == nil {
			b.WriteString(lipgloss.NewStyle().Foreground(theme.Current.TextDim).Render("·"))
			continue
		}
		h := *p.Remaining / r.Points.Planned
		g := projnav.Glyph(math.Max(0.01, h))
		if *p.Remaining > p.Ideal {
			b.WriteString(toned("warning", g))
		} else {
			b.WriteString(toned("primary", g))
		}
	}
	return b.String()
}

// renderP2Cycle paints Ciclo: the ruler, then Backlog │ the viewed cycle.
// A book without cycles shows the empty state with its one action.
func (m Model) renderP2Cycle(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	if v.cycErr != "" && len(v.cycles) == 0 {
		return []string{lipgloss.NewStyle().Foreground(t.Warning).Render(" " + truncate(v.cycErr, w-2))}
	}
	if len(v.cycles) == 0 {
		out := make([]string, max(1, h))
		msg := i18n.T(i18n.PnavCycEmpty)
		out[max(0, h/2-1)] = dim.Render(strings.Repeat(" ", max(0, (w-lipgloss.Width(msg))/2)) + msg)
		return out
	}
	lines := []string{v.renderRuler(w), ""}
	lw := (w - 1) / 2
	rw := w - 1 - lw
	back, cyc := v.cycleCols()
	left := []string{lipgloss.NewStyle().Bold(true).Foreground(t.Secondary).Render(" "+i18n.T(i18n.PnavCycBacklog)) + dim.Render(fmt.Sprintf(" · %d", len(back)))}
	right := v.cycleHeader(rw)
	for len(left) < len(right) {
		left = append(left, "")
	}
	for len(right) < len(left) {
		right = append(right, "")
	}
	body := max(1, h-len(lines)-len(left))
	lrows, lcur := v.cycRows(back, 0, lw, nil)
	rrows, rcur := v.cycRows(cyc, 1, rw, v.carriedOut())
	lrows, rrows = scrollTo(lrows, lcur, body), scrollTo(rrows, rcur, body)
	left, right = append(left, lrows...), append(right, rrows...)
	sep := dim.Render("│")
	for i := 0; i < max(len(left), len(right)); i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		lines = append(lines, padRight(truncateToVisualWidth(l, lw), lw)+sep+truncateToVisualWidth(r, rw))
	}
	return lines
}

// cycRows are one column's issue lines (the cursor marked when the column
// has the focus) and the line the cursor is on; carried, the issues
// carried out of the cycle, follow quietly.
func (v *p2View) cycRows(idx []int, c, w int, carried []p2Row) ([]string, int) {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	on := lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true)
	sel := map[string]bool{}
	if v.visual && v.ccol == c {
		for _, r := range v.cycSelection() {
			sel[r.Path] = true
		}
	}
	var out []string
	cur := 0
	for _, i := range idx {
		r := v.rows[i]
		text := v.rowText(r, w-4, 0)
		prefix := "  "
		if tag := v.hintTag(i); tag != "" {
			prefix = tag
		}
		line := " " + prefix + text
		switch {
		case r.Path == v.focus && v.ccol == c:
			cur = len(out)
			line = on.Render(padRight(" > "+text, w-1))
		case sel[r.Path]:
			line = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Render(padRight(line, w-1))
		case r.Category == "done" || r.Category == "canceled":
			line = dim.Render(truncate(line, w-1))
		default:
			line = v.toneTypeCell(line, r.Type)
		}
		out = append(out, line)
	}
	if len(carried) > 0 {
		out = append(out, dim.Render(" "+i18n.N(i18n.PnavCycCarriedOut, len(carried), len(carried))))
		for _, r := range carried {
			to := ""
			if r.Cycle != "" {
				to = " → " + linkLabel(r.Cycle)
			}
			out = append(out, dim.Render(truncate("   ↷ "+r.Key+" "+r.Title+to, w-1)))
		}
	}
	return out, cur
}

// cycLegend is Ciclo's legend (§1): `[c ]c` ciclo · `L H` planejar ·
// `h l` coluna · `c` ciclos · `Tab` painel; without cycles, `C` novo.
func cycLegend(v *p2View, keys LegendItem) []LegendItem {
	if len(v.cycles) == 0 && v.cycLoaded {
		return []LegendItem{{"C", i18n.PnavLgNewCycle}, {"1–6 v", i18n.PnavLgViews}, keys}
	}
	return []LegendItem{{"[c ]c", i18n.PnavLgCycStep}, {"L H", i18n.PnavLgCycPlan}, {"h l", i18n.P2LgColumn}, {"c", i18n.PnavLgCycles}, {"Tab", i18n.QvLgPanel}, keys}
}

// cycStepN is a counted step's size (`7]c` is seven; `[C` six, §6.2).
func cycStepN(key string, n int) int {
	by := n
	if key == "C" {
		by = 6 * n
	}
	return by
}
