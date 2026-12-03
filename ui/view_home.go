package ui

import (
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/theme"
)

// The empty home (SPEC-PARTE2 §2): shown when the book has no last
// note. Calm: the book's name, its sync state and the recent notes; the
// floating explorer opens over it on arrival.

// notesButton is the top-line explorer button (mouse; also `-`).
const notesButton = " ≡ notas "

// notesButtonWidth is its width in columns (the click target).
var notesButtonWidth = lipgloss.Width(notesButton)

// renderNotesButton paints the button; lit while the overlay is open.
func (m Model) renderNotesButton() string {
	t := theme.Current
	st := lipgloss.NewStyle().Foreground(t.Primary).Background(t.SelectedBg).Bold(true)
	if m.floatExp {
		st = st.Foreground(t.Background).Background(t.Accent)
	}
	return st.Render(notesButton)
}

// bookName is the active book's name (the folder name otherwise).
func (m Model) bookName() string {
	if m.bookMgr != nil {
		if v, ok := m.bookMgr.View(m.activeBookID); ok && v.Book.Name != "" {
			return v.Book.Name
		}
	}
	n := filepath.Base(m.rootDir)
	if n == "" || n == "." || n == "/" {
		return "(root)"
	}
	return n
}

// syncGlyph is the book state dot, alive: it breathes (braille) while
// syncing and pulses right after a remote change.
func (m Model) syncGlyph(st books.State) string {
	g := st.Glyph()
	style := lipgloss.NewStyle().Foreground(stateColor(st))
	if st == books.StateSyncing {
		if b := m.mo.breatheGlyph(); b != "" {
			g = b
		}
	}
	if a, _ := m.mo.get(animPulse); a.active && a.pos > 0.15 {
		g = "◉"
		style = style.Foreground(theme.Current.Accent).Bold(true)
	}
	return style.Render(g)
}

// renderHome paints the empty book view (HOME2, owner 2026-12-03: the
// per-book home is no longer a destination — the book's recents live
// in Início). A quiet backdrop for the floating explorer: one faint
// line with the book and the two ways out.
func (m Model) renderHome() string {
	t := theme.Current
	h := m.contentHeight()
	faint := lipgloss.NewStyle().Foreground(t.TextDim)
	key := lipgloss.NewStyle().Foreground(secondaryColor)

	top := m.renderNotesButton()
	brand := lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render("lumi ")
	top = padVisual(top, m.width-lipgloss.Width(brand)) + brand

	name := m.bookName()
	if m.bookMgr != nil {
		if v, ok := m.bookMgr.View(m.activeBookID); ok {
			name = m.syncGlyph(v.Status.State) + " " + faint.Render(name)
		}
	}
	line := name + faint.Render(" · ") + key.Render("-") + faint.Render(" explorador · ") +
		key.Render("Esc") + faint.Render(" início")
	w := lipgloss.Width(line)
	left := max(0, (m.width-w)/2)
	out := []string{top}
	for i := 1; i < max(1, h/2); i++ {
		out = append(out, "")
	}
	out = append(out, strings.Repeat(" ", left)+cutVisual(line, 0, m.width))
	return strings.Join(out, "\n")
}
