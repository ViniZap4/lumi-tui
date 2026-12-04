package ui

// The detail card of a Kanban card or a canvas text / group node: the
// hover card (K) with content held in memory instead of a note on disk.
// A card shows its whole title, lane and status, every chip spelled out
// and its continuation lines rendered as prose; x toggles it, i edits
// it, ⏎ follows its first link. A node shows its text (or a group's
// members).

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/theme"
)

type inlineCard struct {
	kind  string // "card" | "node"
	title string
	sub   string   // lane · status, or the node kind
	chips []string // spelled-out metadata
	body  string   // markdown
	links []noteLink
	// the board card it shows (kind card)
	col, card int
}

// detailCard builds the detail of board card (c, i).
func (m Model) detailCard(b *kanban.Board, c, i int) *inlineCard {
	if c < 0 || c >= len(b.Columns) || i < 0 || i >= len(b.Columns[c].Cards) {
		return nil
	}
	col := b.Columns[c]
	cd := col.Cards[i]
	title := cardTitleText(m, cd)
	status := i18n.T(i18n.CoreOpenStatus)
	if cd.Status != "" && cd.Status != " " && cd.Status != "x" && cd.Status != "X" {
		if st := statusSet.Of(cd.Status); st.Name != "" {
			status = st.Name
		}
	}
	if cd.Done {
		status = i18n.T(i18n.CoreDoneStatus)
	}
	ic := &inlineCard{kind: "card", title: title, sub: col.Title + " · " + status, col: c, card: i,
		body: strings.Join(cd.View.Rest, "\n"), links: findLinks(cd.Text)}
	for _, ch := range cd.View.Chips {
		ic.chips = append(ic.chips, ch.Title)
	}
	return ic
}

// openCardDetail opens the focused card's detail.
func (m *Model) openCardDetail(p *notePane, b *kanban.Board) (Model, bool) {
	ci := p.cardIndex(b)
	ic := m.detailCard(b, p.bcol, ci)
	if ic == nil {
		return *m, false
	}
	m.hover = &hoverCard{inline: ic, from: p}
	return *m, true
}

// openNodeDetail opens canvas node i's card (text, or a group's list).
func (m *Model) openNodeDetail(p *notePane, c *canvas.Canvas, i int) {
	n := c.Nodes[i]
	ic := &inlineCard{kind: "node", title: p.canvasNodeTitle(n), sub: nodeKindName(n)}
	switch n.Type {
	case "group":
		var b strings.Builder
		for _, k := range c.Children(i) {
			b.WriteString("- " + nodeGlyph(c.Nodes[k]) + " " + p.canvasNodeTitle(c.Nodes[k]) + "\n")
		}
		ic.body = b.String()
		if ic.body == "" {
			ic.body = i18n.T(i18n.CoreEmptyGroup)
		}
	default:
		ic.body = n.Text
		ic.links = findLinks(n.Text)
	}
	if d := c.Degree(n.ID); d > 0 {
		for _, e := range c.Edges {
			other := ""
			arrow := "→"
			switch n.ID {
			case e.FromNode:
				other = e.ToNode
			case e.ToNode:
				other, arrow = e.FromNode, "←"
			default:
				continue
			}
			lbl := arrow + " "
			if k := c.Index(other); k >= 0 {
				lbl += p.canvasNodeTitle(c.Nodes[k])
			}
			if e.Label != "" {
				lbl += " (" + e.Label + ")"
			}
			ic.chips = append(ic.chips, lbl)
		}
	}
	m.hover = &hoverCard{inline: ic, from: p}
}

// updateInlineCard handles keys on a detail card.
func (m Model) updateInlineCard(key string) (tea.Model, tea.Cmd) {
	h := m.hover
	ic := h.inline
	p := h.from
	if p == nil || m.ws == nil || m.ws.nodeOf(p) == nil {
		m.hover = nil
		return m, nil
	}
	switch key {
	case "esc", "q", "K":
		m.hover = nil
	case "j", "down":
		h.scroll++
	case "k", "up":
		h.scroll = max(0, h.scroll-1)
	case "enter", "o":
		if len(ic.links) == 0 {
			m.hover = nil
			return m, nil
		}
		m.hover = nil
		how := "replace"
		if key == "o" {
			how = "vsplit"
		}
		return m.followLink(p, ic.links[0], how)
	case "x":
		if ic.kind != "card" || p.view != viewBoard {
			return m, nil
		}
		b := p.board()
		cmd := m.applyBoard(p, b.Toggle(ic.col, ic.card))
		if nc := m.detailCard(p.board(), ic.col, ic.card); nc != nil {
			h.inline = nc
		}
		return m, cmd
	case "i", "e":
		m.hover = nil
		if ic.kind != "card" || p.view != viewBoard {
			m.statusMsg = i18n.T(i18n.CoreCanvasEditElsewhere)
			return m, nil
		}
		b := p.board()
		if ic.col < len(b.Columns) && ic.card < len(b.Columns[ic.col].Cards) {
			p.bedit = true
			p.binput, p.bvalue = "edit", b.Columns[ic.col].Cards[ic.card].Title
		}
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

// renderInlineCard draws a detail card centred over the notes.
func (m Model) renderInlineCard(base string) string {
	h := m.hover
	ic := h.inline
	t := theme.Current
	w := max(24, min(72, m.width-6))
	iw := w - 2
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var b strings.Builder
	for i, l := range wrapWords(ic.title, iw) {
		if i == 4 {
			break
		}
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(t.Primary).Render(l) + "\n")
	}
	b.WriteString(dim.Render(truncate(ic.sub, iw)) + "\n")
	if len(ic.chips) > 0 {
		for _, l := range wrapWords(strings.Join(ic.chips, "  ·  "), iw) {
			b.WriteString(lipgloss.NewStyle().Foreground(t.Secondary).Render(l) + "\n")
		}
	}
	b.WriteString(lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", iw)) + "\n")
	var lines []string
	if strings.TrimSpace(ic.body) != "" {
		lines = strings.Split(strings.TrimRight(m.prose.render(dedent(ic.body), iw), "\n"), "\n")
	} else {
		lines = []string{dim.Render(i18n.T(i18n.CoreNoDescription))}
	}
	rows := min(14, max(3, m.contentHeight()-12))
	h.scroll = clamp(h.scroll, 0, max(0, len(lines)-rows))
	end := min(len(lines), h.scroll+rows)
	b.WriteString(strings.Join(lines[h.scroll:end], "\n"))
	b.WriteString("\n")
	var keys []string
	if ic.kind == "card" {
		keys = append(keys, i18n.T(i18n.CoreCardKeyDone), i18n.T(i18n.CoreCardKeyEdit))
	}
	if len(ic.links) > 0 {
		keys = append(keys, i18n.T(i18n.CoreCardKeyFollow), i18n.T(i18n.CoreCardKeyBeside))
	}
	if len(lines) > rows {
		keys = append(keys, i18n.T(i18n.CoreCardKeyScroll))
	}
	keys = append(keys, i18n.T(i18n.CoreCardKeyClose))
	b.WriteString(dim.Render(truncate(strings.Join(keys, " · "), iw)))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Accent).
		Background(surfaceBg).Padding(0, 1).Width(w).Render(b.String())
	return m.overlayCenter(base, box, false)
}

// dedent drops the indentation every non-blank line shares (card
// continuation lines are indented under their list item).
func dedent(s string) string {
	lines := strings.Split(s, "\n")
	min := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if min < 0 || n < min {
			min = n
		}
	}
	if min <= 0 {
		return s
	}
	for i, l := range lines {
		if len(l) >= min {
			lines[i] = l[min:]
		}
	}
	return strings.Join(lines, "\n")
}
