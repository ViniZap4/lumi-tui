package ui

// A small keyboard popover shared by Início's row menu (`m`), the task
// status picker (`gS`, docs/SPEC-KEYMAP.md §4.3) and the quick pickers
// (several projects, an issue's workflow status). It is not a context of
// its own: j/k/↓/↑/Tab move, ⏎ picks, Esc/q close, and an item's letter
// picks it at once. In the status picker `!` `?` `*` toggle the modifier
// and `0` clears it (they win over statuses with the same symbol, still
// reachable with j/k).

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// popItem is one row: key picks it directly ("" none), value is what the
// popup's run receives.
type popItem struct {
	key, label, value string
	glyph             string
	col               lipgloss.Color
	// preview is shown under the list while the item is the cursor's
	// (the template picker).
	preview string
}

type popup struct {
	title string
	// note is a read-only line under the title (Início's row menu: the
	// book's access level).
	note  string
	items []popItem
	cur   int
	// status: the status picker (modifier keys, symbol letters)
	status bool
	mod    string
	run    func(m Model, it popItem, mod string) (tea.Model, tea.Cmd)
}

// openPopup shows p over the current view.
func (m *Model) openPopup(p *popup) {
	if p == nil || len(p.items) == 0 {
		return
	}
	m.popup = p
}

func (m Model) updatePopup(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.popup
	key := msg.String()
	switch key {
	case "esc", "q", "ctrl+c":
		m.popup = nil
		return m, nil
	case "j", "down", "tab", "ctrl+n":
		p.cur = (p.cur + 1) % len(p.items)
		return m, nil
	case "k", "up", "shift+tab", "ctrl+p":
		p.cur = (p.cur - 1 + len(p.items)) % len(p.items)
		return m, nil
	case "enter", "l":
		if key == "l" && p.status {
			break // a status symbol, handled below
		}
		m.popup = nil
		return p.run(m, p.items[p.cur], p.mod)
	}
	if p.status {
		switch key {
		case "!", "?", "*":
			if p.mod == key {
				p.mod = ""
			} else {
				p.mod = key
			}
			return m, nil
		case "0":
			p.mod = ""
			return m, nil
		}
	}
	for i, it := range p.items {
		if it.key != "" && it.key == key {
			p.cur = i
			m.popup = nil
			return p.run(m, it, p.mod)
		}
	}
	return m, nil
}

// renderPopup is the popover box.
func (m Model) renderPopup() string {
	p := m.popup
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	w := 20
	for _, it := range p.items {
		w = max(w, lipgloss.Width(it.label)+8)
		for _, l := range strings.Split(it.preview, "\n") {
			w = max(w, min(48, lipgloss.Width(l)+2))
		}
	}
	w = min(max(w, lipgloss.Width(p.title)+2, lipgloss.Width(p.note)+2), max(20, m.width-6))
	var rows []string
	rows = append(rows, lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(p.title))
	if p.note != "" {
		rows = append(rows, dim.Render(truncate(p.note, w)))
	}
	for i, it := range p.items {
		k := "  "
		if it.key != "" {
			k = padRight(keyGlyph(it.key), 2)
		}
		g := ""
		if it.glyph != "" {
			gs := lipgloss.NewStyle()
			if it.col != "" {
				gs = gs.Foreground(it.col)
			}
			g = gs.Render(it.glyph) + " "
		}
		line := dim.Render(k) + " " + g + truncate(it.label, w-6)
		if i == p.cur {
			line = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).
				Render(padRight(stripAnsi(line), w))
		}
		rows = append(rows, line)
	}
	foot := i18n.T(i18n.CorePopupFoot)
	if p.status {
		foot = i18n.T(i18n.CorePopupStatusFoot)
		if p.mod != "" {
			foot = i18n.T(i18n.CorePopupMark, p.mod, foot)
		}
	}
	if pv := p.items[p.cur].preview; pv != "" {
		rows = append(rows, dim.Render(strings.Repeat("─", w)))
		for i, l := range strings.Split(pv, "\n") {
			if i >= 8 {
				break
			}
			rows = append(rows, dim.Render(truncate(l, w)))
		}
	}
	rows = append(rows, dim.Render(truncate(foot, w)))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Border).
		Padding(0, 1).Render(strings.Join(rows, "\n"))
}

// keyGlyph is how a popup shows a key.
func keyGlyph(k string) string {
	switch k {
	case "enter":
		return "⏎"
	case " ":
		return "␣"
	}
	return k
}

// statusPopup is the task status picker for an item whose marker is cur
// (symbol + modifier); pick runs with the chosen symbol and modifier.
func statusPopup(title, cur string, pick func(m Model, sym, mod string) (tea.Model, tea.Cmd)) *popup {
	sym, mod := cur, ""
	if n := len(sym); n > 1 && strings.ContainsAny(sym[n-1:], "!?*") {
		sym, mod = sym[:n-1], sym[n-1:]
	}
	p := &popup{title: title, status: true, mod: mod}
	for i, st := range statusSet.List() {
		g, col := statusGlyph(st.Symbol, "")
		p.items = append(p.items, popItem{key: st.Symbol, label: st.Name + "  [" + st.Symbol + "]", value: st.Symbol, glyph: g, col: col})
		if st.Symbol == sym {
			p.cur = i
		}
	}
	p.run = func(m Model, it popItem, mod string) (tea.Model, tea.Cmd) { return pick(m, it.value, mod) }
	return p
}
