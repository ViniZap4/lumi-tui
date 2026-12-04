package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/recents"
)

// useBookOpen sets on_book_open in the (test) config for one test.
func useBookOpen(t *testing.T, mode string) {
	t.Helper()
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, ".config", "lumi", "config.yaml")
	old, had := os.ReadFile(p)
	c := config.Load()
	c.OnBookOpen = mode
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had == nil {
			_ = os.WriteFile(p, old, 0o644)
		} else {
			_ = os.Remove(p)
		}
	})
}

// pinStart fixes Início's clock and agenda services for one test.
func pinStart(t *testing.T, now time.Time, items []StartItem) *[]string {
	t.Helper()
	var calls []string
	oldNow, oldSvc := startNow, Services
	startNow = func() time.Time { return now }
	Services = HomeServices{
		Agenda: func(from, to string) ([]StartItem, error) {
			calls = append(calls, "agenda "+from+" "+to)
			return items, nil
		},
		Toggle: func(it StartItem, checked bool) error {
			calls = append(calls, "toggle "+it.Title)
			return nil
		},
		Daily: func(root string) (string, error) {
			calls = append(calls, "daily")
			return "", errors.New("sem nota do dia")
		},
	}
	startCache.Lock()
	startCache.ok = false
	startCache.Unlock()
	t.Cleanup(func() { startNow, Services = oldNow, oldSvc })
	return &calls
}

func TestGreetingAndLongDate(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 2, h, 0, 0, 0, time.Local) }
	for h, want := range map[int]string{6: "Bom dia", 11: "Bom dia", 12: "Boa tarde", 17: "Boa tarde", 18: "Boa noite", 2: "Boa noite"} {
		if got := greeting(at(h)); got != want {
			t.Errorf("greeting(%d) = %q", h, got)
		}
	}
	if got := longDatePT(at(9)); got != "quarta-feira, 2 de dezembro de 2026" {
		t.Fatalf("long date %q", got)
	}
}

func TestStartTodayPicksOverdueThenTodayCapped(t *testing.T) {
	today := "2026-12-02"
	items := []StartItem{
		{Title: "amanhã", Kind: "task", Date: "2026-12-03"},
		{Title: "hoje tarde", Kind: "task", Date: today, Time: "15:00"},
		{Title: "hoje sem hora", Kind: "task", Date: today},
		{Title: "feita", Kind: "task", Date: today, Done: true},
		{Title: "atrasada", Kind: "card", Date: "2026-11-28", Overdue: true},
		{Title: "diária", Kind: "daily", Date: today},
		{Title: "hoje cedo", Kind: "task", Date: today, Time: "08:00"},
	}
	got, n := startToday(items, today, 3)
	if n != 4 || len(got) != 3 {
		t.Fatalf("n=%d len=%d", n, len(got))
	}
	want := []string{"atrasada", "hoje cedo", "hoje tarde"}
	for i, w := range want {
		if got[i].Title != w {
			t.Errorf("[%d] = %q, want %q", i, got[i].Title, w)
		}
	}
}

func TestStartFlatNavigation(t *testing.T) {
	s := &startState{}
	counts := [secCount]int{2, 0, 3, len(startActions)}
	// j crosses sections (the empty Recentes has no rows)
	startMove(s, counts, 1)
	startMove(s, counts, 1)
	if s.sec != secBooks || s.cur[secBooks] != 0 {
		t.Fatalf("j j → %d/%v", s.sec, s.cur)
	}
	// a count, clamped at the end (no wrap)
	startMove(s, counts, 100)
	if s.sec != secActions || s.cur[secActions] != len(startActions)-1 {
		t.Fatalf("100j → %d/%v", s.sec, s.cur)
	}
	startMove(s, counts, -7)
	if s.sec != secBooks || s.cur[secBooks] != 1 {
		t.Fatalf("7k → %d/%v", s.sec, s.cur)
	}
	// gg / G
	startSetFlat(s, counts, 0)
	if s.sec != secToday || s.cur[secToday] != 0 {
		t.Fatalf("gg → %d/%v", s.sec, s.cur)
	}
	startSetFlat(s, counts, 1<<30)
	if s.sec != secActions {
		t.Fatalf("G → %d", s.sec)
	}
	// n / N wrap
	startCycle(s, counts, 1)
	if s.sec != secToday || s.cur[secToday] != 0 {
		t.Fatalf("n wraps to the first item: %d/%v", s.sec, s.cur)
	}
	startCycle(s, counts, -1)
	if s.sec != secActions {
		t.Fatalf("N wraps to the last item: %d", s.sec)
	}
	// Tab skips empty sections and wraps
	s.sec = secToday
	startTab(s, counts, 1)
	if s.sec != secBooks {
		t.Fatalf("Tab skips the empty Recentes: %d", s.sec)
	}
	startTab(s, counts, -1)
	startTab(s, counts, -1)
	if s.sec != secActions {
		t.Fatalf("Shift-Tab wraps backwards: %d", s.sec)
	}
	// counts parse
	s.count = "12"
	if n := s.takeCount(); n != 12 || s.count != "" {
		t.Fatalf("count %d", n)
	}
	if n := s.takeCount(); n != 1 {
		t.Fatalf("no count → %d", n)
	}
	if !startMatch("acao", "Revisão da Ação") || startMatch("xyz", "Ação") || !startMatch("", "x") {
		t.Fatal("filter folds case and accents")
	}
}

func TestBookLanding(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "proj")
	_ = os.MkdirAll(sub, 0o755)
	mustWrite(t, filepath.Join(sub, "a.md"), "# a\n")
	last := filepath.Join(sub, "a.md")
	cases := []struct {
		mode, last, dir, sel string
		open                 bool
	}{
		{config.OnBookOpenRoot, last, root, "", false},
		{config.OnBookOpenLastFolder, last, sub, last, false},
		{config.OnBookOpenLastNote, last, "", "", true},
		{config.OnBookOpenLastFolder, "", root, "", false},
		{config.OnBookOpenLastNote, "", root, "", false},
		{"banana", last, root, "", false},
		{config.OnBookOpenLastFolder, "/elsewhere/x.md", root, "", false},
	}
	for _, c := range cases {
		dir, sel, open := bookLanding(c.mode, root, c.last)
		if dir != c.dir || sel != c.sel || open != c.open {
			t.Errorf("%s %q → %q %q %v", c.mode, c.last, dir, sel, open)
		}
	}
}

func TestOnBookOpenPlacesTheExplorer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := notesVault(t)
	sub := filepath.Join(dir, "proj")
	_ = os.MkdirAll(sub, 0o755)
	mustWrite(t, filepath.Join(sub, "zeta.md"), "---\ntitle: Zeta\n---\n\nz\n")
	mustWrite(t, filepath.Join(sub, "alfa.md"), "---\ntitle: Alfa\n---\n\na\n")
	if err := rememberLastNote(dir, filepath.Join(sub, "zeta.md")); err != nil {
		t.Fatal(err)
	}
	// default root: the explorer at the root, first row
	m := drive(NewModelWithInitialNote(dir, ""))
	if m.viewMode != ViewHome || !m.floatExp || m.currentDir != dir || m.cursor != 0 {
		t.Fatalf("root: view %v dir %s cursor %d", m.viewMode, m.currentDir, m.cursor)
	}
	useBookOpen(t, config.OnBookOpenLastFolder)
	m = drive(NewModelWithInitialNote(dir, ""))
	if !m.floatExp || m.currentDir != sub || m.cursor >= len(m.items) || m.items[m.cursor].Name != "Zeta" {
		t.Fatalf("last_folder: dir %s cursor %d", m.currentDir, m.cursor)
	}
	useBookOpen(t, config.OnBookOpenLastNote)
	m = drive(NewModelWithInitialNote(dir, ""))
	if m.viewMode != ViewFullNote || m.ws.focus.buf.note.Title != "Zeta" {
		t.Fatalf("last_note: view %v", m.viewMode)
	}
}

// newStartModel: two local books (this one and another) plus a bound
// book without a folder, at Início.
func newStartModel(t *testing.T) (Model, string, string, *[]string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	a := notesVault(t)
	b := t.TempDir()
	mustWrite(t, filepath.Join(b, "plano.md"), "---\ntitle: Plano\n---\n\n- [ ] revisar @due(2026-12-02)\n")
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.Local)
	calls := pinStart(t, now, []StartItem{
		{BookID: "a", Book: "Alpha", Root: a, Note: "two.md", Kind: "task", Title: "Pagar conta", Date: "2026-12-02", Time: "10:00"},
		{BookID: "b", Book: "Beta", Root: b, Note: "plano.md", Kind: "task", Title: "Revisar plano", Date: "2026-11-30", Overdue: true},
		{BookID: "a", Book: "Alpha", Root: a, Note: "board.md", Kind: "card", Title: "Card amanhã", Date: "2026-12-03"},
	})
	_ = recents.Opened(recents.Entry{BookID: "b", Book: "Beta", Root: b, Path: "plano.md", Title: "Plano", At: time.Now()})
	_ = recents.Opened(recents.Entry{BookID: "a", Book: "Alpha", Root: a, Path: "one.md", Title: "One", At: time.Now()})
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "a", Name: "Alpha", Kind: books.KindLocal, Path: a})
	reg.Add(books.Book{ID: "b", Name: "Beta", Kind: books.KindLocal, Path: b})
	reg.Add(books.Book{ID: "c", Name: "Equipe", Kind: books.KindBound, ServerURL: "https://lumi.example", Account: "ana", VaultID: "v"})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	m := NewStartModel(a).WithBooks(feed.NewManager(st, nil), "a")
	m = settle(m, m.Init())
	m.width, m.height = 100, 30
	return m, a, b, calls
}

func TestStartScreenSectionsAndKeys(t *testing.T) {
	m, a, b, calls := newStartModel(t)
	if m.viewMode != ViewStart || m.legendContext() != CtxStart || m.modeName() != "INÍCIO" {
		t.Fatalf("not at Início: %v %v", m.viewMode, m.legendContext())
	}
	v := stripAnsi(m.View())
	for _, want := range []string{"Bom dia", "quarta-feira, 2 de dezembro de 2026", "◌ ana@lumi.example", "Hoje", "atrasada 30/11", "Revisar plano",
		"10:00  Pagar conta", "Recentes", "One", "Plano", "Livros", "Alpha", "Equipe (sem pasta)", "servidor", "Nova nota", "Calendário"} {
		if !strings.Contains(v, want) {
			t.Errorf("Início missing %q", want)
		}
	}
	if strings.Contains(v, "Card amanhã") {
		t.Error("Hoje shows only today and overdue")
	}
	golden(t, "start-100x30", m.View())

	// x checks the Hoje item under the cursor (overdue first)
	m = keys(t, m, "x")
	if got := strings.Join(*calls, ","); !strings.Contains(got, "toggle Revisar plano") {
		t.Fatalf("x → %s", got)
	}
	// Tab → Recentes (the start state is shared by Model copies, so the
	// in-place open runs before j moves the shared cursor)
	m = keys(t, m, "tab")
	if m.start.sec != secRecent {
		t.Fatalf("tab → %d", m.start.sec)
	}
	// ⏎ on a note of this book opens it in place
	m3 := keys(t, m, "enter")
	if m3.viewMode != ViewFullNote || m3.ws.focus.buf.note.Title != "One" {
		t.Fatalf("open in place: %v", m3.viewMode)
	}
	m2 := keys(t, m, "j", "enter")
	if m2.SwitchTarget() != b || m2.SwitchNote() != filepath.Join(b, "plano.md") {
		t.Fatalf("switch %q %q", m2.SwitchTarget(), m2.SwitchNote())
	}
	// Space g h comes back to Início from the note
	m3 = keys(t, m3, " ", "g", "h")
	if m3.viewMode != ViewStart || m3.showPalette {
		t.Fatalf("Space g h: %v palette %v", m3.viewMode, m3.showPalette)
	}
	// Esc returns to the open note
	m3 = keys(t, m3, "esc")
	if m3.viewMode != ViewFullNote {
		t.Fatal("Esc goes back to the open book")
	}
	// the palette's "Início" (: command mode)
	m3 = keys(t, m3, " ", ";")
	m3 = typeText(t, m3, "inicio")
	m3 = keys(t, m3, "enter")
	if m3.viewMode != ViewStart {
		t.Fatal("palette Início")
	}
	// the editor's :inicio
	m4 := keys(t, m3, "esc", "i")
	m4 = keys(t, m4, ":", "i", "n", "i", "c", "i", "o", "enter")
	if m4.viewMode != ViewStart {
		t.Fatalf(":inicio from the editor: %v", m4.viewMode)
	}
	_ = a
}

func TestStartBooksAndActions(t *testing.T) {
	m, a, b, _ := newStartModel(t)
	// Livros: this book opens in place (explorer at the root), another
	// restarts the program on it
	m = keys(t, m, "tab", "tab")
	if m.start.sec != secBooks {
		t.Fatalf("sec %d", m.start.sec)
	}
	in := keys(t, m, "enter")
	if in.viewMode != ViewHome || !in.floatExp || in.currentDir != a {
		t.Fatalf("this book: %v %v %s", in.viewMode, in.floatExp, in.currentDir)
	}
	out := keys(t, m, "j", "enter")
	if out.SwitchTarget() != b {
		t.Fatalf("other book: %q", out.SwitchTarget())
	}
	// gb goes to the Livros section (SPEC-KEYMAP Início)
	if g := keys(t, m, "shift+tab", "g", "b"); g.floatExp || g.start.sec != secBooks || g.start.cur[secBooks] != 0 {
		t.Fatalf("gb: float %v sec %d", g.floatExp, g.start.sec)
	}
	// Agenda quick action: the Agenda pane on its own (no note open; a
	// fresh model: copies share the motion state of the overlay opened
	// above), every book like Hoje
	m, _, _, _ = newStartModel(t)
	ag := keys(t, m, "shift+tab", "j", "enter")
	if ag.viewMode != ViewSolo || ag.solo == nil || ag.solo.mode != calAgenda || !ag.solo.allBooks ||
		!strings.Contains(stripAnsi(ag.View()), "Agenda · a partir de 02/12") || ag.legendContext() != CtxCalendar {
		t.Fatalf("agenda: %v %+v", ag.viewMode, ag.solo)
	}
	golden(t, "start-agenda-100x30", ag.View())
	if back := keys(t, ag, "q"); back.solo != nil || back.viewMode != ViewStart {
		t.Fatal("q closes the agenda and comes back to Início")
	}
	// a: Nova nota → the explorer's create prompt in this book
	if n := keys(t, m, "a"); !n.showInput || n.inputMode != "create" {
		t.Fatal("a → create prompt")
	}
}

func TestRecentsRecordedWhenANoteOpens(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	m = openNamed(t, m, "Two")
	got := recents.Load()
	if len(got) != 1 || got[0].Path != "two.md" || got[0].Title != "Two" {
		t.Fatalf("recents %+v", got)
	}
}
