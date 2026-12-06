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
	if !strings.Contains(v, "/ PLANO▏") || !strings.Contains(v, "Plano") {
		t.Fatalf("filter line and matches:\n%s", v)
	}
	for _, gone := range []string{"Pagar conta", "One", "Ações", "Nova nota", "Hoje"} {
		if strings.Contains(v, gone) {
			t.Errorf("filter keeps %q", gone)
		}
	}
	// ⏎ keeps it, the cursor on the first match (the recent note: no book matches)
	m = keys(t, m, "enter")
	if m.start.typing || m.start.query != "PLANO" || m.start.sec != secRecent || m.start.cur[secRecent] != 0 {
		t.Fatalf("enter: %+v", m.start)
	}
	golden(t, "start-filter-100x30", stripAnsi(m.View()))
	// n / N wrap over the single match
	m = keys(t, m, "n")
	if m.start.sec != secRecent {
		t.Fatalf("n → %d", m.start.sec)
	}
	m = keys(t, m, "N")
	if m.start.sec != secRecent {
		t.Fatalf("N → %d", m.start.sec)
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

func TestStartMotionsSingleList(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	// Livros 3 (no filter: no Recentes): G is the last book, gg the first
	m = keys(t, m, "G")
	if m.start.sec != secBooks || m.start.cur[secBooks] != 2 {
		t.Fatalf("G → %d/%v", m.start.sec, m.start.cur)
	}
	m = keys(t, m, "g", "g")
	if m.start.sec != secBooks || m.start.cur[secBooks] != 0 {
		t.Fatalf("gg → %d/%v", m.start.sec, m.start.cur)
	}
	m = keys(t, m, "2", "j")
	if m.start.cur[secBooks] != 2 {
		t.Fatalf("2j → %v", m.start.cur)
	}
	m = keys(t, m, "ctrl+u")
	if m.start.cur[secBooks] != 0 {
		t.Fatalf("⌃u → %v", m.start.cur)
	}
	m = keys(t, m, "k")
	if m.start.cur[secBooks] != 0 {
		t.Fatal("k at the top clamps")
	}
}

func TestStartMinimalView(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	v := stripAnsi(m.View())
	for _, want := range []string{"Início", "3 livros", "2 tarefas hoje", "Alpha", "Beta", "Equipe (sem pasta)", "g1", "explorador", "buscar", "atalhos"} {
		if !strings.Contains(v, want) {
			t.Errorf("Início missing %q", want)
		}
	}
	for _, gone := range []string{"Hoje\n", "Recentes", "Ações", "Pagar conta", "Bom dia", "Nova nota", "One"} {
		if strings.Contains(v, gone) {
			t.Errorf("minimal Início keeps %q", gone)
		}
	}
	golden(t, "start-100x30", m.View())
	// the removed keys do nothing
	for _, k := range []string{"tab", "shift+tab", "b", "x"} {
		o := keys(t, m, k)
		if o.start.sec != secBooks || o.start.cur != m.start.cur {
			t.Errorf("%s still moves: %v", k, o.start.cur)
		}
	}
}

func TestStartBooksLastOpenedFirst(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	// Beta's recent note was opened first, Alpha's last: Alpha leads, then Beta,
	// then Equipe (never opened)
	var names []string
	reg := m.shelfRegistry()
	for _, ix := range m.startBooks() {
		names = append(names, reg[ix].Name)
	}
	if got := strings.Join(names, ","); got != "Alpha,Beta,Equipe" {
		t.Fatalf("order %s", got)
	}
	// g2 opens the second book of that list (Beta)
	if o := keys(t, m, "g", "2"); o.SwitchTarget() == "" {
		t.Fatal("g2 opens Beta")
	}
}

func TestStartAgendaKey(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	m = keys(t, m, "t")
	if m.viewMode == ViewStart {
		t.Fatal("t opens the agenda")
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

func TestStartFilterOpensRecentNote(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	m = keys(t, m, "/")
	m = typeText(t, m, "one")
	m = keys(t, m, "enter")
	if m.start.sec != secRecent {
		t.Fatalf("cursor on the note: %d", m.start.sec)
	}
	if o := keys(t, m, "enter"); o.viewMode != ViewFullNote || o.ws.focus.buf.note.Title != "One" {
		t.Fatalf("enter opens the note in place: %v", o.viewMode)
	}
}
