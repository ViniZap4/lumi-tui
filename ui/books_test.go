package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
)

func runeKey(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func newBooksModel(t *testing.T) (Model, string, string) {
	t.Helper()
	a, b := t.TempDir(), t.TempDir()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "a", Name: "Alpha", Kind: books.KindLocal, Path: a})
	reg.Add(books.Book{ID: "b", Name: "Beta", Kind: books.KindLocal, Path: b})
	reg.Add(books.Book{ID: "c", Name: "Remote", Kind: books.KindBound, ServerURL: "https://s", Account: "u", VaultID: "v"})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	mgr := feed.NewManager(st, nil)
	m := NewModelWithInitialNote(a, "").WithBooks(mgr, "a")
	m.width, m.height = 120, 40
	return m, a, b
}

func pressKeys(m Model, keys ...string) (Model, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		var tm tea.Model
		tm, cmd = m.Update(runeKey(k))
		m = tm.(Model)
	}
	return m, cmd
}

func TestGbOpensSwitcherAndEnterSwitches(t *testing.T) {
	m, _, b := newBooksModel(t)
	m, _ = pressKeys(m, "g", "b")
	if m.bk == nil || m.legendContext() != CtxBooks || !m.bk.typing {
		t.Fatal("gb should drop the switcher under the chip, the filter focused")
	}
	view := stripAnsi(m.View())
	for _, want := range []string{"◫ Alpha", "▴", "filtrar livros ou contas", "Este aparelho", "u@s", "Alpha", "Beta", "Remote", "sem pasta", "aberto", "g1", "g3", "Novo livro", "Ligar livro de um servidor", "Contas e servidores"} {
		if !strings.Contains(view, want) {
			t.Errorf("switcher missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "⌂ Contas ›") {
		t.Error("no accounts layer any more")
	}
	// the cursor starts on the open book; j / k move while the filter is
	// empty, across the account groups
	if m.shelfBook() != 0 {
		t.Fatalf("cursor on %d, want the open book", m.shelfBook())
	}
	m, _ = pressKeys(m, "j", "j")
	if m.shelfBook() != 2 {
		t.Fatalf("j j → %d, want Remote", m.shelfBook())
	}
	m, _ = pressKeys(m, "k")
	tm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = tm.(Model)
	if m.SwitchTarget() != b || cmd == nil || m.bk != nil {
		t.Fatalf("switch target %q", m.SwitchTarget())
	}
}

// newShelfModel has books on four accounts: local, ana@a, bia@b, ana@b
// (interleaved in selector order).
func newShelfModel(t *testing.T) Model {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	a := t.TempDir()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "l1", Name: "Diário", Kind: books.KindLocal, Path: "~/Diário"})
	reg.Add(books.Book{ID: "r1", Name: "Trabalho", Kind: books.KindBound, ServerURL: "https://lumi.a.dev", Account: "ana", VaultID: "v1"})
	reg.Add(books.Book{ID: "r2", Name: "Família", Kind: books.KindBound, ServerURL: "https://notes.b.org", Account: "bia", VaultID: "v2"})
	reg.Add(books.Book{ID: "r3", Name: "Projetos", Kind: books.KindBound, ServerURL: "https://lumi.a.dev", Account: "ana", VaultID: "v3"})
	reg.Add(books.Book{ID: "r4", Name: "Receitas", Kind: books.KindBound, ServerURL: "https://notes.b.org", Account: "ana", VaultID: "v4"})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	m := NewModelWithInitialNote(a, "").WithBooks(feed.NewManager(st, nil), "l1")
	m.width, m.height = 100, 30
	return m
}

func TestSwitcherGroupsAndListKeys(t *testing.T) {
	m := newShelfModel(t)
	m, _ = pressKeys(m, "g", "b")
	m = settle(m, nil)
	reg := m.bookMgr.Registry()
	var got []string
	for _, ix := range shelfFlat(shelfGroups(reg)) {
		got = append(got, reg[ix].Name)
	}
	if strings.Join(got, ",") != "Diário,Trabalho,Projetos,Família,Receitas" {
		t.Fatalf("order %v", got)
	}
	v := stripAnsi(m.View())
	for _, want := range []string{"ana@lumi.a.dev", "bia@notes.b.org", "ana@notes.b.org", "g3"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %q:\n%s", want, v)
		}
	}
	// Tab leaves the filter for the list; there 3j, h (nothing above),
	// Tab (next account), J / K (order, the cursor follows)
	m = keys(t, m, "tab")
	if m.bk.typing {
		t.Fatal("Tab leaves the filter")
	}
	m = keys(t, m, "3", "j")
	if ix := m.shelfBook(); reg[ix].ID != "r2" {
		t.Fatalf("3j → %s", reg[ix].Name)
	}
	m = keys(t, m, "h")
	if m.bk == nil || m.bk.typing || m.bk.query != "" {
		t.Fatal("h does nothing in the list")
	}
	m = keys(t, m, "tab")
	if ix := m.shelfBook(); reg[ix].ID != "r4" {
		t.Fatalf("tab → %s", reg[ix].Name)
	}
	m = keys(t, m, "K")
	reg = m.bookMgr.Registry()
	if ix := m.shelfBook(); ix < 0 || reg[ix].ID != "r4" {
		t.Fatal("cursor follows the moved book")
	}
	// the footer actions are rows: G, then down lands on them
	m = keys(t, m, "G", "down")
	if m.swActionAt() != 0 {
		t.Fatalf("down past the books: action %d", m.swActionAt())
	}
	// a letter that is no key goes back to the filter and types itself
	m = keys(t, m, "r")
	if !m.bk.typing || m.bk.query != "r" {
		t.Fatalf("r → typing %v query %q", m.bk.typing, m.bk.query)
	}
	// q types in the filter; Esc clears it, then closes
	m = keys(t, m, "q")
	if m.bk.query != "rq" {
		t.Fatalf("q in the filter types: %q", m.bk.query)
	}
	m = keys(t, m, "esc")
	if m.bk == nil || m.bk.query != "" {
		t.Fatal("Esc clears the filter first")
	}
	m = keys(t, m, "esc")
	if m.bk != nil {
		t.Fatal("Esc again closes")
	}
	// q closes from the list
	m = keys(t, m, "g", "b", "tab", "q")
	if m.bk != nil {
		t.Fatal("q in the list closes")
	}
}

func TestSwitcherFilterByBookOrAccount(t *testing.T) {
	m := newShelfModel(t)
	m = keys(t, m, "g", "b")
	// typing filters (accents folded) by book or account
	m = keys(t, m, "f", "a", "m")
	if strings.Join(shelfNames(m), ",") != "Família" {
		t.Fatalf("fam → %v", shelfNames(m))
	}
	m = keys(t, m, "ctrl+u")
	m = typeText(t, m, "bia")
	if strings.Join(shelfNames(m), ",") != "Família" {
		t.Fatalf("bia (account) → %v", shelfNames(m))
	}
	m = keys(t, m, "ctrl+u")
	m = typeText(t, m, "dia")
	if strings.Join(shelfNames(m), ",") != "Diário" {
		t.Fatalf("dia (accents) → %v", shelfNames(m))
	}
	// g then a letter types both while the filter is empty
	m = keys(t, m, "ctrl+u", "g", "e")
	if m.bk.query != "ge" {
		t.Fatalf("g e → %q", m.bk.query)
	}
	m = keys(t, m, "ctrl+u")
	m = typeText(t, m, "rec")
	golden(t, "switcher-filter-100x30", stripAnsi(m.View()))
	// ⏎ opens the book under the cursor (Receitas has no folder: the
	// clone card asks first)
	m = keys(t, m, "enter")
	if m.bk != nil || (m.clone == nil && m.acct == nil) {
		t.Fatalf("enter: switcher %v clone %v acct %v", m.bk != nil, m.clone != nil, m.acct != nil)
	}
}

func TestSwitcherMouseAndChip(t *testing.T) {
	m := newShelfModel(t)
	click := func(m Model, x, y int) Model {
		tm, _ := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		return settle(tm.(Model), nil)
	}
	// a click on the chip opens the switcher; again closes it
	x, y := findText(t, m.View(), "◫ Diário")
	if y != 0 {
		t.Fatalf("chip on row %d, want the first row", y)
	}
	m = click(m, x, y)
	if m.bk == nil {
		t.Fatal("chip click opens the switcher")
	}
	m = click(m, x, 0)
	if m.bk != nil {
		t.Fatal("chip click closes it")
	}
	m = click(m, x, 0)
	// a click on a book opens it (Família: no folder, the clone card)
	x, y = findText(t, m.View(), "Família")
	m = click(m, x, y)
	if m.bk != nil || (m.clone == nil && m.acct == nil) {
		t.Fatal("click on Família opens it")
	}
	// a click on a footer action runs it
	m = newShelfModel(t)
	m = click(m, 2, 0)
	x, y = findText(t, m.View(), "Contas e servidores")
	m = click(m, x, y)
	if m.acct == nil {
		t.Fatal("Contas e servidores opens the accounts screen")
	}
	// outside closes
	m = newShelfModel(t)
	m = click(m, 2, 0)
	m = click(m, 90, 20)
	if m.bk != nil {
		t.Fatal("a click outside closes the switcher")
	}
}

func TestSwitcherHints(t *testing.T) {
	m := newShelfModel(t)
	m = keys(t, m, "g", "b", "tab", "f")
	if !m.bk.hints || m.legendContext() != CtxBooks {
		t.Fatal("f in the list starts hint mode")
	}
	v := stripAnsi(m.View())
	// the chip takes the first label, the books the next ones
	if !strings.HasPrefix(v, "a") || !strings.Contains(v, " s ") || !strings.Contains(v, " d ") {
		t.Fatalf("labels:\n%s", v)
	}
	// d is the second book (Trabalho, no folder)
	m = keys(t, m, "d")
	if m.bk != nil {
		t.Fatal("a label opens its row")
	}
	m = newShelfModel(t)
	m = keys(t, m, "g", "b", "tab", "f", "a")
	if m.bk != nil {
		t.Fatal("the chip's label closes the switcher")
	}
}

func TestSwitcherNewBook(t *testing.T) {
	m := newShelfModel(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	m = keys(t, m, "g", "b", "tab", "a")
	if !m.showInput || m.inputMode != "newbook" {
		t.Fatal("a in the list: Novo livro asks a name")
	}
	m = typeText(t, m, "Ideias Soltas")
	tm, _ := m.Update(keyMsg("enter"))
	m = tm.(Model)
	var b books.Book
	for _, x := range m.bookMgr.Registry() {
		if x.Name == "Ideias Soltas" {
			b = x
		}
	}
	if b.ID == "" || b.Path != "~/lumi/ideias-soltas" || m.SwitchTarget() != filepath.Join(home, "lumi", "ideias-soltas") {
		t.Fatalf("new book %+v target %q", b, m.SwitchTarget())
	}
}

func TestSwitcherGoldens(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 45}} {
		m := newShelfModel(t)
		m.width, m.height = sz[0], sz[1]
		m = keys(t, m, "esc", "g", "b") // over the book's home, the explorer closed
		golden(t, fmt.Sprintf("switcher-%dx%d", sz[0], sz[1]), stripAnsi(m.View()))
		m = keys(t, m, "tab", "f")
		golden(t, fmt.Sprintf("switcher-hints-%dx%d", sz[0], sz[1]), stripAnsi(m.View()))
	}
}

func TestG3OnPathlessBookAsksSignInInsteadOfCLIHint(t *testing.T) {
	m, _, _ := newBooksModel(t)
	m, _ = pressKeys(m, "g", "3")
	if m.SwitchTarget() != "" || strings.Contains(m.toastMsg, "<slug>") {
		t.Fatalf("target %q toast %q", m.SwitchTarget(), m.toastMsg)
	}
	// no account for u@s yet: the sign-in card comes first, prefilled
	if m.acct == nil || m.acct.form == nil || m.acct.form.server != "https://s" || m.acct.form.user != "u" ||
		m.acct.then == nil || m.acct.then.bookID != "c" {
		t.Fatalf("sign-in for the book's account expected, got %+v", m.acct)
	}
}

func TestGsDetailsAndStatusSegment(t *testing.T) {
	m, _, _ := newBooksModel(t)
	if !strings.Contains(m.View(), "não ligado") {
		t.Error("status line should show the book state")
	}
	m, _ = pressKeys(m, "g", "s")
	if !m.showBookDetails || !strings.Contains(m.View(), "estado") {
		t.Fatal("gs should open details")
	}
	m, _ = pressKeys(m, "x")
	if m.showBookDetails {
		t.Fatal("any key closes details")
	}
}

func TestPickerJKReorders(t *testing.T) {
	m, _, _ := newBooksModel(t)
	m, _ = pressKeys(m, "g", "b")
	m = keys(t, m, "tab", "J")
	if got := m.bookMgr.Registry()[1].ID; got != "a" {
		t.Fatalf("J should move Alpha down, order now has %s at 2", got)
	}
}

// Início's hint mode labels the chip too (last): its label drops the
// switcher.
func TestStartHintsLabelTheChip(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	m = keys(t, m, "f")
	row := strings.Split(stripAnsi(m.View()), "\n")[0]
	lab := strings.Fields(row)[0]
	if strings.HasPrefix(lab, "◫") {
		t.Fatalf("chip without a label: %q", row)
	}
	lab = strings.TrimSuffix(lab, "◫")
	m = typeText(t, m, lab)
	if m.bk == nil {
		t.Fatalf("label %q did not open the switcher", lab)
	}
}
