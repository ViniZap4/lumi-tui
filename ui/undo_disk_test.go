package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/vim"
)

// autosaved is m after the autosave of its focused note fired.
func autosaved(m Model) Model {
	b := m.ws.focus.buf
	next, _ := m.Update(autosaveMsg{path: b.path, seq: b.editSeq})
	return next.(Model)
}

// What the other side wrote is not mine to undo: after a merge, a conflict or
// a refresh, no `u` (nor ⌃r) and autosave takes it out of the file. My own
// edits still go and come back, except after a conflict.
func TestUndoNeverTakesTheOtherSidesText(t *testing.T) {
	for name, c := range map[string]struct {
		from, to string // their change
		copies   int
		mine     string // the keys after which my text is in the file
	}{
		"merge":    {"# one", "# one, deles", 0, "ctrl+r"},
		"conflict": {"example.com).", "example.com). deles", 1, ""},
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
				if got := readFile(t, file); !strings.Contains(got, "deles") || strings.Contains(got, " meu") != (k == c.mine) {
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
		if m.statusMsg == i18n.T(i18n.CoreUndoRestarts) {
			t.Fatal("undo was lost")
		}
		for _, k := range []string{"u", "ctrl+r"} {
			m = autosaved(keys(t, m, k))
			if got := readFile(t, file); !strings.Contains(got, "deles") || strings.Contains(got, " meu") != (k == "ctrl+r") {
				t.Fatalf("after %s:\n%s", k, got)
			}
		}
	})
	// their change is where mine was: that step cannot be taken back alone
	t.Run("refresh, same line", func(t *testing.T) {
		dir := notesVault(t)
		file := filepath.Join(dir, "one.md")
		m := keys(t, openNamed(t, newTreeModel(t, dir), "One"), "i", "G", "A")
		m = autosaved(keys(t, typeText(t, m, " meu"), "esc"))
		mustWrite(t, file, strings.Replace(readFile(t, file), " meu", " meu, deles", 1))
		m.reloadBuffer(m.ws.focus.buf.path)
		if m.statusMsg != i18n.T(i18n.CoreUndoRestarts) {
			t.Fatalf("not told: %q", m.statusMsg)
		}
		m = autosaved(keys(t, m, "u"))
		if got := readFile(t, file); !strings.Contains(got, " meu, deles") {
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
	// typing goes on over a merge: what came after it is a step of its own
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
		for i, mine := range []bool{true, false} {
			m = autosaved(keys(t, m, "u"))
			if got := readFile(t, file); strings.Contains(got, "depois") || strings.Contains(got, "meu") != mine || !strings.Contains(got, "deles") {
				t.Fatalf("after %d u:\n%s", i+1, got)
			}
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
			line := stripAnsi(m.renderStatusLine())
			if got := strings.Contains(line, i18n.N(i18n.CoreUnsavedAway, 1)); got != (name != "in its pane") {
				t.Fatalf("status line: %q", line)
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

const shopping = "# Compras\n\n- [ ] leite\n- [ ] pão\n- [ ] ovos\n- [ ] arroz\n"

// theirShopping is shopping without the bread, and changed on both ends.
const theirShopping = "# Compras do mês\n\n- [ ] leite\n- [ ] ovos\n- [ ] arroz\n- [ ] feijão\n"

func typingBread(t *testing.T) (Model, *noteBuffer, string) {
	t.Helper()
	dir := notesVault(t)
	file := filepath.Join(dir, "lista.md")
	mustWrite(t, file, shopping)
	m := keys(t, openNamed(t, newTreeModel(t, dir), "Lista"), "i", "g", "g", "j", "j", "j", "A")
	b := m.ws.focus.buf
	if !b.eng.Typing() || b.eng.Cursor().Line != 3 {
		t.Fatalf("setup: at %v", b.eng.Cursor())
	}
	return m, b, file
}

// The line being typed in was deleted by somebody else: what is typed next never
// lands in another task.
func TestTypingInALineThatIsGone(t *testing.T) {
	t.Run("refresh", func(t *testing.T) {
		m, b, file := typingBread(t)
		mustWrite(t, file, theirShopping)
		m.reloadBuffer(b.path)
		if b.eng.Text()+"\n" != shopping || !b.eng.Typing() || m.statusMsg != i18n.T(i18n.CoreChangedOnDisk) {
			t.Fatalf("%q, status %q", b.eng.Text(), m.statusMsg)
		}
		m = keys(t, m, "esc")
		if b.eng.Text()+"\n" != theirShopping || b.dirty() || b.waiting {
			t.Fatalf("after Esc: %q", b.eng.Text())
		}
	})
	t.Run("refresh, nobody types", func(t *testing.T) {
		m, b, file := typingBread(t)
		mustWrite(t, file, theirShopping)
		m.reloadBuffer(b.path)
		if m.watchHeld() == nil || m.watchHeld() != nil {
			t.Fatal("the timer is armed never, or twice")
		}
		next, _ := m.Update(refreshHeldMsg{b.path, b.editSeq - 1})
		if m = next.(Model); b.eng.Text()+"\n" != shopping || !b.held {
			t.Fatalf("changed under the hands of who types, or not armed again: %q", b.eng.Text())
		}
		next, _ = m.Update(refreshHeldMsg{b.path, b.editSeq})
		if m = next.(Model); !b.eng.Typing() || b.waiting || len(b.eng.Lines()[b.eng.Cursor().Line]) != 0 || strings.Count(b.eng.Text(), "\n") != strings.Count(theirShopping, "\n") {
			t.Fatalf("%q", b.eng.Text())
		}
		m = autosaved(keys(t, m, "esc"))
		if b.eng.Text()+"\n" != theirShopping || readFile(t, file) != theirShopping {
			t.Fatalf("after Esc: %q", b.eng.Text())
		}
	})
	t.Run("refresh, typing on", func(t *testing.T) {
		m, b, file := typingBread(t)
		mustWrite(t, file, theirShopping)
		m.reloadBuffer(b.path)
		m = autosaved(typeText(t, m, " integral"))
		m = keys(t, m, "esc")
		if got := readFile(t, file); got != theirShopping || len(conflictCopies(t, filepath.Dir(file))) != 1 {
			t.Fatal(got)
		}
	})
	t.Run("conflict", func(t *testing.T) {
		m, b, file := typingBread(t)
		m = typeText(t, m, " integral")
		mustWrite(t, file, theirShopping)
		m = autosaved(m)
		if !b.eng.Typing() || b.dirty() || readFile(t, file) != theirShopping || len(conflictCopies(t, filepath.Dir(file))) != 1 {
			t.Fatalf("typing %v, dirty %v, %s", b.eng.Typing(), b.dirty(), readFile(t, file))
		}
		m = autosaved(keys(t, typeText(t, m, "duzia"), "esc"))
		got := readFile(t, file)
		if !strings.Contains(got, "\nduzia\n") || strings.Replace(got, "duzia\n", "", 1) != theirShopping {
			t.Fatal(got)
		}
	})
}

// The same task three times and lines added above: typing goes on in the one it
// was in.
func TestTypingInOneOfThreeEqualTasks(t *testing.T) {
	dir := notesVault(t)
	file := filepath.Join(dir, "lista.md")
	mustWrite(t, file, "# Lista\n\n- [ ] igual\n- [ ] igual\n- [ ] igual\n")
	m := keys(t, openNamed(t, newTreeModel(t, dir), "Lista"), "i", "g", "g", "j", "j", "j", "A")
	b := m.ws.focus.buf
	mustWrite(t, file, "# Lista\n\n- [ ] nova\n- [ ] outra\n- [ ] igual\n- [ ] igual\n- [ ] igual\n")
	m.reloadBuffer(b.path)
	autosaved(keys(t, typeText(t, m, ", meu"), "esc"))
	if got := readFile(t, file); got != "# Lista\n\n- [ ] nova\n- [ ] outra\n- [ ] igual\n- [ ] igual, meu\n- [ ] igual\n" {
		t.Fatal(got)
	}
}

// A popup over a task that somebody deletes meanwhile: no other task changes.
func TestAPopupOverATaskThatIsGone(t *testing.T) {
	for name, c := range map[string]struct {
		open, pick []string
	}{
		"status":     {[]string{"g", "S"}, []string{"/"}},
		"recurrence": {[]string{" ", "t", "r"}, []string{"enter"}},
	} {
		t.Run(name, func(t *testing.T) {
			m, b, file := typingBread(t)
			m = keys(t, m, "esc")
			m = keys(t, m, c.open...)
			if m.popup == nil && m.recur == nil {
				t.Fatal("nothing opened")
			}
			mustWrite(t, file, theirShopping)
			m = keys(t, m, c.pick...)
			if got := readFile(t, file); got != theirShopping || b.eng.Text()+"\n" != theirShopping || m.statusMsg != i18n.T(i18n.CoreTaskMoved) {
				t.Fatalf("status %q, %s", m.statusMsg, got)
			}
		})
	}
}

// A template whose place is gone is not inserted: the picker opens again.
func TestATemplateWhosePlaceIsGone(t *testing.T) {
	m, b, file := typingBread(t)
	if err := os.Mkdir(filepath.Join(filepath.Dir(file), "Modelos"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(filepath.Dir(file), "Modelos", "simples.md"), "do modelo\n")
	m = keys(t, m, "esc")
	m, _ = m.templateInsertStart()
	if m.popup == nil {
		t.Fatal("no picker")
	}
	first := m.popup
	mustWrite(t, file, theirShopping)
	m = keys(t, m, "enter")
	if got := readFile(t, file); got != theirShopping || m.popup == nil || m.popup == first || b.eng.Text()+"\n" != theirShopping {
		t.Fatalf("popup %v, %s", m.popup != nil, got)
	}
}

// "Done" is for what is in the note: not when it is only in a conflict copy, nor
// when it could not be saved.
func TestAnActionThatIsNotInTheNoteIsNotDone(t *testing.T) {
	inPlace := func(t *testing.T, file, from, to string) {
		mustWrite(t, file, strings.Replace(readFile(t, file), from, to, 1))
	}
	for name, c := range map[string]struct {
		note   string
		theirs [2]string // the same place as the action
		do     func(m *Model)
		done   string
	}{
		"toggle a task": {"Lista", [2]string{"[ ] pão", "[/] pão"}, func(m *Model) {
			m.toggleTask(m.ws.focus.buf, 3)
		}, i18n.T(i18n.CoreTaskDone)},
		":w": {"Lista", [2]string{"pão", "deles"}, func(m *Model) {
			b := m.ws.focus.buf
			b.eng.SetText(strings.Replace(b.eng.Text(), "pão", "meu", 1))
			*m, _ = m.runEffect(m.ws.focus, vim.Effect{Kind: vim.EffWrite})
		}, i18n.T(i18n.CoreWritten, "lista.md")},
		"undo on a board": {"Board", [2]string{"beta", "deles"}, func(m *Model) {
			b := m.ws.focus.buf
			b.eng.SetText(strings.Replace(b.eng.Text(), "beta", "meu", 1))
			b.eng.SetText(strings.Replace(b.eng.Text(), "meu", "meu dois", 1))
			next, _ := m.Update(keyMsg("u"))
			*m = next.(Model)
		}, i18n.T(i18n.BoardUndone)},
	} {
		for _, how := range []string{"saved", "conflict", "not saved"} {
			t.Run(name+", "+how, func(t *testing.T) {
				dir := notesVault(t)
				mustWrite(t, filepath.Join(dir, "lista.md"), shopping)
				m := openNamed(t, newTreeModel(t, dir), c.note)
				file := m.ws.focus.buf.path
				switch how {
				case "conflict":
					inPlace(t, file, c.theirs[0], c.theirs[1])
				case "not saved": // a folder in its place: for root too
					if err := os.Remove(file); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(file, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				c.do(&m)
				if got := strings.Contains(m.statusMsg, c.done); got != (how == "saved") {
					t.Fatalf("status %q", m.statusMsg)
				}
				if how != "saved" && m.toastMsg == "" {
					t.Fatal("not told")
				}
				if n := len(conflictCopies(t, dir)); (n == 1) != (how == "conflict") {
					t.Fatalf("%d copies", n)
				}
			})
		}
	}
}

// A card I moved, and somebody else deleted or moved after that: `u` neither
// brings it back nor puts it on the board twice.
func TestUndoOfAMoveOfACardTheyChanged(t *testing.T) {
	for name, below := range map[string]string{"deleted": "", "moved back up": "- [ ] beta\n", "moved to a new lane": "## Fim\n\n"} {
		t.Run(name, func(t *testing.T) {
			dir := notesVault(t)
			file := filepath.Join(dir, "board.md")
			if below == "## Fim\n\n" {
				mustWrite(t, file, strings.Replace(readFile(t, file), "%% kanban", below+"%% kanban", 1))
			}
			m := openNamed(t, newTreeModel(t, dir), "Board")
			m.ws.focus.bcol, m.ws.focus.bcard = 0, 0
			before := readFile(t, file)
			m = keys(t, m, "L")
			mine := readFile(t, file)
			var card string
			for l := range strings.Lines(mine) {
				if strings.Contains(l, "alpha") {
					card += l
				}
			}
			if mine == before || strings.Count(card, "\n") != 1 {
				t.Fatalf("setup:\n%s", mine)
			}
			theirs := strings.Replace(mine, card, "", 1)
			if below != "" {
				theirs = strings.Replace(theirs, below, below+card, 1)
			}
			mustWrite(t, file, theirs)
			m.reloadBuffer(m.ws.focus.buf.path)
			for range 3 {
				m = autosaved(keys(t, m, "u"))
				if got := readFile(t, file); got != theirs {
					t.Fatalf("got\n%s\nwant\n%s", got, theirs)
				}
			}
		})
	}
}
