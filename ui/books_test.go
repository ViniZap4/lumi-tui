package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/recents"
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

// A canvas that waits: the details say which, what a yes means and the command.
func TestBookDetailsSayWhichCanvasWaits(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.PtBR: {"esperam", "sub/mapa.canvas", "todas as pessoas com acesso", "tire-o do livro", "lumi vault sync https://s/", "--new-canvas"},
		i18n.En:   {"waiting", "sub/mapa.canvas", "everybody with access", "out of the book", "lumi vault sync https://s/", "--new-canvas"},
	} {
		withLang(t, lang)
		dir, cacheDir := t.TempDir(), t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sub", "mapa.canvas"), []byte(`{"nodes":[]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		c := feed.LoadCache(cacheDir, "c", "v", "https://s")
		c.Waiting = map[string]string{"sub/mapa.canvas": "h", "sub/longe.canvas": "h"}
		if err := c.Save(cacheDir, "c"); err != nil {
			t.Fatal(err)
		}
		reg := &books.Registry{}
		reg.Add(books.Book{ID: "c", Name: "Remote", Kind: books.KindBound, ServerURL: "https://s", Account: "u", VaultID: "v", Path: dir})
		mgr := feed.NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
		mgr.SetCacheDir(cacheDir)
		m := NewModelWithInitialNote(dir, "").WithBooks(mgr, "c")
		m.width, m.height = 120, 40
		m, _ = pressKeys(m, "g", "s")
		v := stripAnsi(m.View())
		flat := strings.Join(strings.Fields(strings.ReplaceAll(v, "│", " ")), " ")
		for _, w := range want {
			if !strings.Contains(flat, w) {
				t.Errorf("%s: no %q in\n%s", lang, w, v)
			}
		}
		var copied string
		was := projClipboard
		projClipboard = func(s string) error { copied = s; return nil }
		m, _ = pressKeys(m, "y")
		projClipboard = was
		if !strings.HasPrefix(copied, "lumi vault sync https://s/") || !strings.HasSuffix(copied, " --new-canvas sub/mapa.canvas") || strings.Contains(copied, "\n") || !m.showBookDetails {
			t.Errorf("%s: copied %q", lang, copied)
		}
		if strings.Contains(v, "longe.canvas") {
			t.Errorf("%s: a file that is not there is listed", lang)
		}
	}
}

// The lists of files and the notices show no control or bidi character of a name.
func TestNoRawNamesInTheLists(t *testing.T) {
	const bad = "a\u202e\u009bx"
	it := Item{Name: bad, Path: "/l/" + bad + ".md", Note: &domain.Note{Title: bad, Path: "/l/" + bad + ".md"}}
	m := NewModelWithInitialNote(t.TempDir(), "")
	m.width, m.height = 100, 30
	m.items = []Item{it, {Name: bad, IsFolder: true, Path: "/l/" + bad}}
	m.searchResults = m.items
	m.showToast(bad, ToastInfo, time.Second)
	m.statusMsg = bad
	for name, v := range map[string]string{
		"row": m.renderCenterRow(it, 60, false, false), "folder row": m.renderCenterRow(m.items[1], 60, true, false), "preview": m.renderNotePreview(it, 60, 20, 58),
		"folder": m.renderFolderPreview(m.items[1], 60, 20, 58), "toast": m.toastMsg, "status": m.renderStatusLine(),
		"recent": recentTitle(recents.Entry{Path: "x/" + bad + ".md"}), "recent title": recentTitle(recents.Entry{Title: bad}),
		"pending": strings.Join(firstPaths([]string{bad}), ""),
	} {
		if strings.ContainsAny(v, "\u202e\u009b") || !strings.Contains(v, "a\ufffd") {
			t.Errorf("%s: %q", name, v)
		}
	}
}

// LUMI-144: gb is books.open, Início with the cursor on the open book;
// there is no switcher any more.
func TestGbOpensInicioOnTheOpenBook(t *testing.T) {
	m, _, b := newBooksModel(t)
	m = keys(t, m, "g", "b")
	if m.viewMode != ViewStart || m.start.sec != secBooks || m.start.typing || m.start.query != "" {
		t.Fatal("gb opens Início, the filter empty")
	}
	reg := m.shelfRegistry()
	if got := reg[m.startBooks()[m.start.cur[secBooks]]].ID; got != "a" {
		t.Fatalf("cursor on %s, want the open book", got)
	}
	view := stripAnsi(m.View())
	for _, want := range []string{"◫ Alpha", "Este aparelho", "u@s", "Alpha", "Beta", "Remote", "sem pasta", "aberto", "g1", "g3",
		"a Novo livro", "u Ligar livro de um servidor", "s Contas e servidores"} {
		if !strings.Contains(view, want) {
			t.Errorf("Início missing %q:\n%s", want, view)
		}
	}
	for _, gone := range []string{"▾", "▴", "filtrar livros ou contas", "gb livros"} {
		if strings.Contains(view, gone) {
			t.Errorf("switcher remnant %q:\n%s", gone, view)
		}
	}
	// gb then Esc is a round trip back to the book
	if back := keys(t, m, "esc"); back.viewMode == ViewStart {
		t.Fatal("Esc leaves Início for the book")
	}
	// the headers are not rows: j from Beta lands on Remote
	m = keys(t, m, "j")
	if got := reg[m.startBooks()[m.start.cur[secBooks]]].ID; got != "b" {
		t.Fatalf("j → %s", got)
	}
	tm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = tm.(Model)
	if m.SwitchTarget() != b || cmd == nil {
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

func startNames(m Model) []string {
	reg := m.shelfRegistry()
	var out []string
	for _, ix := range m.startBooks() {
		out = append(out, reg[ix].Name)
	}
	return out
}

// SPEC-PARTE2 §2.2: more than one account groups Início under account
// headers (not rows), the group of the most recently opened book first.
func TestInicioGroupsByAccount(t *testing.T) {
	m := newShelfModel(t)
	m = keys(t, m, "g", "b")
	if got := strings.Join(startNames(m), ","); got != "Diário,Trabalho,Projetos,Família,Receitas" {
		t.Fatalf("order %v", got)
	}
	v := stripAnsi(m.View())
	for _, want := range []string{"Este aparelho", "ana@lumi.a.dev", "bia@notes.b.org", "ana@notes.b.org", "g3"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %q:\n%s", want, v)
		}
	}
	// j walks books only: 3j from Diário is Família
	m = keys(t, m, "3", "j")
	if got := startNames(m)[m.start.cur[secBooks]]; got != "Família" {
		t.Fatalf("3j → %s", got)
	}
	// the filter matches a header's text too (the whole group shows)
	m = keys(t, m, "/")
	m = typeText(t, m, "bia")
	if got := strings.Join(startNames(m), ","); got != "Família" {
		t.Fatalf("bia (header) → %v", got)
	}
	m = keys(t, m, "esc", "/")
	m = typeText(t, m, "lumi.a")
	if got := strings.Join(startNames(m), ","); got != "Trabalho,Projetos" {
		t.Fatalf("lumi.a (header) → %v", got)
	}
	m = keys(t, m, "esc", "/")
	m = typeText(t, m, "dia")
	if got := strings.Join(startNames(m), ","); got != "Diário" {
		t.Fatalf("dia (accents) → %v", got)
	}
	// gb on Início clears the filter and goes back to the open book
	m = keys(t, m, "enter", "g", "b")
	if m.start.query != "" || startNames(m)[m.start.cur[secBooks]] != "Diário" {
		t.Fatalf("gb on Início: query %q", m.start.query)
	}
}

// One account (local books only): no headers.
func TestInicioOneAccountHasNoHeaders(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "a", Name: "Alpha", Kind: books.KindLocal, Path: t.TempDir()})
	reg.Add(books.Book{ID: "b", Name: "Beta", Kind: books.KindLocal, Path: t.TempDir()})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	m := NewStartModel(reg.Books[0].Path).WithBooks(feed.NewManager(st, nil), "a")
	m.width, m.height = 100, 30
	if v := stripAnsi(m.View()); strings.Contains(v, "Este aparelho") || !strings.Contains(v, "Beta") {
		t.Fatalf("a header with one account:\n%s", v)
	}
}

func TestChipClickOpensInicio(t *testing.T) {
	m := newShelfModel(t)
	x, y := findText(t, m.View(), "◫ Diário")
	if y != 0 {
		t.Fatalf("chip on row %d, want the first row", y)
	}
	tm, _ := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = settle(tm.(Model), nil)
	if m.viewMode != ViewStart || startNames(m)[m.start.cur[secBooks]] != "Diário" {
		t.Fatal("a click on the chip opens Início on the open book")
	}
}

// Início's book actions (LUMI-144): a, u, s, the hint labels and the
// palette.
func TestInicioBookActions(t *testing.T) {
	m := newShelfModel(t)
	m = keys(t, m, "g", "b", "u")
	if m.acct == nil || m.acct.cursor >= len(m.acct.rows) || m.acct.rows[m.acct.cursor].kind != rowBook || m.acct.rows[m.acct.cursor].book.Path != "" {
		t.Fatal("u opens the link flow on a server book without a folder")
	}
	m = newShelfModel(t)
	m = keys(t, m, "g", "b", "s")
	if m.acct == nil {
		t.Fatal("s opens Contas e servidores")
	}
	// hint mode labels the three actions after the rows
	m = newShelfModel(t)
	m = keys(t, m, "g", "b", "f")
	labels := hintLabels(len(m.startHintTargets()))
	ts := m.startHintTargets()
	var acct string
	for k, tg := range ts {
		if tg[0] == startHintAction && bookActions[tg[1]].id == "accounts" {
			acct = labels[k]
		}
	}
	if acct == "" || !strings.Contains(stripAnsi(m.View()), acct+" Contas e servidores") {
		t.Fatalf("no label %q on the action:\n%s", acct, stripAnsi(m.View()))
	}
	m = typeText(t, m, acct)
	if m.acct == nil {
		t.Fatal("the action's label runs it")
	}
	// the palette has them too
	for id, check := range map[string]func(Model) bool{
		"newbook":  func(m Model) bool { return m.showInput && m.inputMode == "newbook" },
		"linkbook": func(m Model) bool { return m.acct != nil },
		"accounts": func(m Model) bool { return m.acct != nil },
	} {
		m = newShelfModel(t)
		tm, _ := m.runCommand(id)
		if !check(tm.(Model)) {
			t.Errorf("palette %s", id)
		}
	}
}

func TestInicioNewBook(t *testing.T) {
	m := newShelfModel(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	m = keys(t, m, "g", "b", "a")
	if !m.showInput || m.inputMode != "newbook" {
		t.Fatal("a on Início: Novo livro asks a name")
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

func TestInicioBooksGoldens(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 45}} {
		m := newShelfModel(t)
		m.width, m.height = sz[0], sz[1]
		m = keys(t, m, "esc", "g", "b")
		golden(t, fmt.Sprintf("inicio-books-%dx%d", sz[0], sz[1]), stripAnsi(m.View()))
		m = keys(t, m, "f")
		golden(t, fmt.Sprintf("inicio-books-hints-%dx%d", sz[0], sz[1]), stripAnsi(m.View()))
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

// Início's hint mode labels the chip too (last): it is books.open, the
// cursor back on the open book.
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
	if m.viewMode != ViewStart || m.start.hints || m.start.sec != secBooks {
		t.Fatalf("label %q did not land on the open book", lab)
	}
}
