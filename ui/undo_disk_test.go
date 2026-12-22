package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

// autosaved is m after the autosave of its focused note fired.
func autosaved(m Model) Model {
	b := m.ws.focus.buf
	next, _ := m.Update(autosaveMsg{path: b.path, seq: b.editSeq})
	return next.(Model)
}

// What the other side wrote is not mine to undo: after a merge, a conflict or
// a refresh, no `u` (nor ⌃r) and autosave takes it out of the file.
func TestUndoNeverTakesTheOtherSidesText(t *testing.T) {
	for name, c := range map[string]struct {
		from, to string // their change
		copies   int
		mine     bool // still in the file
	}{
		"merge":    {"# one", "# one, deles", 0, true},
		"conflict": {"example.com).", "example.com). deles", 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := notesVault(t)
			file := filepath.Join(dir, "one.md")
			m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "A")
			m = keys(t, typeText(t, m, " meu"), "esc")
			mustWrite(t, file, strings.Replace(readFile(t, file), c.from, c.to, 1))
			m = autosaved(m)
			for _, k := range []string{"u", "u", "u", "ctrl+r", "ctrl+r"} {
				m = autosaved(keys(t, m, k))
				if got := readFile(t, file); !strings.Contains(got, "deles") || strings.Contains(got, " meu") != c.mine {
					t.Fatalf("after %s:\n%s", k, got)
				}
			}
			if n := len(conflictCopies(t, dir)); n != c.copies {
				t.Fatalf("%d copies", n)
			}
		})
	}
	t.Run("refresh", func(t *testing.T) {
		dir := notesVault(t)
		file := filepath.Join(dir, "one.md")
		m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "A")
		m = autosaved(keys(t, typeText(t, m, " meu"), "esc"))
		mustWrite(t, file, strings.Replace(readFile(t, file), "# one", "# one, deles", 1))
		m.reloadBuffer(m.ws.focus.buf.path)
		if m.statusMsg == "" {
			t.Fatal("not told")
		}
		m = autosaved(keys(t, m, "u"))
		if got := readFile(t, file); !strings.Contains(got, "deles") || !strings.Contains(got, " meu") {
			t.Fatal(got)
		}
	})
	t.Run("same change", func(t *testing.T) {
		dir := notesVault(t)
		file := filepath.Join(dir, "one.md")
		m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "A")
		m = keys(t, typeText(t, m, " igual"), "esc")
		mustWrite(t, file, strings.Replace(readFile(t, file), "example.com).", "example.com). igual", 1))
		m = autosaved(keys(t, autosaved(m), "u"))
		if got := readFile(t, file); !strings.Contains(got, " igual") {
			t.Fatal(got)
		}
	})
	// typing goes on over a merge: only what came after it can be undone
	t.Run("insert mode", func(t *testing.T) {
		dir := notesVault(t)
		file := filepath.Join(dir, "one.md")
		m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "o")
		m = typeText(t, m, "meu")
		mustWrite(t, file, strings.Replace(readFile(t, file), "# one", "# one, deles", 1))
		m = autosaved(m)
		m = autosaved(keys(t, typeText(t, m, "depois"), "esc"))
		if got := readFile(t, file); !strings.Contains(got, "depois") || !strings.Contains(got, "deles") {
			t.Fatal(got)
		}
		m = autosaved(keys(t, m, "u", "u"))
		if got := readFile(t, file); strings.Contains(got, "depois") || !strings.Contains(got, "meu") || !strings.Contains(got, "deles") {
			t.Fatal(got)
		}
	})
}

// On a board `u` saves at once.
func TestBoardUndoNeverTakesTheOtherSidesText(t *testing.T) {
	for _, c := range [][2]string{{"beta", "beta, deles"}, {"{}", `{"deles":1}`}} {
		dir := notesVault(t)
		file := filepath.Join(dir, "board.md")
		m := openNamed(t, newTreeModel(t, dir), "Board")
		mustWrite(t, file, strings.Replace(readFile(t, file), c[0], c[1], 1))
		m = keys(t, m, "L")
		if got := readFile(t, file); !strings.Contains(got, c[1]) {
			t.Fatalf("L:\n%s", got)
		}
		keys(t, m, "u", "u")
		if got := readFile(t, file); !strings.Contains(got, c[1]) {
			t.Fatalf("u:\n%s", got)
		}
	}
}

// The file has no space at the end of the note; the text being typed does. A
// save between two words is not somebody else's change.
func TestAutosaveBetweenTwoWords(t *testing.T) {
	dir := notesVault(t)
	file := filepath.Join(dir, "one.md")
	m := autosaved(keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "o"))
	m = autosaved(typeText(t, m, "uma "))
	m.reloadBuffer(m.ws.focus.buf.path)
	m = autosaved(keys(t, typeText(t, m, "frase"), "esc"))
	if got := readFile(t, file); !strings.Contains(got, "\numa frase\n") || len(conflictCopies(t, dir)) != 0 {
		t.Fatalf("copies %v, file:\n%s", conflictCopies(t, dir), got)
	}
	autosaved(keys(t, m, "u"))
	if got := readFile(t, file); strings.Contains(got, "uma") {
		t.Fatalf("undo was lost:\n%s", got)
	}
}

// Edits that could not be written stay open whatever closes the pane, and
// lumi asks before it ends.
func TestEditsThatCannotBeSavedStayOpen(t *testing.T) {
	two := func(t *testing.T, m *Model, how string) {
		n, err := filesystem.ReadNote(filepath.Join(m.rootDir, "two.md"))
		if err != nil {
			t.Fatal(err)
		}
		m.openNoteIn(n, how)
	}
	for name, away := range map[string]func(*testing.T, *Model){
		"in its pane": func(*testing.T, *Model) {},
		"closed":      func(_ *testing.T, m *Model) { m.closePane() },
		"replaced":    func(t *testing.T, m *Model) { two(t, m, "replace") },
		"only":        func(t *testing.T, m *Model) { two(t, m, "vsplit"); m.onlyPane() },
	} {
		t.Run(name, func(t *testing.T) {
			dir := notesVault(t)
			file := filepath.Join(dir, "one.md")
			before := readFile(t, file)
			m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "A")
			m = keys(t, typeText(t, m, " meu"), "esc")
			// a folder in its place: the write fails for root too
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(file, 0o755); err != nil {
				t.Fatal(err)
			}
			at := m.ws.focus.buf.path
			away(t, &m)
			if b := m.ws.bufs[at]; b == nil || !strings.Contains(b.eng.Text(), " meu") {
				t.Fatal("the edits are gone")
			}
			ask := func(m Model) Model {
				next, cmd := m.Update(keyMsg("ctrl+c"))
				m = next.(Model)
				if quits(cmd) || !m.showConfirm || !strings.Contains(m.confirmMsg, "one.md") {
					t.Fatalf("not asked: %q", m.confirmMsg)
				}
				return m
			}
			m = ask(m)
			if next, cmd := m.Update(keyMsg("enter")); quits(cmd) || !next.(Model).showConfirm {
				t.Fatal("enter answered")
			}
			if next, cmd := m.Update(keyMsg("y")); !quits(cmd) || next.(Model).showConfirm {
				t.Fatal("y does not quit")
			}
			m = ask(keys(t, m, "n"))
			m = keys(t, m, "esc")
			// another book ends the program too
			next, cmd := m.startOpenNote("", t.TempDir(), "x.md")
			if m = next.(Model); quits(cmd) || m.SwitchTarget() != "" {
				t.Fatal("went to the other book")
			}
			m = keys(t, m, "n")
			// there is space again
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, file, before)
			if _, cmd := m.Update(keyMsg("ctrl+c")); !quits(cmd) || !strings.Contains(readFile(t, file), " meu") {
				t.Fatalf("not saved:\n%s", readFile(t, file))
			}
		})
	}
}

// A merge that adds lines above leaves the cursor of every pane on its words:
// typing goes on where it was.
func TestAMergeAboveLeavesTheCursorOnItsLine(t *testing.T) {
	dir := notesVault(t)
	file := filepath.Join(dir, "one.md")
	above := func() {
		mustWrite(t, file, strings.Replace(readFile(t, file), "# one\n", "deles\n\ndeles\n\n# one\n", 1))
	}
	m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G")
	first := m.ws.focus
	m.openNoteIn(first.buf.note, "vsplit")
	m.ws.focus.view = viewSource
	m = keys(t, m, "G", "A")
	line := first.cur.Line
	m = typeText(t, m, " meu")
	above()
	m = autosaved(m)
	if first == m.ws.focus || first.cur.Line != line+4 {
		t.Fatalf("the other pane is at %d, was at %d", first.cur.Line, line)
	}
	m = autosaved(keys(t, typeText(t, m, " depois"), "esc"))
	if got := readFile(t, file); !strings.Contains(got, "example.com). meu depois\n") || strings.Count(got, "deles") != 2 {
		t.Fatal(got)
	}
	// nothing of mine to merge: the file is read again
	at := m.ws.focus.buf.eng.Cursor()
	above()
	m.reloadBuffer(m.ws.focus.buf.path)
	if now := m.ws.focus.buf.eng.Cursor(); now.Line != at.Line+4 || now.Col != at.Col {
		t.Fatalf("at %v, was at %v", now, at)
	}
}
