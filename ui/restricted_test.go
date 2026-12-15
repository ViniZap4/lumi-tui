package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/feed"
)

// SPEC-ENTERPRISE §8.5, §8.8: on a bound book the restricted folders this
// account sees carry the lock (kind folder.restricted, tone warning); a
// note a folder rule took away keeps its file, which reads "sem acesso",
// and links to it render unresolved.
func restrictedBook(t *testing.T) (Model, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "RH"))
	mustWrite(t, filepath.Join(root, "RH", "folha.md"), "# folha\n")
	mustMkdir(t, filepath.Join(root, "Aberta"))
	mustWrite(t, filepath.Join(root, "guia.md"), "---\nid: guia\ntitle: Guia\n---\n# Guia\n\nVer [o segredo](segredo.md).\n")
	mustWrite(t, filepath.Join(root, "segredo.md"), "---\nid: segredo\ntitle: Segredo\n---\n# Segredo\n")
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "rb", Name: "Equipe", Kind: books.KindBound, ServerURL: "https://lumi.example", Account: "ana", VaultID: "v", Path: root})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	mgr := feed.NewManager(st, nil)
	cache := t.TempDir()
	mgr.SetCacheDir(cache)
	c := feed.LoadCache(cache, "rb", "v", "https://lumi.example")
	c.Unsynced = map[string]feed.UnsyncedNote{"segredo": {Path: "segredo.md", Reason: feed.UnsyncedHidden, Since: time.Now()}}
	if err := c.Save(cache, "rb"); err != nil {
		t.Fatal(err)
	}
	resetRestrictedState()
	boundRestricted.Store("rb", []string{"RH"})
	t.Cleanup(resetRestrictedState)
	m := NewModelWithInitialNote(root, "").WithBooks(mgr, "rb")
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = settle(tm.(Model), m.loadItems) // not Init: waitForBooks would block
	m.refreshLostNotes()
	return m, root
}

func TestRestrictedFolderLockAndLostNote(t *testing.T) {
	m, root := restrictedBook(t)
	_ = m.View() // publishes the frame's book binding
	if st := styleOfPath(filepath.Join(root, "RH"), true); st.Kind != "folder.restricted" || st.Icon != "folder.lock" || st.Tone != "warning" {
		t.Fatalf("RH style %+v", st)
	}
	if st := styleOfPath(filepath.Join(root, "Aberta"), true); st.Kind != "folder" {
		t.Fatalf("an open folder got %+v", st)
	}
	out := stripAnsi(m.View())
	if !strings.Contains(out, "▣ RH/") {
		t.Errorf("no lock on RH:\n%s", out)
	}
	if !strings.Contains(out, "segredo.md · sem acesso") && !strings.Contains(out, "Segredo · sem acesso") {
		t.Errorf("the lost note is not marked:\n%s", out)
	}
	setIcons(config.IconsNerd)
	if g := iconFor(styleOfPath(filepath.Join(root, "RH"), true)); g != string(rune(0xf023)) {
		t.Errorf("nerd lock %q", g)
	}
	setIcons(config.IconsASCII)
	if g := iconFor(styleOfPath(filepath.Join(root, "RH"), true)); g != "L" {
		t.Errorf("ascii lock %q", g)
	}
	setIcons(config.IconsAuto)

	// links to the lost note read unresolved, like a missing note
	if n := m.resolveLink(filepath.Join(root, "guia.md"), "segredo.md"); n != nil {
		t.Errorf("a link resolved to the lost note %s", n.Path)
	}
	if r := bookIndexOf(root).resolveHref("guia.md", "segredo.md"); r != nil {
		t.Errorf("the link index resolved the lost note: %+v", r)
	}
	if m.findNoteLoose("segredo") != "" {
		t.Error("the transclusion router found the lost note")
	}

	// opening the file (it is the user's) says it no longer syncs
	m = cursorTo(t, m, "Segredo")
	m = keys(t, m, "enter")
	if m.ws == nil || m.ws.focus == nil {
		t.Fatal("the file did not open")
	}
	if !strings.Contains(m.statusMsg, "não está mais visível") {
		t.Errorf("status %q", m.statusMsg)
	}
	if !strings.Contains(stripAnsi(m.View()), "sem acesso") {
		t.Errorf("the pane title lacks the mark")
	}
}

// A local book has neither locks nor lost notes.
func TestRestrictedNeedsBoundBook(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "RH"))
	m := NewModelWithInitialNote(root, "")
	m = drive(m)
	_ = m.View()
	if st := styleOfPath(filepath.Join(root, "RH"), true); st.Kind != "folder" {
		t.Fatalf("local RH %+v", st)
	}
}
