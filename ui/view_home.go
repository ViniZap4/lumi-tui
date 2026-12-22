package ui

import (
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// The empty home (SPEC-PARTE2 §2): shown when the book has no last
// note. Calm: the book's name, its sync state and the recent notes; the
// floating explorer opens over it on arrival.

// notesButton is the top-line explorer button (mouse; also `-`).
func notesButton() string { return i18n.T(i18n.CoreNotesButton) }

// notesButtonWidth is its width in columns (the click target).
var notesButtonWidth = lipgloss.Width(notesButton())

// renderNotesButton paints the button; lit while the overlay is open.
func (m Model) renderNotesButton() string {
	t := theme.Current
	st := lipgloss.NewStyle().Foreground(onSelected(t.Primary)).Background(t.SelectedBg).Reverse(mono).Bold(true)
	if m.floatExp {
		st = st.Foreground(t.On(t.Accent)).Background(t.Accent).Reverse(mono)
	}
	return st.Render(notesButton())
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
		return i18n.T(i18n.CoreRootParen)
	}
	return n
}

// syncGlyph is the book state dot: static in every state (DESIGN-
// LANGUAGE §8.5, TUI column), lit in accent for one beat right after a
// remote change.
func (m Model) syncGlyph(st books.State) string {
	style := lipgloss.NewStyle().Foreground(stateColor(st))
	if m.mo.lit(beatSync) {
		style = style.Foreground(theme.Current.Accent).Bold(true)
	}
	return style.Render(st.Glyph())
}

// renderHome paints the bare backdrop of a book with no note in view
// (HOME2, SPEC-PARTE2 §2 "No dead ends"): reached only by Esc on the
// explorer, every other path opens the explorer instead. Centred and
// quiet: the book's name, its sync state and note count, and the ways
// out (an empty book also says how to start).
func (m Model) renderHome() string {
	t := theme.Current
	h := m.contentHeight()
	faint := lipgloss.NewStyle().Foreground(t.TextDim)

	top := m.renderNotesButton()
	brand := lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render("lumi ")
	top = padVisual(top, m.width-lipgloss.Width(brand)) + brand
	if m.floatExp {
		return top // under the explorer the backdrop stays quiet
	}

	st := books.StateLocal
	if m.bookMgr != nil {
		if v, ok := m.bookMgr.View(m.activeBookID); ok {
			st = v.Status.State
		}
	}
	state := m.syncGlyph(st) + " " + lipgloss.NewStyle().Foreground(stateColor(st)).Render(st.Label())
	n := bookNoteCount(m.rootDir)
	if n >= 0 {
		state += faint.Render(" · " + i18n.N(i18n.CoreNNotes, n))
	}
	ways := []way{{"-", i18n.T(i18n.CoreWayExplorer)}, {"Esc", i18n.T(i18n.CoreWayHome)}, {"gb", i18n.T(i18n.CoreWayBooks)},
		{"Space", i18n.T(i18n.CoreWayCommands)}, {"?", i18n.T(i18n.CoreWayKeys)}}
	if n == 0 {
		ways = append([]way{{"a", i18n.T(i18n.CoreWayCreate)}}, ways...)
	}
	outs := m.waysOut(ways)
	block := append([]string{
		lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render(truncate(m.bookName(), max(4, m.width-4))),
		state,
		"",
	}, outs...)
	out := []string{top}
	for i := 1; i < max(1, (h-len(block))/2); i++ {
		out = append(out, "")
	}
	for _, l := range block {
		l = cutVisual(l, 0, m.width)
		out = append(out, strings.Repeat(" ", max(0, (m.width-lipgloss.Width(l))/2))+l)
	}
	return strings.Join(out, "\n")
}

// way is one key and its label on a ways-out line.
type way struct{ k, label string }

// waysOut is the ways-out line shared by the book backdrop and Início,
// wrapped on " · " to the width (80×24 and narrower).
func (m Model) waysOut(ways []way) []string {
	faint := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	key := lipgloss.NewStyle().Foreground(secondaryColor)
	var outs []string
	cur, curW := "", 0
	for _, w := range ways {
		item := key.Render(w.k) + faint.Render(" "+w.label)
		iw := lipgloss.Width(item)
		if curW > 0 && curW+3+iw > min(m.width-4, 72) {
			outs, cur, curW = append(outs, cur), "", 0
		}
		if curW > 0 {
			cur += faint.Render(" · ")
			curW += 3
		}
		cur, curW = cur+item, curW+iw
	}
	return append(outs, cur)
}
