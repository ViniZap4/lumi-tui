package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/settings"
	"github.com/vinizap/lumi/tui-client/theme"
)

// The settings screen draws from the model only: every fact it shows
// (vimrc summary, book settings, sync state) was read when it opened or
// after a change, never here.
//
//	 Ajustes                                        / filtrar
//	 ──────────────────────────────────────────────────────────
//	 1 Geral          │ Aparência
//	▌2 Aparência      │ ▸ Tema               ‹ escuro ›
//	 3 Editor         │   Tema escuro          tokyo-night
//	 …                │   …
//	                  │ ──────────────────────────────────────
//	                  │ Automático segue o fundo do terminal…
//	                  │ padrão: escuro
//	                  │ ✓ salvo · Tema: escuro

const settingsDetailRows = 5 // rule + 2 description + default + the message line

func (m Model) renderConfig() string {
	t := theme.Current
	h := m.contentHeight()
	w := m.width

	// header: title on the left, the filter (or its hint) on the right
	title := lipgloss.NewStyle().Bold(true).Foreground(t.Primary).Render(i18n.T(i18n.SetTitle))
	var right string
	switch {
	case m.set.filtering:
		right = lipgloss.NewStyle().Foreground(t.Accent).Render("/ ") +
			lipgloss.NewStyle().Foreground(t.Text).Render(m.set.filter) +
			lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
	case m.set.filter != "":
		right = lipgloss.NewStyle().Foreground(t.Muted).Render(i18n.T(i18n.SetFilterLabel)) +
			lipgloss.NewStyle().Foreground(t.Text).Render(m.set.filter) +
			lipgloss.NewStyle().Foreground(t.Muted).Render(i18n.T(i18n.SetEscClears))
	default:
		right = lipgloss.NewStyle().Foreground(t.Muted).Render(i18n.T(i18n.SetSlashFilter))
	}
	gap := max(1, w-lipgloss.Width(title)-lipgloss.Width(right)-1)
	header := title + strings.Repeat(" ", gap) + right + " "
	rule := lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", w))

	bodyH := max(1, h-2)
	leftW := settingsLeftWidth(w)
	var body string
	if leftW == 0 {
		body = m.renderSettingsPane(w-2, bodyH)
		body = indentBlock(body, "  ")
	} else {
		left := m.renderSettingsSections(leftW, bodyH)
		sepLines := make([]string, bodyH)
		bar := lipgloss.NewStyle().Foreground(t.Separator).Render("│")
		for i := range sepLines {
			sepLines[i] = bar + " "
		}
		paneW := w - leftW - 2
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Join(sepLines, "\n"), m.renderSettingsPane(paneW, bodyH))
	}
	return header + "\n" + rule + "\n" + body
}

// settingsLeftWidth is the section column's width (0: too narrow, the
// section name heads the pane instead).
func settingsLeftWidth(w int) int {
	switch {
	case w < 64:
		return 0
	case w >= 120:
		return 26
	}
	return 22
}

func indentBlock(s, pad string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = pad + lines[i]
	}
	return strings.Join(lines, "\n")
}

// renderSettingsSections is the left column: the sections in registry
// order, the current one marked (bold when it has the focus), each with
// its count of changed rows; under a search the sections without a match
// dim.
func (m Model) renderSettingsSections(w, h int) string {
	t := theme.Current
	cur := m.settingsSection()
	hits := map[string]bool{}
	if m.set.filter != "" {
		for _, i := range m.settingsVisible() {
			hits[m.configItems[i].Section] = true
		}
	}
	lines := make([]string, 0, h)
	for _, id := range m.settingsSecIDs() {
		label := sectionLabel(id)
		if n := m.settingsModified(id); n > 0 {
			label = i18n.T(i18n.SetSectionCount, label, n)
		}
		label = truncate(label, w-3)
		switch {
		case id == cur && (m.set.filter == "" || hits[id]):
			line := padRight("▌ "+label, w-1)
			st := lipgloss.NewStyle().Bold(true).Foreground(t.Primary)
			if m.set.secFocus {
				st = st.Foreground(onSelected(t.Primary)).Background(t.SelectedBg).Reverse(mono)
			}
			lines = append(lines, st.Render(line)+" ")
		case m.set.filter != "" && !hits[id]:
			lines = append(lines, lipgloss.NewStyle().Foreground(t.Ink4).Faint(mono).Render(padRight("  "+label, w)))
		default:
			lines = append(lines, lipgloss.NewStyle().Foreground(t.Text).Render(padRight("  "+label, w)))
		}
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}

// renderSettingsPane is the right side: the rows (each with its one-line
// help), the theme sample in Aparência, and the focused row's explanation.
func (m Model) renderSettingsPane(paneW, h int) string {
	t := theme.Current
	w := min(paneW, 96) // a calm measure on wide terminals
	vis := m.settingsVisible()
	var out []string

	// narrow screens: the section list is the first level
	if settingsLeftWidth(m.width) == 0 && m.set.secFocus && m.set.filter == "" {
		for _, id := range m.settingsSecIDs() {
			st := lipgloss.NewStyle().Foreground(t.Text)
			pre := "  "
			if id == m.settingsSection() {
				st, pre = st.Bold(true).Foreground(t.Primary), "▌ "
			}
			out = append(out, st.Render(truncate(pre+sectionLabel(id), w)))
		}
		for len(out) < h {
			out = append(out, "")
		}
		for i := range out {
			out[i] = padVisual(out[i], paneW)
		}
		return strings.Join(out[:h], "\n")
	}

	// heading
	head := sectionLabel(m.settingsSection())
	if n := m.settingsModified(m.settingsSection()); n > 0 {
		head = i18n.T(i18n.SetSectionCount, head, n)
	}
	if m.set.filter != "" {
		head = i18n.T(i18n.SetResults, len(vis), m.set.filter)
		if len(vis) == 1 {
			head = i18n.T(i18n.SetOneResult, m.set.filter)
		}
	}
	out = append(out, lipgloss.NewStyle().Bold(true).Foreground(t.Text).Render(truncate(head, w)), "")

	// rows: section groups under a filter; label column sized to content
	labelW := 0
	for _, i := range vis {
		labelW = max(labelW, runewidth.StringWidth(m.configItems[i].Label))
	}
	labelW = min(labelW, max(12, w*11/20))
	var rows []settingsLine
	lastSec := ""
	for _, i := range vis {
		it := m.configItems[i]
		if m.set.filter != "" && it.Section != lastSec {
			rows = append(rows, settingsLine{lipgloss.NewStyle().Foreground(t.Muted).Render(sectionLabel(it.Section)), -1})
			lastSec = it.Section
		}
		rows = append(rows, settingsLine{m.renderSettingRow(it, i == m.configCursor && !m.set.secFocus, labelW, w), i})
		if it.Help != "" {
			rows = append(rows, settingsLine{lipgloss.NewStyle().Foreground(t.TextDim).Render(truncate("    "+it.Help, w)), i})
		}
	}
	if len(vis) == 0 {
		rows = append(rows, settingsLine{lipgloss.NewStyle().Foreground(t.Muted).Render(i18n.T(i18n.SetNoMatch)), -1})
	}

	// what fits: the rows, the focused row's detail right under them,
	// then (Aparência) the theme sample in what is left
	avail := max(2, h-len(out)-1-settingsDetailRows)
	start := 0
	if last := lastIndexOfRow(rows, m.configCursor); last >= avail {
		start = last - avail + 1
	}
	end := min(len(rows), start+avail)
	for _, r := range rows[start:end] {
		out = append(out, r.s)
	}
	out = append(out, "")
	out = append(out, m.renderSettingDetail(w)...)
	if free := h - len(out) - 1; m.set.filter == "" && m.settingsSection() == "appearance" && free >= 3 {
		out = append(out, "")
		out = append(out, m.renderThemeSample(w, free)...)
	}
	for i := range out {
		out[i] = padVisual(out[i], paneW)
	}
	if len(out) > h {
		out = out[:h]
	}
	return strings.Join(out, "\n")
}

// settingsLine is a drawn line of the pane (row -1: a group heading).
type settingsLine struct {
	s   string
	row int
}

func lastIndexOfRow(rows []settingsLine, cur int) int {
	last := 0
	for i, r := range rows {
		if r.row == cur {
			last = i
		}
	}
	return last
}

// renderSettingRow is one row: marker, non-default dot, label, value and
// the source badge.
func (m Model) renderSettingRow(it ConfigItem, focused bool, labelW, w int) string {
	t := theme.Current
	label := truncate(it.Label, labelW)
	valW := max(4, w-labelW-6)

	var val string
	valStyle := lipgloss.NewStyle().Foreground(t.Muted)
	switch it.Kind {
	case ConfigToggle:
		if it.Value == "on" {
			val = i18n.T(i18n.SetDotOn)
			valStyle = lipgloss.NewStyle().Foreground(t.Secondary)
		} else {
			val = i18n.T(i18n.SetDotOff)
		}
	case ConfigCycle:
		val = it.display()
		if focused {
			val = "‹ " + truncate(val, valW-4) + " ›"
		}
		valStyle = lipgloss.NewStyle().Foreground(t.Secondary)
	case ConfigNumber:
		val = it.display()
		if focused && m.set.stepper {
			val = "‹ " + val + " ›"
		}
		valStyle = lipgloss.NewStyle().Foreground(t.Secondary)
	case ConfigInput:
		val = it.display()
		valStyle = lipgloss.NewStyle().Foreground(t.Text)
	case ConfigAction:
		val = i18n.T(i18n.SetOpenArrow)
		if it.Value != "" {
			val = it.Value + " ›"
		}
		valStyle = lipgloss.NewStyle().Foreground(t.Accent)
	case ConfigInfo:
		val = it.Value
		valStyle = lipgloss.NewStyle().Foreground(t.Text)
	}
	if focused && m.set.editing {
		// the field being typed: the buffer and a caret, framed
		buf := m.set.edit
		if bw := runewidth.StringWidth(buf); bw > valW-3 {
			buf = "…" + runewidth.TruncateLeft(buf, bw-(valW-4), "")
		}
		val = "[" + buf + "▏]"
		valStyle = lipgloss.NewStyle().Foreground(t.Text).Underline(true)
	}
	// the source badge (a word, never colour alone): where the value comes from
	badge := ""
	switch it.Kind {
	case ConfigCycle, ConfigToggle, ConfigNumber, ConfigInput:
		badge = i18n.T(i18n.SetSrcDefault)
		if it.modified() {
			badge = i18n.T(i18n.SetSrcDevice)
		}
	}
	val = truncate(val, valW)
	dot := " "
	if it.modified() {
		dot = "•"
	}
	hl := m.set.hl != "" && it.ID == m.set.hl
	pad := strings.Repeat(" ", max(0, labelW-runewidth.StringWidth(label)))
	badgeS := ""
	if badge != "" {
		badgeS = lipgloss.NewStyle().Foreground(t.Muted).Render("  " + truncate(badge, max(0, valW-runewidth.StringWidth(val)-2)))
	}
	if focused {
		sel := lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono)
		valStyle = washed(valStyle, t.SelectedBg)
		return sel.Foreground(onSelected(t.Accent)).Bold(true).Render("▸"+dot+label+pad) +
			sel.Render("  ") + sel.Inherit(valStyle).Bold(true).Render(val) + badgeS
	}
	lab := m.highlightMatch(label, lipgloss.NewStyle().Foreground(t.Text))
	if hl {
		lab = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Underline(true).Render(label)
	}
	return " " + lipgloss.NewStyle().Foreground(t.Muted).Render(dot) + lab + pad + "  " +
		valStyle.Render(val) + badgeS
}

// highlightMatch draws label with the search words marked (accent, bold).
func (m Model) highlightMatch(label string, base lipgloss.Style) string {
	words := strings.Fields(settings.Fold(m.set.filter))
	if len(words) == 0 {
		return base.Render(label)
	}
	rs := []rune(label)
	folded := make([]rune, len(rs))
	for i, r := range rs {
		f := []rune(settings.Fold(string(r)))
		if len(f) == 1 {
			folded[i] = f[0]
		} else {
			folded[i] = ' '
		}
	}
	mark := make([]bool, len(rs))
	for _, w := range words {
		wr := []rune(w)
		for i := 0; i+len(wr) <= len(folded); i++ {
			if string(folded[i:i+len(wr)]) == w {
				for k := i; k < i+len(wr); k++ {
					mark[k] = true
				}
			}
		}
	}
	hi := lipgloss.NewStyle().Foreground(theme.Current.Accent).Bold(true).Underline(true)
	var b strings.Builder
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && mark[j] == mark[i] {
			j++
		}
		if mark[i] {
			b.WriteString(hi.Render(string(rs[i:j])))
		} else {
			b.WriteString(base.Render(string(rs[i:j])))
		}
		i = j
	}
	return b.String()
}

// renderSettingDetail is the explanation block of the focused row: a
// rule, up to two lines of description beyond the help, the default and
// the confirm / "salvo" line (at most settingsDetailRows).
func (m Model) renderSettingDetail(w int) []string {
	t := theme.Current
	out := []string{lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", w))}
	var it ConfigItem
	ok := m.configCursor >= 0 && m.configCursor < len(m.configItems) && !m.set.secFocus &&
		(m.set.filter == "" || indexOf(m.settingsVisible(), m.configCursor) >= 0)
	if ok {
		it = m.configItems[m.configCursor]
	}
	if it.Key == "dark_theme" || it.Key == "light_theme" {
		it.Desc = themeRowDesc(it.Value, it.Key == "dark_theme")
	}
	if it.Desc != it.Help {
		desc := wrapWords(it.Desc, w)
		if len(desc) > 2 {
			desc = desc[:2]
			desc[1] = truncate(desc[1]+" …", w)
		}
		inKey := false
		for _, l := range desc {
			var s string
			s, inKey = renderKeyed(l, inKey)
			out = append(out, s)
		}
	}

	// default (and where the value lives)
	var def string
	if ok {
		switch it.Kind {
		case ConfigCycle, ConfigToggle, ConfigNumber, ConfigInput:
			def = i18n.T(i18n.SetDefaultLabel) + it.displayOf(it.Default)
			if it.Kind == ConfigToggle {
				def = i18n.T(i18n.SetDefaultLabel) + onOffLabels()[it.Default]
			}
			if it.modified() {
				def += i18n.T(i18n.SetChanged)
			}
		case ConfigInfo:
			def = i18n.T(i18n.SetReadOnly)
		}
	}
	if def != "" {
		out = append(out, lipgloss.NewStyle().Foreground(t.Muted).Render(truncate(def, w)))
	}

	// the confirm / stepper / confirmation / error line
	var msg string
	switch {
	case m.set.confirm != nil && m.set.confirm.section != "":
		msg = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(truncate(
			i18n.T(i18n.SetConfirmSection, len(m.set.confirm.rows), m.set.confirm.label), w))
	case m.set.confirm != nil:
		msg = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(truncate(i18n.T(i18n.SetConfirmOne, m.set.confirm.label), w))
	case m.set.editing && m.set.editErr != "":
		msg = lipgloss.NewStyle().Foreground(t.Error).Render(truncate("✗ "+m.set.editErr, w))
	case m.set.editing:
		msg = lipgloss.NewStyle().Foreground(t.Muted).Render(truncate(i18n.T(i18n.SetEditHint), w))
	case m.set.stepper && m.set.flash == "":
		msg = lipgloss.NewStyle().Foreground(t.Muted).Render(truncate(i18n.T(i18n.SetStepperHint), w))
	case m.set.flashErr:
		msg = lipgloss.NewStyle().Foreground(t.Error).Render(truncate("✗ "+m.set.flash, w))
	case m.set.flash != "":
		msg = lipgloss.NewStyle().Foreground(t.Success).Render(truncate("✓ "+m.set.flash, w))
	}
	if msg != "" {
		out = append(out, msg)
	}
	return out
}

// renderKeyed draws `key` spans of a description line as keys (accent,
// bold); inKey carries an open span across wrapped lines.
func renderKeyed(l string, inKey bool) (string, bool) {
	t := theme.Current
	text := lipgloss.NewStyle().Foreground(t.TextDim)
	key := lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	var b strings.Builder
	for i, part := range strings.Split(l, "`") {
		if i > 0 {
			inKey = !inKey
		}
		if part == "" {
			continue
		}
		if inKey {
			b.WriteString(key.Render(part))
		} else {
			b.WriteString(text.Render(part))
		}
	}
	return b.String(), inKey
}

// settingsSample is the prose the theme preview draws.
func settingsSample() string { return i18n.T(i18n.SetSample) }

// renderThemeSample draws the sample with the prose renderer, cut to n
// lines (pure: no I/O).
func (m Model) renderThemeSample(w, n int) []string {
	s, _, _ := renderMarkdown(settingsSample(), max(10, w-2), proseOpts{})
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for len(lines) > 0 && strings.TrimSpace(stripAnsi(lines[0])) == "" {
		lines = lines[1:]
	}
	if len(lines) > n {
		lines = lines[:n]
	}
	return lines
}
