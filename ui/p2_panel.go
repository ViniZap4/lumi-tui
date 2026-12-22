package ui

// The issue panel on the projects v2 screen (docs/SPEC-QUADRO-VIVO.md
// §11, §11.1, §10.5; SPEC-NAVEGACAO §4): a box beside the board (the
// board makes room, LUMI-250) holding the quiet note: the key and title,
// one properties line (the grid in its place on Space v p / Enter), one
// flow line, the tasks as body lines, and the conversation line as the
// box's last line; the conversations sheet rises over its lower half.
// `Tab` opens it focused and toggles the focus; j/k walk its rows and
// x / X / r act on the row under the cursor (E18). Every write is an op
// through Services.ProjectOp, so undo (u) reverts it like any other.

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/notaline"
	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
	"github.com/vinizap/lumi/tui-client/theme"
)

// p2Panel is the panel's state (shared by Model copies via *p2View).
type p2Panel struct {
	open, focus bool
	row         int
	grid        bool      // the properties grid replaces the line (§11.1)
	sheet       convSheet // the conversations sheet (§10.5)
	dPend       bool      // the first d of `d d` on a property row
	card        string    // the issue the panel last showed (panelCard)
	// dock is the side the panel docks to in a wide pane: "right" (the
	// default) or "left" (Ctrl-w H / L); a pane under 100 columns docks
	// it at the bottom whatever this says (SPEC-NAVEGACAO-PROJETOS §4)
	dock string
	zoom bool // Ctrl-w z: the panel fills its pane (no window beside it)
}

// p2PRow is one row the panel's j/k visit: the properties line (or, with
// the grid open, its fields and `+ propriedade`), the flow line, the
// tasks, the conversation line.
type p2PRow struct {
	kind  string // line | field | add | link | linkadd | flow | task | comment
	line  int    // task: its file line; link: its index in `links`
	field string // field: the property key
}

// panelRows lists the rows of the focused issue.
func (v *p2View) panelRows() []p2PRow {
	r, ok := v.cur()
	if !ok {
		return nil
	}
	var out []p2PRow
	switch {
	case v.panel.grid:
		for _, f := range v.propKeys(r) {
			out = append(out, p2PRow{kind: "field", field: f})
		}
		out = append(out, p2PRow{kind: "add"})
	case len(v.propsLine(r).Items) > 0:
		out = append(out, p2PRow{kind: "line"})
	}
	// the issue's external links (SPEC-PROJECTS §3.4)
	for i := range v.issueLinkItems(r) {
		out = append(out, p2PRow{kind: "link", line: i})
	}
	if v.panel.grid && v.details[r.Path] != nil {
		out = append(out, p2PRow{kind: "linkadd"})
	}
	if v.flowText(r) != "" {
		out = append(out, p2PRow{kind: "flow"})
	}
	d := v.details[r.Path]
	if d != nil {
		for _, t := range d.tasks {
			out = append(out, p2PRow{kind: "task", line: t.line})
		}
	}
	if v.convSummary(r).Show { // threads, a draft or pending ones (§10.5)
		out = append(out, p2PRow{kind: "comment"})
	}
	return out
}

// panelCur is the row under the panel cursor.
func (v *p2View) panelCur() (p2PRow, bool) {
	rows := v.panelRows()
	if len(rows) == 0 {
		return p2PRow{}, false
	}
	v.panel.row = clamp(v.panel.row, 0, len(rows)-1)
	return rows[v.panel.row], true
}

// conv is the focused issue's comments.
func (v *p2View) conv(r p2Row) convNote {
	if d := v.details[r.Path]; d != nil {
		return d.conv
	}
	return convNote{}
}

// --- keys ------------------------------------------------------------------------------------

// p2PanelToggle is Tab: open the panel focused, else toggle the focus.
func (m Model) p2PanelToggle(v *p2View) (Model, tea.Cmd) {
	switch {
	case !v.panel.open:
		v.panel.open, v.panel.focus, v.panel.row = true, true, 0
	default:
		v.panel.focus = !v.panel.focus
	}
	return m, nil
}

// panelCard runs after every update: when the panel shows another
// issue, that note's first open sets its read marker and the previous
// issue's sheet closes (its draft stored). Frames never write.
func (v *p2View) panelCard() {
	r, ok := v.cur()
	if !ok || !v.panel.open || v.panel.card == r.Path {
		return
	}
	v.panel.card = r.Path
	notestate.Opened(v.noteKey(r.Path), p2Now().Format(markFmt))
	if s := &v.panel.sheet; s.open && s.note.Note != r.Path {
		s.close()
	}
}

// p2PanelKey runs one key while the panel has the focus; ok=false lets
// the screen handle it (u, f, q, …).
func (m Model) p2PanelKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	if mm, cmd, ok := m.p2LinkKey(v, key); ok {
		return mm, cmd, true
	}
	if mm, cmd, ok := m.p2PropKey(v, key); ok {
		return mm, cmd, true
	}
	switch key {
	case "j", "down":
		v.panel.row++
		v.panelCur()
	case "k", "up":
		v.panel.row = max(0, v.panel.row-1)
	case "tab", "shift+tab":
		// back to the body (SPEC-NAVEGACAO-PROJETOS §3.2), out of full screen
		v.panel.focus, v.panel.zoom = false, false
	case "esc", "q":
		if v.panel.grid {
			return m.p2GridToggle(v), nil, true
		}
		// NAVEGACAO §4: Esc / q close the panel, the board keeps the card
		v.panel.open, v.panel.focus, v.panel.zoom = false, false, false
	case "C":
		mm, cmd := m.p2SheetOpen(v, true)
		return mm, cmd, true
	case "a":
		if v.panel.grid {
			mm, cmd := m.p2PropAdd(v)
			return mm, cmd, true
		}
	case "x", "X", "r", "enter":
		row, ok := v.panelCur()
		if !ok {
			return m, nil, true
		}
		mm, cmd := m.p2PanelAct(v, row, key)
		return mm, cmd, true
	default:
		return m, nil, false
	}
	return m, nil, true
}

// p2PanelAct is x / X / r / a / Enter on a panel row (E18).
func (m Model) p2PanelAct(v *p2View, row p2PRow, key string) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	switch row.kind + " " + key {
	case "task x", "task X":
		t := v.details[r.Path].taskOf(row.line)
		if t == nil {
			return m, nil
		}
		if key == "X" {
			return m.p2TaskOp(v, r, t, map[string]any{"symbol": cancelTarget(t.sym)})
		}
		return m.p2TaskOp(v, r, t, map[string]any{"cycle": true})
	case "line enter":
		return m.p2GridToggle(v), nil
	case "add enter":
		return m.p2PropAdd(v)
	case "flow enter", "flow x":
		return m.p2MovePicker(v, r, nil)
	case "comment enter":
		return m.p2SheetOpen(v, false)
	case "field x":
		return m.p2Toggle(v)
	case "field r":
		return m.p2Prompt(v, "release", "release"), nil
	}
	return m, nil
}

// cancelTarget is X's symbol (§9.2): cancelled → to-do, else cancelled.
func cancelTarget(sym string) string {
	if statusSet.Of(sym).Type == ops.StatusCancelled {
		return " "
	}
	return "-"
}

// p2GridToggle opens / closes the properties grid in place of the line
// (Space v p, Enter on the line, Esc); the cursor goes to the line's
// row. Open or closed is remembered on this device.
func (m Model) p2GridToggle(v *p2View) Model {
	v.panel.open, v.panel.focus = true, true
	v.panel.grid, v.panel.row = !v.panel.grid, 0
	on := v.panel.grid
	if m.cfg != nil {
		m.cfg.PanelProps = on
	}
	m.persist(func(c *config.Config) { c.PanelProps = on })
	return m
}

// sheetOn: the sheet is open on the focused issue (panelCard closes it
// when the card under it changes).
func (v *p2View) sheetOn() bool {
	s := &v.panel.sheet
	r, ok := v.cur()
	return ok && s.open && v.panel.open && s.note.Note == r.Path
}

// p2SheetOpen opens the sheet on the focused issue, focused; on a bound
// book comment.list marks what the ledger does not vouch for.
func (m Model) p2SheetOpen(v *p2View, compose bool) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	v.panel.open, v.panel.focus = true, true
	v.panelCard()
	k := v.noteKey(r.Path)
	v.panel.sheet.members = v.members
	v.panel.sheet.openSheet(k, compose, p2Now())
	if compose && notestate.Hidden(k) {
		m.statusMsg = i18n.T(i18n.EntNoteUnsynced)
	}
	do := v.opFn()
	return m, verifyCmd(k, func(args map[string]any) (any, error) {
		args[NoteArg] = r.Path
		res, _, err := do("comment.list", args)
		return res, err
	})
}

// p2SheetKey is a key while the sheet has the keyboard (context
// `comments`); writes go through the issue's note ops.
func (m Model) p2SheetKey(v *p2View, msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	r, _ := v.cur()
	s := &v.panel.sheet
	act := s.key(msg, v.conv(r))
	switch {
	case act.pass:
		return m, nil, !sheetPass[msg.String()]
	case act.save:
		return m, saveLater(s), true
	case act.warn != "":
		m.statusMsg = act.warn
	case act.undo:
		mm, cmd := m.p2Undo(v, false)
		return mm, cmd, true
	case act.op != "":
		mm, cmd := m.p2NoteOp(v, r, act.op, act.args, act.note)
		if sent := s.sendingDraft(); sent != nil && cmd != nil {
			inner := cmd
			cmd = func() tea.Msg {
				msg := inner()
				if d, ok := msg.(p2DoneMsg); ok {
					d.sent = sent
					return d
				}
				return msg
			}
		}
		return mm, cmd, true
	}
	return m, nil, true
}

// sheetPass are the keys the sheet leaves to its host: the leader, hint
// mode, help, panes and the explorer.
var sheetPass = map[string]bool{" ": true, "f": true, "F": true, "?": true, "ctrl+w": true, "ctrl+c": true, "-": true}

// --- writes ----------------------------------------------------------------------------------

// p2NoteOp runs one note-scope op on the issue's note.
func (m Model) p2NoteOp(v *p2View, r p2Row, op string, args map[string]any, note string) (Model, tea.Cmd) {
	args[NoteArg] = r.Path
	return m.p2Write(v, note, r.Path, func(do p2Op) (string, error) {
		_, cs, err := do(op, args)
		return cs, err
	})
}

// p2TaskOp is one task.setStatus on a task of the issue; the planner
// (or the executor) adds the follow step in the same plan (§8.3) and the
// result names it.
func (m Model) p2TaskOp(v *p2View, r p2Row, t *p2Task, extra map[string]any) (Model, tea.Cmd) {
	args := map[string]any{"task": t.addr, NoteArg: r.Path}
	for k, x := range extra {
		args[k] = x
	}
	if t.mod != "" {
		if _, ok := args["symbol"]; ok {
			args["modifier"] = t.mod
		}
	}
	return m.p2Write(v, "", r.Path, func(do p2Op) (string, error) {
		res, cs, err := do("task.setStatus", args)
		if err != nil {
			return cs, err
		}
		if note := v.followNote(res); note != "" {
			return cs, &p2Note{note}
		}
		return cs, nil
	})
}

// p2Note is a write that succeeded with something to say (a follow
// rule's toast); onP2Done shows it as a note, not an error.
type p2Note struct{ text string }

func (n *p2Note) Error() string { return n.text }

// followNote is the toast of result.follow (§8.3).
func (v *p2View) followNote(res any) string {
	m, _ := res.(map[string]any)
	f, _ := m["follow"].(map[string]any)
	if f == nil {
		return ""
	}
	to, _ := f["to"].(string)
	trig, _ := f["trigger"].(string)
	if to == "" {
		return ""
	}
	why := map[string]i18n.Key{"started": i18n.QvRuleStarted, "all_done": i18n.QvRuleAllDone, "reopened": i18n.QvRuleReopened}[trig]
	if why == "" {
		why = i18n.QvRuleStarted
	}
	return i18n.T(i18n.QvRuleMoved, i18n.T(why), v.statusName(to))
}

// p2Advance is x / gt on a card (E16): the card's next task advances one
// step; with every task done it says so; a card without tasks keeps
// concluir / reabrir.
func (m Model) p2Advance(v *p2View) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok || v.visual || (v.display == p2Tree && v.tab == p2TabIssues) {
		return m.p2Toggle(v)
	}
	d := v.details[r.Path]
	if d == nil || d.prog.Total == 0 {
		return m.p2Toggle(v)
	}
	if d.prog.Next == nil {
		m.statusMsg = i18n.T(i18n.QvAllDone)
		return m, nil
	}
	t := d.taskOf(d.prog.Next.Line)
	if t == nil {
		return m.p2Toggle(v)
	}
	return m.p2TaskOp(v, r, t, map[string]any{"cycle": true})
}

// p2CancelTask is X on a card: its next task is cancelled (nothing on a
// card without tasks; cancelling the issue stays dd).
func (m Model) p2CancelTask(v *p2View) (Model, tea.Cmd) {
	if v.panel.open && v.panel.focus {
		if row, ok := v.panelCur(); ok && row.kind == "task" {
			return m.p2PanelAct(v, row, "X")
		}
	}
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	d := v.details[r.Path]
	if d == nil || d.prog.Next == nil {
		return m, nil
	}
	t := d.taskOf(d.prog.Next.Line)
	if t == nil {
		return m, nil
	}
	return m.p2TaskOp(v, r, t, map[string]any{"symbol": "-"})
}

// --- the recurrence box (§9.3) -----------------------------------------------------------------

// p2Recurrence is Space t r on a card or a panel task row: the presets
// in a bordered box; Enter writes one date.set {field: recurrence}.
func (m Model) p2Recurrence(v *p2View) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	d := v.details[r.Path]
	var t *p2Task
	if v.panel.open && v.panel.focus {
		if row, ok := v.panelCur(); ok && row.kind == "task" {
			t = d.taskOf(row.line)
		}
	}
	if t == nil && d != nil && d.prog.Next != nil {
		t = d.taskOf(d.prog.Next.Line)
	}
	if t == nil {
		m.statusMsg = i18n.T(i18n.TplNoTask)
		return m, nil
	}
	addr, path, line := t.addr, r.Path, t.line
	cur := ops.DatesOf(t.text).Recurrence
	m.openRecurEditor(cur, t.due, func(m Model, rule, due string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		var val any = rule
		if rule == "" {
			val = nil
		}
		return m.p2Write(p, i18n.T(i18n.QvRecurSet), path, func(do p2Op) (string, error) {
			var ids []string
			if due != "" {
				// the reference date (SPEC-DATES §3.4) or the day N
				_, cs, err := do("date.set", map[string]any{NoteArg: path, "target": addr, "field": "due", "value": due})
				if err != nil {
					return "", err
				}
				ids = append(ids, cs)
				// the line changed: so did its address
				if b, err := os.ReadFile(filepath.Join(p.root, filepath.FromSlash(path))); err == nil {
					if x := readP2Detail(string(b)).taskOf(line); x != nil {
						addr = x.addr
					}
				}
			}
			_, cs, err := do("date.set", map[string]any{NoteArg: path, "target": addr, "field": "recurrence", "value": val})
			ids = append(ids, cs)
			return joinCS(ids), err
		})
	})
	return m, nil
}

// p2Now is the panel's clock (relative comment times; tests pin it).
var p2Now = time.Now

// --- rendering -----------------------------------------------------------------------------------

// panelWidth is the panel's width beside a body of w cells.
func panelWidth(w int) int { return clamp(w*2/5, 30, 48) }

// renderP2Panel paints the panel box (w×h, border included): the key
// and title, the properties line (or the grid in its place), the flow
// line, the tasks, and the conversation line as the box's last line;
// the sheet takes the lower half of the box (all of it under 24 rows).
func (m Model) renderP2Panel(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	iw, inner := max(8, w-4), max(1, h-2)
	r, ok := v.cur()
	if !ok {
		return boxLines([]string{dim.Render(truncate(i18n.T(i18n.QvPanelNoIssue), iw))}, w, h, v.panel.focus, -1)
	}
	sheet := v.sheetOn()
	rows := v.panelRows()
	cur := -1
	if v.panel.focus && !sheet && len(rows) > 0 {
		cur = clamp(v.panel.row, 0, len(rows)-1)
	}
	lines := []string{lipgloss.NewStyle().Bold(true).Render(r.ref())}
	for _, l := range wrapText(r.Title, iw) {
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(l))
	}
	cursorLine := -1
	var foot []string
	for i, row := range rows {
		var s string
		switch row.kind {
		case "line":
			s = v.propsLineText(r, iw)
		case "field":
			s = v.fieldRow(r, row.field)
		case "add":
			if p := v.pathRow(r); p != "" {
				lines = append(lines, truncateToVisualWidth(p, iw))
			}
			s = dim.Render(i18n.T(i18n.NotaAddProp))
		case "link", "linkadd":
			if i == 0 || (rows[i-1].kind != "link" && rows[i-1].kind != "linkadd") {
				lines = append(lines, lipgloss.NewStyle().Foreground(t.TextDim).Render(i18n.T(i18n.LinkSection)))
			}
			if row.kind == "linkadd" {
				s = dim.Render(i18n.T(i18n.LinkAddRow))
				break
			}
			it, _ := v.linkRowItem(r, row)
			s = linkRowText(it)
		case "flow":
			s = v.flowText(r)
		case "task":
			if i == 0 || rows[i-1].kind != "task" {
				lines = append(lines, "")
			}
			s = taskRow(*v.details[r.Path].taskOf(row.line))
		case "comment":
			s = convLine(v.convSummary(r), p2Now(), iw)
			if i == cur {
				s = rowCursor(s, iw)
			}
			foot = []string{s}
			continue
		}
		if i == cur {
			cursorLine, s = len(lines), rowCursor(s, iw)
		}
		lines = append(lines, truncateToVisualWidth(s, iw))
	}
	if sheet {
		foot = v.panel.sheet.render(v.conv(r), iw, sheetHeight(inner), p2Now(), v.panel.focus)
	}
	return boxLines(append(windowRows(lines, inner-len(foot), cursorLine), foot...), w, h, v.panel.focus, -1)
}

// statusLook is how the book's registry shows a status.
func (v *p2View) statusLook(id string) (string, string, string) {
	st, _ := v.statusOf(id)
	return strings.TrimSpace(p2StatusGlyph(st.Category)), v.statusName(id), stageTone(st)
}

// propsLine composes the issue's properties line (§11.1).
func (v *p2View) propsLine(r p2Row) notaline.Line {
	in := notaline.Input{Today: opsToday(), Closed: r.Category == "done" || r.Category == "canceled"}
	if d := v.details[r.Path]; d != nil {
		in.Props, in.Tasks = noteProps(d.meta, d.keys, v.propCtx()), lineTasks(d.prog)
	} else {
		meta := map[string]any{"status": r.Status}
		for _, k := range panelFields[1:] {
			if x := v.propVal(r, k); x != nil {
				meta[k] = x
			}
		}
		in.Props = noteProps(meta, panelFields, v.propCtx())
	}
	return notaline.Compose(in)
}

// propsLineText is the line fitted to w cells.
func (v *p2View) propsLineText(r p2Row, w int) string {
	return propLine(v.propsLine(r), w, func(it notaline.Item) (string, string) { return lineItem(it, opsToday(), v.statusLook) })
}

// convSummary is the issue's conversation line (§10.5).
func (v *p2View) convSummary(r p2Row) notaline.Conv {
	return convSummary(v.noteKey(r.Path), v.conv(r))
}

// fieldRow is a grid row: `label value`.
func (v *p2View) fieldRow(r p2Row, f string) string {
	dim := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	val, label := v.propShow(v.propDesc(r, f), v.propVal(r, f)), f // a user key keeps its name
	if hasStr(panelFields, f) {
		val, label = v.fieldValue(r, f), fieldLabel(f)
	}
	return dim.Render(padRight(truncate(label, 10), 10)) + " " + val
}

// pathRow is the grid's read-only `Caminho` (the trail of §5.2, returns
// marked); "" under two stops.
func (v *p2View) pathRow(r p2Row) string {
	d := v.details[r.Path]
	if d == nil {
		return ""
	}
	tv, ok := ops.TrailDisplay(v.statuses, d.trail)
	if !ok || len(tv.Shown) < 2 {
		return ""
	}
	dim := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	var parts []string
	for i, id := range tv.Shown {
		name := v.statusName(id)
		if i > 0 && tv.ReturnHops[i-1] {
			name = toned("warning", returnGlyph()) + name
		}
		parts = append(parts, name)
	}
	return dim.Render(padRight(i18n.T(i18n.NotaPath), 10)) + " " + strings.Join(parts, dim.Render(" → "))
}

// flowText is the flow line under the properties line, `→ Feito L   →
// Reprovado J   ↺ Fazendo H` ("" outside the flow).
func (v *p2View) flowText(r p2Row) string {
	if v.canonStatus(r) == "" {
		return ""
	}
	tr, _ := ops.FlowTransitions(v.statuses)
	ft := tr[r.Status]
	names := func(ids []string) string {
		var out []string
		for _, id := range ids {
			out = append(out, v.statusName(id))
		}
		return strings.Join(out, ", ")
	}
	var parts []string
	if len(ft.Forward) > 0 {
		parts = append(parts, lineTone("", "→ "+names(ft.Forward)+" L"))
	}
	if len(ft.Branch) > 0 {
		parts = append(parts, lineTone("", "→ "+names(ft.Branch)+" J"))
	}
	if len(ft.Return) > 0 {
		parts = append(parts, toned("warning", returnGlyph())+lineTone("", " "+names(ft.Return)+" H"))
	}
	return strings.Join(parts, "   ")
}

// taskRow is a task as a body line: its status glyph, the text, the due
// date (late in the warning tone).
func taskRow(tk p2Task) string {
	dim := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	g, gc := statusGlyph(tk.sym, tk.mod)
	text := tk.text
	if tk.due != "" {
		text = strings.Join(strings.Fields(reDueToken.ReplaceAllString(text, "")), " ")
	}
	if tk.cat == "canceled" {
		text = dim.Strikethrough(true).Render(text)
	}
	s := lipgloss.NewStyle().Foreground(gc).Render(g) + " " + text
	switch {
	case tk.late:
		s += " " + toned("warning", lateGlyph()+" "+tk.due)
	case tk.due != "":
		s += " " + dim.Render(tk.due)
	}
	return s
}

// fieldLabel is a property row's name.
func fieldLabel(f string) string {
	switch f {
	case "status":
		return i18n.T(i18n.ProjColStatus)
	case "type":
		return i18n.T(i18n.QvFieldType)
	case "priority":
		return i18n.T(i18n.ProjColPriority)
	case "assignee":
		return i18n.T(i18n.ProjColAssignee)
	case "projects":
		return i18n.T(i18n.QvFieldProjects)
	case "cycle":
		return i18n.T(i18n.P2GroupCycle)
	case "release":
		return "release"
	case "due":
		return i18n.T(i18n.ProjColDue)
	}
	return f
}

func (v *p2View) fieldValue(r p2Row, f string) string {
	switch f {
	case "status":
		return v.statusName(r.Status)
	case "type":
		return r.Type
	case "priority":
		return r.Priority
	case "assignee":
		return r.Assignee
	case "projects":
		var ps []string
		for _, p := range r.Projects {
			ps = append(ps, linkLabel(p))
		}
		return strings.Join(ps, ", ")
	case "cycle":
		return linkLabel(r.Cycle)
	case "release":
		return linkLabel(r.Release)
	case "due":
		return r.Due
	}
	return ""
}

// commentWhen is a comment's time, relative when it parses.
func commentWhen(at string, now time.Time) string {
	tm, err := time.ParseInLocation("2006-01-02 15:04", at, time.Local)
	if err != nil {
		return at
	}
	return i18n.Relative(tm, now)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// wrapText splits s into lines of at most w cells (words kept whole when
// they fit).
func wrapText(s string, w int) []string {
	if w < 4 {
		w = 4
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case lipgloss.Width(line)+1+lipgloss.Width(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
			for lipgloss.Width(line) > w {
				out = append(out, truncateToVisualWidth(line, w))
				line = string([]rune(line)[len([]rune(truncateToVisualWidth(line, w))):])
			}
		}
		out = append(out, line)
	}
	return out
}

// windowRows is exactly h of lines, scrolled so cursorLine shows.
func windowRows(lines []string, h, cursorLine int) []string {
	top := 0
	if cursorLine >= h {
		top = cursorLine - h + 1
	}
	out := make([]string, max(0, h))
	for i := range out {
		if k := top + i; k < len(lines) {
			out[i] = lines[k]
		}
	}
	return out
}

// boxLines draws lines in a rounded box w×h, windowed so cursorLine shows.
func boxLines(lines []string, w, h int, focused bool, cursorLine int) []string {
	t := theme.Current
	bc := t.Border
	if focused {
		bc = t.Accent
	}
	bs := lipgloss.NewStyle().Foreground(bc)
	iw := max(1, w-4)
	out := []string{bs.Render("╭" + strings.Repeat("─", w-2) + "╮")}
	for _, s := range windowRows(lines, max(1, h-2), cursorLine) {
		out = append(out, bs.Render("│")+" "+padRight(truncateToVisualWidth(s, iw), iw)+" "+bs.Render("│"))
	}
	return append(out, bs.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}
