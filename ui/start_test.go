package ui

import (
	"errors"
	"os"
	"path/filepath"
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
func pinStart(t testing.TB, now time.Time, items []StartItem) *[]string {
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
	if got := longDate(at(9)); got != "quarta-feira, 2 de dezembro de 2026" {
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
	counts := [secCount]int{0, 3, 2, 0} // books, then the filtered notes
	startMove(s, counts, 1)
	if s.sec != secBooks || s.cur[secBooks] != 1 {
		t.Fatalf("j → %d/%v", s.sec, s.cur)
	}
	// a count crosses into the notes, clamped at the end (no wrap)
	startMove(s, counts, 100)
	if s.sec != secRecent || s.cur[secRecent] != 1 {
		t.Fatalf("100j → %d/%v", s.sec, s.cur)
	}
	startMove(s, counts, -3)
	if s.sec != secBooks || s.cur[secBooks] != 1 {
		t.Fatalf("3k → %d/%v", s.sec, s.cur)
	}
	startSetFlat(s, counts, 0)
	if s.sec != secBooks || s.cur[secBooks] != 0 {
		t.Fatalf("gg → %d/%v", s.sec, s.cur)
	}
	startSetFlat(s, counts, 1<<30)
	if s.sec != secRecent {
		t.Fatalf("G → %d", s.sec)
	}
	// n / N wrap
	startCycle(s, counts, 1)
	if s.sec != secBooks || s.cur[secBooks] != 0 {
		t.Fatalf("n wraps to the first item: %d/%v", s.sec, s.cur)
	}
	startCycle(s, counts, -1)
	if s.sec != secRecent {
		t.Fatalf("N wraps to the last item: %d", s.sec)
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
func newStartModel(t testing.TB) (Model, string, string, *[]string) {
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
