package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/vim"
)

// typedAt is a note without a header, open in the editor with text typed in it
// and the cursor at line, col.
func typedAt(t *testing.T, old, text string, line, col int) (Model, *noteBuffer, string) {
	t.Helper()
	dir := notesVault(t)
	file := filepath.Join(dir, "plano.md")
	mustWrite(t, file, old)
	m := keys(t, openNamed(t, newTreeModel(t, dir), "Plano"), "i")
	b := m.ws.focus.buf
	b.eng.SetText(text)
	b.eng.SetCursor(vim.Pos{Line: line, Col: col})
	return m, b, file
}

// A header typed by hand waits for the cursor to leave it, fences included, and
// then leaves the text, with the space being typed after it kept.
func TestHeaderTypedByHand(t *testing.T) {
	m, b, file := typedAt(t, "corpo\n", "---\ntitle: Meu\n---\n\ncorpo\nfim ", 0, 0)
	for line := range 3 {
		b.eng.SetCursor(vim.Pos{Line: line})
		next, again := m.Update(autosaveMsg{path: b.path, seq: b.editSeq})
		m = next.(Model)
		if got := readFile(t, file); got != "corpo\n" || !b.dirty() || again == nil {
			t.Fatalf("line %d: dirty %v, timer %v, file %q", line, b.dirty(), again != nil, got)
		}
	}
	b.eng.SetCursor(vim.Pos{Line: 5, Col: 2})
	m = autosaved(m)
	if at := b.eng.Cursor(); b.eng.Text() != "corpo\nfim " || at != (vim.Pos{Line: 1, Col: 2}) || b.dirty() || b.note.Title != "Meu" {
		t.Fatalf("%q at %v, title %q", b.eng.Text(), at, b.note.Title)
	}
	m = keys(t, m, "A")
	m = autosaved(keys(t, typeText(t, m, "novo"), "esc"))
	if got := readFile(t, file); got != "---\ntitle: Meu\n---\n\ncorpo\nfim novo\n" || len(conflictCopies(t, filepath.Dir(file))) != 0 {
		t.Fatal(got)
	}
	autosaved(keys(t, m, "u", "u", "u"))
	if got := readFile(t, file); strings.Count(got, "title:") != 1 {
		t.Fatal(got)
	}
}

// :w takes the header with the cursor still in it.
func TestHeaderTypedByHandForced(t *testing.T) {
	m, b, file := typedAt(t, "corpo\n", "---\ntitle: Meu\n---\ncorpo", 1, 3)
	m = keys(t, typeText(t, m, ":w"), "enter")
	if got := readFile(t, file); got != "---\ntitle: Meu\n---\ncorpo\n" || b.eng.Text() != "corpo" || b.dirty() {
		t.Fatalf("%q, buffer %q", got, b.eng.Text())
	}
}

// `---` typed above a rule further down is not a header: nothing between them
// leaves the editor, and the file says so to every reader.
func TestARuleTypedAtTheTop(t *testing.T) {
	const text = "---\n\nprosa\n\n---\nfim"
	m, b, file := typedAt(t, "prosa\n\n---\nfim\n", text, 0, 3)
	for range 2 {
		m = autosaved(m)
		if got := readFile(t, file); got != "\n"+text+"\n" || b.eng.Text() != text || b.dirty() {
			t.Fatalf("%q, buffer %q", got, b.eng.Text())
		}
	}
}

// What was text before stays text, even if it reads like a header.
func TestAHeaderThatWasTextStaysText(t *testing.T) {
	const text = "---\ntitle: um\n---\n\nfim"
	m, b, file := typedAt(t, "\n"+text+"\n", text+" novo", 4, 0)
	autosaved(m)
	if got := readFile(t, file); got != "\n"+text+" novo\n" || b.eng.Text() != text+" novo" {
		t.Fatalf("%q, buffer %q", got, b.eng.Text())
	}
}

// Prose between two rules may look like YAML. With no key lumi knows it stays,
// the status line says so once, and a known key added later makes it a header.
func TestABlockWithoutAKnownKeyStaysText(t *testing.T) {
	const text = "---\nObs: texto\n---\n\nfim"
	m, b, file := typedAt(t, "fim\n", text, 1, 3)
	if next, again := m.Update(autosaveMsg{path: b.path, seq: b.editSeq}); again == nil || readFile(t, file) != "fim\n" {
		t.Fatal("saved with the cursor in the block")
	} else {
		m = next.(Model)
	}
	b.eng.SetCursor(vim.Pos{Line: 4})
	told := i18n.T(i18n.CoreHeaderText)
	m = autosaved(m)
	if got := readFile(t, file); got != "\n"+text+"\n" || b.eng.Text() != text || b.dirty() || m.toastMsg != told {
		t.Fatalf("%q, buffer %q, toast %q", got, b.eng.Text(), m.toastMsg)
	}
	m.toastMsg = ""
	b.eng.SetText(text + " novo")
	m = autosaved(m)
	if got := readFile(t, file); got != "\n"+text+" novo\n" || m.toastMsg != "" {
		t.Fatalf("%q, toast %q", got, m.toastMsg)
	}
	b.eng.SetText("---\nObs: texto\ntitle: Meu\n---\n\nfim")
	b.eng.SetCursor(vim.Pos{Line: 5})
	autosaved(m)
	if got := readFile(t, file); got != "---\nObs: texto\ntitle: Meu\n---\n\nfim\n" || b.eng.Text() != "fim" {
		t.Fatalf("%q, buffer %q", got, b.eng.Text())
	}
}

// A property the book defines is a known key. The autosave waits for the
// book's properties, which may take the network; one that cannot read them
// leaves the block as text.
func TestABookPropertyMakesAHeader(t *testing.T) {
	old := PropsInfo
	t.Cleanup(func() { PropsInfo = old })
	const text = "---\nCliente: x\n---\n\nfim"
	for name, schema := range map[string]map[string]any{"defined": {"Cliente": "text"}, "other": {"Prazo": "date"}, "unread": nil} {
		PropsInfo = func(_, _ string) (map[string]any, []string) { return schema, nil }
		m, b, file := typedAt(t, "fim\n", text, 4, 0)
		ask := m.askHeadProps(b)
		if ask == nil || m.askHeadProps(b) != nil {
			t.Fatal("asked never, or twice")
		}
		m = autosaved(m)
		if got := readFile(t, file); got != "fim\n" {
			t.Fatalf("%s: saved before the answer: %q", name, got)
		}
		next, _ := m.Update(ask())
		m = autosaved(next.(Model))
		want := "\n" + text + "\n"
		if name == "defined" {
			want = text + "\n"
		}
		if got := readFile(t, file); got != want || b.dirty() {
			t.Fatalf("%s: %q", name, got)
		}
	}
}

// `--- ` is a fence to Lumi.app: the header is taken, with clean fences.
func TestATypedHeaderWithBlanksAfterItsFences(t *testing.T) {
	m, b, file := typedAt(t, "fim\n", "--- \ntitle: Meu\n---\t\n\nfim", 4, 0)
	autosaved(m)
	if got := readFile(t, file); got != "---\ntitle: Meu\n---\n\nfim\n" || b.eng.Text() != "fim" {
		t.Fatalf("%q, buffer %q", got, b.eng.Text())
	}
}
