package ui

// Task statuses in the reader and on boards (docs/SPEC-PROJECTS.md §2,
// SPEC-LFM 1.3 §3.4): `[/]`, `[-]`, `[x!]`… render as the status icon of
// the theme (plus a modifier badge), CANCELLED dimmed and struck. Glamour
// only knows GFM `[ ]`/`[x]`, so a pre-pass rewrites the other markers to
// GFM boxes (remembering the status of each task that is drawn) and a
// post-pass swaps the rendered ☐/☑ of those tasks for the status glyph.

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/theme"
	gast "github.com/yuin/goldmark/ast"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// statusSet is the registry the TUI draws with (the book's custom
// registry is applied by the planners; drawing uses the defaults, so an
// unknown symbol is an open task with the generic glyph).
var statusSet = ops.NewStatusSet(nil)

// reTask is a markdown task item with any status marker ("- [ ] x",
// "1. [/] y", "> - [x!] z"): group 2 is the status, group 3 the modifier.
var reTask = regexp.MustCompile(`^((?:[ \t]*>)*[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+\[)([^\[\]\r\n])([!?*])?\]([ \t]|$)`)

type taskMark struct {
	sym, mod string
	line     int // in the text it was read from, -1 when no op can change it
}

func (k taskMark) plain() bool { return k.mod == "" && (k.sym == " " || k.sym == "x" || k.sym == "X") }

// taskSeq marks the row of a drawn task box, for the code that has to know which
// task it is: text may start with the same glyph. It has no width, stripAnsi
// takes it away, and it never gets to the terminal.
const taskSeq = "\x1b[990m"

// prepTaskStatuses rewrites the markers goldmark does not know to `[ ]` / `[x]`
// and returns the tasks it draws, in order. The parser says which lines are one:
// what looks like a task in code, in HTML or in a comment is not.
func prepTaskStatuses(md string) (string, []taskMark) {
	if !strings.Contains(md, "]") {
		return md, nil
	}
	lines := strings.Split(md, "\n")
	probe := slices.Clone(lines)
	found := strings.Contains(md, "[ ]") || strings.Contains(md, "[x]") || strings.Contains(md, "[X]")
	for i, l := range lines {
		if m := reTask.FindStringSubmatchIndex(l); m != nil {
			probe[i], found = l[:m[4]]+" ]"+l[m[8]:], true
		}
	}
	if !found {
		return md, nil
	}
	var marks []taskMark
	changed := false
	for _, i := range drawnTasks(strings.Join(probe, "\n")) {
		l := lines[i]
		m := reTask.FindStringSubmatchIndex(l)
		if m == nil { // drawn as one, but no op knows it
			marks = append(marks, taskMark{sym: " ", line: -1})
			continue
		}
		k := taskMark{sym: l[m[4]:m[5]], line: i}
		if m[6] >= 0 {
			k.mod = l[m[6]:m[7]]
		}
		marks = append(marks, k)
		if k.plain() {
			continue
		}
		st := statusSet.Of(k.sym)
		box := " "
		if st.Done() {
			box = "x"
		}
		rest := l[m[1]:]
		if st.Type == ops.StatusCancelled && strings.TrimSpace(rest) != "" && !strings.Contains(rest, "~~") {
			lead := len(rest) - len(strings.TrimLeft(rest, " \t"))
			trail := strings.TrimRight(rest, " \t")
			rest = rest[:lead] + "~~" + strings.TrimSpace(rest) + "~~" + rest[len(trail):]
		}
		sep := l[m[8]:m[9]]
		lines[i] = l[:m[3]-1] + "[" + box + "]" + sep + rest
		changed = true
	}
	if !changed {
		return md, marks
	}
	return strings.Join(lines, "\n"), marks
}

// drawnTasks are the lines of the tasks of md, in the order mdr draws them.
func drawnTasks(md string) []int {
	r := &mdr{src: []byte(md)}
	var out []int
	line, at := 0, 0
	_ = gast.Walk(parseMD(r.src), func(n gast.Node, in bool) (gast.WalkStatus, error) {
		if !in || n.Kind() != gast.KindListItem {
			return gast.WalkContinue, nil
		}
		if task, _ := r.taskOf(n); task {
			start := n.FirstChild().Lines().At(0).Start
			if start < at {
				line, at = 0, 0
			}
			line, at = line+bytes.Count(r.src[at:start], []byte("\n")), start
			out = append(out, line)
		}
		return gast.WalkContinue, nil
	})
	return out
}

// statusGlyph is the glyph (and modifier badge) of a marker and its colour.
func statusGlyph(sym, mod string) (string, lipgloss.Color) {
	st := statusSet.Of(sym)
	icon := st.Icon
	if icon == "" {
		icon = "dot"
	}
	g := theme.TaskGlyph(icon, asciiOnly())
	if mod != "" {
		g += mod
	}
	return g, theme.Tone(st.Tone)
}

// fgSGR is a foreground SGR for a theme colour in the output's colour
// profile ("" with no colours).
func fgSGR(c lipgloss.Color) string { return sgrFor(c, false) }

// decorateTaskStatuses swaps the k-th rendered task box for its status
// glyph when the k-th source task is not plain GFM.
func decorateTaskStatuses(out string, marks []taskMark) string {
	need := false
	for _, k := range marks {
		if !k.plain() {
			need = true
			break
		}
	}
	if !need {
		return out
	}
	lines := strings.Split(out, "\n")
	k := 0
	for i, l := range lines {
		if k >= len(marks) {
			break
		}
		if !strings.Contains(l, taskSeq) {
			continue
		}
		mk := marks[k]
		k++
		if mk.plain() {
			continue
		}
		box := "☐"
		at := strings.Index(l, box)
		if j := strings.Index(l, "☑"); j >= 0 && (at < 0 || j < at) {
			box, at = "☑", j
		}
		if at < 0 {
			continue
		}
		g, col := statusGlyph(mk.sym, mk.mod)
		repl := g
		if sgr := fgSGR(col); sgr != "" {
			repl = sgr + g + "\x1b[39m"
		}
		nl := l[:at] + repl + l[at+len(box):]
		// keep the row's width: a wider glyph eats trailing padding
		if extra := len([]rune(g)) - 1; extra > 0 {
			for e := 0; e < extra; e++ {
				if j := strings.LastIndex(nl, " "); j > at+len(repl) && strings.TrimSpace(stripAnsi(nl[j:])) == "" {
					nl = nl[:j] + nl[j+1:]
				}
			}
		}
		lines[i] = nl
	}
	return strings.Join(lines, "\n")
}

// cardMark is a board card's box: the status glyph (or ☐/☑), its colour
// and whether the card reads as finished (dimmed, struck when cancelled).
func cardMark(sym, mod string, done bool) (mark string, col lipgloss.Color, strike bool) {
	t := theme.Current
	if sym == "" || (mod == "" && (sym == " " || sym == "x" || sym == "X")) {
		if done {
			return "☑", t.TextDim, true
		}
		return "☐", t.Text, false
	}
	g, c := statusGlyph(sym, mod)
	st := statusSet.Of(sym)
	return g, c, st.Type == ops.StatusCancelled || st.Type == ops.StatusDone
}

// --- the status picker on a note (gS; SPEC-KEYMAP §4.3) --------------

// planSetStatus sets the status of the task on body line l (0-based)
// with task.setStatus; ok=false when the line is not a lumi-ops task.
func planSetStatus(body string, l int, meta map[string]any, sym, mod string) (next string, ok bool) {
	defer func() {
		if recover() != nil {
			next, ok = "", false
		}
	}()
	ctx := ops.Ctx{Kind: "markdown", Frontmatter: ops.FrontmatterExternal, Meta: meta, Today: opsToday()}
	out, oerr := ops.Run("note.outline", body, nil, ctx)
	if oerr != nil {
		return "", false
	}
	raw, _ := json.Marshal(out.Result)
	var view struct {
		Tasks []struct {
			Addr json.RawMessage `json:"addr"`
			Line int             `json:"line"`
		} `json:"tasks"`
	}
	if json.Unmarshal(raw, &view) != nil {
		return "", false
	}
	for _, t := range view.Tasks {
		if t.Line != l+1 {
			continue
		}
		args, _ := json.Marshal(map[string]any{"task": t.Addr, "symbol": sym, "modifier": mod})
		res, oerr := ops.Run("task.setStatus", body, args, ctx)
		if oerr != nil {
			return "", false
		}
		n, err := ops.ApplyWire(body, res.Edits)
		return n, err == nil
	}
	return "", false
}

// readerStatusPick is gS on the reader's cursor line: the status picker
// of that task (one task.setStatus, saved like x).
func (m Model) readerStatusPick(p *notePane, d *readerDoc) (Model, tea.Cmd) {
	c := d.eng.Cursor()
	if c.Line >= len(d.tasks) || d.tasks[c.Line] < 0 {
		m.statusMsg = i18n.T(i18n.CoreGSNotTask)
		return m, nil
	}
	src := d.tasks[c.Line]
	was := p.buf.eng.Text()
	lines := strings.Split(was, "\n")
	cur := " "
	if src < len(lines) {
		if loc := reTask.FindStringSubmatch(lines[src]); loc != nil {
			cur = loc[2] + loc[3]
		}
	}
	buf := p.buf
	m.openPopup(statusPopup(i18n.T(i18n.CoreTaskStatusTitle), cur, func(m Model, sym, mod string) (tea.Model, tea.Cmd) {
		src, ok := m.lineStill(buf, was, src)
		if !ok {
			return m, nil
		}
		next, ok := planSetStatus(buf.eng.Text(), src, buf.meta, sym, mod)
		if !ok {
			m.statusMsg = i18n.T(i18n.CoreTaskNoStatus)
			return m, nil
		}
		at := buf.eng.Cursor()
		buf.eng.SetText(next)
		buf.eng.SetCursor(at)
		cmd, _ := m.saveDone(buf, i18n.T(i18n.CoreStatusX, statusSet.Of(sym).Name))
		return m, cmd
	}))
	return m, nil
}

// boardStatusPick is gS on the focused card (card.setStatus).
func (m Model) boardStatusPick(p *notePane, b *kanban.Board) (Model, tea.Cmd) {
	ci := p.cardIndex(b)
	if ci < 0 {
		m.statusMsg = i18n.T(i18n.CoreGSNoCard)
		return m, nil
	}
	addr := opsCardAddr(p, b, p.bcol, ci)
	if addr == nil {
		m.statusMsg = i18n.T(i18n.CoreGSCardNotFound)
		return m, nil
	}
	buf := p.buf
	cur := " "
	if b.Columns[p.bcol].Cards[ci].Done {
		cur = "x"
	}
	m.openPopup(statusPopup(i18n.T(i18n.CoreCardStatusTitle), cur, func(m Model, sym, mod string) (tea.Model, tea.Cmd) {
		ctx := ops.Ctx{Kind: "board", Frontmatter: ops.FrontmatterExternal, Meta: buf.meta, Today: opsToday()}
		args, _ := json.Marshal(map[string]any{"card": addr, "symbol": sym, "modifier": mod})
		res, oerr := ops.Run("card.setStatus", buf.eng.Text(), args, ctx)
		if oerr != nil {
			m.statusMsg = i18n.T(i18n.CoreStatusX, oerr.Message)
			return m, nil
		}
		next, err := ops.ApplyWire(buf.eng.Text(), res.Edits)
		if err != nil {
			return m, nil
		}
		buf.eng.SetText(next)
		cmd, _ := m.saveDone(buf, i18n.T(i18n.CoreStatusX, statusSet.Of(sym).Name))
		return m, cmd
	}))
	return m, nil
}
