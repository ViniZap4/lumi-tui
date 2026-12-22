package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

type breakMsg struct{}

// breaking is a Model that panics on breakMsg.
type breaking struct{ Model }

func (b breaking) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(breakMsg); ok {
		panic("test")
	}
	tm, cmd := b.Model.Update(msg)
	return breaking{tm.(Model)}, cmd
}

func editedOne(t *testing.T) (Model, string) {
	t.Helper()
	dir := notesVault(t)
	m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "A")
	return typeText(t, m, " meu"), filepath.Join(dir, "one.md")
}

// After a panic there is no model; the edits still reach the disk.
func TestEditsSurviveAPanic(t *testing.T) {
	m, file := editedOne(t)
	p := tea.NewProgram(breaking{m}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutSignalHandler())
	go p.Send(breakMsg{})
	if final, err := p.Run(); err == nil || final != nil {
		t.Fatalf("no panic: %v, %v", final, err)
	}
	var out bytes.Buffer
	m.Edits().Flush(&out)
	if got := readFile(t, file); !strings.Contains(got, " meu") || out.Len() != 0 {
		t.Fatalf("%s\n%s", got, out.String())
	}
}

// A text that cannot go to its note is kept where only the user can read it.
func TestEditsThatCannotBeFlushedAreKept(t *testing.T) {
	m, file := editedOne(t)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	m.Edits().Flush(&out)
	kept, err := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".config", "lumi", "state", "recovered", "*-one.md"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("%v, %v\n%s", kept, err, out.String())
	}
	t.Cleanup(func() { os.Remove(kept[0]) })
	if st, err := os.Stat(kept[0]); err != nil || st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("%v, %v", st, err)
	}
	if !strings.Contains(readFile(t, kept[0]), " meu") || !strings.Contains(out.String(), kept[0]) || strings.Contains(out.String(), " meu") {
		t.Fatal(out.String())
	}
}

// A header typed in the text of a note without one becomes the note's header.
func TestHeaderTypedByHand(t *testing.T) {
	dir := notesVault(t)
	file := filepath.Join(dir, "plano.md")
	mustWrite(t, file, "corpo\n")
	m := keys(t, openNamed(t, newTreeModel(t, dir), "Plano"), "i")
	b := m.ws.focus.buf
	b.eng.SetText("---\ntitle: Meu\n---\n\ncorpo\nfim")
	at := b.eng.Cursor()
	at.Line, at.Col = 5, 1
	b.eng.SetCursor(at)
	m = autosaved(m)
	if at = b.eng.Cursor(); b.eng.Text() != "corpo\nfim" || at.Line != 1 || at.Col != 1 || b.dirty() || b.note.Title != "Meu" {
		t.Fatalf("%q at %v, title %q", b.eng.Text(), at, b.note.Title)
	}
	m = keys(t, m, "A")
	m = autosaved(keys(t, typeText(t, m, " novo"), "esc"))
	if got := readFile(t, file); got != "---\ntitle: Meu\n---\n\ncorpo\nfim novo\n" || len(conflictCopies(t, dir)) != 0 {
		t.Fatalf("copies %v\n%s", conflictCopies(t, dir), got)
	}
	autosaved(keys(t, m, "u", "u", "u"))
	if got := readFile(t, file); strings.Count(got, "title:") != 1 {
		t.Fatal(got)
	}
}
