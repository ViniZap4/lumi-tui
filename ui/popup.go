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

	"github.com/ViniZap4/lumi-spec/go/ops"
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
	// kind: "" a row; "label" a section head (not a cursor stop);
	// "group" a foldable group head (the cycle picker's quarters), open
	// when its rows follow
	kind string
	open bool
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
	// picker: the keymap context `picker` (SPEC-NAVEGACAO-PROJETOS §6.4;
	// the view picker): a query filters the rows; with it empty j k G q
	// h l are keys, otherwise text (`/` first types them into an empty
	// query); Esc clears the query, then closes.
	picker bool
	query  string
	typing bool
	run    func(m Model, it popItem, mod string) (tea.Model, tea.Cmd)
	// build, when set, rebuilds the rows from the query (the cycle
	// picker, SPEC-NAVEGACAO-PROJETOS §6.4: sections and quarters
	// without a match disappear, the order never changes) and places
	// the cursor; fold folds or unfolds the group under the cursor (op
	// open | close | toggle), false when there is none
	build func(p *popup)
	fold  func(p *popup, op string) bool
	// foot replaces the default foot line
	foot string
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
	if p.picker {
		return m.updatePicker(p, msg)
	}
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

// shown are the indexes of the rows the picker's query matches (every
// whitespace-separated token, folded, a substring of the label).
func (p *popup) shown() []int {
	var out []int
	if p.build != nil {
		// the rows are already the query's; section heads are no stops
		for i, it := range p.items {
			if it.kind != "label" {
				out = append(out, i)
			}
		}
		return out
	}
	toks := strings.Fields(ops.FoldStatus(p.query))
	for i, it := range p.items {
		lab := ops.FoldStatus(it.label)
		ok := true
		for _, t := range toks {
			if !strings.Contains(lab, t) {
				ok = false
			}
		}
		if ok {
			out = append(out, i)
		}
	}
	return out
}

// updatePicker is a key in the `picker` context.
func (m Model) updatePicker(p *popup, msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	text := p.query != "" || p.typing
	shown := p.shown()
	at := -1
	for k, i := range shown {
		if i == p.cur {
			at = k
		}
	}
	move := func(d int) {
		if len(shown) == 0 {
			return
		}
		if at < 0 {
			p.cur = shown[0]
			return
		}
		p.cur = shown[(at+d+len(shown))%len(shown)]
	}
	setQuery := func(q string) {
		p.query = q
		if p.build != nil {
			p.build(p)
			shown = p.shown()
			return
		}
		shown = p.shown()
		if len(shown) == 0 {
			return
		}
		p.cur = shown[0]
		for _, i := range shown {
			if ops.FoldStatus(p.items[i].label) == ops.FoldStatus(strings.TrimSpace(q)) {
				p.cur = i
				break
			}
		}
	}
	switch key {
	case "ctrl+c":
		m.popup = nil
		return m, nil
	case "esc":
		if text {
			p.typing = false
			setQuery("")
			return m, nil
		}
		m.popup = nil
		return m, nil
	case "down", "ctrl+n", "ctrl+j", "tab":
		move(1)
		return m, nil
	case "up", "ctrl+p", "ctrl+k", "shift+tab":
		move(-1)
		return m, nil
	case "enter":
		if at < 0 {
			return m, nil
		}
		if p.items[p.cur].kind == "group" && p.fold != nil {
			p.fold(p, "toggle")
			return m, nil
		}
		m.popup = nil
		return p.run(m, p.items[p.cur], p.mod)
	case "backspace":
		if r := []rune(p.query); len(r) > 0 {
			setQuery(string(r[:len(r)-1]))
		}
		return m, nil
	}
	for _, it := range p.items {
		if it.key != "" && it.key == key {
			// a row's digit picks it at once
			m.popup = nil
			return p.run(m, it, p.mod)
		}
	}
	if !text {
		switch key {
		case "j":
			move(1)
			return m, nil
		case "k":
			move(-1)
			return m, nil
		case "G":
			if len(shown) > 0 {
				p.cur = shown[len(shown)-1]
			}
			return m, nil
		case "q":
			m.popup = nil
			return m, nil
		case "h", "l":
			// folds: the quarter under the cursor (the view picker has none)
			if p.fold != nil {
				p.fold(p, map[string]string{"h": "close", "l": "open"}[key])
			}
			return m, nil
		case "/":
			p.typing = true
			return m, nil
		}
	}
	if msg.Type == tea.KeyRunes || key == " " {
		setQuery(p.query + string(msg.Runes))
		if key == " " {
			setQuery(p.query + " ")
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
	if p.picker {
		w = max(w, lipgloss.Width(i18n.T(i18n.PnavPickerFoot))+2)
	}
	w = min(max(w, lipgloss.Width(p.title)+2, lipgloss.Width(p.note)+2), max(20, m.width-6))
	var rows []string
	rows = append(rows, lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(p.title))
	if p.note != "" {
		rows = append(rows, dim.Render(truncate(p.note, w)))
	}
	if p.picker && (p.query != "" || p.typing) {
		rows = append(rows, lipgloss.NewStyle().Foreground(t.Text).Render(truncate(i18n.T(i18n.PnavPickerQuery, p.query)+"▏", w)))
	}
	vis := map[int]bool{}
	for _, i := range p.shown() {
		vis[i] = true
	}
	for i, it := range p.items {
		if p.picker && !vis[i] && it.kind != "label" {
			continue
		}
		switch it.kind {
		case "label":
			rows = append(rows, dim.Render(truncate(it.label, w)))
			continue
		case "group":
			mark := "▸ "
			if it.open {
				mark = "▾ "
			}
			line := dim.Render(truncate(mark+it.label, w))
			if i == p.cur {
				line = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).Render(padRight(mark+it.label, w))
			}
			rows = append(rows, line)
			continue
		}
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
	if p.picker {
		foot = i18n.T(i18n.PnavPickerFoot)
	}
	if p.foot != "" {
		foot = p.foot
	}
	if p.status {
		foot = i18n.T(i18n.CorePopupStatusFoot)
		if p.mod != "" {
			foot = i18n.T(i18n.CorePopupMark, p.mod, foot)
		}
	}
	if p.cur >= 0 && p.cur < len(p.items) && p.items[p.cur].preview != "" {
		pv := p.items[p.cur].preview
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
