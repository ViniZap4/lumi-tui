package ui

// Note boards with `lumi-flow` (SPEC-QUADRO-VIVO §2.2, §3, §4, §12): the
// frontmatter groups lanes into steps (columns) and names transitions;
// the file order never changes. The TUI draws one column per step, a
// stacked step's lanes separated by a rule `├─ Reprovado ─` (a `↓` marks
// a branch transition), and one dim line per return under the board
// (`↺ volta · Reprovado → Fazendo`). h/l walk steps with a per-column
// memory by card, j/k walk a step's cards through its stacked stages (an
// empty stage is one stop), H/L follow the transitions (FlowResolve: the
// reopen fallback, the picker for several targets, the policy), J/K past
// a stage's edge cross into the stacked stage. A flow that no longer
// validates opens as plain columns with a warning chip.
//
// On every board (flow or not): x/gt advance the card's next task
// (card.task.setStatus cycle, E16; a card without tasks toggles), X
// cancels it, Tab opens the card panel, K in Reading moves a focused
// card up (E17; gh is the hover), u/Ctrl-r undo in Reading (E8 amended).

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/theme"
)

// boardFlowLayout is a board's valid lumi-flow, laid out.
type boardFlowLayout struct {
	steps  [][]int // lane indexes per column, top to bottom
	stepOf map[int]int
	stages []ops.IssueStatus
	byID   map[string]ops.IssueStatus
	policy string
	arrows []ops.FlowArrow
}

// boardFlowState is the flow part of boardState.
type boardFlowState struct {
	done    bool
	layout  *boardFlowLayout
	warn    string
	colMem  map[int]string // step → the card last focused there (title)
	confirm *boardFlowPending
	count   string
	panel   boardPanel
}

type boardFlowPending struct {
	lane, card int // the card (real index)
	to         int // the target lane
	note       string
}

// boardPanel is the card panel (Tab): one list of task rows.
type boardPanel struct {
	open, focus bool
	row         int
}

// flow is the board's flow layout (nil without a valid lumi-flow); the
// warning is set when the key is there but does not validate.
func (p *notePane) flow(b *kanban.Board) *boardFlowLayout {
	fs := &p.bv.fl
	if fs.done {
		return fs.layout
	}
	fs.done, fs.layout, fs.warn = true, nil, ""
	raw, ok := p.buf.meta[ops.BoardFlowKey]
	if !ok || raw == nil {
		return nil
	}
	lanes := make([]string, len(b.Columns))
	complete := map[string]bool{}
	for i, c := range b.Columns {
		lanes[i] = c.Title
		if c.Complete {
			complete[c.Title] = true
		}
	}
	f, err := ops.NormalizeBoardFlow(raw, lanes)
	if err != nil || f == nil {
		fs.warn = i18n.T(i18n.QvFlowInvalid)
		return nil
	}
	idx := map[string]int{}
	for i, l := range lanes {
		if _, dup := idx[l]; !dup {
			idx[l] = i
		}
	}
	l := &boardFlowLayout{stepOf: map[int]int{}, byID: map[string]ops.IssueStatus{}, policy: f.Policy}
	for s, col := range f.Columns(lanes) {
		var row []int
		for _, title := range col {
			if i, ok := idx[title]; ok {
				row = append(row, i)
				l.stepOf[i] = s
			}
		}
		l.steps = append(l.steps, row)
	}
	l.stages = f.Stages(lanes, complete)
	for i := range l.stages {
		if t := f.Tones[l.stages[i].ID]; t != "" {
			l.stages[i].Tone = t
		}
		l.byID[l.stages[i].ID] = l.stages[i]
	}
	l.arrows = ops.FlowArrows(l.stages)
	fs.layout = l
	return l
}

// flowWarn is the invalid-flow chip ("" when none).
func (p *notePane) flowWarn(b *kanban.Board) string {
	p.flow(b)
	return p.bv.fl.warn
}

// --- navigation ------------------------------------------------------------

// flowStop is one focus stop of a step: a card (vis ≥ 0) or an empty
// stage (vis -1).
type flowStop struct{ lane, vis int }

func (p *notePane) flowStops(b *kanban.Board, l *boardFlowLayout, step int) []flowStop {
	var out []flowStop
	if step < 0 || step >= len(l.steps) {
		return nil
	}
	for _, li := range l.steps[step] {
		n := len(visibleCards(b, li, p.bfilter))
		if n == 0 {
			out = append(out, flowStop{li, -1})
			continue
		}
		for v := 0; v < n; v++ {
			out = append(out, flowStop{li, v})
		}
	}
	return out
}

// flowAt is the index of the focus among the step's stops.
func (p *notePane) flowAt(stops []flowStop) int {
	for i, s := range stops {
		if s.lane == p.bcol && (s.vis == p.bcard || s.vis < 0) {
			return i
		}
	}
	for i, s := range stops {
		if s.lane == p.bcol {
			return i
		}
	}
	return 0
}

func (p *notePane) setFlowStop(s flowStop) {
	p.bcol = s.lane
	p.bcard = max(0, s.vis)
}

// flowVertical is j/k (d = ±n) and gg/G (edge) inside the step.
func (p *notePane) flowVertical(b *kanban.Board, l *boardFlowLayout, d int, edge bool) {
	stops := p.flowStops(b, l, l.stepOf[p.bcol])
	if len(stops) == 0 {
		return
	}
	i := p.flowAt(stops)
	switch {
	case edge && d < 0:
		i = 0
	case edge:
		i = len(stops) - 1
	default:
		i = clamp(i+d, 0, len(stops)-1)
	}
	p.setFlowStop(stops[i])
}

// cardKey names the focused card for the column memory.
func (p *notePane) cardKey(b *kanban.Board) string {
	if ci := p.cardIndex(b); ci >= 0 {
		return b.Columns[p.bcol].Cards[ci].Title
	}
	return ""
}

// flowColumn is h/l: d steps; returning to a step focuses the card last
// focused there when it is still there and visible, else the first stage
// with a visible card (its first card), else the first stage.
func (p *notePane) flowColumn(b *kanban.Board, l *boardFlowLayout, d int) {
	fs := &p.bv.fl
	cur := l.stepOf[p.bcol]
	to := clamp(cur+d, 0, len(l.steps)-1)
	if to == cur {
		return
	}
	if fs.colMem == nil {
		fs.colMem = map[int]string{}
	}
	if k := p.cardKey(b); k != "" {
		fs.colMem[cur] = k
	}
	stops := p.flowStops(b, l, to)
	if len(stops) == 0 {
		return
	}
	if k := fs.colMem[to]; k != "" {
		for _, s := range stops {
			if s.vis >= 0 && b.Columns[s.lane].Cards[visibleCards(b, s.lane, p.bfilter)[s.vis]].Title == k {
				p.setFlowStop(s)
				return
			}
		}
	}
	for _, s := range stops {
		if s.vis >= 0 {
			p.setFlowStop(s)
			return
		}
	}
	p.setFlowStop(stops[0])
}

// --- moves -----------------------------------------------------------------

// flowAtEdge: the card is the last (down) / first (up) of its lane.
func (p *notePane) flowAtEdge(b *kanban.Board, ci int, down bool) bool {
	if down {
		return ci == len(b.Columns[p.bcol].Cards)-1
	}
	return ci == 0
}

// flowMove is H/L/J/K on a flow board (n repeats H/L while each step
// resolves to one target, §4.2).
func (m Model) flowMove(p *notePane, b *kanban.Board, l *boardFlowLayout, key string, n int) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	for i := 0; i < max(1, n); i++ {
		b = p.board()
		ci := p.cardIndex(b)
		if ci < 0 {
			break
		}
		if (key == "J" || key == "K") && !p.flowAtEdge(b, ci, key == "J") {
			mm, cmd := m.boardMove(p, b, map[string]string{"J": "down", "K": "up"}[key])
			m = mm.(Model)
			cmds = append(cmds, cmd)
			continue
		}
		from := b.Columns[p.bcol].Title
		o := ops.FlowResolve(l.stages, l.policy, from, key, nil)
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
			return m, tea.Batch(cmds...)
		case ops.FlowPick:
			mm, cmd := m.flowPicker(p, b, l, o.Targets)
			return mm, tea.Batch(append(cmds, cmd)...)
		}
		to := laneIndex(b, o.To)
		if to < 0 {
			break
		}
		cd := b.Columns[p.bcol].Cards[ci]
		switch o.Action {
		case ops.FlowRefuse:
			return m, tea.Batch(append(cmds, m.showToast(i18n.T(i18n.QvBlocked, from, o.To), ToastError, 3e9))...)
		case ops.FlowAsk:
			p.bv.fl.confirm = &boardFlowPending{lane: p.bcol, card: ci, to: to}
			m.statusMsg = i18n.T(i18n.QvConfirmMove, from, o.To)
			return m, tea.Batch(cmds...)
		}
		note := ""
		switch {
		case o.Fallback || (o.Return != nil && *o.Return && o.InFlow != nil && !*o.InFlow):
			note = i18n.T(i18n.QvReopened, cardLabel(cd), from, o.To)
		case o.Return != nil && *o.Return:
			note = i18n.T(i18n.QvCardReturned, cardLabel(cd), o.To)
		case o.Warn != nil && *o.Warn:
			note = i18n.T(i18n.QvOutOfFlowMoved, from, o.To)
		}
		cmd, ok := m.flowMoveTo(p, b, ci, to, key)
		if cmds = append(cmds, cmd); !ok {
			break
		}
		if note != "" {
			cmds = append(cmds, m.showToast(note, ToastInfo, 3e9))
		}
		if key == "J" || key == "K" {
			break
		}
	}
	return m, tea.Batch(cmds...)
}

func cardLabel(cd kanban.Card) string { return truncate(strings.TrimSpace(cd.Title), 32) }

func laneIndex(b *kanban.Board, title string) int {
	for i, c := range b.Columns {
		if c.Title == title {
			return i
		}
	}
	return -1
}

// flowMoveTo moves card ci of the focused lane into lane to (one
// card.move edit): the top of a lower stacked stage (J), the bottom of
// an upper one (K), else the same position as today's lane moves.
func (m *Model) flowMoveTo(p *notePane, b *kanban.Board, ci, to int, key string) (cmd tea.Cmd, ok bool) {
	ti := min(ci, len(b.Columns[to].Cards))
	switch key {
	case "J":
		ti = 0
	case "K":
		ti = len(b.Columns[to].Cards)
	}
	if cmd = m.applyBoard(p, b.Move(p.bcol, ci, to, ti)); !p.buf.stored() {
		return cmd, false // the board does not have it: the notice says so
	}
	p.bcol, p.bfilter, p.bcard = to, "", ti
	return cmd, true
}

// flowPicker is the flow-aware "mover para" (§4.3) limited to targets
// (all stages when nil): in-flow first, 1–9 pick.
func (m Model) flowPicker(p *notePane, b *kanban.Board, l *boardFlowLayout, targets []string) (Model, tea.Cmd) {
	ci := p.cardIndex(b)
	if ci < 0 {
		m.statusMsg = i18n.T(i18n.BoardNoCardFocus)
		return m, nil
	}
	from := b.Columns[p.bcol].Title
	pop := &popup{title: i18n.T(i18n.QvPickTitle)}
	k := 0
	off := map[string]bool{}
	for _, r := range ops.FlowPicker(l.stages, from) {
		off[r.ID] = r.Off
		if targets != nil && !hasStr(targets, r.ID) {
			continue
		}
		k++
		key := ""
		if k <= 9 {
			key = strconv.Itoa(k)
		}
		tag := i18n.T(i18n.QvInFlow)
		if r.Off {
			tag = i18n.T(i18n.QvOffFlow)
		}
		s := l.byID[r.ID]
		pop.items = append(pop.items, popItem{key: key, label: r.ID + "  · " + tag, value: r.ID,
			glyph: strings.TrimSpace(p2StatusGlyph(s.Category)), col: theme.Tone(stageTone(s))})
	}
	lane, card := p.bcol, ci
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		f := m.ws.focus
		if f == nil || f.buf != p.buf {
			return m, nil
		}
		b := f.board()
		to := laneIndex(b, it.value)
		if to < 0 || lane >= len(b.Columns) || card >= len(b.Columns[lane].Cards) {
			return m, nil
		}
		f.bcol = lane
		if off[it.value] {
			if l.policy == ops.FlowBlock {
				return m, m.showToast(i18n.T(i18n.QvBlocked, from, it.value), ToastError, 3e9)
			}
			cmd, ok := m.flowMoveTo(f, b, card, to, "")
			if ok {
				cmd = tea.Batch(cmd, m.showToast(i18n.T(i18n.QvOutOfFlowMoved, from, it.value), ToastInfo, 3e9))
			}
			return m, cmd
		}
		cmd, _ := m.flowMoveTo(f, b, card, to, "")
		return m, cmd
	}
	m.openPopup(pop)
	return m, nil
}

// flowConfirmKey answers the inline confirm (y/Enter moves).
func (m Model) flowConfirmKey(p *notePane, key string) (tea.Model, tea.Cmd) {
	c := p.bv.fl.confirm
	p.bv.fl.confirm = nil
	m.statusMsg = ""
	if key != "y" && key != "enter" {
		m.statusMsg = i18n.T(i18n.BoardCancelled)
		return m, nil
	}
	b := p.board()
	if c.lane >= len(b.Columns) || c.card >= len(b.Columns[c.lane].Cards) || c.to >= len(b.Columns) {
		return m, nil
	}
	p.bcol = c.lane
	from, to := b.Columns[c.lane].Title, b.Columns[c.to].Title
	cmd, ok := m.flowMoveTo(p, b, c.card, c.to, "")
	if !ok {
		return m, cmd
	}
	return m, tea.Batch(cmd, m.showToast(i18n.T(i18n.QvOutOfFlowMoved, from, to), ToastInfo, 3e9))
}

// --- card tasks (x, X) -----------------------------------------------------

// cardTask is one task line inside a card.
type cardTask struct {
	n         int // 0-based among the card's task lines
	sym, mod  string
	text      string
	line      int // index into Body
	cancelled bool
	done      bool
}

func cardTasks(cd kanban.Card) []cardTask {
	var out []cardTask
	for i, l := range cd.Body {
		m := reTask.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		st := statusSet.Of(m[2])
		out = append(out, cardTask{n: len(out), sym: m[2], mod: m[3], text: strings.TrimSpace(l[len(m[0]):]), line: i,
			cancelled: st.Type == ops.StatusCancelled, done: st.Type == ops.StatusDone})
	}
	return out
}

// nextCardTask is the card's first open task (-1 none), as TaskProgress.
func nextCardTask(ts []cardTask) int {
	for i, t := range ts {
		st := statusSet.Of(t.sym)
		if st.Type == ops.StatusNonTask || t.done || t.cancelled {
			continue
		}
		return i
	}
	return -1
}

// cardTaskOp runs card.task.setStatus on the focused card's task n and
// follows the card when the board's follow rule moved it.
func (m Model) cardTaskOp(p *notePane, b *kanban.Board, n int, args map[string]any) (tea.Model, tea.Cmd) {
	ci := p.cardIndex(b)
	addr := opsCardAddr(p, b, p.bcol, ci)
	if addr == nil {
		m.statusMsg = i18n.T(i18n.CoreGSCardNotFound)
		return m, nil
	}
	args["card"], args["n"] = addr, n
	raw, _ := json.Marshal(args)
	ctx := ops.Ctx{Kind: "board", Frontmatter: ops.FrontmatterExternal, Meta: p.buf.meta, Today: opsToday()}
	res, oerr := ops.Run("card.task.setStatus", p.buf.eng.Text(), raw, ctx)
	if oerr != nil {
		m.statusMsg = i18n.T(i18n.CoreStatusX, oerr.Message)
		return m, nil
	}
	next, err := ops.ApplyWire(p.buf.eng.Text(), res.Edits)
	if err != nil {
		return m, nil
	}
	p.buf.eng.SetText(next)
	save, ok := m.saveDone(p.buf, "")
	if !ok {
		return m, save
	}
	cmds := []tea.Cmd{save}
	var r map[string]any
	if rb, err := json.Marshal(res.Result); err == nil {
		_ = json.Unmarshal(rb, &r)
	}
	if f, ok := r["follow"].(map[string]any); ok {
		to, _ := f["to"].(string)
		from, _ := f["from"].(string)
		nb := p.board()
		if li := laneIndex(nb, to); li >= 0 {
			p.bcol, p.bfilter = li, ""
			p.bcard = 0
			if c, ok := r["card"].(map[string]any); ok {
				if i, ok := c["i"].(float64); ok {
					p.bcard = int(i)
				}
			}
		}
		cmds = append(cmds, m.showToast(i18n.T(i18n.QvRuleMoved, from, to), ToastInfo, 3e9))
	}
	return m, tea.Batch(cmds...)
}

// cardAdvance is x / gt on a card (E16): its next task one step; a card
// with no task toggles done; every task done says so.
func (m Model) cardAdvance(p *notePane, b *kanban.Board) (tea.Model, tea.Cmd) {
	ci := p.cardIndex(b)
	if ci < 0 {
		return m, nil
	}
	ts := cardTasks(b.Columns[p.bcol].Cards[ci])
	if len(ts) == 0 {
		return m.boardToggle(p, b)
	}
	i := nextCardTask(ts)
	if i < 0 {
		m.statusMsg = i18n.T(i18n.QvAllDone)
		return m, nil
	}
	return m.cardTaskOp(p, b, ts[i].n, map[string]any{"cycle": true})
}

// cardCancel is X on a card: its next task cancelled (nothing without).
func (m Model) cardCancel(p *notePane, b *kanban.Board) (tea.Model, tea.Cmd) {
	ci := p.cardIndex(b)
	if ci < 0 {
		return m, nil
	}
	ts := cardTasks(b.Columns[p.bcol].Cards[ci])
	i := nextCardTask(ts)
	if i < 0 {
		m.statusMsg = i18n.T(i18n.TplNoTask)
		return m, nil
	}
	return m.cardTaskOp(p, b, ts[i].n, map[string]any{"symbol": cancelTarget(ts[i].sym), "modifier": ts[i].mod})
}

// --- panel -----------------------------------------------------------------

func (m Model) boardPanelToggle(p *notePane, b *kanban.Board) (tea.Model, tea.Cmd) {
	pn := &p.bv.fl.panel
	switch {
	case !pn.open:
		pn.open, pn.focus, pn.row = true, true, 0
	default:
		pn.focus = !pn.focus
	}
	return m, nil
}

// boardPanelKey handles keys while the panel has the focus; ok=false
// passes the key on.
func (m Model) boardPanelKey(p *notePane, b *kanban.Board, key string) (tea.Model, tea.Cmd, bool) {
	pn := &p.bv.fl.panel
	ci := p.cardIndex(b)
	var ts []cardTask
	if ci >= 0 {
		ts = cardTasks(b.Columns[p.bcol].Cards[ci])
	}
	switch key {
	case "esc", "q":
		pn.open, pn.focus = false, false
		return m, nil, true
	case "tab":
		pn.focus = false
		return m, nil, true
	case "j", "down":
		pn.row = clamp(pn.row+1, 0, max(0, len(ts)-1))
		return m, nil, true
	case "k", "up":
		pn.row = clamp(pn.row-1, 0, max(0, len(ts)-1))
		return m, nil, true
	case "x", "X":
		if pn.row >= len(ts) {
			return m, nil, true
		}
		t := ts[pn.row]
		args := map[string]any{"cycle": true}
		if key == "X" {
			args = map[string]any{"symbol": cancelTarget(t.sym), "modifier": t.mod}
		}
		mm, cmd := m.cardTaskOp(p, b, t.n, args)
		return mm, cmd, true
	}
	return m, nil, false
}

// renderBoardPanel is the card panel: lane pill, title, progress, tasks
// and, on a flow board, "daqui vai para".
func (m Model) renderBoardPanel(p *notePane, b *kanban.Board, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	head := lipgloss.NewStyle().Foreground(t.Secondary).Bold(true)
	iw := max(8, w-4)
	pn := &p.bv.fl.panel
	var lines []string
	cursor := -1
	ci := p.cardIndex(b)
	if ci < 0 {
		lines = append(lines, dim.Render(i18n.T(i18n.BoardNoCardFocus)))
		return boxLines(lines, w, h, pn.focus, -1)
	}
	lane := b.Columns[p.bcol]
	cd := lane.Cards[ci]
	l := p.flow(b)
	tone := "accent"
	if l != nil {
		tone = stageTone(l.byID[lane.Title])
	} else if lane.Complete {
		tone = "success"
	}
	lines = append(lines, toned(tone, "● "+lane.Title))
	for _, s := range wrapText(strings.TrimSpace(cardTitleText(m, cd)), iw) {
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(s))
	}
	ts := cardTasks(cd)
	if len(ts) > 0 {
		var c ops.TaskCounts
		for _, x := range ts {
			switch {
			case x.done:
				c.Done++
			case x.cancelled:
				c.Canceled++
			case statusSet.Of(x.sym).Type == ops.StatusInProgress:
				c.Doing++
			default:
				c.Todo++
			}
		}
		c.Total = c.Done + c.Doing + c.Todo
		lines = append(lines, toned("success", taskBar(c, 8))+" "+progressLabel(c), "", head.Render(i18n.T(i18n.QvPanelTasks)))
		pn.row = clamp(pn.row, 0, len(ts)-1)
		for i, x := range ts {
			g, gc := statusGlyph(x.sym, x.mod)
			row := lipgloss.NewStyle().Foreground(gc).Render(g) + " " + x.text
			for k, s := range []string{truncateToVisualWidth(row, iw)} {
				if i == pn.row && pn.focus && k == 0 {
					cursor = len(lines)
					s = selStyle().Bold(true).Render(padRight(truncateToVisualWidth(stripAnsi(s), iw), iw))
				}
				lines = append(lines, s)
			}
		}
	}
	if l != nil {
		tr, _ := ops.FlowTransitions(l.stages)
		ft := tr[lane.Title]
		lines = append(lines, "", head.Render(i18n.T(i18n.QvPanelGoesTo)))
		add := func(k string, ids []string) {
			for _, id := range ids {
				lines = append(lines, dim.Render(k+" ")+toned(stageTone(l.byID[id]), id))
			}
		}
		add("L", ft.Forward)
		add("J", ft.Branch)
		add("H", ft.Return)
		if len(ft.Return) == 0 {
			if l.stepOf[p.bcol] == 0 {
				lines = append(lines, dim.Render(i18n.T(i18n.QvFlowStart)))
			} else {
				lines = append(lines, dim.Render(i18n.T(i18n.QvReopenHint)))
			}
		}
	}
	return boxLines(lines, w, h, pn.focus, cursor)
}

// --- rendering -------------------------------------------------------------

// flowWindow picks the steps drawn (the focused one in view).
func (p *notePane) flowWindow(l *boardFlowLayout, avail int) (start, end, cw int) {
	n := len(l.steps)
	cw = clamp((avail-(n-1))/max(1, n), laneMinW, laneMaxW)
	per := max(1, (avail+1)/(cw+1))
	cur := l.stepOf[p.bcol]
	start = clamp(p.bv.start, 0, max(0, n-1))
	if cur < start {
		start = cur
	}
	if cur >= start+per {
		start = cur - per + 1
	}
	start = clamp(start, 0, max(0, n-per))
	end = min(n, start+per)
	if k := end - start; k > 0 {
		cw = min(laneMaxW, max(cw, (avail-(k-1))/k))
	}
	p.bv.start = start
	return start, end, min(avail, cw)
}

// renderFlowBoard draws a flow board: steps as columns, stacked stages,
// return lines under the board, the footer.
func (m Model) renderFlowBoard(p *notePane, b *kanban.Board, l *boardFlowLayout, w, h int) []string {
	t := theme.Current
	if _, ok := l.stepOf[p.bcol]; !ok {
		p.bcol = l.steps[0][0]
	}
	var returns []string
	for _, a := range l.arrows {
		if a.Kind != "return" {
			continue
		}
		g := pick(asciiOnly(), "<-", "↺")
		returns = append(returns, toned("warning", " "+i18n.T(i18n.QvReturnArrow, g, a.From, a.To)))
	}
	if len(returns) > 3 {
		returns = append(returns[:2], lipgloss.NewStyle().Foreground(t.TextDim).Render(fmt.Sprintf(" … +%d", len(returns)-2)))
	}
	bodyH := max(3, h-1-len(returns))
	avail := max(laneMinW, w-2)
	start, end, cw := p.flowWindow(l, avail)
	var cols [][]string
	x := 1
	for s := start; s < end; s++ {
		cols = append(cols, m.renderFlowStep(p, b, l, s, x, cw, bodyH))
		x += cw + 1
	}
	sep := lipgloss.NewStyle().Foreground(t.Separator).Render("│")
	arrow := lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	out := make([]string, 0, h)
	for r := 0; r < bodyH; r++ {
		var row strings.Builder
		if r == 0 && start > 0 {
			row.WriteString(arrow.Render("‹"))
		} else {
			row.WriteString(" ")
		}
		lineW := 1
		for i, c := range cols {
			if i > 0 {
				row.WriteString(sep)
				lineW++
			}
			row.WriteString(c[r])
			lineW += cw
		}
		if r == 0 && end < len(l.steps) {
			row.WriteString(strings.Repeat(" ", max(0, w-1-lineW)))
			row.WriteString(arrow.Render("›"))
		}
		out = append(out, row.String())
	}
	out = append(out, returns...)
	return append(out, m.boardFooter(p, b, w, start, end))
}

// renderFlowStep is one step: its stages top to bottom.
func (m Model) renderFlowStep(p *notePane, b *kanban.Board, l *boardFlowLayout, step, x, cw, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	type span struct{ y0, y1, lane, vis int }
	var lines []string
	var spans []span
	focus := -1
	focusStep := l.stepOf[p.bcol] == step
	lanes := l.steps[step]
	for k, li := range lanes {
		col := b.Columns[li]
		st := l.byID[col.Title]
		tone := stageTone(st)
		count := fmt.Sprintf("%d", len(col.Cards))
		if col.WIP > 0 {
			count = fmt.Sprintf("%d/%d", len(col.Cards), col.WIP)
		}
		glyph := strings.TrimSpace(p2StatusGlyph(st.Category))
		hy := len(lines)
		if k == 0 {
			ts := lipgloss.NewStyle().Bold(true)
			rule := lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", cw))
			if focusStep {
				ts = ts.Foreground(t.Primary)
				rule = lipgloss.NewStyle().Foreground(t.Primary).Render(strings.Repeat("━", cw))
			}
			title := truncate(col.Title, max(1, cw-runewidth.StringWidth(count)-5))
			gap := max(1, cw-3-runewidth.StringWidth(glyph)-runewidth.StringWidth(title)-runewidth.StringWidth(count))
			lines = append(lines, padVisual(" "+toned(tone, glyph)+" "+ts.Render(title)+strings.Repeat(" ", gap)+dim.Render(count), cw), rule)
		} else {
			branch := false
			for _, a := range l.arrows {
				if a.Kind == "branch" && a.To == col.Title {
					branch = true
				}
			}
			lead := pick(asciiOnly(), "+- ", "├─ ")
			if branch {
				lead = pick(asciiOnly(), "v- ", "↓─ ")
			}
			name := truncate(col.Title, max(1, cw-runewidth.StringWidth(count)-8))
			fill := max(1, cw-runewidth.StringWidth(lead)-runewidth.StringWidth(glyph)-runewidth.StringWidth(name)-runewidth.StringWidth(count)-4)
			lines = append(lines, "", dim.Render(lead)+toned(tone, glyph)+" "+lipgloss.NewStyle().Bold(true).Render(name)+" "+dim.Render(strings.Repeat(pick(asciiOnly(), "-", "─"), fill))+" "+dim.Render(count))
		}
		p.bv.hits = append(p.bv.hits, boardHit{x0: x, x1: x + cw, y0: hy, y1: len(lines), col: li, vis: -1})
		vis := visibleCards(b, li, p.bfilter)
		if len(vis) == 0 {
			y0 := len(lines)
			slot := dim.Render(truncate("  "+pick(asciiOnly(), "-", "╌")+" "+i18n.T(i18n.QvEmptyStage), cw))
			if focusStep && p.bcol == li {
				slot = selStyle().Foreground(onSelected(t.TextDim)).Render(padRight(stripAnsi(slot), cw))
				focus = len(spans)
			}
			lines = append(lines, slot)
			spans = append(spans, span{y0, len(lines), li, -1})
			continue
		}
		for vi, idx := range vis {
			if vi > 0 {
				lines = append(lines, "")
			}
			y0 := len(lines)
			f := focusStep && p.bcol == li && vi == p.bcard
			if f {
				focus = len(spans)
			}
			lines = append(lines, m.cachedCardBlock(p, b, col.Cards[idx], cw, f)...)
			spans = append(spans, span{y0, len(lines), li, vi})
		}
	}
	off := 0
	if len(lines) > h {
		scroll := 0
		if focusStep && focus >= 0 {
			scroll = clamp(p.bv.scroll, 0, len(lines)-h)
			sp := spans[focus]
			if sp.y0 < scroll {
				scroll = sp.y0
			}
			if sp.y1 > scroll+h {
				scroll = max(sp.y0, sp.y1-h)
			}
			p.bv.scroll = scroll
		}
		lines = lines[scroll:min(len(lines), scroll+h)]
		off = -scroll
	}
	for _, sp := range spans {
		y0, y1 := clamp(sp.y0+off, 0, h), clamp(sp.y1+off, 0, h)
		if y1 > y0 && sp.vis >= 0 {
			p.bv.hits = append(p.bv.hits, boardHit{x0: x, x1: x + cw, y0: y0, y1: y1, col: sp.lane, vis: sp.vis})
		}
	}
	return fitBlock(lines, cw, h)
}

// --- counts ----------------------------------------------------------------

// boardCount eats a count digit (0 only continues one); ok=false when key
// is not part of a count.
func (p *notePane) boardCount(key string) bool {
	fs := &p.bv.fl
	if len(key) != 1 || key[0] < '0' || key[0] > '9' || (key == "0" && fs.count == "") {
		return false
	}
	if len(fs.count) < 4 {
		fs.count += key
	}
	return true
}

// takeCount is the pending count (1 when none), cleared.
func (p *notePane) takeCount() int {
	n, _ := strconv.Atoi(p.bv.fl.count)
	p.bv.fl.count = ""
	return max(1, n)
}

// --- recurrence (Space t r on a card) ----------------------------------------

// focusBoardCard is the focused board pane when a card has the focus.
func (m Model) focusBoardCard() (*notePane, bool) {
	if m.ws == nil || m.ws.focus == nil || m.ws.focus.buf == nil || m.viewMode != ViewFullNote {
		return nil, false
	}
	p := m.ws.focus
	if p.view != viewBoard || p.cardIndex(p.board()) < 0 {
		return nil, false
	}
	return p, true
}

// boardRecurrence opens the rule editor on the focused card: its own
// `🔁` (the card's dates live on its lines, SPEC-DATES §2).
func (m Model) boardRecurrence(p *notePane) (Model, tea.Cmd) {
	b := p.board()
	ci := p.cardIndex(b)
	cd := b.Columns[p.bcol].Cards[ci]
	d := ops.DatesOf(strings.Join(append([]string{cd.Title}, cd.Body...), " "))
	lane, card := p.bcol, ci
	m.openRecurEditor(d.Recurrence, d.Due, func(m Model, rule, due string) (tea.Model, tea.Cmd) {
		m.reloadBuffer(p.buf.path)
		if nb := p.board(); lane >= len(nb.Columns) || card >= len(nb.Columns[lane].Cards) || nb.Columns[lane].Cards[card].Text != cd.Text {
			m.statusMsg = i18n.T(i18n.CoreTaskMoved)
			return m, nil
		}
		addrOf := func(body string) (json.RawMessage, bool) {
			nb := kanban.Parse(body, p.buf.meta)
			if lane >= len(nb.Columns) || card >= len(nb.Columns[lane].Cards) {
				return nil, false
			}
			a := cardAddrOf(body, p.buf.meta, nb, lane, card)
			if a == nil {
				return nil, false
			}
			raw, _ := json.Marshal(a)
			return raw, true
		}
		next, ok := planDateSets(p.buf.eng.Text(), "board", p.buf.meta, "target", addrOf, recurSets(rule, due))
		if !ok {
			m.statusMsg = i18n.T(i18n.CoreGSCardNotFound)
			return m, nil
		}
		p.buf.eng.SetText(next)
		cmd, _ := m.saveDone(p.buf, i18n.T(i18n.QvRecurSet))
		return m, cmd
	})
	return m, nil
}

// --- keys shared by Reading and Edit -----------------------------------------

// boardSharedKey handles the keys both board modes give the same meaning
// (SPEC-QUADRO-VIVO §12): counts, h/l/j/k/G (flow-aware), H/L/J/K and
// Shift-arrows (flow moves), x/X (card.advance / task.cancel), Tab and
// the panel, the inline flow confirm, u/Ctrl-r (undo in Reading too, E8
// amended). K in Reading moves only a focused card (E17).
func (m Model) boardSharedKey(p *notePane, b *kanban.Board, key string) (tea.Model, tea.Cmd, bool) {
	fs := &p.bv.fl
	if fs.confirm != nil {
		mm, cmd := m.flowConfirmKey(p, key)
		return mm, cmd, true
	}
	if fs.panel.open && fs.panel.focus {
		if mm, cmd, ok := m.boardPanelKey(p, b, key); ok {
			return mm, cmd, true
		}
	}
	if p.boardCount(key) {
		return m, nil, true
	}
	if dir, ok := boardShiftArrow[key]; ok {
		key = map[string]string{"left": "H", "right": "L", "down": "J", "up": "K"}[dir]
	}
	l := p.flow(b)
	switch key {
	case "h", "left", "l", "right":
		n := p.takeCount()
		if key == "h" || key == "left" {
			n = -n
		}
		if l != nil {
			p.flowColumn(b, l, n)
		} else {
			d := 1
			if n < 0 {
				d = -1
			}
			for i := 0; i < abs(n); i++ {
				p.boardColumn(b, d)
			}
		}
		return m, nil, true
	case "j", "down", "k", "up":
		n := p.takeCount()
		if key == "k" || key == "up" {
			n = -n
		}
		if l != nil {
			p.flowVertical(b, l, n, false)
		} else {
			vis := visibleCards(b, p.bcol, p.bfilter)
			p.bcard = clamp(p.bcard+n, 0, max(0, len(vis)-1))
		}
		return m, nil, true
	case "G":
		p.takeCount()
		if l != nil {
			p.flowVertical(b, l, 1, true)
		} else {
			p.bcard = max(0, len(visibleCards(b, p.bcol, p.bfilter))-1)
		}
		return m, nil, true
	case "H", "L", "J", "K":
		if key == "K" && !p.bedit && p.cardIndex(b) < 0 {
			p.takeCount()
			return m, nil, false // E17: the hover
		}
		n := p.takeCount()
		if l != nil {
			mm, cmd := m.flowMove(p, b, l, key, n)
			return mm, cmd, true
		}
		var cmds []tea.Cmd
		var mm tea.Model = m
		for i := 0; i < n; i++ {
			var cmd tea.Cmd
			mm, cmd = mm.(Model).boardMove(p, p.board(), map[string]string{"H": "left", "L": "right", "J": "down", "K": "up"}[key])
			cmds = append(cmds, cmd)
		}
		return mm, tea.Batch(cmds...), true
	case "x":
		p.takeCount()
		mm, cmd := m.cardAdvance(p, b)
		return mm, cmd, true
	case "X":
		p.takeCount()
		mm, cmd := m.cardCancel(p, b)
		return mm, cmd, true
	case "m":
		if l != nil && !p.bedit {
			p.takeCount()
			mm, cmd := m.flowPicker(p, b, l, nil)
			return mm, cmd, true
		}
	case "tab":
		if !p.bedit {
			p.takeCount()
			mm, cmd := m.boardPanelToggle(p, b)
			return mm, cmd, true
		}
	case "esc":
		if fs.panel.open && p.bfilter == "" {
			fs.panel.open, fs.panel.focus = false, false
			return m, nil, true
		}
	case "u", "ctrl+r":
		p.takeCount()
		if key == "u" {
			if cmd, ok := m.undoHalf(p.buf); ok {
				return m, cmd, true
			}
		}
		before := p.buf.eng.Gen()
		p.buf.eng.Feed(key)
		if p.buf.eng.Gen() != before {
			cmd, _ := m.saveDone(p.buf, i18n.T(map[string]i18n.Key{"u": i18n.BoardUndone, "ctrl+r": i18n.BoardRedone}[key]))
			return m, cmd, true
		}
		m.statusMsg = i18n.T(map[string]i18n.Key{"u": i18n.BoardNothingUndo, "ctrl+r": i18n.BoardNothingRedo}[key])
		return m, nil, true
	}
	fs.count = ""
	return m, nil, false
}

// bufferMeta is a buffer's frontmatter for the planners (external mode).
// The generic frontmatter reader splits lumi-flow's nested flow lists
// (`[ [A], [B, C] ]`) at the inner commas, so a board's lumi-flow is read
// with ReadBoardFlow over the head and stored as the normalised object
// (an invalid one keeps the raw value: the board warns and opens as
// columns, and the planners ignore it).
func bufferMeta(head, body string) map[string]any {
	meta := ops.ReadFrontmatter(head)
	if _, ok := meta[ops.BoardFlowKey]; !ok || meta == nil {
		return meta
	}
	b := kanban.Parse(body, meta)
	lanes := make([]string, len(b.Columns))
	for i, c := range b.Columns {
		lanes[i] = c.Title
	}
	f, warn := ops.ReadBoardFlow(head, lanes)
	if f == nil || warn != "" {
		return meta
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return meta
	}
	var v map[string]any
	if json.Unmarshal(raw, &v) == nil {
		meta[ops.BoardFlowKey] = v
	}
	return meta
}
