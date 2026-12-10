package ui

// The flow Quadro (docs/SPEC-QUADRO-VIVO.md §2–§4, §12): columns are the
// registry's steps, a step stacks its stages top to bottom, and the board
// keys follow the transitions. Everything flow-shaped (columns, arrows,
// H/L/J/K resolution, the reopen fallback, the picker order) comes from
// the shared go/ops planners; this file only maps it onto the screen.

import (
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// p2Stage is one stage of a step: an issue status (or "Outros").
type p2Stage struct {
	id, name, cat, tone, icon string
	rows                      []int
}

// p2Stop is one cursor stop of a column: a card, or an empty stage
// (row -1), which is still a focus and a target (§3).
type p2Stop struct {
	row   int
	stage string
}

// stops are the column's cursor stops, top to bottom through its stages.
func (c p2Col) stops() []p2Stop {
	var out []p2Stop
	for _, s := range c.stages {
		if len(s.rows) == 0 {
			out = append(out, p2Stop{row: -1, stage: s.id})
			continue
		}
		for _, r := range s.rows {
			out = append(out, p2Stop{row: r, stage: s.id})
		}
	}
	return out
}

// p2OthersID names the "Outros" stage (unknown statuses, outside the flow).
const p2OthersID = "\x00others"

// statusOf is the registry entry of id.
func (v *p2View) statusOf(id string) (ops.IssueStatus, bool) {
	for _, s := range v.statuses {
		if s.ID == id {
			return s, true
		}
	}
	return ops.IssueStatus{}, false
}

// stageTone is a stage's tone: its registry tone, else the category
// default (§2.3: backlog/todo muted, active accent, done success).
func stageTone(s ops.IssueStatus) string {
	if s.Tone != "" && !strings.HasPrefix(s.Tone, "#") {
		return s.Tone
	}
	switch s.Category {
	case "active":
		return "accent"
	case "done":
		return "success"
	}
	return "muted"
}

// boardCols lays the rows out by step (FlowColumns): canceled is never a
// column; unknown statuses go to "Outros" after the last step.
func (v *p2View) boardCols(rows []p2Row) []p2Col {
	byStatus := map[string][]int{}
	for i, r := range rows {
		byStatus[r.Status] = append(byStatus[r.Status], i)
	}
	var cols []p2Col
	for _, step := range ops.FlowColumns(v.statuses) {
		var c p2Col
		for _, id := range step {
			s, _ := v.statusOf(id)
			st := p2Stage{id: id, name: s.Name, cat: s.Category, tone: stageTone(s), icon: s.Icon, rows: byStatus[id]}
			delete(byStatus, id)
			c.stages = append(c.stages, st)
			c.rows = append(c.rows, st.rows...)
		}
		if len(c.stages) > 0 {
			c.id, c.name = c.stages[0].id, c.stages[0].name
		}
		cols = append(cols, c)
	}
	var other []int
	for i, r := range rows {
		if _, ok := byStatus[r.Status]; !ok {
			continue
		}
		if s, ok := v.statusOf(r.Status); ok && s.Category == "canceled" {
			continue
		}
		if r.Category == "canceled" {
			continue
		}
		other = append(other, i)
	}
	if len(other) > 0 {
		name := i18n.T(i18n.P2Others)
		cols = append(cols, p2Col{id: p2OthersID, name: name, rows: other,
			stages: []p2Stage{{id: p2OthersID, name: name, cat: "todo", tone: "muted", rows: other}}})
	}
	return cols
}

// boardPos is the cursor's column and stop index (-1 when nowhere).
func (v *p2View) boardPos(l p2Layout) (col, stop int) {
	rows := v.shown()
	for c, cl := range l.cols {
		for k, s := range cl.stops() {
			if v.slot != "" {
				if s.row < 0 && s.stage == v.slot {
					return c, k
				}
				continue
			}
			if s.row >= 0 && rows[s.row].Path == v.focus {
				return c, k
			}
		}
	}
	return -1, 0
}

// setStop puts the cursor on a stop.
func (v *p2View) setStop(s p2Stop) {
	if s.row < 0 {
		v.slot = s.stage
		return
	}
	v.slot = ""
	v.focus = v.shown()[s.row].Path
}

// stopKey is what the per-column memory keeps for a stop.
func (v *p2View) stopKey(s p2Stop) string {
	if s.row < 0 {
		return "slot:" + s.stage
	}
	return v.shown()[s.row].Path
}

// boardMove is j / k on the board: through the step's stacked stages, an
// empty stage being one stop.
func (v *p2View) boardMove(n int) {
	l := v.layout()
	c, k := v.boardPos(l)
	if c < 0 {
		v.boardFirst(l)
		return
	}
	st := l.cols[c].stops()
	v.setStop(st[clamp(k+n, 0, len(st)-1)])
}

// boardFirst focuses the first card of the board (else the first stop).
func (v *p2View) boardFirst(l p2Layout) {
	for _, c := range l.cols {
		for _, s := range c.stops() {
			if s.row >= 0 {
				v.setStop(s)
				return
			}
		}
	}
	if len(l.cols) > 0 {
		if st := l.cols[0].stops(); len(st) > 0 {
			v.setStop(st[0])
		}
	}
}

// boardEnd is gg / G: the first / last stop of the whole step.
func (v *p2View) boardEnd(last bool) {
	l := v.layout()
	c, _ := v.boardPos(l)
	if c < 0 {
		return
	}
	st := l.cols[c].stops()
	if last {
		v.setStop(st[len(st)-1])
	} else {
		v.setStop(st[0])
	}
}

// boardCol is h / l: one step left / right. Each column remembers the
// stop last focused there by card id (§12): returning focuses it when it
// is still there, else the first stage with a card, its first card,
// else the column's first (empty) stage.
func (v *p2View) boardCol(d int) {
	l := v.layout()
	c, k := v.boardPos(l)
	if c < 0 {
		v.boardFirst(l)
		return
	}
	to := c + d
	if to < 0 || to >= len(l.cols) {
		return
	}
	if v.colMem == nil {
		v.colMem = map[string]string{}
	}
	v.colMem[l.cols[c].id] = v.stopKey(l.cols[c].stops()[k])
	st := l.cols[to].stops()
	if mem := v.colMem[l.cols[to].id]; mem != "" {
		for _, s := range st {
			if v.stopKey(s) == mem {
				v.setStop(s)
				return
			}
		}
	}
	for _, s := range st {
		if s.row >= 0 {
			v.setStop(s)
			return
		}
	}
	v.setStop(st[0])
}

// --- moves (§4) ----------------------------------------------------------------------

// p2Pending is a move waiting for the inline confirm (flow_policy confirm).
type p2Pending struct {
	row  p2Row
	to   string
	note string
}

// statusName is a status's display name (the raw id when unknown).
func (v *p2View) statusName(id string) string {
	if s, ok := v.statusOf(id); ok && s.Name != "" {
		return s.Name
	}
	return id
}

// canonStatus maps a row's status to the registry id ("" when unknown).
func (v *p2View) canonStatus(r p2Row) string {
	if _, ok := v.statusOf(r.Status); ok {
		return r.Status
	}
	return ""
}

// p2FlowKey is H / L / J / K on the board: FlowResolve on the focused
// card, then the move, the picker, the confirm or a notice.
func (m Model) p2FlowKey(v *p2View, key string, n int) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	if (key == "J" || key == "K") && !v.atStageEdge(r, key == "J") {
		return m.p2Reorder(v, map[bool]int{true: 1, false: -1}[key == "J"])
	}
	if v.canonStatus(r) == "" {
		return m, nil // "Outros" is outside the flow: m moves it
	}
	det := v.details[r.Path]
	var trail any
	if det != nil {
		trail = det.trail
	}
	o := ops.FlowResolve(v.statuses, v.policy, r.Status, key, trail)
	switch o.Action {
	case ops.FlowNothing:
		switch o.Reason {
		case "no_forward":
			m.statusMsg = i18n.T(i18n.QvNoForward)
		case "start":
			m.statusMsg = i18n.T(i18n.QvFlowStart)
		case "stack_edge":
			m.statusMsg = i18n.T(i18n.QvStackEdge)
		}
		return m, nil
	case ops.FlowPick:
		return m.p2MovePicker(v, r, o.Targets)
	}
	mm, cmd := m.p2FlowApply(v, r, o)
	// counts repeat a move while each step resolves to one target (§4.2)
	if n > 1 && (key == "L" || key == "H") && o.Action == ops.FlowMove {
		v.repeat = repeatMove{key: key, n: n - 1}
	}
	return mm, cmd
}

type repeatMove struct {
	key string
	n   int
}

// atStageEdge: the card is the last (J) / first (K) of its stage, so J/K
// cross into the stacked stage instead of reordering.
func (v *p2View) atStageEdge(r p2Row, down bool) bool {
	l := v.layout()
	for _, c := range l.cols {
		for _, s := range c.stages {
			for k, i := range s.rows {
				if v.shown()[i].Path != r.Path {
					continue
				}
				if down {
					return k == len(s.rows)-1
				}
				return k == 0
			}
		}
	}
	return false
}

// p2FlowApply carries out one resolved move under the policy.
func (m Model) p2FlowApply(v *p2View, r p2Row, o ops.FlowOutcome) (Model, tea.Cmd) {
	from, to := v.statusName(r.Status), v.statusName(o.To)
	switch o.Action {
	case ops.FlowRefuse:
		return m, m.showToast(i18n.T(i18n.QvBlocked, from, to), ToastError, 3*1e9)
	case ops.FlowAsk:
		v.confirmMove = &p2Pending{row: r, to: o.To}
		m.statusMsg = i18n.T(i18n.QvConfirmMove, from, to)
		return m, nil
	}
	return m.p2MoveTo(v, r, o.To, v.moveNote(r, o))
}

// moveNote is the toast a move makes (§4.1): returns, reopenings and
// out-of-flow moves say so; plain forward moves say nothing.
func (v *p2View) moveNote(r p2Row, o ops.FlowOutcome) string {
	from, to := v.statusName(r.Status), v.statusName(o.To)
	ret := o.Return != nil && *o.Return
	switch {
	case o.Warn != nil && *o.Warn && ret:
		return i18n.T(i18n.QvReopened, r.ref(), from, to)
	case o.Warn != nil && *o.Warn:
		return i18n.T(i18n.QvOutOfFlowMoved, from, to)
	case ret:
		n := 1
		if d := v.details[r.Path]; d != nil {
			n = d.returns + 1
		}
		return i18n.T(i18n.QvReturned, r.ref(), to, n)
	}
	return ""
}

// p2MoveTo writes one issue.move to status (trail and closed_at come
// from the planners / the executor).
func (m Model) p2MoveTo(v *p2View, r p2Row, status, note string) (Model, tea.Cmd) {
	return m.p2Write(v, note, r.Path, func(do p2Op) (string, error) {
		_, cs, err := do("issue.move", map[string]any{"issue": r.ref(), "status": status})
		return cs, err
	})
}

// p2MovePicker is the flow-aware "mover para" picker (§4.3): in-flow
// first, then out-of-flow, canceled last; 1–9 pick at once. only limits
// it to the targets of an ambiguous H / L.
func (m Model) p2MovePicker(v *p2View, r p2Row, only []string) (Model, tea.Cmd) {
	pop := &popup{title: i18n.T(i18n.QvPickTitle) + " · " + r.ref()}
	rows := ops.FlowPicker(v.statuses, v.canonStatus(r))
	if v.canonStatus(r) == "" {
		rows = nil
		for _, s := range v.statuses {
			rows = append(rows, ops.FlowPickRow{ID: s.ID})
		}
	}
	_, explicit := ops.FlowTransitions(v.statuses)
	for _, pr := range rows {
		if len(only) > 0 && !hasStr(only, pr.ID) {
			continue
		}
		s, _ := v.statusOf(pr.ID)
		label := s.Name
		if explicit && s.Category != "canceled" && v.canonStatus(r) != "" {
			tag := i18n.T(i18n.QvInFlow)
			if pr.Off {
				tag = i18n.T(i18n.QvOffFlow)
			}
			label += " · " + tag
		}
		k := ""
		if len(pop.items) < 9 {
			k = strconv.Itoa(len(pop.items) + 1)
		}
		pop.items = append(pop.items, popItem{key: k, label: label, value: pr.ID, glyph: strings.TrimSpace(p2StatusGlyph(s.Category)), col: theme.Tone(stageTone(s))})
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		cur, ok := p.cur()
		if !ok {
			return m, nil
		}
		if p.canonStatus(cur) == "" {
			return m.p2MoveTo(p, cur, it.value, "")
		}
		o := ops.FlowCheck(p.statuses, p.policy, cur.Status, it.value)
		return m.p2FlowApply(p, cur, o)
	}
	m.openPopup(pop)
	return m, nil
}

// onBoard: the focused issue is a card of the board (canceled issues are
// never a column).
func (v *p2View) onBoard() bool {
	l := v.layout()
	rows := v.shown()
	for _, i := range l.order {
		if rows[i].Path == v.focus {
			return true
		}
	}
	return false
}

func hasStr(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
