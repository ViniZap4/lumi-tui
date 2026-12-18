package ui

// Ciclo (docs/SPEC-NAVEGACAO-PROJETOS.md §6, wave N3): the sprint ruler
// over two columns, Backlog │ the viewed cycle, with the cycle keys
// (`[c ]c [C ]C g a c g42⏎ C S X L H`), the cycle picker and the carry
// prompt of `X`.
//
// Points come from one batched read, cycle.summary {project} (registry
// 1.13.0, §6.1.1): every cycle of the book in ruler order with the
// project's planned and done points, so the ruler's heights are the
// project's over the book's whole timeline. The viewed cycle's burndown
// comes from cycle.report. Both go through Services.ProjectOp: the
// executor on a bound book (it hands the planner the caller's visible
// notes only, so restricted issues never count), the Go planners on a
// local one. Every read runs off the UI thread.

import (
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/projnav"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// p2Cycle is one cycle.summary row: a projnav.Cycle (it decodes as is)
// plus the counts the column header and the picker read.
type p2Cycle struct {
	projnav.Cycle
	Capacity   *float64 `json:"capacity,omitempty"`
	Issues     int      `json:"issues"`
	DoneIssues int      `json:"done_issues"`
	CarriedOut int      `json:"carried_out"`
}

// p2Report is cycle.report {cycle, project}: the viewed cycle in detail.
type p2Report struct {
	Cycle struct {
		Path   string `json:"path"`
		Status string `json:"status"`
	} `json:"cycle"`
	Points struct {
		Planned    float64 `json:"planned"`
		Done       float64 `json:"done"`
		Open       float64 `json:"open"`
		CarriedOut int     `json:"carried_out"`
	} `json:"points"`
	Issues struct {
		Total int `json:"total"`
		Done  int `json:"done"`
		Open  int `json:"open"`
	} `json:"issues"`
	Load     *float64 `json:"load"`
	Burndown []struct {
		Date      string   `json:"date"`
		Ideal     float64  `json:"ideal"`
		Remaining *float64 `json:"remaining"`
	} `json:"burndown"`
	ByAssignee []struct {
		Assignee *string `json:"assignee"`
		Planned  float64 `json:"planned"`
		Done     float64 `json:"done"`
	} `json:"by_assignee"`
}

// p2CycData is what a read brought of the cycles: the summary, the
// viewed cycle's report and, for Relatórios, project.status and the rows
// the flow chart counts.
type p2CycData struct {
	read    bool // the summary was read (cycles is the book's, maybe empty)
	cycles  []p2Cycle
	viewed  string
	report  *p2Report
	status  map[string]any
	repRows []p2Row
	err     error
}

// p2CycAct is a cycle move waiting for the summary (a key outside Ciclo
// before the cycles were ever read): step by n, the active cycle, a
// number or a name.
type p2CycAct struct {
	kind string // step | active | goto | name
	n    int
	name string
}

// cycProject is the `project` argument of the cycle reads: the project
// note, or "all" for the overview (§6.1.1).
func (v *p2View) cycProject() string {
	if v.overview || v.projPath == "" {
		return "all"
	}
	return strings.TrimSuffix(v.projPath, ".md")
}

// readCycleSummary reads every page of cycle.summary (≤ 1000 rows each,
// so a real book is one request); a stale cursor restarts once.
func readCycleSummary(op p2Op, project string) ([]p2Cycle, error) {
	var out []p2Cycle
	after, restarted := "", false
	for page := 0; page < 64; page++ {
		a := map[string]any{"project": project}
		if after != "" {
			a["after"] = after
		}
		res, _, err := op("cycle.summary", a)
		if err != nil {
			if after != "" && !restarted && strings.Contains(err.Error(), "cursor") {
				out, after, restarted = nil, "", true
				continue
			}
			return nil, err
		}
		var pg struct {
			Cycles []p2Cycle `json:"cycles"`
			More   bool      `json:"more"`
			Next   string    `json:"next"`
		}
		reJSONInto(res, &pg)
		out = append(out, pg.Cycles...)
		if !pg.More || pg.Next == "" {
			break
		}
		after = pg.Next
	}
	return out, nil
}

// readCycleReport is cycle.report of one cycle (nil when it cannot be read).
func readCycleReport(op p2Op, cycle, project string) *p2Report {
	if cycle == "" {
		return nil
	}
	res, _, err := op("cycle.report", map[string]any{"cycle": cycle, "project": project})
	if err != nil {
		return nil
	}
	var r p2Report
	if !reJSONInto(res, &r) {
		return nil
	}
	return &r
}

// readCycles is the cycle part of a read: the summary, the viewed cycle
// (the wanted one when it still exists, else the default, §6.2) and its
// report; for Relatórios also project.status and the rows of every issue.
func readCycles(op p2Op, project, wanted string, reports bool) p2CycData {
	d := p2CycData{}
	cs, err := readCycleSummary(op, project)
	if err != nil {
		d.err = err
		return d
	}
	d.read, d.cycles = true, cs
	d.viewed = viewedPath(cs, wanted)
	d.report = readCycleReport(op, d.viewed, project)
	if reports {
		if res, _, err := op("project.status", map[string]any{"project": project}); err == nil {
			reJSONInto(res, &d.status)
		}
		cursor := ""
		for page := 0; page < 8; page++ {
			a := map[string]any{"project": project, "query": "status:all", "limit": 1000}
			if cursor != "" {
				a["cursor"] = cursor
			}
			res, _, err := op("issue.list", a)
			if err != nil {
				break
			}
			rows, _, next := toP2Rows(res)
			d.repRows = append(d.repRows, rows...)
			if next == "" {
				break
			}
			cursor = next
		}
	}
	return d
}

// ordered is the summary as projnav cycles (already in ruler order).
func cycOrdered(cs []p2Cycle) []projnav.Cycle {
	out := make([]projnav.Cycle, len(cs))
	for i, c := range cs {
		out[i] = c.Cycle
	}
	return out
}

// viewedPath is the wanted cycle when the book still has it, else the
// default one (§6.2 DefaultIndex); "" without cycles.
func viewedPath(cs []p2Cycle, wanted string) string {
	for _, c := range cs {
		if c.Path == wanted && wanted != "" {
			return wanted
		}
	}
	if i := projnav.DefaultIndex(cycOrdered(cs)); i >= 0 {
		return cs[i].Path
	}
	return ""
}

// viewedIndex is the viewed cycle's place in the ruler (-1 none).
func (v *p2View) viewedIndex() int {
	for i, c := range v.cycles {
		if c.Path == v.cycle {
			return i
		}
	}
	return projnav.DefaultIndex(cycOrdered(v.cycles))
}

// viewedCycle is the viewed cycle's summary row.
func (v *p2View) viewedCycle() (p2Cycle, bool) {
	if i := v.viewedIndex(); i >= 0 && i < len(v.cycles) {
		return v.cycles[i], true
	}
	return p2Cycle{}, false
}

// applyCyc keeps what a read brought of the cycles.
func (v *p2View) applyCyc(d p2CycData) {
	if !d.read {
		if d.err != nil {
			v.cycErr = d.err.Error()
		}
		return
	}
	v.cycErr = ""
	v.cycles, v.cycLoaded = d.cycles, true
	if d.viewed != "" || len(d.cycles) == 0 {
		v.cycle = d.viewed
	}
	if d.report != nil || v.report == nil || v.report.Cycle.Path != v.cycle {
		v.report = d.report
	}
	if d.status != nil {
		v.pstatus = d.status
	}
	if d.repRows != nil {
		v.repRows = d.repRows
	}
}

// loadP2Cycles reads the summary only (a cycle key outside Ciclo before
// the cycles were ever read); the pending move runs when it lands.
func (m *Model) loadP2Cycles(v *p2View) tea.Cmd {
	if v == nil || Services.ProjectOp == nil {
		return nil
	}
	v.cgen++
	gen, op, project := v.cgen, v.opFn(), v.cycProject()
	return func() tea.Msg {
		d := p2CycData{}
		cs, err := readCycleSummary(op, project)
		d.read, d.cycles, d.err = err == nil, cs, err
		return p2LoadedMsg{v: v, gen: gen, kind: "cycles", cyc: d}
	}
}

// loadP2Report reads the viewed cycle's report (a step in Ciclo or
// Relatórios: the columns and the ruler re-render at once from what the
// screen holds; only the burndown waits for this).
func (m *Model) loadP2Report(v *p2View) tea.Cmd {
	if v == nil || Services.ProjectOp == nil || v.cycle == "" {
		return nil
	}
	v.rgen++
	gen, op, project, cycle := v.rgen, v.opFn(), v.cycProject(), v.cycle
	return func() tea.Msg {
		return p2LoadedMsg{v: v, gen: gen, kind: "report", cyc: p2CycData{viewed: cycle, report: readCycleReport(op, cycle, project)}}
	}
}

// onP2Partial applies a summary-only or report-only read.
func (m Model) onP2Partial(msg p2LoadedMsg) (tea.Model, tea.Cmd) {
	v := msg.v
	switch msg.kind {
	case "report":
		if msg.gen != v.rgen || msg.cyc.viewed != v.cycle {
			return m, nil
		}
		v.report = msg.cyc.report
		return m, nil
	case "carry":
		if msg.cyc.viewed == v.cycle && v.tab == p2TabCycle {
			m.p2CycleClosePrompt(v, msg.cyc.report)
		}
		return m, nil
	case "cycles":
		if msg.gen != v.cgen {
			return m, nil
		}
		v.applyCyc(msg.cyc)
		if a := v.cycPending; a != nil {
			v.cycPending = nil
			if msg.cyc.err != nil {
				return m, m.showToast(msg.cyc.err.Error(), ToastError, 4*time.Second)
			}
			return m.p2CycleAct(v, *a)
		}
	}
	return m, nil
}

// p2RefreshEvery is the shortest gap between two reloads of the project
// screens on feed events (SPEC-NAVEGACAO-PROJETOS §6.1.1: a refresh
// re-reads the summary, the report, the issue pages and the details).
var p2RefreshEvery = 2 * time.Second

// p2RefreshNow is the throttle's clock (tests move it).
var p2RefreshNow = time.Now

// p2Refresh is the per-book throttle: what the events since the last
// reload asked for, and whether a trailing reload is scheduled.
type p2Refresh struct {
	book                     string
	last                     time.Time
	pending                  bool
	settings, notes, folders bool
}

// p2RefreshMsg is the trailing reload of a book's project screens.
type p2RefreshMsg struct{ book string }

// p2RefreshCmd reloads the project screens for a feed event: at once
// when the last reload is 2 s old, else once when the 2 s are up, with
// every event of the gap folded in (settings: the property sources;
// notes: every screen; folders: Ciclo and Relatórios, whose points
// follow the caller's access).
func (m *Model) p2RefreshCmd(settings, notes, folders bool) tea.Cmd {
	r := &m.p2ref
	if r.book != m.activeBookID {
		*r = p2Refresh{book: m.activeBookID}
	}
	r.settings, r.notes, r.folders = r.settings || settings, r.notes || notes, r.folders || folders
	if r.pending {
		return nil
	}
	if wait := r.last.Add(p2RefreshEvery).Sub(p2RefreshNow()); wait > 0 {
		r.pending = true
		book := r.book
		return tea.Tick(wait, func(time.Time) tea.Msg { return p2RefreshMsg{book: book} })
	}
	return m.p2RefreshFire()
}

// p2RefreshFire runs the reload the events asked for and restarts the gap.
func (m *Model) p2RefreshFire() tea.Cmd {
	r := &m.p2ref
	settings, notes, folders := r.settings, r.notes, r.folders
	r.last, r.pending, r.settings, r.notes, r.folders = p2RefreshNow(), false, false, false, false
	if settings || notes {
		return m.staleP2Props(settings, notes) // every screen, Ciclo included
	}
	if folders {
		return m.reloadP2Cycles()
	}
	return nil
}

// reloadP2Cycles reads Ciclo and Relatórios again after a folder rule
// changed (vault.updated {folders}): the points are the caller's visible
// issues only (§6.1.1), so a change of access changes them. Settings and
// mirror changes reload every project screen already (staleP2Props).
func (m *Model) reloadP2Cycles() tea.Cmd {
	if m.ws == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, p := range m.ws.leaves() {
		if v := p.p2; v != nil && v.gen > 0 && (v.tab == p2TabCycle || v.tab == p2TabReports) {
			cmds = append(cmds, m.loadP2(v))
		}
	}
	return tea.Batch(cmds...)
}

// --- the two columns ------------------------------------------------------------------

// cycleCols are the rows of the two columns (indexes into v.rows):
// Backlog, the open issues with no cycle in rank order; the viewed cycle,
// the issues whose `cycle` is it.
func (v *p2View) cycleCols() (back, cyc []int) {
	if len(v.cycles) == 0 {
		return nil, nil // the empty state: no columns (§6)
	}
	for i, r := range v.rows {
		if r.Ghost {
			continue
		}
		switch {
		case r.Cycle == "" && r.Category != "done" && r.Category != "canceled":
			back = append(back, i)
		case v.cycle != "" && r.Cycle == v.cycle:
			cyc = append(cyc, i)
		}
	}
	return back, cyc
}

// cycleCol is the column ccol's rows.
func (v *p2View) cycleCol(c int) []int {
	back, cyc := v.cycleCols()
	if c == 1 {
		return cyc
	}
	return back
}

// carriedOut are the issues `cycle.close` carried out of the viewed
// cycle (its `carried` holds it; they no longer link it), from the files
// the screen read. They draw quietly under the cycle's own issues: they
// are the rest of its plan (SPEC-PROJECTS-V2 §3.3).
func (v *p2View) carriedOut() []p2Row {
	if v.cycle == "" {
		return nil
	}
	want := strings.TrimSuffix(v.cycle, ".md")
	var out []p2Row
	for _, r := range v.rows {
		if r.Ghost || r.Cycle == v.cycle {
			continue
		}
		d := v.details[r.Path]
		if d == nil || d.meta == nil {
			continue
		}
		for _, e := range propStrings(d.meta["carried"]) {
			e = strings.TrimSuffix(strings.Trim(strings.TrimSpace(e), "[]"), ".md")
			if e == want || (!strings.Contains(e, "/") && e == projnav.Stem(v.cycle)) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// colOf is the column holding path (-1 none) and its place there.
func (v *p2View) colOf(path string) (col, idx int) {
	back, cyc := v.cycleCols()
	for c, rows := range [][]int{back, cyc} {
		for k, i := range rows {
			if v.rows[i].Path == path {
				return c, k
			}
		}
	}
	return -1, 0
}

// cycFix keeps the Ciclo cursor on an issue of its column: the person's
// cursor issue where a column shows it, else the cursor so far, else the
// column's first issue; an empty column keeps the cursor (none).
func (v *p2View) cycFix() {
	if v.shared != "" {
		if c, _ := v.colOf(v.shared); c >= 0 {
			v.ccol, v.focus = c, v.shared
			return
		}
	}
	if c, _ := v.colOf(v.focus); c >= 0 {
		v.ccol = c
		return
	}
	if col := v.cycleCol(v.ccol); len(col) > 0 {
		v.focus = v.rows[col[0]].Path
		return
	}
	v.focus = ""
}

// cycMove is j / k (and the half pages) inside the column.
func (v *p2View) cycMove(n int) {
	col := v.cycleCol(v.ccol)
	if len(col) == 0 {
		return
	}
	_, k := v.colOf(v.focus)
	if c, _ := v.colOf(v.focus); c != v.ccol {
		k = 0
		n = 0
	}
	v.focus = v.rows[col[clamp(k+n, 0, len(col)-1)]].Path
}

// cycCross is h / l: the other column, the cursor on the same row index
// (clamped); the outer edges refuse.
func (m *Model) cycCross(v *p2View, d int) {
	to := v.ccol + d
	if to < 0 || to > 1 {
		m.p2Refuse(v, i18n.T(map[bool]i18n.Key{true: i18n.PnavFirstColumn, false: i18n.PnavLastColumn}[d < 0]))
		return
	}
	_, k := v.colOf(v.focus)
	v.ccol = to
	if col := v.cycleCol(to); len(col) > 0 {
		v.focus = v.rows[col[clamp(k, 0, len(col)-1)]].Path
	} else {
		v.focus = ""
	}
}

// cycSelection is what L / H act on: the visual range in the column, or
// the cursor issue.
func (v *p2View) cycSelection() []p2Row {
	col := v.cycleCol(v.ccol)
	if v.visual {
		a, b := -1, -1
		for k, i := range col {
			if v.rows[i].Path == v.vAnchor {
				a = k
			}
			if v.rows[i].Path == v.focus {
				b = k
			}
		}
		if a >= 0 && b >= 0 {
			if a > b {
				a, b = b, a
			}
			var out []p2Row
			for _, i := range col[a : b+1] {
				out = append(out, v.rows[i])
			}
			return out
		}
	}
	if c, k := v.colOf(v.focus); c >= 0 {
		return []p2Row{v.rows[v.cycleCol(c)[k]]}
	}
	return nil
}

// --- keys ------------------------------------------------------------------------------

// p2CycleKey is a key of the Ciclo body (§6.2, §3.2); counted: a count
// came before it (`91c` jumps instead of opening the picker).
func (m Model) p2CycleKey(v *p2View, key string, n int, counted bool) (Model, tea.Cmd, bool) {
	switch key {
	case "j", "down":
		v.cycMove(n)
	case "k", "up":
		v.cycMove(-n)
	case "G":
		v.cycMove(1 << 20)
	case "ctrl+d":
		v.cycMove(max(1, m.contentHeight()/2))
	case "ctrl+u":
		v.cycMove(-max(1, m.contentHeight()/2))
	case "h", "left":
		m.cycCross(v, -1)
	case "l", "right":
		m.cycCross(v, 1)
	case "c":
		if counted {
			mm, cmd := m.p2CycleAct(v, p2CycAct{kind: "goto", n: n})
			return mm, cmd, true
		}
		m.p2CyclePicker(v, "")
	case "C":
		m.showInput, m.inputMode, m.inputValue = true, "p2cycnew", v.cycleDraft()
	case "S":
		mm, cmd := m.p2CycleStart(v)
		return mm, cmd, true
	case "X":
		mm, cmd := m.p2CycleCloseAsk(v)
		return mm, cmd, true
	case "L", ">", "H", "<":
		mm, cmd := m.p2CyclePlan(v, key == "L" || key == ">")
		return mm, cmd, true
	case "J", "K":
		mm, cmd := m.p2CycleReorder(v, map[bool]int{true: 1, false: -1}[key == "J"])
		return mm, cmd, true
	case "x":
		mm, cmd := m.p2Advance(v)
		return mm, cmd, true
	case "m":
		mm, cmd := m.p2StatusPick(v)
		return mm, cmd, true
	case "t":
		mm, cmd := m.p2TypePick(v)
		return mm, cmd, true
	case "p":
		return m.p2Prompt(v, "projects", "projects"), nil, true
	case "r":
		return m.p2Prompt(v, "release", "release"), nil, true
	case "e":
		if r, ok := v.cur(); ok {
			m.showInput, m.inputMode, m.inputValue = true, "p2edit", r.Title
		}
	case "a", "A":
		child := key == "A"
		if child {
			if _, ok := v.cur(); !ok {
				return m, nil, true
			}
		}
		m.showInput, m.inputMode, m.inputValue = true, map[bool]string{false: "p2add", true: "p2addchild"}[child], ""
	case "d", "y", "s":
		v.prefix = key
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "p2filter", v.query
	case "enter", "o":
		mm, cmd := m.p2Open(v, key == "o")
		return mm, cmd, true
	case "tab", "shift+tab":
		if _, ok := v.cur(); !ok {
			m.p2Refuse(v, i18n.T(i18n.PnavNoIssueHere))
			return m, nil, true
		}
		mm, cmd := m.p2PanelToggle(v)
		return mm, cmd, true
	case "V":
		v.visual = !v.visual
		v.vAnchor = v.focus
	case "u":
		mm, cmd := m.p2Undo(v, false)
		return mm, cmd, true
	case "ctrl+r":
		mm, cmd := m.p2Undo(v, true)
		return mm, cmd, true
	case "f", "F":
		if len(v.hintTargets()) == 0 {
			m.statusMsg = i18n.T(i18n.ProjNothingToOpen)
			return m, nil, true
		}
		v.hints.start(key == "F")
	default:
		return m, nil, false
	}
	return m, nil, true
}

// p2CycleAct moves the viewed cycle (§6.2, §6.3): from another view it
// opens Ciclo on the resulting cycle; a jump to a cycle that does not
// exist stays where it is with the notice; a step past an end refuses.
// Before the cycles were ever read it reads them first.
func (m Model) p2CycleAct(v *p2View, a p2CycAct) (Model, tea.Cmd) {
	if !v.cycLoaded {
		v.cycPending = &a
		return m, m.loadP2Cycles(v)
	}
	ordered := cycOrdered(v.cycles)
	if len(ordered) == 0 && a.kind != "name" {
		m.p2Refuse(v, i18n.T(i18n.PnavCycNone))
		return m, nil
	}
	vi := v.viewedIndex()
	to := -1
	switch a.kind {
	case "step":
		var edge string
		to, edge = projnav.StepCycle(len(ordered), vi, a.n)
		switch edge {
		case "first":
			m.p2Refuse(v, i18n.T(i18n.PnavCycFirst))
			return m, nil
		case "last":
			m.p2Refuse(v, i18n.T(i18n.PnavCycLast))
			return m, nil
		}
	case "active":
		to = projnav.DefaultIndex(ordered)
	case "goto":
		i, nf := projnav.ResolveNumber(ordered, a.n)
		if nf != nil {
			m.p2Refuse(v, cycNotFound(a.n, nf))
			return m, nil
		}
		to = i
	case "name":
		i, ok := projnav.ResolveName(ordered, a.name)
		if !ok {
			mm, cmd := m.p2ShowCycle(v, "")
			mm.p2CyclePicker(v, a.name)
			return mm, cmd
		}
		to = i
	}
	if to < 0 || to >= len(ordered) {
		return m, nil
	}
	return m.p2ShowCycle(v, ordered[to].Path)
}

// cycNotFound is the refused jump's notice (projnav.Notice's shape, the
// copy from the catalog).
func cycNotFound(n int, nf *projnav.NotFound) string {
	if nf.First == "" {
		return i18n.T(i18n.PnavCycNone)
	}
	rng := nf.First + "–" + nf.Last
	if nf.First == nf.Last {
		rng = nf.First
	}
	return i18n.T(i18n.PnavCycMissing, n, rng)
}

// p2ShowCycle views a cycle ("" keeps the viewed one) in Ciclo: from
// another view it switches there (one read); in Ciclo the columns and
// the ruler re-render at once, the cursor stays in its column on the
// same row index (clamped), and only the report is read again.
func (m Model) p2ShowCycle(v *p2View, path string) (Model, tea.Cmd) {
	if path != "" {
		v.cycle = path
	}
	if v.tab != p2TabCycle {
		return m.p2SetView(v, projnav.ViewCycle)
	}
	_, k := v.colOf(v.focus)
	if col := v.cycleCol(v.ccol); len(col) > 0 {
		v.focus = v.rows[col[clamp(k, 0, len(col)-1)]].Path
	} else {
		v.focus = ""
	}
	if v.report != nil && v.report.Cycle.Path != v.cycle {
		v.report = nil
	}
	return m, m.loadP2Report(v)
}

// p2CycleStart is S (§6.2.1): cycle.set {status: active} on the viewed
// cycle. It closes no other cycle; an active one says so and a closed
// one refuses.
func (m Model) p2CycleStart(v *p2View) (Model, tea.Cmd) {
	c, ok := v.viewedCycle()
	if !ok {
		m.p2Refuse(v, i18n.T(i18n.PnavCycNone))
		return m, nil
	}
	switch c.State() {
	case "active":
		m.statusMsg = i18n.T(i18n.PnavCycIsActive)
		return m, nil
	case "closed":
		m.p2Refuse(v, i18n.T(i18n.PnavCycIsClosed))
		return m, nil
	}
	note := i18n.T(i18n.PnavCycStarted, c.Name())
	if i := projnav.ActiveIndex(cycOrdered(v.cycles)); i >= 0 {
		note = i18n.T(i18n.PnavCycStillActive, v.cycles[i].Name())
	}
	path := c.Path
	return m.p2Write(v, note, "", func(do p2Op) (string, error) {
		_, cs, err := do("cycle.set", map[string]any{"cycle": path, "field": "status", "value": "active"})
		return cs, err
	})
}

// cycNext is the cycle a close carries to, as the planner picks it: the
// first not-closed cycle after the viewed one in ruler order whose start
// is after its end (any later one when the viewed cycle has no end).
func (v *p2View) cycNext() (p2Cycle, bool) {
	vi := v.viewedIndex()
	if vi < 0 {
		return p2Cycle{}, false
	}
	cur := v.cycles[vi]
	for _, c := range v.cycles[vi+1:] {
		// a dated cycle after this one's end: cycle.close {carry: next}
		// refuses an undated one
		if c.State() != "closed" && c.Start != "" && (cur.End == "" || c.Start > cur.End) {
			return c, true
		}
	}
	return p2Cycle{}, false
}

// p2CycleCloseAsk is X (§6.2.1): a closed cycle refuses; otherwise the
// cycle's open issues are counted over the whole book (cycle.report
// {project: "all"}: cycle.close carries every open issue of the cycle
// the caller can see, not only this project's) and the carry prompt opens.
func (m Model) p2CycleCloseAsk(v *p2View) (Model, tea.Cmd) {
	c, ok := v.viewedCycle()
	if !ok {
		m.p2Refuse(v, i18n.T(i18n.PnavCycNone))
		return m, nil
	}
	if c.State() == "closed" {
		m.p2Refuse(v, i18n.T(i18n.PnavCycIsClosed))
		return m, nil
	}
	op, path := v.opFn(), c.Path
	return m, func() tea.Msg {
		return p2LoadedMsg{v: v, kind: "carry", cyc: p2CycData{viewed: path, report: readCycleReport(op, path, "all")}}
	}
}

// p2CycleClosePrompt is the carry prompt, two rows in the picker
// context: carry the open issues to the next cycle (the default; disabled
// without one) or return them to the backlog. r is the book-wide report
// (nil: the project's counts stand in).
func (m *Model) p2CycleClosePrompt(v *p2View, r *p2Report) {
	c, ok := v.viewedCycle()
	if !ok || c.State() == "closed" {
		return
	}
	open := c.Issues - c.DoneIssues
	if r != nil && r.Cycle.Path == c.Path {
		open = r.Issues.Open // the caller's visible open issues
	}
	open = max(0, open)
	pop := &popup{title: i18n.T(i18n.PnavCycCloseTitle, c.Name()), picker: true, foot: i18n.T(i18n.CorePopupFoot)}
	if nx, ok := v.cycNext(); ok {
		pop.items = append(pop.items, popItem{label: i18n.N(i18n.PnavCycCarryNext, open, open, nx.Name()), value: "next"})
	} else {
		pop.items = append(pop.items, popItem{label: i18n.T(i18n.PnavCycCarryNoNext), value: ""})
		pop.cur = 1
	}
	pop.items = append(pop.items, popItem{label: i18n.N(i18n.PnavCycCarryBacklog, open, open), value: "backlog"})
	path, name := c.Path, c.Name()
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		if it.value == "" {
			m.p2Refuse(p, i18n.T(i18n.PnavCycCarryNoNext))
			return m, nil
		}
		return m.p2CycleClose(p, path, name, it.value)
	}
	m.openPopup(pop)
}

// p2CycleClose runs cycle.close {cycle, carry}, following `next` past 500
// issues; the changesets are one undo (newest first).
func (m Model) p2CycleClose(v *p2View, path, name, carry string) (Model, tea.Cmd) {
	do := v.opFn()
	return m, func() tea.Msg {
		var ids []string
		carried, after := 0, ""
		for i := 0; i < 64; i++ {
			a := map[string]any{"cycle": path, "carry": carry}
			if after != "" {
				a["after"] = after
			}
			res, cs, err := do("cycle.close", a)
			if err != nil {
				return p2DoneMsg{v: v, changeset: joinCS(ids), err: err}
			}
			ids = append(ids, cs)
			var r struct {
				Carried int    `json:"carried"`
				Next    string `json:"next"`
			}
			reJSONInto(res, &r)
			carried += r.Carried
			if r.Next == "" {
				break
			}
			after = r.Next
		}
		return p2DoneMsg{v: v, changeset: joinCS(ids), note: i18n.N(i18n.PnavCycClosedDone, carried, name, carried)}
	}
}

// p2CyclePlan is L / > (in) and H / < (out), §6.2.1: one cycle.plan of
// the cursor issue or the visual selection, one changeset. The edges
// refuse here before any request: L on an issue already in the viewed
// cycle, L into a closed cycle, H on an issue with no cycle.
func (m Model) p2CyclePlan(v *p2View, in bool) (Model, tea.Cmd) {
	c, ok := v.viewedCycle()
	if !ok {
		m.p2Refuse(v, i18n.T(i18n.PnavCycNone))
		return m, nil
	}
	rows := v.cycSelection()
	if len(rows) == 0 {
		return m, nil
	}
	var keys []any
	for _, r := range rows {
		switch {
		case in && r.Cycle == c.Path:
			continue
		case !in && r.Cycle != c.Path:
			continue
		}
		keys = append(keys, r.ref())
	}
	switch {
	case in && c.State() == "closed":
		m.p2Refuse(v, i18n.T(i18n.PnavCycIsClosed))
		return m, nil
	case in && len(keys) == 0:
		m.p2Refuse(v, i18n.T(i18n.PnavCycInCycle))
		return m, nil
	case !in && len(keys) == 0:
		m.p2Refuse(v, i18n.T(i18n.PnavCycInBacklog))
		return m, nil
	}
	mode, note := "add", i18n.T(i18n.PnavCycPlannedIn, c.Name())
	if !in {
		mode, note = "remove", i18n.T(i18n.PnavCycReturned)
	}
	v.visual = false
	path, focus := c.Path, v.focus
	return m.p2Write(v, note, focus, func(do p2Op) (string, error) {
		_, cs, err := do("cycle.plan", map[string]any{"cycle": path, "issues": keys, "mode": mode})
		return cs, err
	})
}

// p2CycleReorder is J / K in Ciclo: one place down / up among the
// column's neighbours (issue.move before / after; the rank is the
// book's, so the Backlog order is the rank order).
func (m Model) p2CycleReorder(v *p2View, d int) (Model, tea.Cmd) {
	c, k := v.colOf(v.focus)
	if c < 0 {
		return m, nil
	}
	col := v.cycleCol(c)
	if k+d < 0 || k+d >= len(col) {
		return m, nil
	}
	r, other := v.rows[col[k]], v.rows[col[k+d]]
	arg := map[bool]string{true: "after", false: "before"}[d > 0]
	return m.p2Write(v, "", r.Path, func(do p2Op) (string, error) {
		_, cs, err := do("issue.move", map[string]any{"issue": r.ref(), arg: other.ref()})
		return cs, err
	})
}

// cycleDraft is C's prefilled line: the next name (the last cycle's
// number plus one, "S6" after "S5") and the dates after the last dated
// cycle with its length (else from today, two weeks).
func (v *p2View) cycleDraft() string {
	name, start, days := "", parseDay(opsToday()), 13
	for i := len(v.cycles) - 1; i >= 0; i-- {
		c := v.cycles[i]
		if name == "" {
			if n, ok := projnav.Number(c.Name()); ok {
				name = strings.TrimSuffix(c.Name(), strconv.Itoa(n)) + strconv.Itoa(n+1)
			}
		}
		if s, e := parseDay(c.Start), parseDay(c.End); !s.IsZero() && !e.IsZero() && !e.Before(s) {
			days = int(e.Sub(s).Hours()/24 + 0.5)
			if next := e.AddDate(0, 0, 1); next.After(start) {
				start = next
			}
			break
		}
	}
	if start.IsZero() {
		return name
	}
	return strings.TrimSpace(name + " " + start.Format("2006-01-02") + " " + start.AddDate(0, 0, days).Format("2006-01-02"))
}

// parseCycleLine splits C's line into the title and its trailing dates
// (start, end; the draft's when absent, an end from the draft's length).
func (v *p2View) parseCycleLine(line string) (title, start, end string) {
	words := strings.Fields(line)
	var dates []string
	for len(words) > 1 && len(dates) < 2 && !parseDay(words[len(words)-1]).IsZero() {
		dates = append([]string{words[len(words)-1]}, dates...)
		words = words[:len(words)-1]
	}
	title = strings.Join(words, " ")
	d := strings.Fields(v.cycleDraft())
	if len(d) >= 2 {
		start, end = d[len(d)-2], d[len(d)-1]
	}
	switch len(dates) {
	case 2:
		start, end = dates[0], dates[1]
	case 1:
		s, ds, de := parseDay(dates[0]), parseDay(start), parseDay(end)
		start, end = dates[0], s.AddDate(0, 0, 13).Format("2006-01-02")
		if !ds.IsZero() && !de.IsZero() {
			end = s.Add(de.Sub(ds)).Format("2006-01-02")
		}
	}
	return title, start, end
}

// p2CycleCreate is C's prompt: cycle.create {title, start, end}; the new
// cycle is viewed once the screen reloads.
func (m Model) p2CycleCreate(v *p2View, line string) (Model, tea.Cmd) {
	title, start, end := v.parseCycleLine(line)
	if title == "" {
		return m, nil
	}
	do := v.opFn()
	return m, func() tea.Msg {
		res, cs, err := do("cycle.create", map[string]any{"title": title, "start": start, "end": end})
		var r struct {
			Path string `json:"path"`
		}
		reJSONInto(res, &r)
		return p2DoneMsg{v: v, changeset: cs, err: err, note: i18n.T(i18n.PnavCycCreated, title), cycle: r.Path}
	}
}
