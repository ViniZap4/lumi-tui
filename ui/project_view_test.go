package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The project note view (SPEC-KEYMAP §4.4): project.md in Reading shows
// the tabs; the verbs plan with go/ops over the folder and undo restores
// the files.

func projViewModel(t testing.TB) (Model, string) {
	t.Helper()
	dir := projectVault(t)
	os.MkdirAll(filepath.Join(dir, "milestones"), 0o755)
	mustWrite(t, filepath.Join(dir, "milestones", "Beta.md"), "---\nlumi: milestone\ntitle: Beta\ndue: 2026-12-10\n---\n# Beta\n")
	oldToday, oldNow := opsToday, startNow
	opsToday = func() string { return "2026-12-02" }
	startNow = func() time.Time { return time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local) }
	oldClip := projClipboard
	var clip string
	projClipboard = func(s string) error { clip = s; return nil }
	t.Cleanup(func() { opsToday, startNow, projClipboard = oldToday, oldNow, oldClip; _ = clip })
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	m.cfg.ReduceMotion = true
	return m, dir
}

func TestProjectViewOpensOnProjectNote(t *testing.T) {
	m, dir := projViewModel(t)
	m = openNamed(t, m, "App")
	pv := m.ws.focus.proj
	if pv == nil || m.legendContext() != CtxProject || m.modeName() != "PROJETO" {
		t.Fatalf("project.md did not open the project view: %v", m.legendContext())
	}
	v := stripAnsi(m.View())
	for _, want := range []string{"1 Projeto", "6 Relatórios", "APP · App", "Marcos", "Beta", "Issues recentes", "APP-1 Login"} {
		if !strings.Contains(v, want) {
			t.Errorf("home tab missing %q", want)
		}
	}
	golden(t, "project-home-100x30", m.View())
	// tabs: 1–6 at once, ]v / [v cycle; a count starts with 7–9
	m = keys(t, m, "5")
	if pv.tab != tabIssues {
		t.Fatalf("5 → %d", pv.tab)
	}
	m = keys(t, m, "]", "v")
	if pv.tab != tabReports {
		t.Fatalf("]v → %d", pv.tab)
	}
	m = keys(t, m, "[", "v", "[", "v")
	if pv.tab != tabRoadmap {
		t.Fatalf("[v [v → %d", pv.tab)
	}
	m = keys(t, m, "1", "7", "j")
	if pv.tab != tabHome || pv.count != "" || pv.cur[tabHome] != len(pv.rows())-1 {
		t.Fatalf("7j: tab %d cur %d", pv.tab, pv.cur[tabHome])
	}
	// q shows the note; it does not come back by itself
	m = keys(t, m, "q")
	if m.ws.focus.proj != nil || m.legendContext() != CtxReader {
		t.Fatal("q closes the project view")
	}
	// Space P b reopens it at the Backlog
	m = keys(t, m, " ", "P", "b")
	if p := m.ws.focus.proj; p == nil || p.tab != tabBacklog || len(p.board) != 2 {
		t.Fatalf("Space P b: %+v", m.ws.focus.proj)
	}
	golden(t, "project-backlog-100x30", m.View())
	// Space P c on a v1 book opens its Sprint, as on the web
	m = keys(t, m, " ", "P", "c")
	if p := m.ws.focus.proj; p == nil || p.tab != tabSprint {
		t.Fatalf("Space P c on v1: %+v", m.ws.focus.proj)
	}
	_ = dir
}

func TestProjectViewBoardVerbsAndUndo(t *testing.T) {
	m, dir := projViewModel(t)
	m = openNamed(t, m, "App")
	m = keys(t, m, "2")
	pv := m.ws.focus.proj
	issue := filepath.Join(dir, "notas", "APP-1 Login.md")
	backlog := filepath.Join(dir, "backlog.md")
	before := readFile(t, backlog)
	// L: issue.move to Pronto (the status follows)
	m = keys(t, m, "L")
	if got := readFile(t, issue); !strings.Contains(got, "status: Pronto") {
		t.Fatalf("L:\n%s", got)
	}
	if pv.col != 1 || len(pv.board[1].cards) != 1 {
		t.Fatalf("cursor after L: col %d", pv.col)
	}
	// u restores both files; ⌃r redoes; . repeats (H back)
	m = keys(t, m, "u")
	if readFile(t, backlog) != before || !strings.Contains(readFile(t, issue), "status: Ideias") {
		t.Fatal("u did not restore the files")
	}
	m = keys(t, m, "ctrl+r")
	if !strings.Contains(readFile(t, issue), "status: Pronto") {
		t.Fatal("⌃r did not redo")
	}
	// x on the Complete lane sends the issue back to the first lane
	pv.col, pv.cur[tabBacklog] = 1, 0
	m = keys(t, m, "x")
	if !strings.Contains(readFile(t, issue), "status: Ideias") {
		t.Fatalf("x back:\n%s", readFile(t, issue))
	}
	m = keys(t, m, "h", ".")
	if !strings.Contains(readFile(t, issue), "status: Pronto") {
		t.Fatal(". repeats x")
	}
	// a: a new issue in the cursor's lane (issue.create)
	m = keys(t, m, "a")
	m = typeText(t, m, "Cadastro")
	m = keys(t, m, "enter")
	if _, err := os.Stat(filepath.Join(dir, "notas", "APP-2 Cadastro.md")); err != nil {
		t.Fatalf("a: %v (%s)", err, m.statusMsg)
	}
	// dd + y archives the card (card.archive)
	pv.col, pv.cur[tabBacklog] = 0, 0
	m = keys(t, m, "d", "d")
	if !pv.confirm {
		t.Fatal("dd asks first")
	}
	m = keys(t, m, "y")
	if got := readFile(t, backlog); !strings.Contains(got, "Archive") && !strings.Contains(got, "Arquiv") {
		t.Fatalf("dd y:\n%s", got)
	}
	// yy copies a link to the issue
	pv.col, pv.cur[tabBacklog] = 1, 0
	m = keys(t, m, "y", "y")
	if !strings.Contains(m.statusMsg, "APP-1 Login") {
		t.Fatalf("yy: %q", m.statusMsg)
	}
	// Enter opens the issue note in the pane
	m = keys(t, m, "enter")
	if !strings.HasSuffix(m.ws.focus.buf.path, "APP-1 Login.md") || m.ws.focus.proj != nil {
		t.Fatalf("⏎ opened %s", m.ws.focus.buf.path)
	}
}

func TestProjectViewSprintPlanIssuesRoadmap(t *testing.T) {
	m, dir := projViewModel(t)
	m = openNamed(t, m, "App")
	pv := m.ws.focus.proj
	// : sprint new S1 (sprint.create, active from today)
	m = keys(t, m, ":")
	m = typeText(t, m, "sprint new S1")
	m = keys(t, m, "enter")
	sprint := filepath.Join(dir, "sprints", "S1.md")
	if _, err := os.Stat(sprint); err != nil {
		t.Fatalf(":sprint new: %v (%s / %s)", err, m.statusMsg, m.toastMsg)
	}
	// Space P l: plan mode; x picks, p plans into the active sprint
	m = keys(t, m, " ", "P", "l")
	if pv.tab != tabBacklog || !pv.plan {
		t.Fatalf("Space P l: tab %d plan %v", pv.tab, pv.plan)
	}
	m = keys(t, m, "x")
	if countTrue(pv.picked) != 1 {
		t.Fatal("x picks in plan mode")
	}
	m = keys(t, m, "p")
	if got := readFile(t, sprint); !strings.Contains(got, "APP-1 Login") {
		t.Fatalf("p did not plan into S1:\n%s", got)
	}
	m = keys(t, m, "3")
	if pv.boardAt != "sprints/S1.md" || len(pv.board) == 0 {
		t.Fatalf("sprint tab: %q", pv.boardAt)
	}
	// Issues: l to the assignee column, e edits the cell (issue.set)
	m = keys(t, m, "5", "l", "l", "l", "e")
	if !m.showInput || !strings.HasSuffix(m.inputMode, "\x00assignee") {
		t.Fatalf("e on pessoa: %q", m.inputMode)
	}
	m = typeText(t, m, "ana")
	m = keys(t, m, "enter")
	if got := readFile(t, filepath.Join(dir, "notas", "APP-1 Login.md")); !strings.Contains(got, "assignee: ana") {
		t.Fatalf("issue.set assignee:\n%s", got)
	}
	m = keys(t, m, "S", "g", "r")
	if pv.sortCol != 3 || !pv.sortDesc || pv.groupCol != 3 {
		t.Fatalf("S / gr: %d %v %d", pv.sortCol, pv.sortDesc, pv.groupCol)
	}
	golden(t, "project-issues-100x30", m.View())
	// Roadmap: the milestone moves a day (l), a week in the weeks zoom
	m = keys(t, m, "4")
	rows := pv.rows()
	for i, r := range rows {
		if r.kind == "milestone" {
			pv.cur[tabRoadmap] = i
		}
	}
	ms := filepath.Join(dir, "milestones", "Beta.md")
	m = keys(t, m, "l")
	if got := readFile(t, ms); !strings.Contains(got, "due: 2026-12-11") {
		t.Fatalf("l:\n%s", got)
	}
	m = keys(t, m, "+", "H")
	if got := readFile(t, ms); !strings.Contains(got, "due: 2026-12-04") {
		t.Fatalf("+ H:\n%s", got)
	}
	golden(t, "project-roadmap-100x30", m.View())
	// Relatórios: l / t
	m = keys(t, m, "6", "l", "t")
	if pv.chart != 1 || !pv.table {
		t.Fatal("reports l t")
	}
}
