package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/transclude"
)

// hoverCard is the `K` link card (SPEC-PARTE2 §4): the rendered note
// (first ~40 lines, scrollable), title, folder and updated time; or a
// URL card for external links (no fetch).
type hoverCard struct {
	note   *domain.Note
	anchor string // heading / block: the card shows that fragment
	url    string
	from   *notePane
	scroll int
	win    bool // Ctrl-w pressed inside the card
	// inline: a board card's or canvas node's own content (detail_card.go)
	inline *inlineCard
}

const hoverMaxLines = 40

func (m Model) openHover(p *notePane, l noteLink) (Model, tea.Cmd) {
	if l.external {
		m.hover = &hoverCard{url: l.target, from: p}
		return m, nil
	}
	n := p.buf.note
	if l.target != "" || l.anchor == "" {
		n = m.resolveLink(p.buf.path, l.target)
	}
	if n == nil {
		m.statusMsg = i18n.T(i18n.CoreNoteNotFound, l.target)
		return m, nil
	}
	m.hover = &hoverCard{note: n, anchor: l.anchor, from: p}
	return m, nil
}

func (m Model) updateHover(key string) (tea.Model, tea.Cmd) {
	h := m.hover
	if h.inline != nil {
		return m.updateInlineCard(key)
	}
	if h.win {
		h.win = false
		switch key {
		case "f", "enter", "ctrl+f":
			return m.hoverOpen("vsplit")
		case "F":
			return m.hoverOpen("hsplit")
		}
		return m, nil
	}
	switch key {
	case "esc", "q", "K":
		m.hover = nil
	case "j", "down":
		h.scroll++
	case "k", "up":
		h.scroll = max(0, h.scroll-1)
	case "enter":
		return m.hoverOpen("replace")
	case "ctrl+w":
		h.win = true
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) hoverOpen(how string) (tea.Model, tea.Cmd) {
	h := m.hover
	m.hover = nil
	if h.url != "" {
		openURLFn(h.url)
		m.statusMsg = i18n.T(i18n.CoreOpenedInBrowser)
		return m, nil
	}
	if h.from != nil && m.ws != nil && m.ws.nodeOf(h.from) != nil {
		m.setFocus(h.from)
	}
	m.syncFocusOut()
	cmd := m.openNoteIn(h.note, how)
	if h.anchor != "" {
		m.jumpToAnchor(m.ws.focus, h.anchor)
	}
	return m, cmd
}

// renderHover draws the card centred over the notes.
func (m Model) renderHover(base string) string {
	h := m.hover
	if h.inline != nil {
		return m.renderInlineCard(base)
	}
	t := theme.Current
	w := max(24, min(72, m.width-6))
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var b strings.Builder
	if h.url != "" {
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(t.Primary).Render(i18n.T(i18n.CoreExternalLink)))
		b.WriteString("\n\n")
		b.WriteString(lipgloss.NewStyle().Foreground(t.Accent).Render(wrapHard(h.url, w-4)))
		b.WriteString("\n\n")
		b.WriteString(dim.Render(i18n.T(i18n.CoreHoverURLKeys)))
	} else {
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(t.Primary).Render(truncate(h.note.Title, w-4)))
		b.WriteString("\n")
		b.WriteString(dim.Render(truncate(m.noteMeta(h.note), w-4)))
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", w-4)))
		b.WriteString("\n")
		body, _ := readBody(h.note.Path)
		if h.anchor != "" {
			if frag, ok := transclude.Fragment(body, h.anchor); ok {
				body = frag
			}
		}
		src := strings.Split(body, "\n")
		if len(src) > hoverMaxLines {
			src = src[:hoverMaxLines]
		}
		lines := strings.Split(strings.TrimRight(m.prose.render(strings.Join(src, "\n"), w-4), "\n"), "\n")
		rows := min(16, max(4, m.contentHeight()-10))
		h.scroll = clamp(h.scroll, 0, max(0, len(lines)-rows))
		end := min(len(lines), h.scroll+rows)
		b.WriteString(strings.Join(lines[h.scroll:end], "\n"))
		for i := end - h.scroll; i < rows; i++ {
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(dim.Render(i18n.T(i18n.CoreHoverNoteKeys)))
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Accent).
		Background(surfaceBg).Padding(0, 1).Width(w).Render(b.String())
	return m.overlayCenter(base, box, false)
}

func wrapHard(s string, w int) string {
	if w < 1 {
		return s
	}
	r := []rune(s)
	var out []string
	for len(r) > w {
		out = append(out, string(r[:w]))
		r = r[w:]
	}
	return strings.Join(append(out, string(r)), "\n")
}
