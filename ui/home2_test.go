package ui

import (
	"strings"
	"testing"
)

// HOME2 (owner 2026-12-03): vim motions across Início, the `/` filter,
// the Recentes book filter, and the books level's filter / Tab / counts.

func TestStartFilterKeys(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	m = keys(t, m, "/")
	if !m.start.typing || m.legendContext() != CtxFilter {
		t.Fatalf("/ starts the filter: typing %v ctx %v", m.start.typing, m.legendContext())
	}
	m = typeText(t, m, "PLANO")
	v := stripAnsi(m.View())
	if !strings.Contains(v, "/ PLANO▏") || !strings.Contains(v, "Revisar plano") || !strings.Contains(v, "Plano") {
		t.Fatalf("filter line and matches:\n%s", v)
	}
	for _, gone := range []string{"Pagar conta", "One", "Ações", "Nova nota"} {
		if strings.Contains(v, gone) {
			t.Errorf("filter keeps %q", gone)
		}
	}
	// ⏎ keeps it, the cursor on the first match; n / N wrap
	m = keys(t, m, "enter")
	if m.start.typing || m.start.query != "PLANO" || m.start.sec != secToday || m.start.cur[secToday] != 0 {
		t.Fatalf("enter: %+v", m.start)
	}
	golden(t, "start-filter-100x30", stripAnsi(m.View()))
	m = keys(t, m, "n")
	if m.start.sec != secRecent {
		t.Fatalf("n → %d", m.start.sec)
	}
	m = keys(t, m, "n")
	if m.start.sec != secToday {
		t.Fatalf("n wraps → %d", m.start.sec)
	}
	m = keys(t, m, "N")
	if m.start.sec != secRecent {
		t.Fatalf("N wraps back → %d", m.start.sec)
	}
	// accents and case fold: "fam" would not match, "equipe" matches the book
	m = keys(t, m, "esc")
	if m.start.query != "" || m.viewMode != ViewStart {
		t.Fatal("Esc clears the filter first")
	}
	m = keys(t, m, "/")
	m = typeText(t, m, "equípe")
	if flat := m.startBooks(); len(flat) != 1 || m.shelfRegistry()[flat[0]].Name != "Equipe" {
		t.Fatalf("accent-folded book filter: %v", flat)
	}
	m = keys(t, m, "esc")
	if m.start.typing || m.start.query != "" {
		t.Fatal("Esc while typing clears and exits")
	}
}

func TestStartMotionsAcrossSections(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	// Hoje 2, Recentes 2, Livros 3, Ações 6: 3j lands on Recentes' 2nd
	m = keys(t, m, "3", "j")
	if m.start.sec != secRecent || m.start.cur[secRecent] != 1 {
		t.Fatalf("3j → %d/%v", m.start.sec, m.start.cur)
	}
	m = keys(t, m, "G")
	if m.start.sec != secActions || m.start.cur[secActions] != len(startActions)-1 {
		t.Fatalf("G → %d/%v", m.start.sec, m.start.cur)
	}
	m = keys(t, m, "g", "g")
	if m.start.sec != secToday || m.start.cur[secToday] != 0 {
		t.Fatalf("gg → %d/%v", m.start.sec, m.start.cur)
	}
	m = keys(t, m, "ctrl+d")
	if m.start.sec == secToday {
		t.Fatal("⌃d moves half a screen")
	}
	m = keys(t, m, "ctrl+u")
	if m.start.sec != secToday || m.start.cur[secToday] != 0 {
		t.Fatalf("⌃u back to the top: %d/%v", m.start.sec, m.start.cur)
	}
	// k at the very top stays (no wrap)
	m = keys(t, m, "k")
	if m.start.sec != secToday || m.start.cur[secToday] != 0 {
		t.Fatal("k at the top clamps")
	}
}

func TestStartRecentsBookFilter(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	// b cycles: every book → Alpha → Beta (books with recents, shelf
	// order) → every book
	for _, want := range []string{"a", "b", ""} {
		m = keys(t, m, "b")
		if m.start.bookFilter != want {
			t.Fatalf("b → %q, want %q", m.start.bookFilter, want)
		}
	}
	// a Livros row previews its own recents
	m = keys(t, m, "tab", "tab")
	if m.start.sec != secBooks {
		t.Fatalf("sec %d", m.start.sec)
	}
	m = keys(t, m, "j") // Beta
	rec := m.startRecents()
	if len(rec) != 1 || rec[0].Title != "Plano" || !strings.Contains(stripAnsi(m.View()), "Recentes · Beta") {
		t.Fatalf("Livros row previews its recents: %+v", rec)
	}
	// b there makes it sticky and jumps to Recentes
	m = keys(t, m, "b")
	if m.start.bookFilter != "b" || m.start.sec != secRecent || m.start.cur[secRecent] != 0 {
		t.Fatalf("b on Livros: %+v", m.start)
	}
	golden(t, "start-book-filter-100x30", stripAnsi(m.View()))
	// Esc clears the filter first, then the book, and only then leaves
	m = keys(t, m, "/", "p", "l", "enter")
	if m.start.query != "pl" {
		t.Fatalf("query %q", m.start.query)
	}
	m = keys(t, m, "esc")
	if m.start.query != "" || m.start.bookFilter != "b" || m.viewMode != ViewStart {
		t.Fatalf("Esc clears the filter first: %q %q", m.start.query, m.start.bookFilter)
	}
	// h back to every book
	m = keys(t, m, "h")
	if m.start.bookFilter != "" || len(m.startRecents()) != 2 {
		t.Fatalf("h clears the book filter: %q", m.start.bookFilter)
	}
	// o with no open panes opens like Enter
	if o := keys(t, m, "o"); o.viewMode == ViewStart && o.SwitchTarget() == "" {
		t.Fatal("o opens the note")
	}
}

func TestShelfFilterTabAndCounts(t *testing.T) {
	m := newShelfModel(t)
	m = keys(t, m, "g", "b")
	m = settle(m, nil)
	reg := m.bookMgr.Registry()
	name := func(m Model) string {
		if ix := m.shelfBook(); ix >= 0 {
			return reg[ix].Name
		}
		return ""
	}
	// 2j: Diário → Projetos; Tab: next account's first book
	m = keys(t, m, "2", "j")
	if name(m) != "Projetos" {
		t.Fatalf("2j → %s", name(m))
	}
	m = keys(t, m, "tab")
	if name(m) != "Família" {
		t.Fatalf("tab → %s", name(m))
	}
	m = keys(t, m, "shift+tab", "shift+tab")
	if name(m) != "Diário" {
		t.Fatalf("shift+tab ×2 → %s", name(m))
	}
	m = keys(t, m, "G")
	if name(m) != "Receitas" {
		t.Fatalf("G → %s", name(m))
	}
	m = keys(t, m, "ctrl+u")
	if name(m) != "Diário" {
		t.Fatalf("⌃u → %s", name(m))
	}
	// / filters by name (accents folded); n wraps; Esc clears, then closes
	m = keys(t, m, "/", "r", "e")
	if !m.bk.typing || strings.Join(shelfNames(m), ",") != "Receitas" {
		t.Fatalf("filter re → %v", shelfNames(m))
	}
	m = keys(t, m, "backspace", "backspace", "a", "enter")
	if m.bk.typing || strings.Join(shelfNames(m), ",") != "Diário,Trabalho,Família,Receitas" {
		// "Diário" folds to "diario"; Projetos has no a
		t.Fatalf("filter a → %v", shelfNames(m))
	}
	m = keys(t, m, "n", "n", "n", "n")
	if ix := m.shelfBook(); reg[ix].Name != "Diário" {
		t.Fatalf("n wraps → %s", reg[ix].Name)
	}
	m = keys(t, m, "/", "backspace", "i", "l", "enter")
	if strings.Join(shelfNames(m), ",") != "Família" {
		t.Fatalf("filter il → %v", shelfNames(m))
	}
	golden(t, "books-filter-100x30", stripAnsi(m.View()))
	m = keys(t, m, "esc")
	if m.bk == nil || m.bk.query != "" || !m.floatExp {
		t.Fatal("Esc clears the filter first")
	}
	m = keys(t, m, "esc")
	if m.floatExp {
		t.Fatal("Esc again closes the books level")
	}
}

func shelfNames(m Model) []string {
	reg := m.shelfRegistry()
	var out []string
	for _, ix := range shelfFlat(m.bkGroups()) {
		out = append(out, reg[ix].Name)
	}
	return out
}
