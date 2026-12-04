package ui

// Task statuses in the reader and on boards (docs/SPEC-PROJECTS.md §2,
// SPEC-LFM 1.3 §3.4): `[/]`, `[-]`, `[x!]`… render as the status icon of
// the theme (plus a modifier badge), CANCELLED dimmed and struck. Glamour
// only knows GFM `[ ]`/`[x]`, so a pre-pass rewrites the other markers to
// GFM boxes (remembering each task's status in source order) and a
// post-pass swaps the rendered ☐/☑ of those tasks for the status glyph.

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/theme"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// statusSet is the registry the TUI draws with (the book's custom
// registry is applied by the planners; drawing uses the defaults, so an
// unknown symbol is an open task with the generic glyph).
var statusSet = ops.NewStatusSet(nil)

// reTask is a markdown task item with any status marker ("- [ ] x",
// "1. [/] y", "> - [x!] z"): group 2 is the status, group 3 the modifier.
var reTask = regexp.MustCompile(`^((?:[ \t]*>)*[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+\[)([^\[\]\r\n])([!?*])?\]([ \t]|$)`)

type taskMark struct{ sym, mod string }

func (k taskMark) plain() bool { return k.mod == "" && (k.sym == " " || k.sym == "x" || k.sym == "X") }

// prepTaskStatuses rewrites non-GFM markers to `[ ]` / `[x]` (outside
// fenced code) and returns every task's marker in source order.
func prepTaskStatuses(md string) (string, []taskMark) {
	if !strings.Contains(md, "[") {
		return md, nil
	}
	lines := strings.Split(md, "\n")
	var marks []taskMark
	inFence := false // the same fence rule as sourceTasks (reader.go)
	changed := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		m := reTask.FindStringSubmatchIndex(l)
		if m == nil {
			continue
		}
		k := taskMark{sym: l[m[4]:m[5]]}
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

// fgSGR is a foreground SGR for a theme colour ("" when it is not #rrggbb).
func fgSGR(c lipgloss.Color) string {
	s := string(c)
	if len(s) != 7 || s[0] != '#' {
		return ""
	}
	r, e1 := strconv.ParseUint(s[1:3], 16, 8)
	g, e2 := strconv.ParseUint(s[3:5], 16, 8)
	b, e3 := strconv.ParseUint(s[5:7], 16, 8)
	if e1 != nil || e2 != nil || e3 != nil {
		return ""
	}
	return "\x1b[38;2;" + strconv.Itoa(int(r)) + ";" + strconv.Itoa(int(g)) + ";" + strconv.Itoa(int(b)) + "m"
}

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
		t := strings.TrimLeft(stripAnsi(l), " │▌┃>")
		if !strings.HasPrefix(t, "☐ ") && !strings.HasPrefix(t, "☑ ") {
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

// isTaskGlyphLine reports whether a rendered (plain) line starts with a
// task box or a status glyph followed by a space (optionally a badge).
func isTaskGlyphLine(t string) bool {
	if strings.HasPrefix(t, "☐ ") || strings.HasPrefix(t, "☑ ") {
		return true
	}
	for _, g := range theme.TaskGlyphs() {
		if !strings.HasPrefix(t, g) {
			continue
		}
		rest := t[len(g):]
		if len(rest) > 0 && (rest[0] == '!' || rest[0] == '?' || rest[0] == '*') {
			rest = rest[1:]
		}
		if strings.HasPrefix(rest, " ") {
			return true
		}
	}
	return false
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
		m.statusMsg = "gS: o cursor não está numa tarefa"
		return m, nil
	}
	src := d.tasks[c.Line]
	lines := strings.Split(p.buf.eng.Text(), "\n")
	cur := " "
	if src < len(lines) {
		if loc := reTask.FindStringSubmatch(lines[src]); loc != nil {
			cur = loc[2] + loc[3]
		}
	}
	buf := p.buf
	m.openPopup(statusPopup("Status da tarefa", cur, func(m Model, sym, mod string) (tea.Model, tea.Cmd) {
		next, ok := planSetStatus(buf.eng.Text(), src, buf.meta, sym, mod)
		if !ok {
			m.statusMsg = "esta tarefa não aceita status"
			return m, nil
		}
		at := buf.eng.Cursor()
		buf.eng.SetText(next)
		buf.eng.SetCursor(at)
		m.statusMsg = "status: " + statusSet.Of(sym).Name
		return m, m.saveBuffer(buf)
	}))
	return m, nil
}

// boardStatusPick is gS on the focused card (card.setStatus).
func (m Model) boardStatusPick(p *notePane, b *kanban.Board) (Model, tea.Cmd) {
	ci := p.cardIndex(b)
	if ci < 0 {
		m.statusMsg = "gS: nenhum cartão"
		return m, nil
	}
	addr := opsCardAddr(p, b, p.bcol, ci)
	if addr == nil {
		m.statusMsg = "gS: cartão não encontrado"
		return m, nil
	}
	buf := p.buf
	cur := " "
	if b.Columns[p.bcol].Cards[ci].Done {
		cur = "x"
	}
	m.openPopup(statusPopup("Status do cartão", cur, func(m Model, sym, mod string) (tea.Model, tea.Cmd) {
		ctx := ops.Ctx{Kind: "board", Frontmatter: ops.FrontmatterExternal, Meta: buf.meta, Today: opsToday()}
		args, _ := json.Marshal(map[string]any{"card": addr, "symbol": sym, "modifier": mod})
		res, oerr := ops.Run("card.setStatus", buf.eng.Text(), args, ctx)
		if oerr != nil {
			m.statusMsg = "status: " + oerr.Message
			return m, nil
		}
		next, err := ops.ApplyWire(buf.eng.Text(), res.Edits)
		if err != nil {
			return m, nil
		}
		buf.eng.SetText(next)
		m.statusMsg = "status: " + statusSet.Of(sym).Name
		return m, m.saveBuffer(buf)
	}))
	return m, nil
}
