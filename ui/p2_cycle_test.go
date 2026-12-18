package ui

// Ciclo and Relatórios on the TUI (SPEC-NAVEGACAO-PROJETOS §6, wave N3)
// over a model 2 book with cycles, served by the real go/ops planners
// (p2Fake): the shared ruler and picker vectors, the ruler at every
// width, the columns and the cycle keys, `cycle.close` writing `carried`,
// the points per project, the history entry, quiet properties, the
// report charts and the goldens (pt-BR and English).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/projnav"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// p2CycleBook is p2Book with cycles: S1 and S2 closed, S3 active (today,
// 2026-12-06, is inside it; capacity 10, a goal), S4 planned, S5
// planned without dates. WEB-3, WEB-4 and WEB-6 are in S3 (WEB-6 was
// carried out of S2), WEB-5 is done in S2, WEB-1 and WEB-2 are in the
// backlog. The project Outro has WEB-7, 8 points in S3.
func p2CycleBook(t *testing.T) (Model, *p2Fake, string) {
	t.Helper()
	m, f, dir := p2Book(t, 6)
	os.MkdirAll(filepath.Join(dir, "Ciclos"), 0o755)
	cyc := func(name, start, end, status, extra string) {
		dates := ""
		if start != "" {
			dates = "start: " + start + "\nend: " + end + "\n"
		}
		mustWrite(t, filepath.Join(dir, "Ciclos", name+".md"),
			fmt.Sprintf("---\nlumi: cycle\ntitle: %s\n%sstatus: %s\n%s---\n# %s\n", name, dates, status, extra, name))
	}
	cyc("S1", "2026-11-02", "2026-11-13", "closed", "")
	cyc("S2", "2026-11-16", "2026-11-27", "closed", "goal: Login\n")
	cyc("S3", "2026-11-30", "2026-12-11", "active", "goal: Sincronizar\ncapacity: 10\n")
	cyc("S4", "2026-12-14", "2026-12-25", "planned", "")
	cyc("S5", "", "", "planned", "")
	p2Issue(t, dir, 3, "todo", "App", "cycle: \"Ciclos/S3.md\"\nest: 3\n")
	p2Issue(t, dir, 4, "doing", "App", "cycle: \"Ciclos/S3.md\"\nest: 2\nassignee: ana\n")
	p2Issue(t, dir, 5, "done", "App", "cycle: \"Ciclos/S2.md\"\nest: 5\nclosed_at: 2026-11-25\n")
	p2Issue(t, dir, 6, "todo", "App", "cycle: \"Ciclos/S3.md\"\ncarried:\n  - \"Ciclos/S2.md\"\n")
	p2Issue(t, dir, 7, "todo", "Outro", "cycle: \"Ciclos/S3.md\"\nest: 8\n")
	return m, f, dir
}

// p2Issue (re)writes issue WEB-i of a project with extra frontmatter.
func p2Issue(t *testing.T, dir string, i int, status, project, extra string) {
	t.Helper()
	mustWrite(t, filepath.Join(dir, "Issues", fmt.Sprintf("WEB-%d Tarefa %d.md", i, i)),
		fmt.Sprintf("---\nlumi: issue\nkey: WEB-%d\ntitle: Tarefa %d\nstatus: %s\ntype: task\nprojects:\n  - \"[[%s]]\"\nrank: %s\n%s---\n# Tarefa %d\n",
			i, i, status, project, rankOf(i), extra, i))
}

// p2Keys feeds keys and runs every read and write they start to the end.
func p2Keys(t *testing.T, m Model, ks ...string) Model {
	t.Helper()
	for _, k := range ks {
		next, cmd := m.Update(keyMsg(k))
		m = p2Settle(t, next.(Model), cmd)
	}
	return m
}

// p2Cycle opens App on Ciclo (the cursor in Backlog, S3 viewed).
func p2CycleOpen(t *testing.T, width int) (Model, *p2Fake, string, *p2View) {
	t.Helper()
	m, f, dir := p2CycleBook(t)
	m.width = width
	m = p2Open(t, m, "App")
	m = p2Keys(t, m, "4")
	v := m.ws.focus.p2
	if v.viewID() != projnav.ViewCycle || !v.cycLoaded || len(v.cycles) != 5 {
		t.Fatalf("Ciclo: view %s loaded %v cycles %d err %q", v.viewID(), v.cycLoaded, len(v.cycles), v.cycErr+v.err)
	}
	return m, f, dir, v
}

func p2Read(t *testing.T, dir string, i int) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "Issues", fmt.Sprintf("WEB-%d Tarefa %d.md", i, i)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func viewedName(v *p2View) string {
	c, _ := v.viewedCycle()
	return c.Name()
}

// --- the shared vectors ------------------------------------------------------------

type pnavRuler struct {
	Cycles []projnav.Cycle `json:"cycles"`
	Window []struct {
		Name   string `json:"name"`
		N      int    `json:"n"`
		Viewed int    `json:"viewed"`
		Labels int    `json:"labels"`
		Expect *struct {
			First, Last, Centre int
		} `json:"expect"`
	} `json:"window"`
	Step []struct {
		Name   string `json:"name"`
		N      int    `json:"n"`
		Viewed int    `json:"viewed"`
		By     int    `json:"by"`
		Expect struct {
			To   int    `json:"to"`
			Edge string `json:"edge"`
		} `json:"expect"`
	} `json:"step"`
	Glyph []struct {
		Height float64 `json:"height"`
		Expect string  `json:"expect"`
	} `json:"glyph"`
	Truncate []struct {
		Label  string `json:"label"`
		Width  int    `json:"width"`
		Expect string `json:"expect"`
	} `json:"truncate"`
}

type pnavPicker struct {
	Cycles []projnav.Cycle `json:"cycles"`
	Rows   []struct {
		Name   string        `json:"name"`
		Query  string        `json:"query"`
		Viewed string        `json:"viewed"`
		Cursor string        `json:"cursor"`
		Expect []projnav.Row `json:"expect"`
	} `json:"rows"`
}

// TestP2CycleVectors holds the TUI to projnav/ruler.json (window, step,
// glyph, and truncate through the TUI's own display-cell truncate) and
// projnav/picker.json (the cycle picker's rows and cursor, built by the
// TUI's picker from the shared PickerRows).
func TestP2CycleVectors(t *testing.T) {
	var r pnavRuler
	pnavVectors(t, "ruler.json", &r)
	for _, c := range r.Window {
		first, last, centre, ok := projnav.Window(c.N, c.Viewed, c.Labels)
		if (c.Expect == nil) == ok || (ok && (first != c.Expect.First || last != c.Expect.Last || centre != c.Expect.Centre)) {
			t.Errorf("window %s: %d..%d c%d ok=%v", c.Name, first, last, centre, ok)
		}
	}
	for _, c := range r.Step {
		if to, edge := projnav.StepCycle(c.N, c.Viewed, c.By); to != c.Expect.To || edge != c.Expect.Edge {
			t.Errorf("step %s: %d %q", c.Name, to, edge)
		}
	}
	for _, c := range r.Glyph {
		if g := projnav.Glyph(c.Height); g != c.Expect {
			t.Errorf("glyph %v: %q", c.Height, g)
		}
	}
	for _, c := range r.Truncate {
		if got := truncate(c.Label, c.Width); got != c.Expect {
			t.Errorf("truncate %q %d: %q, want %q", c.Label, c.Width, got, c.Expect)
		}
	}
	var p pnavPicker
	pnavVectors(t, "picker.json", &p)
	ordered := projnav.Order(p.Cycles)
	for _, c := range p.Rows {
		v := &p2View{}
		for _, x := range ordered {
			v.cycles = append(v.cycles, p2Cycle{Cycle: x})
		}
		v.cycle = c.Viewed
		var m Model
		m.p2CyclePicker(v, c.Query)
		if m.popup == nil {
			t.Fatalf("rows %s: no picker", c.Name)
		}
		var got []string
		for _, it := range m.popup.items {
			got = append(got, it.kind+":"+strings.TrimPrefix(it.value, "\x00g:")+fmt.Sprint(it.open))
		}
		var exp []string
		for _, x := range c.Expect {
			kind, id := map[string]string{"cycle": "", "label": "label", "group": "group"}[x.Kind], x.Path
			if x.Kind == "group" {
				id = x.Key
			}
			exp = append(exp, kind+":"+id+fmt.Sprint(x.Open))
		}
		if strings.Join(got, " ") != strings.Join(exp, " ") {
			t.Errorf("rows %s:\n got  %v\n want %v", c.Name, got, exp)
		}
		if len(m.popup.items) == 0 {
			if c.Cursor != "" {
				t.Errorf("rows %s: no rows, want the cursor on %q", c.Name, c.Cursor)
			}
			continue
		}
		if cur := m.popup.items[m.popup.cur].value; c.Cursor != "" && cur != c.Cursor {
			t.Errorf("rows %s: cursor %q, want %q", c.Name, cur, c.Cursor)
		}
	}
}

// TestP2RulerFitsEveryWidth: the ruler is one line that never passes the
// pane's width, from the stepper (under 40 columns) to 5 labels, with
// 300 cycles merged into buckets, and its labels are cut by display
// cells (wide characters count two and are dropped whole at the edge).
func TestP2RulerFitsEveryWidth(t *testing.T) {
	v := &p2View{}
	for i := 1; i <= 300; i++ {
		st := map[bool]string{true: "closed", false: "planned"}[i < 200]
		if i == 200 {
			st = "active"
		}
		start := ""
		if i < 290 {
			start = time.Date(2020, 1, 6, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*i).Format("2006-01-02")
		}
		v.cycles = append(v.cycles, p2Cycle{Cycle: projnav.Cycle{Path: fmt.Sprintf("Ciclos/S%d.md", i), Title: fmt.Sprintf("Sprint 冲刺 %d", i),
			Start: start, Status: st, Done: float64(i % 13), Planned: float64(i%7 + 6)}})
	}
	for _, viewed := range []string{"Ciclos/S1.md", "Ciclos/S150.md", "Ciclos/S300.md"} {
		v.cycle = viewed
		for w := 8; w <= 220; w++ {
			line := v.renderRuler(w)
			if strings.Contains(line, "\n") || lipgloss.Width(line) > w {
				t.Fatalf("w=%d viewed %s: %d cells: %q", w, viewed, lipgloss.Width(line), stripAnsi(line))
			}
		}
	}
	v.cycle = "Ciclos/S150.md"
	if got := stripAnsi(v.renderRuler(30)); !strings.Contains(got, "‹ ") || !strings.Contains(got, "encerrado") {
		t.Fatalf("stepper: %q", got)
	}
	if got := stripAnsi(v.renderRuler(160)); !strings.Contains(got, "todos os ciclos (300)") || strings.Count(got, "…") != 5 {
		t.Fatalf("5 labels at 160: %q", got)
	}
	for _, c := range []struct {
		in   string
		w    int
		want string
	}{{"冲刺冲刺", 4, "冲…"}, {"冲刺冲刺", 5, "冲刺…"}, {"S1冲刺", 4, "S1…"}, {"Café", 4, "Café"}, {"Cafe\u0301 S1", 5, "Cafe\u0301…"}, {"🚀S1", 4, "🚀S1"}, {"🚀S1", 3, "🚀…"}, {"🚀🚀S1", 3, "🚀…"}} {
		if got := truncate(c.in, c.w); got != c.want || lipgloss.Width(got) > c.w {
			t.Errorf("truncate %q %d: %q", c.in, c.w, got)
		}
	}
}

// BenchmarkP2Ruler300 is the ruler of 300 cycles at 200 columns
// (PERF-BUDGETS: painted within a frame of the summary).
func BenchmarkP2Ruler300(b *testing.B) {
	v := &p2View{cycle: "Ciclos/S150.md"}
	for i := 1; i <= 300; i++ {
		v.cycles = append(v.cycles, p2Cycle{Cycle: projnav.Cycle{Path: fmt.Sprintf("Ciclos/S%d.md", i), Title: fmt.Sprintf("S%d", i),
			Start: time.Date(2020, 1, 6, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*i).Format("2006-01-02"), Status: "closed", Done: float64(i % 9), Planned: 8}})
	}
	for i := 0; i < b.N; i++ {
		_ = v.renderRuler(200)
	}
}

// --- the columns and the keys ----------------------------------------------------------

func TestP2CycleColumnsAndSteps(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 120)
	if viewedName(v) != "S3" {
		t.Fatalf("default cycle %s, want the active S3", viewedName(v))
	}
	back, cyc := v.cycleCols()
	if len(back) != 2 || len(cyc) != 3 || v.ccol != 0 || v.focus != v.rows[back[0]].Path {
		t.Fatalf("columns %d │ %d, ccol %d focus %q", len(back), len(cyc), v.ccol, v.focus)
	}
	out := stripAnsi(m.View())
	for _, want := range []string{"todos os ciclos (5)", "•S3", "Backlog · 2", "S3 · ativo", "0/6 pts entregues", "carga 60%", "WEB-6"} {
		if !strings.Contains(out, want) {
			t.Errorf("Ciclo lacks %q:\n%s", want, out)
		}
	}
	// l crosses to the cycle on the same row index; l again refuses
	m = p2Keys(t, m, "j", "l")
	if v.ccol != 1 || v.focus != v.rows[cyc[1]].Path {
		t.Fatalf("l: col %d focus %q", v.ccol, v.focus)
	}
	m = p2Keys(t, m, "l")
	if m.statusMsg != "última coluna" {
		t.Fatalf("l at the last column: %q", m.statusMsg)
	}
	// ]c / [c step and refuse at the ends; the column keeps its row
	m = p2Keys(t, m, "]", "c")
	if viewedName(v) != "S4" {
		t.Fatalf("]c: %s", viewedName(v))
	}
	m = p2Keys(t, m, "]", "c", "]", "c")
	if viewedName(v) != "S5" || m.statusMsg != "último ciclo" {
		t.Fatalf("]c past the end: %s %q", viewedName(v), m.statusMsg)
	}
	m = p2Keys(t, m, "[", "C")
	if viewedName(v) != "S1" {
		t.Fatalf("[C: %s", viewedName(v))
	}
	m = p2Keys(t, m, "[", "c")
	if m.statusMsg != "primeiro ciclo" {
		t.Fatalf("[c at the first: %q", m.statusMsg)
	}
}

// TestP2CyclePlanKeys: L plans the cursor issue into the viewed cycle
// (one cycle.plan, one undo), H returns it; the edges refuse before any
// request (already in the cycle, already in the backlog, a closed cycle).
func TestP2CyclePlanKeys(t *testing.T) {
	m, f, dir, v := p2CycleOpen(t, 120)
	m = p2Keys(t, m, "L")
	if !strings.Contains(p2Read(t, dir, 1), "cycle: \"Ciclos/S3.md\"") || len(v.undo) != 1 || m.statusMsg != "planejado em S3" {
		t.Fatalf("L: %q undo %d\n%s", m.statusMsg, len(v.undo), p2Read(t, dir, 1))
	}
	m = p2Keys(t, m, "u")
	if strings.Contains(p2Read(t, dir, 1), "cycle:") {
		t.Fatalf("u kept the plan:\n%s", p2Read(t, dir, 1))
	}
	// H on a backlog issue refuses without a request
	calls := len(f.calls)
	m = p2Keys(t, m, "H")
	if m.statusMsg != "já está no backlog" || len(f.calls) != calls {
		t.Fatalf("H on the backlog: %q (%d calls)", m.statusMsg, len(f.calls)-calls)
	}
	// L on an issue already in the cycle refuses; H returns it
	m = p2Keys(t, m, "l")
	m = p2Keys(t, m, "L")
	if m.statusMsg != "já está no ciclo" || len(f.calls) != calls {
		t.Fatalf("L in the cycle: %q", m.statusMsg)
	}
	m = p2Keys(t, m, "H")
	if strings.Contains(p2Read(t, dir, 3), "cycle:") || m.statusMsg != "devolvido ao backlog" {
		t.Fatalf("H: %q\n%s", m.statusMsg, p2Read(t, dir, 3))
	}
	// a closed cycle refuses L (the planner would too: cycle_closed)
	m = p2Keys(t, m, "h", "[", "c")
	calls = len(f.calls)
	m = p2Keys(t, m, "L")
	if viewedName(v) != "S2" || m.statusMsg != "ciclo encerrado" || len(f.calls) != calls {
		t.Fatalf("L into closed S2: %s %q (%d calls)", viewedName(v), m.statusMsg, len(f.calls)-calls)
	}
	// V selects two backlog issues: one cycle.plan for both
	m = p2Keys(t, m, "]", "c", "]", "c", "g", "g", "V", "j")
	before := len(v.undo)
	m = p2Keys(t, m, ">")
	if len(v.undo) != before+1 || !strings.Contains(p2Read(t, dir, 1), "Ciclos/S4.md") || !strings.Contains(p2Read(t, dir, 2), "Ciclos/S4.md") {
		t.Fatalf("> on a selection: undo %d → %d\n%s", before, len(v.undo), p2Read(t, dir, 2))
	}
}

// TestP2CycleCloseWritesCarried: X opens the carry prompt; carrying to
// the next cycle re-points the open issues and appends the closed cycle
// to their `carried` (SPEC-PROJECTS-V2 §3.3) in one undo; the closed
// cycle's column then lists them quietly as carried out.
func TestP2CycleCloseWritesCarried(t *testing.T) {
	m, _, dir, v := p2CycleOpen(t, 120)
	m = p2Keys(t, m, "X")
	if m.popup == nil || len(m.popup.items) != 2 || m.popup.items[0].label != "Levar 4 abertas para S4" || m.popup.items[1].label != "Devolver 4 ao backlog" {
		t.Fatalf("carry prompt: %+v", m.popup)
	}
	m = p2Keys(t, m, "enter")
	// the whole book's open issues of S3 (WEB-7 is Outro's)
	for _, i := range []int{3, 4, 6, 7} {
		txt := p2Read(t, dir, i)
		if !strings.Contains(txt, "cycle: \"Ciclos/S4.md\"") || !strings.Contains(txt, "Ciclos/S3.md") {
			t.Fatalf("WEB-%d after the close:\n%s", i, txt)
		}
	}
	if txt := p2Read(t, dir, 6); !strings.Contains(txt, "Ciclos/S2.md") {
		t.Fatalf("WEB-6 lost its older carry:\n%s", txt)
	}
	if m.statusMsg != "S3 encerrado · 4 levadas" || len(v.undo) != 1 {
		t.Fatalf("close: %q undo %d", m.statusMsg, len(v.undo))
	}
	c, _ := v.viewedCycle()
	if c.State() != "closed" || c.CarriedOut != 3 || c.Planned != 6 {
		t.Fatalf("S3 after the close: %+v", c)
	}
	out := stripAnsi(m.View())
	if !strings.Contains(out, "3 levadas") || !strings.Contains(out, "↷ WEB-3 Tarefa 3 → S4") {
		t.Fatalf("carried out not shown:\n%s", out)
	}
	// X on the closed cycle refuses; u reverts the close as one gesture
	m = p2Keys(t, m, "X")
	if m.popup != nil || m.statusMsg != "ciclo encerrado" {
		t.Fatalf("X on a closed cycle: %q", m.statusMsg)
	}
	m = p2Keys(t, m, "u")
	if txt := p2Read(t, dir, 3); !strings.Contains(txt, "Ciclos/S3.md\"\n") || strings.Contains(txt, "carried") {
		t.Fatalf("u kept the carry:\n%s", txt)
	}
}

// TestP2CycleCloseWithoutNext: the last cycle has no next one: the carry
// row is disabled (it says to create one) and the cursor is on the
// backlog row, which clears the cycle.
func TestP2CycleCloseWithoutNext(t *testing.T) {
	m, _, dir, v := p2CycleOpen(t, 120)
	for _, n := range []string{"S4", "S5"} {
		os.Remove(filepath.Join(dir, "Ciclos", n+".md"))
	}
	m = p2Keys(t, m, "u") // nothing to undo: a quiet reload is enough
	m = p2Settle(t, m, m.loadP2(v))
	m = p2Keys(t, m, "X")
	if m.popup == nil || m.popup.items[0].label != "crie o próximo ciclo (C)" || m.popup.cur != 1 {
		t.Fatalf("carry prompt without a next cycle: %+v", m.popup)
	}
	m = p2Keys(t, m, "k", "enter")
	if m.statusMsg != "crie o próximo ciclo (C)" {
		t.Fatalf("the disabled row: %q", m.statusMsg)
	}
	m = p2Keys(t, m, "X", "enter")
	if txt := p2Read(t, dir, 3); strings.Contains(txt, "cycle:") || !strings.Contains(txt, "carried") {
		t.Fatalf("to the backlog:\n%s", txt)
	}
}

// TestP2CycleStartAndCreate: S starts a planned cycle and closes no other
// (the notice names the one still active); S on the active one says so;
// C creates a cycle and views it.
func TestP2CycleStartAndCreate(t *testing.T) {
	m, _, dir, v := p2CycleOpen(t, 120)
	m = p2Keys(t, m, "S")
	if m.statusMsg != "já está ativo" {
		t.Fatalf("S on the active cycle: %q", m.statusMsg)
	}
	m = p2Keys(t, m, "]", "c", "S")
	b, _ := os.ReadFile(filepath.Join(dir, "Ciclos", "S4.md"))
	s3, _ := os.ReadFile(filepath.Join(dir, "Ciclos", "S3.md"))
	if !strings.Contains(string(b), "status: active") || !strings.Contains(string(s3), "status: active") || m.statusMsg != "S3 continua ativo" {
		t.Fatalf("S on S4: %q\n%s", m.statusMsg, b)
	}
	m = p2Keys(t, m, "[", "c", "[", "c", "S")
	if m.statusMsg != "ciclo encerrado" {
		t.Fatalf("S on a closed cycle: %q", m.statusMsg)
	}
	m = p2Keys(t, m, "C")
	if !m.showInput || m.inputMode != "p2cycnew" {
		t.Fatalf("C: input %v %q", m.showInput, m.inputMode)
	}
	// the draft: the next number, the dates after the last dated cycle
	// (S4: 14 → 25 dez) with its length
	if m.inputValue != "S6 2026-12-26 2027-01-06" {
		t.Fatalf("C's draft: %q", m.inputValue)
	}
	m = p2Keys(t, m, "enter")
	if viewedName(v) != "S6" || len(v.cycles) != 6 || m.statusMsg != "ciclo criado: S6" {
		t.Fatalf("C: viewed %s, %d cycles, %q %q", viewedName(v), len(v.cycles), m.statusMsg, m.toastMsg)
	}
	if title, start, end := v.parseCycleLine("Sprint de férias 2027-01-11"); title != "Sprint de férias" || start != "2027-01-11" || end != "2027-01-22" {
		t.Fatalf("one date: %q %q %q", title, start, end)
	}
}

// TestP2CycleJumpsFromOtherViews: §6.2–§6.3 from the Quadro: g a, ]c and
// g42⏎ open Ciclo on the resulting cycle (the summary read first); a
// number nobody carries stays put with the notice; :ciclo by name, and a
// name that matches nothing opens the picker with it as the query.
func TestP2CycleJumpsFromOtherViews(t *testing.T) {
	m, _, _ := p2CycleBook(t)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	m = p2Keys(t, m, "g", "4", "2", "enter")
	if v.viewID() != projnav.ViewBoard || m.statusMsg != "ciclo 42 não existe (S1–S5)" {
		t.Fatalf("g42⏎: %s %q", v.viewID(), m.statusMsg)
	}
	m = p2Keys(t, m, "]", "c")
	if v.viewID() != projnav.ViewCycle || viewedName(v) != "S4" {
		t.Fatalf("]c from the Quadro: %s %s", v.viewID(), viewedName(v))
	}
	m = p2Keys(t, m, "1", "g", "a")
	if v.viewID() != projnav.ViewCycle || viewedName(v) != "S3" {
		t.Fatalf("g a: %s %s", v.viewID(), viewedName(v))
	}
	m = p2Keys(t, m, "g", "2", "enter")
	if viewedName(v) != "S2" {
		t.Fatalf("g2⏎: %s", viewedName(v))
	}
	mm, cmd := m.p2Command(v, "ciclo s1")
	m = p2Settle(t, mm.(Model), cmd)
	if viewedName(v) != "S1" {
		t.Fatalf(":ciclo s1: %s", viewedName(v))
	}
	mm, _ = m.p2Command(v, "ciclo login")
	m = mm.(Model)
	if m.popup == nil || m.popup.query != "login" || m.popup.items[m.popup.cur].value != "Ciclos/S2.md" {
		t.Fatalf(":ciclo login: %+v", m.popup)
	}
	// 9 1 c: the count jumps (no picker)
	m = p2Keys(t, m, "esc", "esc", "9", "1", "c")
	if m.popup != nil || m.statusMsg != "ciclo 91 não existe (S1–S5)" {
		t.Fatalf("91c: %q", m.statusMsg)
	}
}

// TestP2CyclePickerKeys: c opens the picker on the viewed cycle; a query
// narrows it (the haystack: goal, months, state in both languages); ⏎
// views the cycle.
func TestP2CyclePickerKeys(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 120)
	m = p2Keys(t, m, "c")
	p := m.popup
	if p == nil || p.items[p.cur].value != "Ciclos/S3.md" {
		t.Fatalf("c: %+v", p)
	}
	// the goal is in the haystack: "login" leaves S2 alone
	m = p2Keys(t, m, "/", "l", "o", "g", "i", "n")
	if got := p.items[p.cur].value; got != "Ciclos/S2.md" {
		t.Fatalf("query login: cursor %q", got)
	}
	for _, it := range p.items {
		if it.kind == "" && it.value != "Ciclos/S2.md" {
			t.Fatalf("query login kept %s", it.value)
		}
	}
	m = p2Keys(t, m, "enter")
	if m.popup != nil || viewedName(v) != "S2" {
		t.Fatalf("⏎: %s", viewedName(v))
	}
}

// TestP2CyclePointsPerProject: the ruler's points are the project's over
// every cycle of the book (cycle.summary {project}); the overview asks
// for "all".
func TestP2CyclePointsPerProject(t *testing.T) {
	m, f, _, v := p2CycleOpen(t, 120)
	_ = m
	s3 := v.cycles[2]
	if s3.Name() != "S3" || s3.Planned != 6 {
		t.Fatalf("App's S3: %+v", s3)
	}
	seen := false
	for _, c := range f.calls {
		if strings.HasPrefix(c, "cycle.summary ") && strings.Contains(c, `"project":"App"`) {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no cycle.summary {project: App}: %v", f.calls)
	}
	w := &p2View{projPath: "Visao.md", overview: true}
	if w.cycProject() != "all" {
		t.Fatalf("overview project %q", w.cycProject())
	}
	cs, err := readCycleSummary(w.opFnFor(t), "Outro")
	if err != nil || len(cs) != 5 || cs[2].Planned != 8 || cs[1].Planned != 0 {
		t.Fatalf("Outro's points: %v %+v", err, cs)
	}
}

// opFnFor is the fake's op as a p2Op.
func (v *p2View) opFnFor(t *testing.T) p2Op {
	return func(op string, args map[string]any) (any, string, error) {
		return Services.ProjectOp("", "", op, args)
	}
}

// TestP2CycleHistoryKeepsThePath: the pane's entry holds the viewed
// cycle's path (never its name); a restore views it again.
func TestP2CycleHistoryKeepsThePath(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 120)
	m = p2Keys(t, m, "]", "c")
	e := v.histEntry()
	if e.Cycle != "Ciclos/S4.md" || e.View != projnav.ViewCycle {
		t.Fatalf("entry %+v", e)
	}
	extra := v.histExtra()
	m = p2Keys(t, m, "[", "c", "[", "c")
	v.restore(extra)
	m = p2Settle(t, m, m.loadP2(v))
	if viewedName(v) != "S4" {
		t.Fatalf("restored %s", viewedName(v))
	}
	v.restore(strings.Replace(extra, "S4", "S99", 1))
	m = p2Settle(t, m, m.loadP2(v))
	if viewedName(v) != "S3" {
		t.Fatalf("a gone cycle restores the default: %s", viewedName(v))
	}
}

// TestP2CycleQuietParts: empty values never show (§1): a cycle without
// points, capacity or carried issues has no such parts in its header,
// and its picker row no bar and no goal.
func TestP2CycleQuietParts(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 120)
	m = p2Keys(t, m, "]", "c")
	head := stripAnsi(strings.Join(v.cycleHeader(80), "\n"))
	if head != " S4 · planejado" {
		t.Fatalf("S4's header: %q", head)
	}
	item := stripAnsi(cycleItem(v.cycles[3]).label)
	if strings.ContainsAny(item, "▰▱") || strings.TrimSpace(item) != "S4             14 dez → 25 dez" {
		t.Fatalf("S4's picker row: %q", item)
	}
	item = cycleItem(v.cycles[4]).label
	if strings.TrimSpace(item) != "S5" {
		t.Fatalf("S5's picker row: %q", item)
	}
	_ = m
}

// TestP2CycleTabOpensThePanel: Ciclo is an issue view (§4): Tab opens the
// panel on the cursor issue, docked inside the pane.
func TestP2CycleTabOpensThePanel(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 140)
	m = p2Keys(t, m, "l", "tab")
	if !v.panel.open || !v.panel.focus {
		t.Fatalf("Tab: panel %v focus %v", v.panel.open, v.panel.focus)
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "Tarefa 3") {
		t.Fatalf("the panel:\n%s", out)
	}
	m = p2Keys(t, m, "esc")
	_ = m
}

// TestP2Reports: h / l between the four charts (wrapping), t toggles the
// table, Tab refuses, / says the filter does not apply.
func TestP2Reports(t *testing.T) {
	m, _, _ := p2CycleBook(t)
	m.width = 120
	m = p2Open(t, m, "App")
	m = p2Keys(t, m, "6")
	v := m.ws.focus.p2
	if v.viewID() != projnav.ViewReports || v.report == nil || v.pstatus == nil || len(v.repRows) != 6 {
		t.Fatalf("Relatórios: report %v status %v rows %d", v.report != nil, v.pstatus != nil, len(v.repRows))
	}
	out := stripAnsi(m.View())
	for _, want := range []string{"Burndown · Velocidade · Fluxo · Contagens", "S3 · ativo · 0/6 pts entregues", "por pessoa: @ana 0/2"} {
		if !strings.Contains(out, want) {
			t.Errorf("burndown lacks %q:\n%s", want, out)
		}
	}
	m = p2Keys(t, m, "l")
	if out := stripAnsi(m.View()); v.chart != repVelocity || !strings.Contains(out, "média dos últimos 2: 2.5 pts") || !strings.Contains(out, "S2") {
		t.Fatalf("velocity:\n%s", out)
	}
	m = p2Keys(t, m, "t")
	if out := stripAnsi(m.View()); !v.table || !strings.Contains(out, "entregue") {
		t.Fatalf("velocity table:\n%s", out)
	}
	m = p2Keys(t, m, "l", "l")
	if out := stripAnsi(m.View()); v.chart != repCounts || !strings.Contains(out, "abertas") {
		t.Fatalf("counts:\n%s", out)
	}
	m = p2Keys(t, m, "l")
	if v.chart != repBurndown {
		t.Fatalf("l wraps: chart %d", v.chart)
	}
	m = p2Keys(t, m, "h")
	if v.chart != repCounts {
		t.Fatalf("h wraps: chart %d", v.chart)
	}
	m = p2Keys(t, m, "tab")
	if m.statusMsg != "sem issue aqui" || v.panel.open {
		t.Fatalf("Tab: %q", m.statusMsg)
	}
}

// --- goldens ------------------------------------------------------------------------

func TestP2CycleGoldens(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 120)
	golden(t, "p2-cycle-120x30", m.View())
	m = p2Keys(t, m, "l")
	withLang(t, i18n.En)
	golden(t, "p2-cycle-en-120x30", m.View())
	withLang(t, i18n.PtBR)
	m = p2Keys(t, m, "[", "c")
	golden(t, "p2-cycle-closed-120x30", m.View())
	m = p2Keys(t, m, "]", "c", "c")
	golden(t, "p2-cycle-picker-120x30", m.View())
	m = p2Keys(t, m, "esc", "X")
	golden(t, "p2-cycle-carry-120x30", m.View())
	m = p2Keys(t, m, "esc")
	m.width = 80
	golden(t, "p2-cycle-80x30", m.View())
	m.width = 52
	golden(t, "p2-cycle-52x30", m.View())
	m.width = 36
	golden(t, "p2-cycle-36x30", m.View())
	_ = v
}

func TestP2ReportsGoldens(t *testing.T) {
	m, _, _ := p2CycleBook(t)
	m.width = 120
	m = p2Open(t, m, "App")
	m = p2Keys(t, m, "6")
	golden(t, "p2-reports-burndown-120x30", m.View())
	m = p2Keys(t, m, "t")
	golden(t, "p2-reports-burndown-table-120x30", m.View())
	m = p2Keys(t, m, "t", "l")
	golden(t, "p2-reports-velocity-120x30", m.View())
	m = p2Keys(t, m, "l")
	golden(t, "p2-reports-flow-120x30", m.View())
	m = p2Keys(t, m, "l")
	golden(t, "p2-reports-counts-120x30", m.View())
	withLang(t, i18n.En)
	golden(t, "p2-reports-counts-en-120x30", m.View())
}

// TestP2CycleNextSkipsUndated: the carry target is a dated cycle after
// the viewed one's end (cycle.close {carry: next} refuses an undated
// one): S3 carries to S4; S4, followed only by the undated S5, has no
// next and its carry prompt offers the backlog.
func TestP2CycleNextSkipsUndated(t *testing.T) {
	m, _, _, v := p2CycleOpen(t, 120)
	if nx, ok := v.cycNext(); !ok || nx.Name() != "S4" {
		t.Fatalf("S3's next: %v %v", nx.Name(), ok)
	}
	m = p2Keys(t, m, "]", "c")
	if nx, ok := v.cycNext(); ok {
		t.Fatalf("S4's next is the undated %s", nx.Name())
	}
	m = p2Keys(t, m, "X")
	if m.popup == nil || m.popup.items[0].value != "" || m.popup.cur != 1 {
		t.Fatalf("S4's carry prompt: %+v", m.popup)
	}
}

// TestP2RefreshThrottle: feed events reload the project screens at most
// once per 2 s per book (§6.1.1): the first at once, the ones inside the
// gap folded into one trailing reload; another book starts its own gap.
func TestP2RefreshThrottle(t *testing.T) {
	m, f, _, _ := p2CycleOpen(t, 120)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	old := p2RefreshNow
	p2RefreshNow = func() time.Time { return now }
	t.Cleanup(func() { p2RefreshNow = old })
	summaries := func() int {
		n := 0
		for _, c := range f.calls {
			if strings.HasPrefix(c, "cycle.summary ") {
				n++
			}
		}
		return n
	}
	base := summaries()
	m = p2Settle(t, m, m.p2RefreshCmd(false, false, true))
	if summaries() != base+1 {
		t.Fatalf("the first event: %d reloads", summaries()-base)
	}
	now = now.Add(500 * time.Millisecond)
	for _, ev := range [][3]bool{{false, true, false}, {true, false, false}, {false, false, true}} {
		if cmd := m.p2RefreshCmd(ev[0], ev[1], ev[2]); (cmd == nil) != (ev != [3]bool{false, true, false}) {
			t.Fatalf("event %v inside the gap: cmd %v", ev, cmd != nil)
		}
	}
	if summaries() != base+1 || !m.p2ref.pending || !m.p2ref.notes || !m.p2ref.settings {
		t.Fatalf("inside the gap: %d reloads, %+v", summaries()-base, m.p2ref)
	}
	// a stale tick of another book does nothing; the book's own reloads once
	next, cmd := m.Update(p2RefreshMsg{book: "other"})
	if m = next.(Model); cmd != nil {
		t.Fatal("another book's tick reloaded")
	}
	now = now.Add(1500 * time.Millisecond)
	next, cmd = m.Update(p2RefreshMsg{book: m.p2ref.book})
	m = p2Settle(t, next.(Model), cmd)
	if summaries() != base+2 || m.p2ref.pending || m.p2ref.notes {
		t.Fatalf("the trailing reload: %d reloads, %+v", summaries()-base, m.p2ref)
	}
	// a book switch starts a fresh gap
	m.activeBookID = "outro"
	m = p2Settle(t, m, m.p2RefreshCmd(false, false, true))
	if summaries() != base+3 {
		t.Fatalf("another book waited for this one's gap")
	}
}
