package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// fitCheck: a frame never wraps (no line wider than the terminal) and
// never scrolls (no more lines than the terminal is tall). A wrapped
// legend or status line pushes the whole screen up a row and flickers.
func fitCheck(t *testing.T, name string, m Model, w, h int) {
	t.Helper()
	m.width, m.height = w, h
	v := m.View()
	lines := strings.Split(v, "\n")
	if len(lines) > h {
		t.Errorf("%s %dx%d: %d lines", name, w, h, len(lines))
	}
	for i, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			t.Errorf("%s %dx%d: line %d is %d wide: %q", name, w, h, i, lw, stripAnsi(l))
		}
	}
	if os.Getenv("LUMI_DUMP") != "" {
		fmt.Printf("=== %s %dx%d\n%s\n", name, w, h, stripAnsi(v))
	}
}

// Every main surface fits 80x24 (and a cramped 60x20) without wrapping.
func TestScreensFitSmallTerminals(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {60, 20}} {
		w, h := sz[0], sz[1]
		start, _, _, _ := newStartModel(t)
		fitCheck(t, "inicio", start, w, h)
		fitCheck(t, "inicio-livros", keys(t, start, "g", "b"), w, h)

		m := newTreeModel(t, notesVault(t))
		m.width, m.height = w, h
		fitCheck(t, "book-explorer", m, w, h)
		fitCheck(t, "book-backdrop", keys(t, m, "esc"), w, h)
		note := openNamed(t, m, "One")
		fitCheck(t, "reader", note, w, h)
		fitCheck(t, "reader-explorer", keys(t, note, "-"), w, h)
		fitCheck(t, "reader-vsplit", keys(t, note, "ctrl+w", "v"), w, h)
		fitCheck(t, "source", keys(t, note, "e"), w, h)
		fitCheck(t, "palette", keys(t, note, " ", " "), w, h)
		fitCheck(t, "help", keys(t, note, "?"), w, h)
		fitCheck(t, "board", openNamed(t, m, "Board"), w, h)

		cal, _, _ := calModel(t)
		fitCheck(t, "calendar", cal, w, h)

		proj, _ := projViewModel(t)
		fitCheck(t, "project", openNamed(t, proj, "App"), w, h)
	}
}
