package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// The flow Quadro and the issue panel (docs/SPEC-QUADRO-VIVO.md) over a
// model 2 book with a branching registry, served by the real planners.

func flowRegistry() []ops.IssueStatus {
	step := func(n int) *int { return &n }
	to := func(ids ...string) *[]string { return &ids }
	return []ops.IssueStatus{
		{ID: "backlog", Name: "Backlog", Category: "backlog", Default: true, Step: step(0)},
		{ID: "todo", Name: "A fazer", Category: "todo", Step: step(1)},
		{ID: "doing", Name: "Fazendo", Category: "active", Step: step(2), To: to("review")},
		{ID: "review", Name: "Revisão", Category: "active", Step: step(3), To: to("done", "rejected")},
		{ID: "rejected", Name: "Reprovado", Category: "active", Step: step(3), To: to("doing"), Tone: "danger"},
		{ID: "done", Name: "Feito", Category: "done", Step: step(4)},
		{ID: "canceled", Name: "Cancelado", Category: "canceled"},
	}
}

func flowBook(t *testing.T, w, h int) (Model, *p2Fake, string) {
	t.Helper()
	dir := t.TempDir()
	// its own project name: the displays the tests pick are remembered
	// per project (config project_display), never leaking into p2_view_test
	mustWrite(t, filepath.Join(dir, "Fluxo.md"), "---\nlumi: project\ntitle: Fluxo\n---\n# Fluxo\n")
	os.MkdirAll(filepath.Join(dir, "Issues"), 0o755)
	issue := func(n int, title, status, extra, body string) {
		mustWrite(t, filepath.Join(dir, "Issues", "WEB-"+itoa(n)+" "+title+".md"),
			"---\nlumi: issue\nkey: WEB-"+itoa(n)+"\ntitle: "+title+"\nstatus: "+status+"\ntype: task\nprojects:\n  - \"Fluxo.md\"\nrank: "+rankOf(n)+"\n"+extra+"---\n# "+title+"\n"+body)
	}
	issue(1, "Login", "todo", "", "\n- [x] tela\n- [/] api\n- [ ] testes 📅 2026-12-01\n- [-] legado\n")
	issue(2, "Cadastro", "doing", "", "")
	issue(3, "Sessão", "review", "trail:\n  at: \"2026-12-07T09:00:00-03:00\"\n  path: todo doing review rejected doing review\n  returns: 1\n  visits: doing:2 rejected:1 review:2 todo:1\n",
		"\n## Comentários\n\n> [!comment] @ana · 2026-12-07 21:02 ^c1\n> Movi para Revisão.\n\n> [!comment] @bia · 2026-12-07 21:20 · re ^c1 ^c2\n> Vi, obrigado.\n")
	issue(4, "Token", "rejected", "", "")
	issue(5, "Logout", "done", "", "")
	oldToday, oldNow := opsToday, p2Now
	opsToday = func() string { return "2026-12-08" }
	p2Now = func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local) }
	t.Cleanup(func() { opsToday, p2Now = oldToday, oldNow })
	f := p2NewFake(t, dir)
	f.statuses, f.now = flowRegistry(), "2026-12-08T10:00:00-03:00"
	m := newTreeModel(t, dir)
	m.width, m.height = w, h
	m.cfg.ReduceMotion = true
	m = p2Open(t, m, "Fluxo")
	// the remembered display is keyed by book and project, the same in
	// every flowBook: leave none behind for the next test
	key := m.ws.focus.p2.displayKey()
	t.Cleanup(func() { m.persist(func(c *config.Config) { delete(c.ProjectDisplay, key) }) })
	// the grid's open state is remembered per device: start closed
	m.cfg.PanelProps, m.ws.focus.p2.panel.grid = false, false
	m = keys(t, m, "1") // Quadro (SPEC-NAVEGACAO-PROJETOS §2)
	m = p2Settle(t, m, m.loadP2(m.ws.focus.p2))
	return m, f, dir
}

func flowKeys(t *testing.T, m Model, ks ...string) Model {
	t.Helper()
	for _, k := range ks {
		var msg tea.KeyMsg
		switch k {
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "ctrl+s":
			msg = tea.KeyMsg{Type: tea.KeyCtrlS}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		tm, cmd := m.Update(msg)
		m = p2Settle(t, tm.(Model), cmd)
	}
	return m
}

func flowFocus(t *testing.T, v *p2View, key string) {
	t.Helper()
	for _, r := range v.rows {
		if r.Key == key {
			v.focus, v.slot = r.Path, ""
			return
		}
	}
	t.Fatalf("no %s", key)
}

func fileOf(t *testing.T, dir string, v *p2View, key string) string {
	t.Helper()
	ms, _ := filepath.Glob(filepath.Join(dir, "Issues", key+" *.md"))
	if len(ms) == 0 {
		return ""
	}
	b, _ := os.ReadFile(ms[0])
	return string(b)
}

func TestFlowBoardLayoutAndGolden(t *testing.T) {
	m, _, _ := flowBook(t, 120, 30)
	v := m.ws.focus.p2
	l := v.layout()
	if len(l.cols) != 5 || len(l.cols[3].stages) != 2 || l.cols[3].stages[1].id != "rejected" {
		t.Fatalf("steps %+v", l.cols)
	}
	out := stripAnsi(m.View())
	for _, want := range []string{"├─ ◐ Reprovado (1) ↓", "↺ volta · Reprovado → Fazendo", "!1", "↺1", "❝2", "▰▱▱▱ 1/3"} {
		if !strings.Contains(out, want) {
			t.Errorf("board lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Cancelado (") {
		t.Errorf("canceled is never a column:\n%s", out)
	}
	golden(t, "p2-flow-board-120x30", m.View())
	withLang(t, i18n.En)
	golden(t, "p2-flow-board-en-120x30", m.View())
}

func TestFlowBoardKeys(t *testing.T) {
	m, _, dir := flowBook(t, 120, 30)
	v := m.ws.focus.p2
	// J at the bottom edge of Revisão crosses into the stacked Reprovado
	flowFocus(t, v, "WEB-3")
	m = flowKeys(t, m, "J")
	if !strings.Contains(fileOf(t, dir, v, "WEB-3"), "status: rejected") {
		t.Fatalf("J did not cross:\n%s", fileOf(t, dir, v, "WEB-3"))
	}
	// H on Reprovado follows the drawn return to Fazendo (in flow): the
	// trail counts the return and the toast says so
	flowFocus(t, v, "WEB-3")
	m = flowKeys(t, m, "H")
	f3 := fileOf(t, dir, v, "WEB-3")
	if !strings.Contains(f3, "status: doing") || !strings.Contains(f3, "returns: 2") {
		t.Fatalf("H return:\n%s", f3)
	}
	if !strings.Contains(m.statusMsg, "voltou para Fazendo") {
		t.Fatalf("toast %q", m.statusMsg)
	}
	// H on Fazendo: no return drawn → reopen fallback (where it came from:
	// Reprovado, a later step? no: the trail's previous stop must be
	// earlier, so the previous step's first stage, A fazer)
	flowFocus(t, v, "WEB-2")
	m = flowKeys(t, m, "H")
	if f := fileOf(t, dir, v, "WEB-2"); !strings.Contains(f, "status: todo") || !strings.Contains(m.statusMsg, "reaberto") {
		t.Fatalf("reopen fallback: %q\n%s", m.statusMsg, f)
	}
	// L on Feito: no next step (the lens "all" shows closed issues)
	m = flowKeys(t, m, "s", "a")
	flowFocus(t, v, "WEB-5")
	m = flowKeys(t, m, "L")
	if m.statusMsg != "Sem próximo passo" {
		t.Fatalf("L at the end: %q", m.statusMsg)
	}
	// u undoes the last move
	m = flowKeys(t, m, "u")
	if !strings.Contains(fileOf(t, dir, v, "WEB-2"), "status: doing") {
		t.Fatalf("undo:\n%s", fileOf(t, dir, v, "WEB-2"))
	}
}

func TestFlowColumnMemoryAndStops(t *testing.T) {
	m, _, _ := flowBook(t, 120, 30)
	v := m.ws.focus.p2
	flowFocus(t, v, "WEB-4") // Reprovado, under Revisão in step 3
	m = flowKeys(t, m, "h", "l")
	if r, _ := v.cur(); r.Key != "WEB-4" {
		t.Fatalf("column memory: %q", r.Key)
	}
	m = flowKeys(t, m, "k")
	if r, _ := v.cur(); r.Key != "WEB-3" {
		t.Fatalf("k through the stack: %q", r.Key)
	}
	// Backlog is empty: one stop on the "vazio" slot
	m = flowKeys(t, m, "h", "h", "h")
	if v.slot != "backlog" {
		t.Fatalf("empty stage stop: slot %q focus %q", v.slot, v.focus)
	}
}

func TestFlowPolicyConfirmAndPicker(t *testing.T) {
	m, f, dir := flowBook(t, 120, 30)
	f.policy = "confirm"
	v := m.ws.focus.p2
	m = p2Settle(t, m, m.loadP2(v))
	flowFocus(t, v, "WEB-2") // Fazendo
	m = flowKeys(t, m, "m")
	if m.popup == nil || !strings.Contains(m.popup.items[0].label, "Revisão · no fluxo") {
		t.Fatalf("picker %+v", m.popup)
	}
	// pick Feito (out of flow) → the inline confirm, then y
	for i, it := range m.popup.items {
		if it.value == "done" {
			m = flowKeys(t, m, it.key)
			_ = i
			break
		}
	}
	if !strings.Contains(m.statusMsg, "não está no fluxo. Mover?") {
		t.Fatalf("confirm %q", m.statusMsg)
	}
	m = flowKeys(t, m, "y")
	if !strings.Contains(fileOf(t, dir, v, "WEB-2"), "status: done") {
		t.Fatalf("confirmed move:\n%s", fileOf(t, dir, v, "WEB-2"))
	}
}

func TestFlowAdvanceFollowsAndPanel(t *testing.T) {
	m, _, dir := flowBook(t, 120, 34)
	v := m.ws.focus.p2
	flowFocus(t, v, "WEB-1")
	m = flowKeys(t, m, "tab")
	if !v.panel.open || !v.panel.focus {
		t.Fatal("Tab did not open the panel")
	}
	golden(t, "p2-flow-panel-120x34", m.View())
	m = flowKeys(t, m, "tab")
	// x advances the next task ([/] api → [x]); the follow rule leaves a
	// todo issue with a started task for Fazendo in the same write
	m = flowKeys(t, m, "x")
	f1 := fileOf(t, dir, v, "WEB-1")
	if !strings.Contains(f1, "- [x] api") || !strings.Contains(f1, "status: doing") {
		t.Fatalf("advance + follow:\n%s", f1)
	}
	if !strings.Contains(m.statusMsg, "Regra: uma tarefa começou → Fazendo") {
		t.Fatalf("rule toast %q", m.statusMsg)
	}
	// C, type, ⌃s: a comment by the local author; the sheet moves to
	// its thread
	m = flowKeys(t, m, "C", "o", "k", "ctrl+s")
	if f := fileOf(t, dir, v, "WEB-1"); !strings.Contains(f, "> [!comment] @ana · ") || !strings.Contains(f, "> ok") {
		t.Fatalf("comment:\n%s", f)
	}
	if !v.sheetOn() || v.panel.sheet.thread != "c1" || v.panel.sheet.composing {
		t.Fatalf("the sheet did not land in the thread: %+v", v.panel.sheet)
	}
	// x in the thread resolves it; Esc closes the sheet, the panel keeps the focus
	m = flowKeys(t, m, "x")
	if f := fileOf(t, dir, v, "WEB-1"); !strings.Contains(f, "[!comment]- @ana") {
		t.Fatalf("resolve:\n%s", f)
	}
	m = flowKeys(t, m, "esc")
	if v.sheetOn() || !v.panel.focus {
		t.Fatal("Esc did not return to the panel")
	}
	// X on a task row cancels it
	for i, r := range v.panelRows() {
		if r.kind == "task" {
			v.panel.row = i
			break
		}
	}
	m = flowKeys(t, m, "X")
	if f := fileOf(t, dir, v, "WEB-1"); !strings.Contains(f, "- [-] tela") {
		t.Fatalf("cancel:\n%s", f)
	}
}

// The panel of an issue with a trail and a thread (the quiet note,
// §10.5, §11.1): one properties line, one flow line and the
// conversation line; the grid holds the trail's Caminho row, the sheet
// the thread.
func TestFlowPanelPathAndComments(t *testing.T) {
	m, _, _ := flowBook(t, 120, 34)
	v := m.ws.focus.p2
	flowFocus(t, v, "WEB-3")
	m = flowKeys(t, m, "tab")
	has := func(where string, wants ...string) {
		t.Helper()
		out := stripAnsi(m.View())
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s lacks %q:\n%s", where, want, out)
			}
		}
	}
	has("panel", "◐ Revisão", "→ Feito L", "→ Reprovado J", "1 conversa · @bia ontem")
	golden(t, "p2-flow-panel-path-120x34", m.View())
	withLang(t, i18n.En)
	golden(t, "p2-flow-panel-path-en-120x34", m.View())
	withLang(t, i18n.PtBR)
	m = flowKeys(t, m, "enter") // the line opens the grid
	has("grid", "Caminho    A fazer → Fazendo", "+ propriedade")
	m = flowKeys(t, m, "esc", "j", "j", "enter", "enter") // the conversation line opens the sheet; Enter the thread
	has("sheet", "‹ Conversas", "@ana", "Movi para Revisão.", "@bia", "Vi, obrigado.", "r responder · x resolver")
}
