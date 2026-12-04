package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// SPEC-PARTE2 §2 "No dead ends" (HOME2; Mac EmptyBookGuard): every
// path that leaves the book with no note in view opens the explorer;
// only Esc on the explorer leaves the bare backdrop.

func send(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, cmd := m.Update(msg)
	return settle(next.(Model), cmd)
}

func wantExplorer(t *testing.T, m Model, why string) {
	t.Helper()
	if !m.floatExp || m.bk != nil {
		t.Fatalf("%s: the explorer should be open (view %v)", why, m.viewMode)
	}
}

func TestClosingTheLastNoteOpensTheExplorerOnItsRow(t *testing.T) {
	for _, seq := range [][]string{{"q"}, {"ctrl+w", "q"}} {
		m := newTreeModel(t, notesVault(t))
		m = openNamed(t, m, "Two")
		m = keys(t, m, seq...)
		wantExplorer(t, m, strings.Join(seq, " "))
		if it, ok := m.currentItem(); !ok || it.Name != "Two" {
			t.Fatalf("%v: cursor on %+v, want the closed note's row", seq, it)
		}
	}
}

func TestEscOnTheExplorerLeavesTheBareBackdrop(t *testing.T) {
	m := newTreeModel(t, notesVault(t))
	m = keys(t, m, "esc")
	if m.floatExp || m.viewMode != ViewHome {
		t.Fatal("Esc closes the explorer")
	}
	// later updates are not a new arrival: the backdrop stays
	m = send(t, m, frameMsg{})
	m = send(t, m, tea.FocusMsg{})
	if m.floatExp {
		t.Fatal("the explorer came back on its own")
	}
	v := stripAnsi(m.View())
	for _, want := range []string{filepath.Base(m.rootDir), "não ligado · 4 notas", "- explorador", "Esc início", "gb livros", "Space comandos", "? atalhos"} {
		if !strings.Contains(v, want) {
			t.Errorf("backdrop missing %q", want)
		}
	}
	// a motion opens the list
	for _, seq := range [][]string{{"g", "g"}, {"G"}, {"ctrl+d"}, {"ctrl+u"}, {"k"}} {
		wantExplorer(t, keys(t, m, seq...), strings.Join(seq, ""))
	}
}

func TestEmptyBookBackdropSaysHowToStart(t *testing.T) {
	m := drive(NewModelWithInitialNote(t.TempDir(), ""))
	m.width, m.height = 100, 30
	m = keys(t, m, "esc")
	if v := stripAnsi(m.View()); !strings.Contains(v, "0 notas") || !strings.Contains(v, "a cria uma nota") {
		t.Fatalf("an empty book says so:\n%s", v)
	}
}

func TestLeavingInicioForAnEmptyBookOpensTheExplorer(t *testing.T) {
	m := newTreeModel(t, notesVault(t))
	m = keys(t, m, "esc") // the bare backdrop
	m = keys(t, m, "esc") // Início
	if m.viewMode != ViewStart {
		t.Fatalf("Esc on the backdrop → %v, want Início", m.viewMode)
	}
	m = keys(t, m, "esc") // back to the book
	wantExplorer(t, m, "Início → empty book")
}

func TestClosingTheCalendarOnAnEmptyBookOpensTheExplorer(t *testing.T) {
	m := newTreeModel(t, notesVault(t))
	pinStart(t, time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local), nil)
	m = keys(t, m, "esc", " ", "d", "a")
	if m.viewMode != ViewSolo {
		t.Fatalf("Space d a on the backdrop → %v", m.viewMode)
	}
	m = keys(t, m, "q")
	wantExplorer(t, m, "agenda closed")
}

func TestDeepLinksToTheBookOrAGoneNoteOpenTheExplorer(t *testing.T) {
	dir := notesVault(t)
	wantExplorer(t, drive(NewModelWithInitialNote(dir, "")), "lumi <book>")
	wantExplorer(t, drive(NewModelWithInitialNote(dir, filepath.Join(dir, "gone.md"))), "lumi <book>/gone.md")
}

func TestANoteDeletedOutsideClosesWithAToastAndTheExplorer(t *testing.T) {
	dir := notesVault(t)
	sub := filepath.Join(dir, "pasta")
	mustMkdir(t, sub)
	mustWrite(t, filepath.Join(sub, "fora.md"), "---\ntitle: Fora\n---\n\ncorpo\n")
	m := drive(NewModelWithInitialNote(dir, filepath.Join(sub, "fora.md")))
	if m.ws == nil || m.ws.root == nil {
		t.Fatal("setup: the note is open")
	}
	if err := os.Remove(filepath.Join(sub, "fora.md")); err != nil {
		t.Fatal(err)
	}
	m = send(t, m, tea.FocusMsg{}) // back to the terminal
	wantExplorer(t, m, "deleted outside")
	if m.ws != nil && m.ws.root != nil {
		t.Fatal("the gone note's pane closed")
	}
	if m.currentDir != sub {
		t.Fatalf("explorer in %s, want the note's folder %s", m.currentDir, sub)
	}
	if !strings.Contains(m.toastMsg, "Fora") || !strings.Contains(m.toastMsg, "apagada") {
		t.Fatalf("toast %q", m.toastMsg)
	}
}

// A note with unsaved edits stays open when its file goes away.
func TestADirtyNoteDeletedOutsideStaysOpen(t *testing.T) {
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	m = openNamed(t, m, "Two")
	m = keys(t, m, "e", "i", "x", "esc")
	if !m.ws.focus.buf.dirty() {
		m.ws.focus.buf.savedGen = -1 // autosave may have run: force dirty
	}
	if err := os.Remove(filepath.Join(dir, "two.md")); err != nil {
		t.Fatal(err)
	}
	m = send(t, m, tea.FocusMsg{})
	if m.ws == nil || m.ws.root == nil || !strings.Contains(m.statusMsg, "sumiu do disco") {
		t.Fatalf("the edited note stays open with a notice (%q)", m.statusMsg)
	}
}
