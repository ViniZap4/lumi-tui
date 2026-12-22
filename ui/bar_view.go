package ui

// The command bar's render (docs/SPEC-COMMAND-BAR.md §5): compact (one
// column) for commands and scopes, split Telescope-style for `/`, `"` and
// item scopes — the list left (40 %, ≥ 32 cols), the preview right. Below
// 100 columns the preview goes under the list; below 70 it is hidden.

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// barGeom is the bar's box and its list/preview areas.
type barGeom struct {
	layout   string // compact, side, below, list (split mode, no room for a preview)
	width    int    // the box (border included)
	inner    int
	listW    int
	listRows int
	pvW      int
	pvRows   int // 0: no preview
}

func (m Model) barGeometry(p barParse) barGeom {
	g := barGeom{layout: "compact"}
	if !p.split() {
		g.width = min(m.width-4, 84)
		if g.width < 20 {
			g.width = m.width
		}
		g.inner = g.width - 4
		g.listW = g.inner
		g.listRows = max(3, min(14, m.height-10))
		return g
	}
	switch {
	case m.width >= 100:
		g.layout = "side"
		g.width = m.width * 9 / 10
		g.inner = g.width - 4
		g.listW = max(32, g.inner*40/100)
		g.pvW = g.inner - g.listW - 3
		g.listRows = max(6, m.height-10)
		g.pvRows = g.listRows
	case m.width >= 70:
		g.layout = "below"
		g.width = m.width - 4
		g.inner = g.width - 4
		g.listW, g.pvW = g.inner, g.inner
		total := max(8, m.height-11)
		g.listRows = max(3, total*55/100)
		g.pvRows = max(2, total-g.listRows)
	default:
		g.layout = "list"
		g.width = max(20, m.width-2)
		g.inner = g.width - 4
		g.listW = g.inner
		g.listRows = max(3, m.height-10)
	}
	return g
}

// renderPalette draws the bar.
func (m Model) renderPalette() string {
	t := theme.Current
	p := m.barParse()
	g := m.barGeometry(p)
	res, total := m.barResults()

	var s strings.Builder
	s.WriteString(m.barInputLine(p) + "\n")
	s.WriteString(lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", g.inner)) + "\n")

	list := m.barListLines(p, res, g)
	switch g.layout {
	case "side":
		pv := m.barPreviewLines(res, g.pvW, g.pvRows)
		bar := lipgloss.NewStyle().Foreground(t.Separator).Render("│")
		for i := 0; i < g.listRows; i++ {
			s.WriteString(fitCell(list[i], g.listW) + " " + bar + " " + fitCell(pv[i], g.pvW) + "\n")
		}
	case "below":
		for _, l := range list {
			s.WriteString(fitCell(l, g.listW) + "\n")
		}
		s.WriteString(lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("┄", g.inner)) + "\n")
		for _, l := range m.barPreviewLines(res, g.pvW, g.pvRows) {
			s.WriteString(fitCell(l, g.pvW) + "\n")
		}
	default:
		for _, l := range list {
			if l == "" && g.layout == "compact" {
				continue
			}
			s.WriteString(l + "\n")
		}
	}
	s.WriteString(lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", g.inner)) + "\n")
	s.WriteString(m.barFooter(p, len(res), total, g.inner))
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Padding(0, 1).
		Width(g.width).
		Render(s.String())
}

// fitCell pads or cuts a styled line to exactly w cells.
func fitCell(s string, w int) string {
	if lipgloss.Width(s) > w {
		s = truncateToVisualWidth(s, w) + "\x1b[0m"
	}
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

// barChipText is the chip shown left of the input.
func (m Model) barChipText() string {
	c := m.bar.chip
	if id, ok := strings.CutPrefix(c, "scope:"); ok {
		return ":" + id
	}
	return c
}

func (m Model) barInputLine(p barParse) string {
	t := theme.Current
	line := lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render("› ")
	if c := m.barChipText(); c != "" {
		line += lipgloss.NewStyle().Foreground(t.On(t.Accent)).Background(t.Accent).Reverse(mono).Bold(true).Render(" "+c+" ") + " "
	}
	return line + lipgloss.NewStyle().Foreground(t.Text).Render(m.paletteQuery) + lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
}

// barListLines renders the list area (exactly g.listRows lines in the
// split layouts; up to that many in compact).
func (m Model) barListLines(p barParse, res []paletteEntry, g barGeom) []string {
	t := theme.Current
	var out []string
	rows := g.listRows
	if note := m.barNotice(p, len(res)); note != "" {
		out = append(out, lipgloss.NewStyle().Foreground(t.TextDim).Italic(true).Render("  "+truncate(note, g.listW-2)))
		rows--
	} else if len(res) == 0 {
		out = append(out, lipgloss.NewStyle().Foreground(t.TextDim).Render("  "+i18n.T(i18n.PalNothing)))
		rows--
	}
	start := 0
	if m.paletteCursor >= rows {
		start = m.paletteCursor - rows + 1
	}
	// the tag column fits the kinds the list shows (today's four always)
	tagW := 4
	kinds := map[paletteKind]bool{palCommand: true, palBook: true, palNote: true, palSetting: true}
	for _, e := range res {
		kinds[e.kind] = true
	}
	for k := range kinds {
		if key, ok := palTags[k]; ok {
			tagW = max(tagW, lipgloss.Width(i18n.T(key)))
		}
	}
	for i := start; i < len(res) && i < start+rows; i++ {
		out = append(out, m.barRow(res[i], g.listW, tagW, i == m.paletteCursor))
	}
	if g.layout != "compact" {
		for len(out) < g.listRows {
			out = append(out, "")
		}
	}
	return out
}

var palTags = map[paletteKind]i18n.Key{
	palCommand: i18n.PalTagCmd, palBook: i18n.PalTagBook, palNote: i18n.PalTagNote, palSetting: i18n.PalTagSet,
	palScope: i18n.PalTagScope, palFolder: i18n.PalTagFolder, palTheme: i18n.PalTagTheme, palJumpText: i18n.PalTagText,
}

// barRow is one list row in w cells.
func (m Model) barRow(e paletteEntry, w, tagW int, selected bool) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	if e.kind == palHit {
		return m.barHitRow(e, w, selected)
	}
	tag := padRight(i18n.T(palTags[e.kind]), tagW)
	tagCell := dim.Render(tag)
	switch e.kind {
	case palNote, palFolder:
		// the kind icon in its tone (SPEC-CORES-TIPOS §6)
		st := styleOfPath(e.id, e.kind == palFolder)
		g := iconFor(st)
		tagCell = kindIcon(st) + strings.Repeat(" ", max(0, tagW-lipgloss.Width(g)))
	case palScope:
		tagCell = lipgloss.NewStyle().Foreground(t.Accent).Render(padRight(":", tagW))
	case palJumpText:
		tagCell = lipgloss.NewStyle().Foreground(t.Accent).Render(padRight(`"`, tagW))
	}
	right := e.keys
	switch e.kind {
	case palCommand, palScope:
	default:
		right = e.detail
		if right == "." {
			right = ""
		}
	}
	label := e.label
	if e.kind == palScope && e.detail != "" {
		label += "  " + dim.Render(e.detail)
	}
	left := tagCell + "  " + label
	lw := tagW + 2 + lipgloss.Width(label)
	rw := lipgloss.Width(right)
	var line string
	switch {
	case lw+rw+2 <= w:
		line = left + strings.Repeat(" ", w-lw-rw) + dim.Render(right)
	default:
		line = truncate(stripAnsi(left), w)
	}
	if selected {
		line = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).Render(padRight(stripAnsi(line), w))
	}
	return line
}

// barHitRow is a full-text hit: "title:line  snippet" with the matches
// marked and in view.
func (m Model) barHitRow(e paletteEntry, w int, selected bool) string {
	t := theme.Current
	head := truncate(e.label, max(6, min(w/3, 28))) + ":" + itoa(e.line)
	hw := lipgloss.Width(head) + 2
	rest := max(4, w-hw)
	text, rs := windowRunes(e.text, e.ranges, rest)
	if selected {
		return lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).
			Render(padRight(truncate(head+"  "+text, w), w))
	}
	base := lipgloss.NewStyle().Foreground(t.Text)
	mark := lipgloss.NewStyle().Foreground(t.Warning).Bold(true)
	return lipgloss.NewStyle().Foreground(t.TextDim).Render(head) + "  " + markRunes(text, rs, base, mark)
}

// windowRunes cuts text to w cells keeping the first range in view.
func windowRunes(text string, rs [][2]int, w int) (string, [][2]int) {
	r := []rune(text)
	start := 0
	if len(rs) > 0 && rs[0][1] > w {
		start = max(0, rs[0][0]-w/4)
	}
	end := min(len(r), start+w)
	if lipgloss.Width(string(r[start:end])) > w {
		// wide runes: shrink until it fits
		for end > start && lipgloss.Width(string(r[start:end])) > w {
			end--
		}
	}
	var out [][2]int
	for _, x := range rs {
		a, b := x[0]-start, x[1]-start
		if b <= 0 || a >= end-start {
			continue
		}
		out = append(out, [2]int{max(0, a), min(end-start, b)})
	}
	return string(r[start:end]), out
}

// markRunes styles the ranges of text with mark, the rest with base.
func markRunes(text string, rs [][2]int, base, mark lipgloss.Style) string {
	r := []rune(text)
	var b strings.Builder
	at := 0
	for _, x := range rs {
		if x[0] > at {
			b.WriteString(base.Render(string(r[at:x[0]])))
		}
		b.WriteString(mark.Render(string(r[x[0]:x[1]])))
		at = x[1]
	}
	if at < len(r) {
		b.WriteString(base.Render(string(r[at:])))
	}
	return b.String()
}

// barPreviewLines is the preview of the highlighted row: exactly h lines
// (blank until the lazy load landed, §5 "Lazy").
func (m Model) barPreviewLines(res []paletteEntry, w, h int) []string {
	var out []string
	if m.paletteCursor < len(res) {
		e := res[m.paletteCursor]
		if barEntryKey(e) == m.bar.pvKey {
			switch e.kind {
			case palHit:
				out = m.barHitPreview(e, w, h)
			case palFolder:
				it := Item{Name: strings.TrimSuffix(e.label, "/"), Path: e.id, IsFolder: true}
				out = strings.Split(m.renderFolderPreview(it, w, h, w-2), "\n")
			case palNote:
				if n := m.bar.pvNote; n != nil {
					it := Item{Name: filepath.Base(e.id), Path: e.id, Note: n}
					mm := m
					mm.previewScroll = m.bar.scroll
					out = strings.Split(mm.renderNotePreview(it, w, h, w-2), "\n")
				}
			}
		}
	}
	if len(out) > h {
		out = out[:h]
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out
}

// barHitPreview is the hit's note as source lines, the matched line
// centred with a band (▶ in the gutter) and every match marked (§5).
func (m Model) barHitPreview(e paletteEntry, w, h int) []string {
	t := theme.Current
	doc := barDocCached(e.id)
	if doc == nil || h < 2 {
		return nil
	}
	lines := strings.Split(doc.raw, "\n")
	q := parseTextQuery(m.bar.sTerm)
	out := []string{lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(truncate(" "+e.label, w-lipgloss.Width(e.detail)-3)) +
		"  " + lipgloss.NewStyle().Foreground(t.TextDim).Render(e.detail)}
	rows := h - 1
	maxTop := max(0, len(lines)-rows)
	top := clamp(clamp(e.line-1-rows/2, 0, maxTop)+m.bar.scroll, 0, maxTop)
	gw := len(fmt.Sprint(len(lines)))
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	for i := top; i < len(lines) && i < top+rows; i++ {
		text := strings.TrimRight(lines[i], "\r")
		rs, _ := q.matchRanges(text)
		tw := max(4, w-gw-3)
		text, rs = windowRunes(strings.ReplaceAll(text, "\t", "  "), rs, tw)
		num := fmt.Sprintf("%*d", gw, i+1)
		if i+1 == e.line {
			band := lipgloss.NewStyle().Background(t.SelectedBg).Foreground(t.Text)
			mark := lipgloss.NewStyle().Background(t.SelectedBg).Foreground(t.Warning).Bold(true).Reverse(mono)
			body := markRunes(text, rs, band, mark) + band.Render(strings.Repeat(" ", max(0, tw-lipgloss.Width(text))))
			out = append(out, lipgloss.NewStyle().Foreground(t.Accent).Render("▶")+dim.Render(num)+" "+body)
			continue
		}
		mark := lipgloss.NewStyle().Foreground(t.Warning)
		out = append(out, " "+dim.Render(num)+" "+markRunes(text, rs, lipgloss.NewStyle().Foreground(t.Text), mark))
	}
	return out
}

// barDocCached is the search cache's copy of a note (no I/O).
func barDocCached(path string) *barDoc {
	barDocs.Lock()
	defer barDocs.Unlock()
	return barDocs.m[path]
}

// barFooter is the dim key line under the list, with the count right
// (§5 "Footer"): the prefixes in `all`, the mode's keys in a chip mode.
func (m Model) barFooter(p barParse, shown, total, w int) string {
	t := theme.Current
	type kv struct {
		k string
		v i18n.Key
	}
	var items []kv
	switch p.mode {
	case bmScopes:
		items = []kv{{"Tab ↵", i18n.BarFtEnter}, {"⌫", i18n.BarFtLeave}, {"Esc", i18n.BarFtClose}}
	case bmScope:
		items = []kv{{"↵", i18n.BarFtRun}, {"⌫", i18n.BarFtBack}}
		if p.split() {
			items = append(items, kv{"⌃d/u", i18n.BarFtPreview})
		}
	case bmPath:
		items = []kv{{"↵", i18n.BarFtOpen}, {"Tab", i18n.BarFtComplete}, {"⇧Tab", i18n.BarFtUp}, {"⌃v ⌃s", i18n.BarFtSplit}, {"⌃d/u", i18n.BarFtPreview}, {"⌫", i18n.BarFtLeave}}
	case bmText:
		items = []kv{{"↵", i18n.BarFtOpenLine}, {"⌃v ⌃s", i18n.BarFtSplit}, {"⌃d/u", i18n.BarFtPreview}, {"⌫", i18n.BarFtLeave}}
	case bmCmdline:
		items = []kv{{"↵", i18n.BarFtRun}, {"Esc", i18n.BarFtClose}}
	default:
		items = []kv{{":", i18n.BarFtScopes}}
		if m.barHasBook() {
			items = append(items, kv{"/", i18n.BarFtPaths}, kv{`"`, i18n.BarFtText})
		}
		items = append(items, kv{"↵", i18n.BarFtOpen}, kv{"Esc", i18n.BarFtClose})
	}
	var parts []string
	for _, it := range items {
		parts = append(parts, it.k+" "+i18n.T(it.v))
	}
	left := strings.Join(parts, "   ")
	right := ""
	switch {
	case p.mode == bmText && len(m.bar.hits) > 0:
		right = i18n.N(i18n.BarNHits, len(m.bar.hits)) + " · " + i18n.N(i18n.BarNNotes, m.bar.sNotes)
	case total > 0:
		right = i18n.T(i18n.BarCount, shown, total)
	}
	if lipgloss.Width(left)+lipgloss.Width(right)+2 > w {
		left = truncate(left, max(0, w-lipgloss.Width(right)-2))
	}
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(right))
	return lipgloss.NewStyle().Foreground(t.TextDim).Render(left + strings.Repeat(" ", gap) + right)
}
