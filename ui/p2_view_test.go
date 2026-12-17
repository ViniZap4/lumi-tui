package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/projnav"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/config"
)

// The projects v2 screen (SPEC-PROJECTS-V2 §6) over a model 2 book, with
// the real go/ops planners behind Services (p2Fake).

func p2Book(t *testing.T, nIssues int) (Model, *p2Fake, string) {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "App.md"), "---\nlumi: project\ntitle: App\n---\n# App\n")
	os.MkdirAll(filepath.Join(dir, "Issues"), 0o755)
	for i := 1; i <= nIssues; i++ {
		st := "backlog"
		if i > 2 {
			st = "todo"
		}
		mustWrite(t, filepath.Join(dir, "Issues", fmt.Sprintf("WEB-%d Tarefa %d.md", i, i)),
			fmt.Sprintf("---\nlumi: issue\nkey: WEB-%d\ntitle: Tarefa %d\nstatus: %s\ntype: task\nprojects:\n  - \"[[App]]\"\nrank: %s\n---\n# Tarefa %d\n", i, i, st, rankOf(i), i))
	}
	mustWrite(t, filepath.Join(dir, "Outro.md"), "---\nlumi: project\ntitle: Outro\n---\n# Outro\n")
	oldToday := opsToday
	opsToday = func() string { return "2026-12-06" }
	t.Cleanup(func() { opsToday = oldToday })
	f := p2NewFake(t, dir)
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	m.cfg.ReduceMotion = true
	// the remembered views live in the (shared) test config: every book
	// starts and leaves with none
	// the one-time `v` notice is its own test (p2_n5_test.go): here it
	// was shown already, so goldens never depend on test order
	m.cfg.NoticesSeen = []string{"pnav.v"}
	forget := func() {
		m.cfg.ProjectDisplay = map[string]string{}
		m.persist(func(c *config.Config) { c.ProjectDisplay = map[string]string{} })
	}
	forget()
	t.Cleanup(forget)
	return m, f, dir
}

// rankOf is a valid fractional rank (SPEC-PROJECTS-V2 §5) sorting like i.
func rankOf(i int) string { return fmt.Sprintf("%c%c", 'b'+rune(i/26), 'a'+rune(i%26)) }

// settle runs the pending commands until the screen is loaded.
func p2Settle(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for i := 0; i < 20 && cmd != nil; i++ {
		msg := cmd()
		var next tea.Cmd
		switch x := msg.(type) {
		case tea.BatchMsg:
			var cs []tea.Cmd
			for _, c := range x {
				if c == nil {
					continue
				}
				if r := c(); r != nil {
					switch r.(type) {
					case p2LoadedMsg, p2DoneMsg:
						var tm tea.Model
						var c2 tea.Cmd
						tm, c2 = m.Update(r)
						m = tm.(Model)
						cs = append(cs, c2)
					}
				}
			}
			next = tea.Batch(cs...)
		case p2LoadedMsg, p2DoneMsg:
			tm, c2 := m.Update(x)
			m, next = tm.(Model), c2
		}
		cmd = next
	}
	return m
}

func p2Open(t *testing.T, m Model, name string) Model {
	t.Helper()
	m = openNamed(t, m, name)
	v := m.ws.focus.p2
	if v == nil {
		t.Fatalf("%s did not open the v2 screen", name)
	}
	m = p2Settle(t, m, m.loadP2(v))
	return m
}

func TestP2OpensListAndLoads(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	if !v.loaded || len(v.rows) != 4 {
		t.Fatalf("loaded=%v rows=%d err=%q", v.loaded, len(v.rows), v.err)
	}
	if v.viewID() != projnav.ViewBoard {
		t.Fatalf("opened on %s, want Quadro (the default)", v.viewID())
	}
	if m.legendContext() != CtxProject {
		t.Fatalf("legend context %v", m.legendContext())
	}
	m = keys(t, m, "2")
	m = p2Settle(t, m, nil)
	out := stripAnsi(m.View())
	for _, want := range []string{"1 Quadro", "2 Lista", "3 Árvore", "4 Ciclo", "5 Roadmap", "6 Relatórios", "4 abertas", "+ Nova", "/ filtrar", "WEB-1", "Tarefa 3"} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q:\n%s", want, out)
		}
	}
	golden(t, "p2-list-100x30", m.View())
}

func TestP2DisplaysAndPersist(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	if v.display != p2Board {
		t.Fatalf("opened on display %d", v.display)
	}
	out := stripAnsi(m.View())
	if !strings.Contains(out, "│") {
		t.Fatalf("board has no columns:\n%s", out)
	}
	golden(t, "p2-board-100x30", m.View())
	m = keys(t, m, "3")
	m = p2Settle(t, m, nil)
	if v.display != p2Tree {
		t.Fatalf("3 → %d", v.display)
	}
	if m.cfg.ProjectDisplayFor(v.displayKey()) != "tree" {
		t.Fatalf("view not remembered: %q", m.cfg.ProjectDisplayFor(v.displayKey()))
	}
	golden(t, "p2-tree-100x30", m.View())
	m = keys(t, m, "2")
	if v.display != p2List {
		t.Fatalf("2 → %d", v.display)
	}
}

// The focused card never leaves the visible column.
func TestP2BoardScrollFollowsFocus(t *testing.T) {
	m, _, _ := p2Book(t, 40)
	m = p2Open(t, m, "App")
	m = keys(t, m, "1")
	m = p2Settle(t, m, nil)
	v := m.ws.focus.p2
	v.lens = "all"
	m = p2Settle(t, m, m.loadP2(v))
	m = keys(t, m, "l") // the long column
	if r, _ := v.cur(); r.Status != "todo" {
		t.Fatalf("l landed on %q", r.Status)
	}
	for i := 0; i < 35; i++ {
		m = keys(t, m, "j")
		r, ok := v.cur()
		if !ok {
			t.Fatal("no focus")
		}
		if !strings.Contains(stripAnsi(m.View()), r.Key) {
			t.Fatalf("after %d j the focused %s is not on screen:\n%s", i+1, r.Key, stripAnsi(m.View()))
		}
	}
	m = keys(t, m, "G")
	r, _ := v.cur()
	if r.Key != "WEB-40" || !strings.Contains(stripAnsi(m.View()), r.Key+" ") && !strings.Contains(stripAnsi(m.View()), r.Key+"\n") {
		t.Fatalf("G: %s off screen", r.Key)
	}
	golden(t, "p2-board-scrolled-100x30", m.View())
}

func TestP2WritesAndUndo(t *testing.T) {
	m, f, dir := p2Book(t, 3)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	first := v.focus
	// L: status forward
	tm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	m = p2Settle(t, tm.(Model), cmd)
	b, _ := os.ReadFile(filepath.Join(dir, first))
	if strings.Contains(string(b), "status: backlog") {
		t.Fatalf("L did not move the status:\n%s", b)
	}
	// u: reverted
	tm, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	m = p2Settle(t, tm.(Model), cmd)
	b, _ = os.ReadFile(filepath.Join(dir, first))
	if !strings.Contains(string(b), "status: backlog") {
		t.Fatalf("u did not revert:\n%s", b)
	}
	// quick capture
	m = keys(t, m, "a")
	for _, r := range "!bug Quebrou @ana" {
		tm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = tm.(Model)
	}
	tm, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = p2Settle(t, tm.(Model), cmd)
	found := false
	for _, r := range m.ws.focus.p2.rows {
		if r.Title == "Quebrou" {
			found = true
		}
	}
	if !found {
		t.Fatalf("capture missing; calls %v err %q", f.calls, m.ws.focus.p2.err)
	}
}

func TestP2FilterGoesToIssueList(t *testing.T) {
	m, f, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	m = keys(t, m, "/")
	for _, r := range "status:todo" {
		tm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = tm.(Model)
	}
	tm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = p2Settle(t, tm.(Model), cmd)
	if n := len(m.ws.focus.p2.rows); n != 2 {
		t.Fatalf("filter rows = %d (calls %v)", n, f.calls)
	}
	last := f.calls[len(f.calls)-1]
	if !strings.Contains(last, "issue.list") || !strings.Contains(last, "status:todo") {
		t.Fatalf("filter was not passed to issue.list: %s", last)
	}
}

var _ = time.Second
