package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/notestate"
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

// namedFile is the file at the end of the only line of out.
func namedFile(t *testing.T, out string) string {
	t.Helper()
	i := strings.Index(out, string(filepath.Separator))
	if i < 0 || strings.Count(out, "\n") != 1 {
		t.Fatalf("no file named: %q", out)
	}
	f := strings.TrimSpace(out[i:])
	t.Cleanup(func() { os.Remove(f) })
	return f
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
	before := readFile(t, file)
	m.Edits().Flush(&out, true)
	if got := readFile(t, file); !strings.Contains(got, " meu") {
		t.Fatalf("%s\n%s", got, out.String())
	}
	if kept := namedFile(t, out.String()); readFile(t, kept) != before {
		t.Fatalf("kept %s", readFile(t, kept))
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
	m.Edits().Flush(&out, false)
	kept, err := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".config", "lumi", "state", "recovered", "local", "*", "*-one.md"))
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

// A panic halfway through a change can leave the buffer with less than there
// was: what the file had is not lost with it.
func TestAPanicWithAnEmptiedBuffer(t *testing.T) {
	m, file := editedOne(t)
	before := readFile(t, file)
	m.ws.focus.buf.eng.SetText("")
	var out bytes.Buffer
	m.Edits().Flush(&out, true)
	if kept := namedFile(t, out.String()); readFile(t, kept) != before {
		t.Fatalf("kept %q", readFile(t, kept))
	}
}

func TestAConflictWhileFlushingIsNamed(t *testing.T) {
	m, file := editedOne(t)
	theirs := strings.Replace(readFile(t, file), "example.com).", "example.com). deles", 1)
	mustWrite(t, file, theirs)
	var out bytes.Buffer
	m.Edits().Flush(&out, false)
	if kept := namedFile(t, out.String()); !strings.Contains(readFile(t, kept), " meu") || filepath.Dir(kept) != filepath.Dir(file) || readFile(t, file) != theirs {
		t.Fatal(out.String())
	}
}

// The book went to another account while a note of the first was open: its text
// is still the first one's.
func TestAnOpenNoteStaysWithItsAccount(t *testing.T) {
	m, _ := editedOne(t)
	was := *m.ws.focus.buf.owner
	m.activeBookID = "de-outra-conta"
	m = typeText(t, m, "x")
	if got := *m.ws.focus.buf.owner; got != was || got == m.noteKey(got.Note) {
		t.Fatalf("%+v, was %+v", got, was)
	}
}

// Recovered texts are told when lumi starts, after any other notice.
func TestRecoveredTextsAreToldAtStart(t *testing.T) {
	root := newYaziVault(t)
	forgetLastNote(t, root)
	told := func(m Model) (Model, string) {
		for _, msg := range drainFast(m.Init()) {
			if msg, ok := msg.(recoveredMsg); ok {
				m.toastMsg = "outro aviso"
				next, _ := m.Update(msg)
				if m = next.(Model); m.toastMsg != "outro aviso" {
					t.Fatalf("over the other notice: %q", m.toastMsg)
				}
				m.toastMsg = ""
				next, _ = m.Update(msg)
				m = next.(Model)
			}
		}
		return m, m.toastMsg
	}
	first := NewModelWithInitialNote(root, "").TellRecovered()
	if _, s := told(first); s != "" {
		t.Fatalf("nothing to tell: %q", s)
	}
	f, err := notestate.Recover(notestate.Key{Book: "b", Note: "n.md"}, notestate.Gen(), "texto", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Remove(f)
		os.Remove(filepath.Join(os.Getenv("HOME"), ".config", "lumi", "state", "recovered", ".told"))
	})
	if _, s := told(first); s != "1 texto recuperado em ~/.config/lumi/state/recovered" {
		t.Fatalf("%q", s)
	}
	if _, s := told(first); s != "" {
		t.Fatalf("told at the next start: %q", s)
	}
	if _, s := told(NewModelWithInitialNote(root, "")); s != "" { // another book, later
		t.Fatalf("told again: %q", s)
	}
}

// editedInBook is editedOne in book "b", which the registry holds as b.
func editedInBook(t *testing.T, b books.Book, accounts ...account.Account) (Model, string, *feed.Manager, *books.Registry) {
	t.Helper()
	dir := notesVault(t)
	reg := &books.Registry{}
	b.ID, b.Name, b.Path = "b", "Livro", dir
	reg.Add(b)
	mgr := feed.NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, accounts)
	mgr.SetCacheDir(t.TempDir())
	m := newTreeModel(t, dir).WithBooks(mgr, "b")
	m = keys(t, openNamed(t, m, "One"), "i", "G", "A")
	return typeText(t, m, " meu"), filepath.Join(dir, "one.md"), mgr, reg
}

// After a sign-out nothing of the account goes to the recovery folder: a crash
// leaves the edit beside the note. Signing in again brings the folder back.
func TestACrashAfterASignOut(t *testing.T) {
	ana := account.Account{Server: "https://s.example", Username: "ana", Token: "t"}
	bound := books.Book{Kind: books.KindBound, ServerURL: ana.Server, Account: ana.Username, VaultID: "v"}
	for name, c := range map[string]struct {
		wipe, again, kept bool
	}{
		"signed out here":            {wipe: true},
		"signed out by another lumi": {},
		"and in again":               {wipe: true, again: true, kept: true},
	} {
		t.Run(name, func(t *testing.T) {
			m, file, mgr, _ := editedInBook(t, bound, ana)
			t.Cleanup(func() { _ = notestate.WipeAccount(ana.Server, ana.Username) })
			before := readFile(t, file)
			if c.wipe {
				ClearRecentsForAccount(ana.Username, ana.Server)
			}
			mgr.RemoveAccount(ana.Server, ana.Username)
			m = typeText(t, m, "!")
			if c.again {
				mgr.AddAccount(ana)
				m = typeText(t, m, "!")
			}
			var out bytes.Buffer
			m.Edits().Flush(&out, true)
			f := namedFile(t, out.String())
			if c.kept {
				if readFile(t, f) != before || !strings.Contains(f, "recovered") || !strings.Contains(readFile(t, file), " meu!!") {
					t.Fatal(out.String())
				}
				return
			}
			if !strings.Contains(readFile(t, f), " meu!") || filepath.Dir(f) != filepath.Dir(file) || !strings.Contains(f, ".conflict-") || readFile(t, file) != before {
				t.Fatal(out.String())
			}
		})
	}
}

// A book that was only local gets an account, and later another one.
func TestAnOpenNoteTakesTheFirstAccount(t *testing.T) {
	m, _, mgr, reg := editedInBook(t, books.Book{Kind: books.KindLocal})
	for _, name := range []string{"ana", "bia"} {
		b := reg.Get("b")
		b.Kind, b.ServerURL, b.Account, b.VaultID = books.KindBound, "https://s.example", name, "v"
		mgr.AddAccount(account.Account{Server: b.ServerURL, Username: name, Token: "t"})
		m = typeText(t, m, "x")
		if k := *m.ws.focus.buf.owner; k != (notestate.Key{Server: b.ServerURL, Account: "ana", Book: "b", Note: "one.md"}) {
			t.Fatalf("%s: %+v", name, k)
		}
	}
}
