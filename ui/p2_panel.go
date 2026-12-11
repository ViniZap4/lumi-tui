package ui

// The issue panel on the projects v2 screen (docs/SPEC-QUADRO-VIVO.md
// §11, SPEC-NAVEGACAO §4): a box beside the board (the board makes room,
// LUMI-250) with the focused issue's key and status, progress, tasks,
// caminho, where it goes from here, the comments and the composer, then
// the properties. `Tab` opens it focused and toggles the focus; its j/k
// walk one list of rows (tasks, comments, fields) and x / X / r act on
// the row under the cursor (E18). Every write is an op through
// Services.ProjectOp, so undo (u) reverts it like any other.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// p2Panel is the panel's state (shared by Model copies via *p2View).
type p2Panel struct {
	open, focus bool
	row         int
	composing   bool
	draft       map[string]string // per issue (per device, this session)
	replyTo     string            // comment id the composer answers ("" a new root)
	expanded    map[string]bool   // resolved threads shown whole, by root id
	dPend       bool              // the first d of `d d` on a property row
}

// p2PRow is one row the panel's j/k visit.
type p2PRow struct {
	kind  string // task | comment | field
	line  int    // task: its file line
	id    string // comment: its id
	field string // field: the issue.set field
}

// panelFields are the property rows.
var panelFields = []string{"status", "type", "priority", "assignee", "projects", "cycle", "release", "due"}

// panelRows lists the rows of the focused issue.
func (v *p2View) panelRows() []p2PRow {
	r, ok := v.cur()
	if !ok {
		return nil
	}
	var out []p2PRow
	d := v.details[r.Path]
	if d != nil {
		for _, t := range d.tasks {
			out = append(out, p2PRow{kind: "task", line: t.line})
		}
		for _, th := range d.threads {
			ids := append([]string{th.Root}, th.Replies...)
			if th.RootMissing {
				ids = th.Replies
			}
			if th.Resolved && !v.panel.expanded[th.Root] {
				ids = ids[:min(1, len(ids))]
			}
			for _, id := range ids {
				out = append(out, p2PRow{kind: "comment", id: id})
			}
		}
	}
	for _, f := range v.propKeys(r) {
		out = append(out, p2PRow{kind: "field", field: f})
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

// commentOf finds a comment and its thread.
func (d *p2Detail) commentOf(id string) (*ops.Comment, *ops.CommentThread) {
	if d == nil {
		return nil, nil
	}
	var c *ops.Comment
	for i := range d.comments {
		if d.comments[i].ID == id {
			c = &d.comments[i]
		}
	}
	for i := range d.threads {
		t := &d.threads[i]
		if t.Root == id || hasStr(t.Replies, id) {
			return c, t
		}
	}
	return c, nil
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

// p2PanelKey runs one key while the panel has the focus; ok=false lets
// the screen handle it (u, f, q, …).
func (m Model) p2PanelKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	if v.panel.composing {
		return m.p2ComposerKey(v, key)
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
	case "tab":
		v.panel.focus = false
	case "esc", "q":
		// NAVEGACAO §4: Esc / q close the panel, the board keeps the card
		v.panel.open, v.panel.focus = false, false
	case "C":
		v.panel.composing, v.panel.replyTo = true, ""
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

// p2PanelAct is x / X / r / Enter on a panel row (E18).
func (m Model) p2PanelAct(v *p2View, row p2PRow, key string) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	d := v.details[r.Path]
	switch row.kind {
	case "task":
		t := d.taskOf(row.line)
		if t == nil {
			return m, nil
		}
		switch key {
		case "x":
			return m.p2TaskOp(v, r, t, map[string]any{"cycle": true})
		case "X":
			return m.p2TaskOp(v, r, t, map[string]any{"symbol": cancelTarget(t.sym)})
		}
	case "comment":
		c, th := d.commentOf(row.id)
		if c == nil || th == nil {
			return m, nil
		}
		switch key {
		case "x":
			op := "comment.resolve"
			note := i18n.T(i18n.QvThreadResolved)
			if th.Resolved {
				op, note = "comment.reopen", i18n.T(i18n.QvThreadReopened)
			}
			return m.p2NoteOp(v, r, op, map[string]any{"id": th.Root}, note)
		case "r":
			v.panel.composing, v.panel.replyTo = true, th.Root
			if th.RootMissing {
				v.panel.replyTo = c.ID
			}
		case "enter":
			if v.panel.expanded == nil {
				v.panel.expanded = map[string]bool{}
			}
			v.panel.expanded[th.Root] = !v.panel.expanded[th.Root]
		}
	case "field":
		switch key {
		case "x":
			return m.p2Toggle(v)
		case "r":
			return m.p2Prompt(v, "release", "release"), nil
		}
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

// p2ComposerKey is a key while the composer has the focus: every key is
// text except ⌃s (send) and Esc (leave, keeping the draft).
func (m Model) p2ComposerKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	r, ok := v.cur()
	if !ok {
		v.panel.composing = false
		return m, nil, true
	}
	if v.panel.draft == nil {
		v.panel.draft = map[string]string{}
	}
	d := v.panel.draft[r.Path]
	switch key {
	case "esc":
		v.panel.composing = false
	case "ctrl+s":
		body := strings.TrimSpace(d)
		if body == "" {
			return m, nil, true
		}
		op, args := "comment.add", map[string]any{"body": body}
		if v.panel.replyTo != "" {
			op, args = "comment.reply", map[string]any{"re": v.panel.replyTo, "body": body}
		}
		v.panel.composing, v.panel.replyTo = false, ""
		delete(v.panel.draft, r.Path)
		mm, cmd := m.p2NoteOp(v, r, op, args, i18n.T(i18n.QvCommentSent))
		return mm, cmd, true
	case "enter", "ctrl+j":
		v.panel.draft[r.Path] = d + "\n"
	case "backspace", "ctrl+h":
		if d != "" {
			_, n := utf8.DecodeLastRuneInString(d)
			v.panel.draft[r.Path] = d[:len(d)-n]
		}
	case "space":
		v.panel.draft[r.Path] = d + " "
	default:
		if utf8.RuneCountInString(key) == 1 || strings.HasPrefix(key, "[") {
			v.panel.draft[r.Path] = d + strings.Trim(key, "[]")
		}
	}
	return m, nil, true
}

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
	if !ok || v.visual || v.display == p2Tree {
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

// p2CommentNew is C: the panel opens focused in the composer.
func (m Model) p2CommentNew(v *p2View) (Model, tea.Cmd) {
	if _, ok := v.cur(); !ok {
		return m, nil
	}
	v.panel.open, v.panel.focus, v.panel.composing, v.panel.replyTo = true, true, true, ""
	return m, nil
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

// renderP2Panel paints the panel box (w×h, border included).
func (m Model) renderP2Panel(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	head := lipgloss.NewStyle().Foreground(t.Secondary).Bold(true)
	iw := max(8, w-4)
	var lines []string
	cursorLine := -1
	add := func(s string) { lines = append(lines, s) }
	r, ok := v.cur()
	if !ok {
		add(dim.Render(truncate(i18n.T(i18n.QvPanelNoIssue), iw)))
		return boxLines(lines, w, h, v.panel.focus, -1)
	}
	d := v.details[r.Path]
	st, _ := v.statusOf(r.Status)
	pill := toned(stageTone(st), strings.TrimSpace(p2StatusGlyph(st.Category))+" "+v.statusName(r.Status))
	add(lipgloss.NewStyle().Bold(true).Render(r.ref()) + "  " + pill)
	for _, l := range wrapText(r.Title, iw) {
		add(lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(l))
	}
	if d != nil && d.prog.Total > 0 {
		add(toned("success", taskBar(d.prog.TaskCounts, 8)) + " " + progressLabel(d.prog.TaskCounts))
		var extra []string
		if d.prog.Canceled > 0 {
			extra = append(extra, dim.Render(i18n.N(i18n.QvCanceledN, d.prog.Canceled, d.prog.Canceled)))
		}
		if d.prog.Late > 0 {
			extra = append(extra, toned("warning", lateGlyph()+" "+i18n.N(i18n.QvLateN, d.prog.Late, d.prog.Late)))
		}
		if len(extra) > 0 {
			add(strings.Join(extra, dim.Render(" · ")))
		}
	}
	rows := v.panelRows()
	cur := -1
	if v.panel.focus && !v.panel.composing {
		cur = clamp(v.panel.row, 0, max(0, len(rows)-1))
	}
	mark := func(i int, s string) string {
		if i == cur {
			cursorLine = len(lines)
			return lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(padRight(truncateToVisualWidth(stripAnsi(s), iw), iw))
		}
		return s
	}
	ri := 0
	// tarefas
	if d != nil && len(d.tasks) > 0 {
		add("")
		add(head.Render(i18n.T(i18n.QvPanelTasks)))
		for _, tk := range d.tasks {
			g, gc := statusGlyph(tk.sym, tk.mod)
			g = lipgloss.NewStyle().Foreground(gc).Render(g)
			text := tk.text
			if tk.due != "" {
				text = strings.Join(strings.Fields(reDueToken.ReplaceAllString(text, "")), " ")
			}
			if tk.cat == "canceled" {
				text = lipgloss.NewStyle().Strikethrough(true).Foreground(t.TextDim).Render(text)
			}
			s := g + " " + text
			if tk.due != "" {
				due := tk.due
				if tk.late {
					due = toned("warning", lateGlyph()+" "+due)
				} else {
					due = dim.Render(due)
				}
				s += " " + due
			}
			add(mark(ri, truncateToVisualWidth(s, iw)))
			ri++
		}
	}
	// caminho
	if d != nil {
		if tv, ok := ops.TrailDisplay(v.statuses, d.trail); ok && len(tv.Shown) > 0 {
			add("")
			add(head.Render(i18n.T(i18n.QvPanelPath)))
			var parts []string
			if tv.Before > 0 {
				parts = append(parts, dim.Render(i18n.T(i18n.QvBefore, tv.Before)))
			}
			for i, id := range tv.Shown {
				name := v.statusName(id)
				if i > 0 && tv.ReturnHops[i-1] {
					name = toned("warning", returnGlyph()) + name
				}
				parts = append(parts, name)
			}
			for _, l := range wrapParts(parts, dim.Render(" → "), iw) {
				add(l)
			}
			if tv.Before > 0 && len(tv.Visits) > 0 {
				var vs []string
				for _, x := range tv.Visits {
					vs = append(vs, v.statusName(x.ID)+" ×"+strconv.Itoa(x.N))
				}
				for _, l := range wrapText(strings.Join(vs, " · "), iw) {
					add(dim.Render(l))
				}
			}
		}
	}
	// daqui vai para
	if v.canonStatus(r) != "" {
		add("")
		add(head.Render(i18n.T(i18n.QvPanelGoesTo)))
		tr, _ := ops.FlowTransitions(v.statuses)
		ft := tr[r.Status]
		names := func(ids []string) string {
			var out []string
			for _, id := range ids {
				out = append(out, v.statusName(id))
			}
			return strings.Join(out, ", ")
		}
		if len(ft.Forward) > 0 {
			add(truncateToVisualWidth(keyCap("L")+" "+names(ft.Forward), iw))
		}
		if len(ft.Branch) > 0 {
			add(truncateToVisualWidth(keyCap("J")+" "+names(ft.Branch), iw))
		}
		switch {
		case len(ft.Return) > 0:
			add(truncateToVisualWidth(keyCap("H")+" "+toned("warning", returnGlyph()+" "+names(ft.Return)), iw))
		case isFirstStep(v.statuses, r.Status):
			add(dim.Render(i18n.T(i18n.QvFlowStart)))
		default:
			add(truncateToVisualWidth(dim.Render(i18n.T(i18n.QvReopenHint)), iw))
		}
	}
	// comentários
	add("")
	add(head.Render(i18n.T(i18n.QvPanelComments)))
	if d == nil || len(d.threads) == 0 {
		add(dim.Render(truncate(i18n.T(i18n.QvNoComments), iw)))
	} else {
		now := p2Now()
		for _, th := range d.threads {
			ids := append([]string{th.Root}, th.Replies...)
			if th.RootMissing {
				ids = th.Replies
				add(dim.Render(truncate(i18n.T(i18n.QvRootMissing), iw)))
			}
			if th.Resolved && !v.panel.expanded[th.Root] && len(ids) > 0 {
				c, _ := d.commentOf(ids[0])
				body := ""
				author := ""
				if c != nil {
					body, author = oneLine(c.Body), c.Author
				}
				s := toned("success", "✓") + dim.Render(" "+i18n.N(i18n.QvResolvedLine, len(ids), author, truncate(body, 48), len(ids)))
				add(mark(ri, truncateToVisualWidth(s, iw)))
				ri++
				continue
			}
			for k, id := range ids {
				c, _ := d.commentOf(id)
				if c == nil {
					ri++
					continue
				}
				ind := ""
				if k > 0 {
					ind = "  "
				}
				hdr := ind + lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("@"+c.Author)
				if c.Agent {
					hdr += " " + toned("info", i18n.T(i18n.QvAgent))
				}
				hdr += dim.Render(" · " + commentWhen(c.At, now))
				if th.Resolved && k == 0 {
					hdr += " " + toned("success", "✓")
				}
				add(mark(ri, truncateToVisualWidth(hdr, iw)))
				ri++
				for _, l := range wrapText(c.Body, iw-len(ind)-2) {
					add(ind + "  " + l)
				}
			}
		}
	}
	// the composer
	if v.panel.composing {
		add("")
		who := i18n.T(i18n.QvComposerAs, composerName())
		if v.panel.replyTo != "" {
			if c, _ := d.commentOf(v.panel.replyTo); c != nil {
				who = i18n.T(i18n.QvReplyingTo, c.Author)
			}
		}
		add(dim.Render(truncate(who, iw)))
		draft := v.panel.draft[r.Path]
		if draft == "" {
			add(dim.Render(truncate(i18n.T(i18n.QvComposerHint), iw)))
		}
		for _, l := range strings.Split(draft+"▏", "\n") {
			for _, w := range wrapText(l, iw-2) {
				add(lipgloss.NewStyle().Foreground(t.Text).Render("> " + w))
			}
		}
		cursorLine = len(lines) - 1
	}
	// propriedades
	add("")
	add(head.Render(i18n.T(i18n.QvPanelFields)))
	for _, f := range v.propKeys(r) {
		val := ""
		if hasStr(panelFields, f) {
			val = v.fieldValue(r, f)
		} else {
			val = v.propShow(v.propDesc(r, f), v.propVal(r, f))
		}
		if val == "" {
			val = dim.Render("—")
		}
		label := fieldLabel(f)
		if !hasStr(panelFields, f) {
			label = truncate(f, 14) // a user key keeps its name
		}
		add(mark(ri, truncateToVisualWidth(dim.Render(padRight(label, 10))+" "+val, iw)))
		ri++
	}
	return boxLines(lines, w, h, v.panel.focus, cursorLine)
}

// isFirstStep: status is in the board's first step.
func isFirstStep(list []ops.IssueStatus, status string) bool {
	cols := ops.FlowColumns(list)
	return len(cols) > 0 && hasStr(cols[0], status)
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

// composerName is who the composer writes as (the executor decides on
// bound books; this is the local name).
func composerName() string {
	if Services.CommentAuthor != nil {
		if n := strings.TrimSpace(Services.CommentAuthor()); n != "" {
			return n
		}
	}
	return "eu"
}

func keyCap(k string) string {
	return lipgloss.NewStyle().Foreground(theme.Current.Accent).Bold(true).Render(k)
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

// wrapParts joins styled parts with sep, breaking lines between parts
// (a part wider than w is truncated).
func wrapParts(parts []string, sep string, w int) []string {
	var out []string
	line := ""
	for _, p := range parts {
		switch {
		case line == "":
			line = p
		case lipgloss.Width(line)+lipgloss.Width(sep)+lipgloss.Width(p) <= w:
			line += sep + p
		default:
			out = append(out, line+strings.TrimRight(sep, " "))
			line = p
		}
	}
	if line != "" {
		out = append(out, line)
	}
	for i := range out {
		out[i] = truncateToVisualWidth(out[i], w)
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
	inner := max(1, h-2)
	top := 0
	if cursorLine >= inner {
		top = cursorLine - inner + 1
	}
	out := []string{bs.Render("╭" + strings.Repeat("─", w-2) + "╮")}
	for i := 0; i < inner; i++ {
		s := ""
		if k := top + i; k < len(lines) {
			s = lines[k]
		}
		out = append(out, bs.Render("│")+" "+padRight(truncateToVisualWidth(s, iw), iw)+" "+bs.Render("│"))
	}
	out = append(out, bs.Render("╰"+strings.Repeat("─", w-2)+"╯"))
	return out
}

var _ = fmt.Sprintf
