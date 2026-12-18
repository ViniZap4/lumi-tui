package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/projnav"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// The keymap vectors' projects2 context (SPEC-KEYMAP §4.9–§4.10) over a
// model 2 book served by the real go/ops planners (p2Fake).

type kmP2Snap struct {
	tab, display, idx, rows        int
	lens, status, query            string
	group                          int
	visual, confirm, hints         bool
	undo, redo, rcur, zoom, folded int
	prefix                         string
	panel, panelFocus              bool
	refused                        int
	focus                          string
	dock                           string
	cycIdx, ccol, chart            int // Ciclo / Relatórios (N3)
	table                          bool
}

func kmSnapshotP2(v *p2View) kmP2Snap {
	s := kmP2Snap{tab: v.tab, display: v.display, lens: v.lens, group: v.group, query: v.query, visual: v.visual,
		confirm: v.confirm, hints: v.hints.on, undo: len(v.undo), redo: len(v.redo), rcur: v.rcur, zoom: v.zoom, folded: len(v.folded) + len(v.gfold),
		prefix: v.prefix, rows: len(v.rows), panel: v.panel.open, panelFocus: v.panel.focus, refused: v.refused, focus: v.focus,
		dock: v.panel.dock, cycIdx: -1, ccol: v.ccol, chart: v.chart, table: v.table}
	if v.cycLoaded {
		s.cycIdx = v.viewedIndex()
	}
	if v.tab == p2TabRoadmap {
		s.idx = v.rcur
	}
	if r, ok := v.cur(); ok {
		s.status = r.Status
		l := v.layout()
		for i, k := range l.order {
			if v.shown()[k].Path == r.Path {
				s.idx = i
			}
		}
	}
	return s
}

func kmSetupP2(t *testing.T, m Model, root string) Model {
	t.Helper()
	mustWrite(t, filepath.Join(root, "Zproj.md"), "---\nlumi: project\ntitle: Zproj\n---\n# Zproj\n")
	mustWrite(t, filepath.Join(root, "Zvisao.md"), "---\nlumi: project\ntitle: Zvisao\nscope: all\n---\n# Zvisao\n")
	os.MkdirAll(filepath.Join(root, "Issues"), 0o755)
	st := []string{"backlog", "backlog", "todo", "todo", "doing", "todo"}
	for i := 1; i <= 24; i++ {
		s := st[i%len(st)]
		parent := ""
		if i%5 == 0 {
			parent = "\nparent: \"[[WEB-1 Item 1]]\""
		}
		typ := "task"
		if i == 1 {
			typ = "epic" // the parent of every fifth issue
		}
		dates := ""
		if i%4 == 0 {
			dates = "\nstart: 2026-12-0" + fmt.Sprint(1+i%5) + "\ndue: 2026-12-1" + fmt.Sprint(i%9)
		}
		mustWrite(t, filepath.Join(root, "Issues", fmt.Sprintf("WEB-%d Item %d.md", i, i)),
			fmt.Sprintf("---\nlumi: issue\nkey: WEB-%d\ntitle: Item %d\nstatus: %s\ntype: %s\nprojects:\n  - \"[[Zproj]]\"\nrank: %s%s%s\n---\n# Item %d\n", i, i, s, typ, rankOf(i), parent, dates, i))
	}
	// ten cycles, a week each (SPEC-NAVEGACAO-PROJETOS §6): S1–S4
	// closed (S1, S2 in 2026 Q3, so the picker has a folded quarter), S5
	// active (the default), S6–S9 and S42 planned; WEB-2, 8, 14 and 20
	// are in S5
	os.MkdirAll(filepath.Join(root, "Ciclos"), 0o755)
	for i, name := range []string{"S1", "S2", "S3", "S4", "S5", "S6", "S7", "S8", "S9", "S42"} {
		st := map[bool]string{true: "closed", false: "planned"}[i < 4]
		if i == 4 {
			st = "active"
		}
		start := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*i)
		mustWrite(t, filepath.Join(root, "Ciclos", name+".md"), fmt.Sprintf("---\nlumi: cycle\ntitle: %s\nstart: %s\nend: %s\nstatus: %s\n---\n# %s\n",
			name, start.Format("2006-01-02"), start.AddDate(0, 0, 4).Format("2006-01-02"), st, name))
	}
	for _, i := range []int{2, 8, 14, 20} {
		p := filepath.Join(root, "Issues", fmt.Sprintf("WEB-%d Item %d.md", i, i))
		b, _ := os.ReadFile(p)
		mustWrite(t, p, strings.Replace(string(b), "---\nlumi: issue\n", "---\nlumi: issue\ncycle: \"Ciclos/S5.md\"\n", 1))
	}
	p2NewFake(t, root)
	oldToday := opsToday
	opsToday = func() string { return "2026-12-06" }
	t.Cleanup(func() { opsToday = oldToday })
	return m
}

// kmFinishP2 loads the screen the book's project note opened and
// applies the case's tab.
func kmFinishP2(m Model, state map[string]any) Model {
	old := kmDrainWait
	kmDrainWait = 400 * time.Millisecond
	defer func() { kmDrainWait = old }()
	if v := kmP2(m); v != nil {
		m = kmSettle(m, m.loadP2(v))
		for _, k := range tabKeys(state) {
			m = kmKeys(m, k)
			m = kmSettle(m, nil)
		}
		if sel, _ := state["selection"].(bool); sel {
			m = kmKeys(m, "V")
		}
		if pn, _ := state["panel"].(bool); pn {
			v.panel.open, v.panel.focus = true, false // open, the body keeps the keys
		}
		m = kmPanelWindow(m, v, state)
	}
	return m
}

// kmPanelWindow applies the N2 state keys (SPEC-NAVEGACAO-PROJETOS
// §3.2): `dock` (left | right | bottom: a pane under 100 columns) and
// `zoom` (the panel full screen).
func kmPanelWindow(m Model, v *p2View, state map[string]any) Model {
	switch state["dock"] {
	case "left", "right":
		// wide enough that each of two side-by-side panes keeps a docked
		// (not bottom) panel
		v.panel.dock, m.width = state["dock"].(string), 2*p2NarrowCols+20
	case "bottom":
		m.width = p2NarrowCols - 10
	}
	if z, _ := state["zoom"].(bool); z {
		v.panel.zoom = true
	}
	return m
}

// tabKeys are the digits that put the screen on the case's view.
func tabKeys(state map[string]any) []string {
	if id, ok := state["tab"].(string); ok {
		if d := projnav.Digit(projnav.View(id)); d > 0 {
			return []string{fmt.Sprint(d)}
		}
	}
	return nil
}

func kmP2(m Model) *p2View {
	if m.ws != nil && m.ws.focus != nil {
		return m.ws.focus.p2
	}
	return nil
}

var kmP2Tabs = map[string][2]int{"list": {p2TabIssues, p2List}, "board": {p2TabIssues, p2Board}, "tree": {p2TabIssues, p2Tree},
	"roadmap": {p2TabRoadmap, -1}, "cycle": {p2TabCycle, -1}, "reports": {p2TabReports, -1}}

// The LUMI-345 link row (state row: link): its item, the file it lives
// in and what y copied.
const kmLinkURL = "https://forge.example/acme/app/pull/12"

var kmLinkFile, kmClip string

var kmP2Checks = map[string]kmCheckFn{
	"link.item.add": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == "p2link:add", "no add box (%q)", a.inputMode)
	},
	"link.item.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(len(openedURLs) == 1 && openedURLs[0] == kmLinkURL, "opened %v", openedURLs)
	},
	"link.item.copy": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(kmClip == kmLinkURL, "copied %q", kmClip)
	},
	"link.item.retitle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && strings.HasPrefix(a.inputMode, "p2link:title:"), "no title box (%q)", a.inputMode)
	},
	"link.item.remove": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		data, _ := os.ReadFile(kmLinkFile)
		return want(kmLinkFile != "" && !strings.Contains(string(data), kmLinkURL), "link still in the file")
	},
	"project.tab": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		w := kmP2Tabs[argS(c.expect.Args, "view")]
		if a.p2.tab != w[0] || (w[1] >= 0 && a.p2.display != w[1]) {
			return fmt.Sprintf("tab/display %d/%d, want %v", a.p2.tab, a.p2.display, w)
		}
		if a.p2.focus != b.p2.focus || a.p2.query != b.p2.query || a.p2.lens != b.p2.lens || a.p2.panel != b.p2.panel {
			return "a view change lost the shared state"
		}
		if a.navLen != b.navLen {
			return fmt.Sprintf("a view change pushed a history entry (%d → %d)", b.navLen, a.navLen)
		}
		if n := c.expect.Notice; n != "" && m.statusMsg != n {
			return fmt.Sprintf("notice %q, want %q", m.statusMsg, n)
		}
		return ""
	},
	"project.views": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if m.popup == nil || !m.popup.picker || len(m.popup.items) != 7 {
			return "no view picker"
		}
		cur := m.popup.items[m.popup.cur].value
		return want(cur == string(kmP2(m).viewID()), "the picker opened on %q", cur)
	},
	// SPEC-NAVEGACAO-PROJETOS §3.1, §3.3: consumed with a notice / silently
	"refuse": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if a.p2.refused <= b.p2.refused || m.statusMsg == "" {
			return "not refused"
		}
		a.p2.refused, a.status = b.p2.refused, b.status
		if d := kmDiff(b, a); d != "" {
			return "a refused key changed " + d
		}
		return ""
	},
	"noop": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if d := kmDiff(b, a); d != "" {
			return "Esc changed " + d
		}
		return want(m.statusMsg == "", "a notice (%q)", m.statusMsg)
	},
	"mode.escape": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(b.p2.visual && !a.p2.visual && a.p2.panel == b.p2.panel, "selection %v → %v, panel %v → %v", b.p2.visual, a.p2.visual, b.p2.panel, a.p2.panel)
	},
	"project.note": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(kmP2(m) == nil && a.view == viewSource && a.note == b.note, "not the project note's source")
	},
	// SPEC-NAVEGACAO-PROJETOS §6.2 (N3): the viewed cycle moves (Ciclo
	// opens on it from another view), or the refusal's notice
	"cycle.next":   kmCycleStep(1),
	"cycle.prev":   kmCycleStep(-1),
	"cycle.active": kmCycleGoto,
	"cycle.goto":   kmCycleGoto,
	"cycle.pick": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if _, ok := c.expect.Args["n"]; ok {
			return kmCycleGoto(c, fx, b, a, m)
		}
		return want(m.popup != nil && m.popup.title == i18n.T(i18n.PnavCycPickerTitle) && m.popup.build != nil, "no cycle picker")
	},
	"cycle.new": kmP2Prompt("p2cycnew"),
	"cycle.start": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// the fixture views the active S5: "já está ativo", nothing written
		return want(m.statusMsg == i18n.T(i18n.PnavCycIsActive) && a.p2.undo == b.p2.undo, "start: %q", m.statusMsg)
	},
	"cycle.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// the carry prompt: carry to the next cycle (S6) or to the backlog
		return want(m.popup != nil && len(m.popup.items) == 2 && m.popup.items[0].value == "next" && m.popup.items[1].value == "backlog", "no carry prompt")
	},
	"cycle.plan": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		v := kmP2(m)
		if a.p2.undo != b.p2.undo+1 || v == nil {
			return fmt.Sprintf("no cycle.plan (%q)", m.statusMsg)
		}
		in := argS(c.expect.Args, "dir") == "in"
		for _, r := range v.rows {
			if r.Path == b.p2.focus {
				return want((r.Cycle == v.cycle) == in, "the issue's cycle is %q", r.Cycle)
			}
		}
		return "the issue is gone"
	},
	"project.chart.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.chart == (b.p2.chart+1)%repCharts, "chart %d → %d", b.p2.chart, a.p2.chart)
	},
	"project.chart.table": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.table != b.p2.table, "table unchanged")
	},
	"project.tab.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.tab != b.p2.tab || a.p2.display != b.p2.display, "the view did not change")
	},
	"project.tab.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.tab != b.p2.tab || a.p2.display != b.p2.display, "the view did not change")
	},
	"project.display": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.display != b.p2.display, "display %d → %d", b.p2.display, a.p2.display)
	},
	"project.lens": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.lens == argS(c.expect.Args, "lens"), "lens %q", a.p2.lens)
	},
	"project.group": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if pick, _ := c.expect.Args["pick"].(bool); pick {
			// §7: `s g` opens the grouping picker (it no longer cycles)
			return want(m.popup != nil && m.popup.title == i18n.T(i18n.P2GroupTitle) && len(m.popup.items) == p2GroupCount && a.p2.group == b.p2.group,
				"no grouping picker")
		}
		return want(a.p2.group != b.p2.group, "group unchanged")
	},
	"project.fold": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.folded != b.p2.folded || argS(c.expect.Args, "op") == "open", "fold unchanged")
	},
	"project.filter.save": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// §7: one note.meta.set of the project note's `filter`
		v := kmP2(m)
		if v == nil {
			return "no project screen"
		}
		got := noteFilterKey(filepath.Join(v.root, filepath.FromSlash(v.projPath)))
		return want(got == v.query && got != "", "saved filter %q, want %q", got, v.query)
	},
	"project.select": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.p2.visual, "not visual") },
	"explorer.filter": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == "p2filter", "no filter prompt")
	},
	"cmdline.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want((a.palette && strings.HasPrefix(a.paletteQuery, ";")) || (a.input && a.inputMode == "p2cmd"), "command line not open")
	},
	"project.item.add": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && strings.HasPrefix(a.inputMode, "p2add"), "no capture prompt")
	},
	"project.item.edit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == "p2edit", "no title prompt")
	},
	"project.item.delete": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.p2.confirm, "no confirm") },
	"project.item.yank": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.Contains(m.statusMsg, "[WEB-") || strings.Contains(m.statusMsg, "[["), "no link copied (%q)", m.statusMsg)
	},
	"project.item.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.undo == b.p2.undo+1, "no issue.move")
	},
	"board.card.move": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		switch argS(c.expect.Args, "dir") {
		case "left", "right":
			return want(a.p2.status != b.p2.status, "status %q → %q", b.p2.status, a.p2.status)
		}
		return want(a.p2.undo == b.p2.undo+1, "no issue.move")
	},
	// SPEC-QUADRO-VIVO §12
	"card.advance": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.undo == b.p2.undo+1, "nothing advanced")
	},
	"task.cancel": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.undo == b.p2.undo+1, "no task cancelled")
	},
	"panel.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.panel != b.p2.panel, "panel unchanged")
	},
	"task.cycle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.undo == b.p2.undo+1, "task unchanged")
	},
	"comment.resolve.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.undo == b.p2.undo+1, "thread unchanged")
	},
	"panel.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(!a.p2.panel && a.p2.visual == b.p2.visual, "panel still open")
	},
	"panel.dock": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.dock == argS(c.expect.Args, "side"), "dock %q", a.p2.dock)
	},
	"panel.focus": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.ctx != b.ctx, "focus unchanged (%s)", a.ctx)
	},
	"task.recurrence.edit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.popup, "no recurrence box") },
	"task.status.pick":     func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.popup, "no picker") },
	"issue.type":           func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.popup, "no picker") },
	"issue.projects":       kmP2Prompt("p2set:projects"),
	"issue.cycle":          kmP2Prompt("p2set:cycle"),
	"issue.release":        kmP2Prompt("p2set:release"),
	"issue.parent": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if argS(c.expect.Args, "action") == "clear" {
			return want(a.p2.undo == b.p2.undo+1, "parent not cleared")
		}
		return want(a.input && a.inputMode == "p2set:parent", "no parent prompt")
	},
	"history.undo": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != b.status, "undo said nothing")
	},
	"history.redo": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != b.status, "redo said nothing")
	},
	"hints.start": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.p2.hints, "hint mode off") },
	"explorer.match.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.idx != b.p2.idx, "cursor did not move")
	},
	"explorer.match.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.idx != b.p2.idx, "cursor did not move")
	},
	"cursor.left": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.status != b.p2.status || a.p2.folded != b.p2.folded || a.p2.display == p2List, "no movement")
	},
	"cursor.right": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.status != b.p2.status || a.p2.folded != b.p2.folded || a.p2.display == p2List, "no movement")
	},
	"project.item.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if argS(c.expect.Args, "split") == "vertical" {
			return want(a.panes == b.panes+1, "not beside")
		}
		return want(a.note != b.note, "no issue note opened")
	},
	"project.open":  kmP2OpenCheck,
	"project.today": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(m.statusMsg != "", "no today") },
	"project.zoom": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.zoom != b.p2.zoom || m.statusMsg != b.status, "zoom unchanged")
	},
	"project.date.shift": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.p2.undo > b.p2.undo || m.statusMsg != b.status, "dates unchanged")
	},
}

// kmPanelFixture opens the panel on the focused card, with a task and a
// comment in its note, the cursor on the case's row kind.
func kmPanelFixture(t *testing.T, m Model, state map[string]any) Model {
	v := kmP2(m)
	if v == nil {
		return m
	}
	r, ok := v.cur()
	if !ok {
		return m
	}
	abs := filepath.Join(v.root, filepath.FromSlash(r.Path))
	b, _ := os.ReadFile(abs)
	head := string(b)
	if row, _ := state["row"].(string); row == "link" && strings.HasPrefix(head, "---\n") {
		// an external link on the issue (SPEC-PROJECTS §3.4)
		head = "---\nlinks:\n  - " + kmLinkURL + "\n" + head[len("---\n"):]
		kmLinkFile = abs
		old := projClipboard
		kmClip = ""
		projClipboard = func(s string) error { kmClip = s; return nil }
		t.Cleanup(func() { projClipboard = old })
		openedURLs = nil
	}
	text := head + "\n- [ ] uma tarefa\n\n## Comentários\n\n> [!comment] @ana · 2026-12-05 10:00 ^c1\n> Olá\n\n" +
		"> [!comment] @bia · 2026-12-05 11:00 ^c2\n> Outra\n\n> [!comment] @bia · 2026-12-05 12:00 ^c3\n> Mais uma\n"
	_ = os.WriteFile(abs, []byte(text), 0o644)
	if v.details == nil {
		v.details = map[string]*p2Detail{}
	}
	v.details[r.Path] = readP2Detail(text)
	v.panel.open, v.panel.focus = true, true
	m = kmPanelWindow(m, v, state)
	if row, _ := state["row"].(string); row != "" {
		for i, pr := range v.panelRows() {
			if pr.kind == row {
				v.panel.row = i
				break
			}
		}
	}
	if row, _ := state["row"].(string); row == "field" {
		v.panel.grid = true // the property rows are the grid's
		for i, pr := range v.panelRows() {
			if pr.kind == "field" {
				v.panel.row = i
				break
			}
		}
	}
	if c, ok := state["composer"].(bool); ok {
		m, _ = m.p2SheetOpen(v, c)
		if c {
			v.panel.sheet.setBody("oi")
		}
	}
	return m
}

// kmP2OpenCheck is project.open on a v2 book (from the screen or from
// any shell context with projects_model: 2): a project picker answered
// with its first row, then the screen on the expected view, scope and
// side.
func kmP2OpenCheck(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
	if c.expect.Args["pick"] == true {
		return want(m.popup != nil, "no project picker")
	}
	if m.popup != nil {
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = kmSettle(next.(Model), cmd)
	}
	v := kmP2(m)
	if v == nil {
		return fmt.Sprintf("no project screen (%q)", m.statusMsg+m.toastMsg)
	}
	if w := argS(c.expect.Args, "view"); w != "" {
		if got := string(v.viewID()); got != w {
			return fmt.Sprintf("view %s, want %s", got, w)
		}
	}
	if argS(c.expect.Args, "scope") == "all" && !v.overview {
		return "not the overview"
	}
	if l := argS(c.expect.Args, "lens"); l != "" && v.lens != l {
		return "lens " + v.lens
	}
	if argS(c.expect.Args, "split") == "vertical" && len(m.ws.leaves()) != b.panes+1 {
		return "not beside"
	}
	return ""
}

func kmP2Prompt(mode string) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == mode, "no %s prompt (%q)", mode, a.inputMode)
	}
}

// kmPrepP2 puts the screen where the command can show: a row with room
// above / below, a parent to clear, a parent to fold.
func kmPrepP2(m Model, cmd string, args map[string]any) Model {
	v := kmP2(m)
	if v == nil {
		return m
	}
	switch {
	case cmd == "project.filter.save":
		v.query = "type:task" // a filter to save
	case cmd == "cursor.up" || cmd == "cursor.top" || (cmd == "scroll.half" && argN(args, 1) < 0):
		m = kmKeys(m, "j", "j")
	case cmd == "cursor.left" && v.display == p2Board && v.tab == p2TabIssues:
		m = kmKeys(m, "l") // a column with one to its left
	case cmd == "board.card.move" && v.tab != p2TabCycle:
		// the second / first row of the "todo" group (room above, below
		// and a status before and after)
		n := 0
		for _, r := range v.shown() {
			if r.Status == "todo" {
				v.focus = r.Path
				if n++; n == 1+btoi(argS(args, "dir") == "up") {
					break
				}
			}
		}
	case cmd == "task.cancel" || cmd == "task.recurrence.edit":
		// the focused card gets a task to act on
		if r, ok := v.cur(); ok {
			abs := filepath.Join(v.root, filepath.FromSlash(r.Path))
			b, _ := os.ReadFile(abs)
			text := string(b) + "\n- [ ] uma tarefa\n"
			_ = os.WriteFile(abs, []byte(text), 0o644)
			if v.details == nil {
				v.details = map[string]*p2Detail{}
			}
			v.details[r.Path] = readP2Detail(text)
		}
	case cmd == "cycle.plan" && argS(args, "dir") == "out":
		m = kmKeys(m, "l") // the cycle's column, an issue planned there
	case cmd == "board.card.move" && v.tab == p2TabCycle:
		// the Backlog's first issue has one below
	case cmd == "issue.parent" && argS(args, "action") == "clear", cmd == "project.fold":
		for _, r := range v.shown() {
			if (cmd == "project.fold" && r.Rollup != nil) || (cmd != "project.fold" && r.Parent != "") {
				v.focus = r.Path
				break
			}
		}
	}
	return m
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// kmWaitFor lets a command that writes finish before the check; the
// others (timers) answer after the usual short wait.
func kmWaitFor(c kmCase) func() {
	if (c.Context != "projects2" && c.Context != "panel" && c.Context != "comments") || c.expect.Command == nil {
		return func() {}
	}
	switch *c.expect.Command {
	case "cycle.plan", "cycle.next", "cycle.prev", "cycle.active", "cycle.goto", "cycle.pick",
		"board.card.move", "project.item.toggle", "card.advance", "task.cancel", "task.cycle", "comment.resolve.toggle", "comment.send", "issue.parent", "history.undo", "history.redo", "project.date.shift", "project.item.yank", "project.filter.save":
		old := kmDrainWait
		kmDrainWait = 400 * time.Millisecond
		return func() { kmDrainWait = old }
	}
	return func() {}
}

// kmTUIGatesPicker are the `picker` cases the view picker gates (N1) and
// the folds (`h`, `l`, `<CR>` on a quarter header) the cycle picker gates (N3).
var kmTUIGatesPicker = map[string]bool{
	"km.picker.j.empty": true, "km.picker.j.query": true, "km.picker.q.query": true, "km.picker._3cC2dj3e_.query": true,
	"km.picker._3cC2dn3e_.query": true, "km.picker._3cUp3e_.query": true, "km.picker.G.empty": true, "km.picker._3cCR3e_": true,
	"km.picker._3cEsc3e_.query": true, "km.picker._3cEsc3e_.empty": true, "km.picker._3cBS3e_.query": true, "km.picker.q.empty": true,
	"km.picker.l.empty": true, "km.picker.h.empty": true, "km.picker._3cCR3e_.group": true,
}

// kmPickerFold: the picker's fold cases run on the cycle picker (the
// view picker has no groups).
var kmPickerFold = map[string]bool{"km.picker.l.empty": true, "km.picker.h.empty": true, "km.picker._3cCR3e_.group": true}

// kmCycleStep checks cycle.next / cycle.prev {n}: the viewed cycle
// moved by n from the one before (the default one when none was viewed
// yet), clamped, and Ciclo shows it.
func kmCycleStep(sign int) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		v := kmP2(m)
		if v == nil || a.p2.tab != p2TabCycle {
			return fmt.Sprintf("not in Ciclo (%q)", m.statusMsg)
		}
		ordered := cycOrdered(v.cycles)
		from := b.p2.cycIdx
		if from < 0 {
			from = projnav.DefaultIndex(ordered)
		}
		to, _ := projnav.StepCycle(len(ordered), from, sign*argN(c.expect.Args, 1))
		return want(a.p2.cycIdx == to, "viewed %d, want %d (from %d)", a.p2.cycIdx, to, from)
	}
}

// kmCycleGoto checks cycle.goto {n} and cycle.active: Ciclo on the
// cycle that carries the number (the default one), or the notice in place.
func kmCycleGoto(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
	v := kmP2(m)
	if v == nil || !v.cycLoaded {
		return "the cycles were not read"
	}
	ordered := cycOrdered(v.cycles)
	to := projnav.DefaultIndex(ordered)
	if _, ok := c.expect.Args["n"]; ok {
		i, nf := projnav.ResolveNumber(ordered, argN(c.expect.Args, 0))
		if nf != nil {
			return want(m.statusMsg == cycNotFound(argN(c.expect.Args, 0), nf) && a.p2.tab == b.p2.tab, "notice %q", m.statusMsg)
		}
		to = i
	}
	return want(a.p2.tab == p2TabCycle && a.p2.cycIdx == to, "tab %d viewed %d, want %d", a.p2.tab, a.p2.cycIdx, to)
}

// kmPickerChecks map the `picker` context's commands to the popup.
var kmPickerChecks = map[string]kmCheckFn{
	"palette.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup != nil && a.popCur != b.popCur && a.popQuery == b.popQuery, "cursor %d → %d", b.popCur, a.popCur)
	},
	"palette.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup != nil && a.popCur != b.popCur && a.popQuery == b.popQuery, "cursor %d → %d", b.popCur, a.popCur)
	},
	"cursor.bottom": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup != nil && a.popCur == len(m.popup.items)-1, "cursor %d", a.popCur)
	},
	"palette.run": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		v := kmP2(m)
		return want(m.popup == nil && v != nil && v.viewID() == projnav.ViewList, "the picked view did not open")
	},
	"picker.clear": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup != nil && b.popQuery != "" && a.popQuery == "", "query %q → %q", b.popQuery, a.popQuery)
	},
	// the cycle picker's quarters (§6.4): the group under the cursor
	// opens, closes or toggles
	"project.fold": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		p := m.popup
		if p == nil || p.build == nil || p.cur < 0 || p.items[p.cur].kind != "group" {
			return "not on a quarter of the cycle picker"
		}
		open := p.items[p.cur].open
		switch argS(c.expect.Args, "op") {
		case "open":
			return want(open, "still folded")
		case "close":
			return want(!open, "still open")
		}
		return want(a.popFolds != b.popFolds, "fold unchanged")
	},
	"palette.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup == nil && kmP2(m) != nil && a.p2.tab == b.p2.tab && a.p2.display == b.p2.display, "picker still open")
	},
}
