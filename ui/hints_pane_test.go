package ui

import (
	"path/filepath"
	"strings"
	"testing"
)

// Hint mode in the calendar / agenda pane and the project view
// (SPEC-KEYMAP §4.4, §4.5): f labels every item, row and card; a label
// opens it here, F beside.

func TestCalendarHints(t *testing.T) {
	m, _, _ := calModel(t)
	cv := m.ws.focus.cal
	h := keys(t, m, "f")
	if !cv.hints.on || cv.hints.split {
		t.Fatal("f starts hint mode")
	}
	v := stripAnsi(h.View())
	// the month grid: Ligar (untimed first) s, Pagar conta a, Entrega d
	for _, want := range []string{"s ☐ Ligar", "a ☐ Pagar", "d ☐ Entrega"} {
		if !strings.Contains(v, want) {
			t.Fatalf("labels missing %q:\n%s", want, v)
		}
	}
	if !strings.Contains(v, "o rótulo abre") {
		t.Fatal("the legend shows hint mode")
	}
	// a letter that starts no label is ignored; Esc leaves
	h = keys(t, h, "z")
	if !cv.hints.on {
		t.Fatal("an unknown letter keeps hint mode")
	}
	h = keys(t, h, "esc")
	if cv.hints.on || h.ws.focus.cal == nil {
		t.Fatal("Esc leaves hint mode, the calendar stays")
	}
	// a: Ligar opens its note here
	o := keys(t, m, "f", "s")
	if o.ws.focus.cal != nil || o.ws.focus.buf.note.Title != "Two" {
		t.Fatalf("f s did not open the item")
	}
	// F a: beside (the calendar stays in its pane)
	m2, _, _ := calModel(t)
	s := keys(t, m2, "F", "s")
	if len(s.ws.leaves()) != 2 {
		t.Fatalf("F s: %d panes", len(s.ws.leaves()))
	}
	// the agenda list labels its rows too
	m3, _, _ := calModel(t)
	ag := keys(t, m3, " ", "d", "a", "f")
	if av := stripAnsi(ag.View()); !strings.Contains(av, "s ☐") || !ag.ws.focus.cal.hints.on {
		t.Fatalf("agenda labels:\n%s", av)
	}
}

func TestProjectViewHints(t *testing.T) {
	m, _ := projViewModel(t)
	m = openNamed(t, m, "App")
	pv := m.ws.focus.proj
	rows := pv.rows()
	login := -1
	for i, r := range rows {
		if strings.Contains(r.title, "Login") {
			login = i
		}
	}
	if login < 0 {
		t.Fatal("no Login row")
	}
	lab := hintLabels(len(rows))[login]
	h := keys(t, m, "f")
	if !pv.hints.on || !strings.Contains(stripAnsi(h.View()), lab+" APP-1 Login") {
		t.Fatalf("row labels:\n%s", stripAnsi(h.View()))
	}
	o := keys(t, h, strings.Split(lab, "")...)
	if o.ws.focus.proj != nil || !strings.Contains(o.ws.focus.buf.note.Title, "Login") {
		t.Fatalf("label %s did not open the issue", lab)
	}
	// Backlog: the cards of every lane carry labels; F opens beside
	m, dir := projViewModel(t)
	mustWrite(t, filepath.Join(dir, "backlog.md"), "---\ntitle: Backlog\nkanban-plugin: board\n---\n\n## Ideias\n\n- [ ] [APP-1 Login](<notas/APP-1 Login.md>) ^l1\n\n## Pronto\n\n- [x] [Beta](<milestones/Beta.md>) ^b1\n")
	m = openNamed(t, m, "App")
	pv = m.ws.focus.proj
	b := keys(t, m, "2", "F")
	if !pv.hints.on || !strings.Contains(stripAnsi(b.View()), "a ") {
		t.Fatalf("board labels:\n%s", stripAnsi(b.View()))
	}
	ts := pv.hintTargets()
	if len(ts) < 2 || ts[len(ts)-1].lane == 0 {
		t.Fatalf("board targets: %v", ts)
	}
	last := hintLabels(len(ts))[len(ts)-1]
	b = keys(t, b, strings.Split(last, "")...)
	if len(b.ws.leaves()) != 2 || pv.col != ts[len(ts)-1].lane {
		t.Fatalf("F %s: %d panes, lane %d", last, len(b.ws.leaves()), pv.col)
	}
	// Relatórios has nothing to label
	m, _ = projViewModel(t)
	m = openNamed(t, m, "App")
	r := keys(t, m, "6", "f")
	if r.ws.focus.proj == nil || r.ws.focus.proj.hints.on {
		t.Fatal("Relatórios: nothing to label")
	}
}
