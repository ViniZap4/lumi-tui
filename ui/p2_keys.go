package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/ViniZap4/lumi-spec/go/projnav"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// p2Op is one op on the screen's book.
type p2Op func(op string, args map[string]any) (any, string, error)

func (v *p2View) opFn() p2Op {
	bookID, root, fn := v.bookID, v.root, Services.ProjectOp
	return func(op string, args map[string]any) (any, string, error) {
		if fn == nil {
			return nil, "", fmt.Errorf("%s", i18n.T(i18n.P2Unavailable))
		}
		return fn(bookID, root, op, args)
	}
}

// updateP2Pane routes a key to the focused pane's project screen; a key
// that moved the cursor makes it the person's cursor issue (§2).
func (m Model) updateP2Pane(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := m.ws.focus.p2
	before := v.focus
	mm, cmd := m.updateP2Key(msg)
	if v.focus != before && v.focus != "" && !isGroupStop(v.focus) {
		v.shared = v.focus
	}
	return mm, cmd
}

func (m Model) updateP2Key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	v := m.ws.focus.p2
	if m.notePrefix != "" && v.prefix == "" {
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
	}
	if m.notePrefix == "" && v.prefix == "" && !v.hints.on && v.tab == p2TabIssues && m.activeSheet() != nil {
		// the sheet has the keyboard (context `comments`): typed text
		// keeps its runes, a paste arrives whole
		if mm, cmd, ok := m.p2SheetKey(v, msg); ok {
			return mm, cmd
		}
	}
	switch key {
	case "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l":
		// SPEC-NAVEGACAO-PROJETOS §3.2: toward the docked panel (or back
		// to the body) before the neighbour panes
		if m.notePrefix == "" && v.prefix == "" && !v.hints.on {
			if mm, cmd, ok := m.p2Spatial(v, key[len(key)-1:], m.paneNav); ok {
				return mm, cmd
			}
		}
	}
	if mm, cmd, ok := m.p2Key(v, key); ok {
		return mm, cmd
	}
	switch key {
	case "ctrl+w", "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l", "ctrl+c", "-":
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
	}
	if mm, cmd, ok := m.globalKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// p2Key runs one key of the screen; ok=false lets the host handle it.
func (m Model) p2Key(v *p2View, key string) (Model, tea.Cmd, bool) {
	if v.hints.on {
		mm, cmd := m.p2HintKey(v, key)
		return mm, cmd, true
	}
	if v.panel.open && v.panel.focus && v.tab == p2TabIssues && v.prefix == "" {
		// SPEC-NAVEGACAO-PROJETOS §3.1: the focused zone owns its keys; a
		// key the panel does not bind is refused there, never passed on
		// to the board behind it (a refused prefix takes its next key)
		if pre := v.swallow; pre != "" {
			v.swallow = ""
			if pre == "g" && p2ShellG[key] {
				// the shell's g layer (g b, g s) is not the board's: it passes
				m.notePrefix = "g"
				if mm, cmd, ok := m.commonNoteKey(key); ok {
					return mm, cmd, true
				}
				m.notePrefix = ""
			}
			m.p2Refuse(v, i18n.T(i18n.PnavPanelRefuse, pre+" "+keyGlyph(key)))
			return m, nil, true
		}
		if mm, cmd, ok := m.p2PanelKey(v, key); ok {
			return mm, cmd, true
		}
		if key == "g" {
			v.swallow = "g" // pending: g b / g s go to the shell, g a and the rest refuse
			return m, nil, true
		}
		if !p2PanelPass[key] {
			if p2PanelPrefix[key] {
				v.swallow = key
			}
			m.p2Refuse(v, i18n.T(i18n.PnavPanelRefuse, keyGlyph(key)))
			return m, nil, true
		}
	}
	if pm := v.confirmMove; pm != nil {
		v.confirmMove = nil
		if key == "y" || key == "enter" {
			mm, cmd := m.p2MoveTo(v, pm.row, pm.to, "")
			return mm, cmd, true
		}
		m.statusMsg = i18n.T(i18n.BoardCancelled)
		return m, nil, true
	}
	if v.confirm {
		v.confirm = false
		if key == "y" || key == "enter" {
			mm, cmd := m.p2Cancel(v)
			return mm, cmd, true
		}
		m.statusMsg = i18n.T(i18n.BoardCancelled)
		return m, nil, true
	}
	if v.prefix != "" {
		return m.p2PrefixKey(v, key)
	}
	// E12: `1`–`6` pick a view at once in every view; a count starts with
	// `7`–`9` and later digits (0 included) continue it, capped at 9999
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		if v.count != "" {
			if len(v.count) < 4 {
				v.count += key
			}
			return m, nil, true
		}
		switch {
		case key[0] >= '1' && key[0] <= '6':
			id, _ := projnav.ByDigit(int(key[0] - '0'))
			mm, cmd := m.p2SetView(v, id)
			return mm, cmd, true
		case key[0] >= '7':
			v.count = key
		}
		return m, nil, true
	}
	n := 1
	if v.count != "" {
		n, _ = strconv.Atoi(v.count)
		n = max(1, n)
	}
	v.count = ""
	// the keys every view shares
	switch key {
	case "v":
		m.p2ViewPicker(v)
		m.p2VNotice()
		return m, nil, true
	case "R":
		// transitional alias of 6 for one release, with its notice
		mm, cmd := m.p2SetView(v, projnav.ViewReports)
		mm.statusMsg = i18n.T(i18n.PnavRNotice)
		return mm, cmd, true
	case "g", "]", "[":
		v.prefix = key
		return m, nil, true
	case ":":
		m.showInput, m.inputMode, m.inputValue = true, "p2cmd", ""
		return m, nil, true
	case "esc":
		// §3.3, the ladder: the selection, then the panel, then nothing
		// (consumed silently; Esc never clears the filter nor leaves)
		switch {
		case v.visual:
			v.visual = false
		case v.panel.open:
			v.panel.open, v.panel.focus, v.panel.zoom = false, false, false
		}
		return m, nil, true
	case "q":
		m.ws.focus.p2, m.ws.focus.projOff = nil, true
		m.statusMsg = i18n.T(i18n.ProjViewIs, m.ws.focus.modeLabel())
		return m, nil, true
	}
	switch v.tab {
	case p2TabRoadmap:
		return m.p2RoadmapKey(v, key, n)
	case p2TabCycle, p2TabReports:
		return m.p2SoonKey(v, key)
	}
	switch key {
	case "j", "down":
		v.moveBy(n)
	case "k", "up":
		v.moveBy(-n)
	case "G":
		v.focusEnd(true)
	case "ctrl+d":
		v.moveBy(max(1, m.contentHeight()/2))
	case "ctrl+u":
		v.moveBy(-max(1, m.contentHeight()/2))
	case "h", "left", "l", "right":
		d := 1
		if key == "h" || key == "left" {
			d = -1
		}
		m.p2Sideways(v, d, n)
	case "d", "y", "z", "s":
		v.prefix = key
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "p2filter", v.query
	case "n", "N":
		d := 1
		if key == "N" {
			d = -1
		}
		v.moveWrap(d)
	case "enter", "o":
		mm, cmd := m.p2Open(v, key == "o")
		return mm, cmd, true
	case "x":
		mm, cmd := m.p2Advance(v)
		return mm, cmd, true
	case "X":
		mm, cmd := m.p2CancelTask(v)
		return mm, cmd, true
	case "C":
		mm, cmd := m.p2SheetOpen(v, true)
		return mm, cmd, true
	case "tab", "shift+tab":
		mm, cmd := m.p2PanelToggle(v)
		return mm, cmd, true
	case "H", "L":
		// SPEC-QUADRO-VIVO §4.1: follow the transitions (reopen fallback,
		// policy); a visual range and the tree keep the registry step
		if !v.visual && v.display != p2Tree {
			mm, cmd := m.p2FlowKey(v, key, n)
			return mm, cmd, true
		}
		d := 1
		if key == "H" {
			d = -1
		}
		mm, cmd := m.p2Shift(v, d*n)
		return mm, cmd, true
	case "J", "K":
		if !v.visual && v.display == p2Board {
			mm, cmd := m.p2FlowKey(v, key, n)
			return mm, cmd, true
		}
		d := 1
		if key == "K" {
			d = -1
		}
		mm, cmd := m.p2Reorder(v, d)
		return mm, cmd, true
	case "m":
		mm, cmd := m.p2StatusPick(v)
		return mm, cmd, true
	case "t":
		mm, cmd := m.p2TypePick(v)
		return mm, cmd, true
	case "p":
		return m.p2Prompt(v, "projects", "projects"), nil, true
	case ">":
		return m.p2Prompt(v, "parent", "parent"), nil, true
	case "<":
		mm, cmd := m.p2SetField(v, "parent", nil)
		return mm, cmd, true
	case "c":
		return m.p2Prompt(v, "cycle", "cycle"), nil, true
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

// p2PanelPass are the keys the focused panel leaves to the screen and
// the shell: the global layer and the verbs on the panel's own issue
// (SPEC-NAVEGACAO-PROJETOS §3.1). Anything else is refused there.
var p2PanelPass = map[string]bool{
	" ": true, "?": true, ",": true, ":": true, "-": true, "/": true, "f": true, "F": true, "u": true, "ctrl+r": true,
	"e": true, "i": true, "a": true, "A": true, "o": true, "m": true, "t": true, "p": true, "c": true, ">": true, "<": true,
	"y": true, "q": true, "ctrl+w": true, "ctrl+h": true, "ctrl+j": true, "ctrl+k": true, "ctrl+l": true, "ctrl+c": true,
	"ctrl+o": true,
}

// p2ShellG are the shell's `g` chords the focused panel lets through
// (§3.1: prefixes belong to the shell); `g a` and the board's refuse.
var p2ShellG = map[string]bool{"b": true, "s": true}

// p2PanelPrefix are the refused keys that start a chord on the board: the
// chord's second key is refused with them (`] c`, `g a`).
var p2PanelPrefix = map[string]bool{"]": true, "[": true, "s": true, "z": true, "d": true}

// p2Refuse is a key the focused zone refuses (§3.1, §3.2 edges): consumed,
// with a margin notice (the terminal has no shake; the notice is the
// Reduce Motion form of it).
func (m *Model) p2Refuse(v *p2View, notice string) {
	v.refused++
	m.statusMsg = notice
}

// p2Sideways is h / l: Quadro columns, Árvore folds; the first and last
// column and a Lista root refuse with their notice.
func (m *Model) p2Sideways(v *p2View, d, n int) {
	switch v.display {
	case p2Board:
		l := v.layout()
		from, _ := v.focusColumn(l)
		for i := 0; i < n; i++ {
			v.moveCol(d)
		}
		if to, _ := v.focusColumn(v.layout()); to == from && from >= 0 {
			m.p2Refuse(v, i18n.T(map[bool]i18n.Key{true: i18n.PnavFirstColumn, false: i18n.PnavLastColumn}[d < 0]))
		}
	case p2Tree:
		v.fold(map[bool]string{true: "zc", false: "zo"}[d < 0])
	default:
		if !v.foldGroup(d < 0) && d < 0 {
			m.p2Refuse(v, i18n.T(i18n.PnavTopLevel))
		}
	}
}

// foldGroup is Lista's h / l (§7, as in Árvore): h folds the group under
// the cursor and puts the cursor on its header; l on a folded header
// opens it, the cursor on its first issue. False when there is nothing
// to fold (no groups, or h on a folded header: the top level).
func (v *p2View) foldGroup(close bool) bool {
	l := v.layout()
	if isGroupStop(v.focus) {
		if close {
			return false
		}
		key := v.focus
		delete(v.gfold, key)
		l = v.layout()
		rows := v.shown()
		for k, ln := range l.lines {
			if ln.gkey == key {
				for _, x := range l.lines[k+1:] {
					if x.row >= 0 {
						v.focus = rows[x.row].Path
					}
					break
				}
			}
		}
		return true
	}
	if !close {
		return true // an open group: nothing to unfold
	}
	key := ""
	for _, ln := range l.lines {
		if ln.row < 0 {
			key = ln.gkey
			continue
		}
		if r := v.shown()[ln.row]; r.Path == v.focus && key != "" {
			v.gfold[key] = true
			v.focus = key
			return true
		}
	}
	return false
}

// p2PrefixKey is the second key of a chord (`g`, `]`, `[`, `d`, `y`, `z`,
// `s`) and the `g`-digits machine (§6.3, D4): after `g` a digit 1–9
// starts a cycle number, `Enter` jumps, `Esc` drops it and any other key
// drops it and is handled alone. An unknown second key drops the prefix
// and is handled alone (§3.1: prefixes belong to the shell).
func (m Model) p2PrefixKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	pre := v.prefix
	if pre == "g" || len(v.gkeys) > 0 {
		seq := v.gkeys
		if len(seq) == 0 {
			seq = []string{"g"}
		}
		res := projnav.GotoKeys(append(append([]string(nil), seq...), vimKeyName(key)))
		switch res.Result {
		case "pending":
			v.gkeys, v.prefix = append(seq, vimKeyName(key)), res.Text
			return m, nil, true
		case "goto":
			v.gkeys, v.prefix = nil, ""
			mm, cmd := m.p2CycleSoon(v)
			return mm, cmd, true
		case "cancel":
			v.gkeys, v.prefix = nil, ""
			return m, nil, true
		case "drop":
			v.gkeys, v.prefix = nil, ""
			return m.p2Key(v, key)
		}
		v.gkeys = nil
	}
	v.prefix = ""
	switch pre + key {
	case "gg":
		v.count = ""
		if v.tab == p2TabRoadmap {
			v.rcur = 0
			v.roadMoved()
		} else {
			v.focusEnd(false)
		}
		return m, nil, true
	case "ga", "[c", "]c", "[C", "]C":
		// the sprint ruler and cycle.active are N3: Ciclo answers in place
		mm, cmd := m.p2CycleSoon(v)
		return mm, cmd, true
	case "]v", "[v":
		d := 1
		if pre == "[" {
			d = -1
		}
		mm, cmd := m.p2SetView(v, projnav.StepView(v.viewID(), d))
		return mm, cmd, true
	}
	if v.tab == p2TabIssues {
		switch pre + key {
		case "gS":
			mm, cmd := m.p2StatusPick(v)
			return mm, cmd, true
		case "gt":
			mm, cmd := m.p2Advance(v)
			return mm, cmd, true
		case "dd":
			if len(v.selection()) == 0 {
				return m, nil, true
			}
			v.confirm = true
			m.statusMsg = i18n.N(i18n.P2CancelConfirm, len(v.selection()))
			return m, nil, true
		case "yy":
			mm, cmd := m.p2Yank(v)
			return mm, cmd, true
		case "zo", "zc", "za":
			v.fold(key)
			return m, nil, true
		case "sb", "sc", "sm", "so", "sn", "sa":
			mm, cmd := m.p2Lens(v, map[string]string{"b": "backlog", "c": "cycle", "m": "mine", "o": "open", "n": "none", "a": "all"}[key])
			return mm, cmd, true
		case "sg":
			m.p2GroupPicker(v)
			return m, nil, true
		case "ss":
			mm, cmd := m.p2SaveFilter(v)
			return mm, cmd, true
		}
	}
	if pre == "g" {
		// the shell's g layer (g b, g s)
		m.notePrefix = "g"
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd, true
		}
		m.notePrefix = ""
	}
	if key == "esc" {
		return m, nil, true // Esc only drops the chord
	}
	return m.p2Key(v, key)
}

// vimKeyName is a Bubbletea key in the vectors' Vim notation.
func vimKeyName(key string) string {
	switch key {
	case "enter":
		return "<CR>"
	case "esc":
		return "<Esc>"
	case " ":
		return "<Space>"
	case "tab":
		return "<Tab>"
	}
	return key
}

// p2CycleSoon answers a cycle key before Ciclo lands (N3): the notice,
// in place (never a toast).
func (m Model) p2CycleSoon(v *p2View) (Model, tea.Cmd) {
	m.statusMsg = i18n.T(i18n.PnavSoon, p2ViewLabel(projnav.ViewCycle))
	return m, nil
}

// p2SoonKey is a key on a view that is not built yet (Ciclo, Relatórios):
// the shared keys above still work, Tab has no issue to open and the rest
// goes to the shell.
func (m Model) p2SoonKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	switch key {
	case "tab", "shift+tab":
		// Relatórios has no issue; Ciclo has one once it lands (N3): until
		// then its body has no cursor, so Tab says the view is coming
		notice := i18n.T(i18n.PnavNoIssueHere)
		if v.tab == p2TabCycle {
			notice = i18n.T(i18n.PnavSoon, p2ViewLabel(projnav.ViewCycle))
		}
		m.p2Refuse(v, notice)
		return m, nil, true
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "p2filter", v.query
		if v.tab == p2TabReports {
			m.statusMsg = i18n.T(i18n.PnavFilterNoRep)
		}
		return m, nil, true
	}
	if p2SoonPass[key] {
		return m, nil, false
	}
	return m, nil, true // the body has nothing to act on: consumed quietly
}

// p2SoonPass are the shell keys an "em breve" body leaves to the host.
var p2SoonPass = map[string]bool{" ": true, "?": true, ",": true, "-": true, "f": true, "F": true, "ctrl+w": true,
	"ctrl+h": true, "ctrl+j": true, "ctrl+k": true, "ctrl+l": true, "ctrl+c": true, "ctrl+o": true}

// p2VNotice is the one-release notice of `v` (§8, SPEC-KEYMAP §4.11): on
// the first `v` press on this device it says v now opens the views (it
// no longer cycles the displays), then never again.
func (m *Model) p2VNotice() {
	const id = "pnav.v"
	if m.cfg == nil || m.cfg.NoticeSeen(id) {
		return
	}
	m.cfg.MarkNotice(id)
	m.persist(func(c *config.Config) { c.MarkNotice(id) })
	m.statusMsg = i18n.T(i18n.PnavVNotice)
}

// p2ViewPicker is `v`: the six views with their digits, then Visão geral
// (context `picker`; the digit picks at once).
func (m *Model) p2ViewPicker(v *p2View) {
	pop := &popup{title: i18n.T(i18n.PnavPickerTitle), picker: true}
	for i, id := range projnav.Views {
		pop.items = append(pop.items, popItem{key: strconv.Itoa(i + 1), label: p2ViewLabel(id), value: string(id)})
		if id == v.viewID() {
			pop.cur = i
		}
	}
	pop.items = append(pop.items, popItem{label: i18n.T(i18n.PnavViewOverview), value: "overview"})
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		if it.value == "overview" {
			return m.openProject2("overview", false)
		}
		return m.p2SetView(p, projnav.View(it.value))
	}
	m.openPopup(pop)
}

// moveWrap is n / N: the next / previous row, wrapping.
func (v *p2View) moveWrap(d int) {
	l := v.layout()
	if len(l.order) == 0 {
		return
	}
	rows := v.shown()
	k := 0
	for i, r := range l.order {
		if rows[r].Path == v.focus {
			k = i
		}
	}
	v.focus = rows[l.order[(k+d+len(l.order))%len(l.order)]].Path
}

// fold is zo / zc / za on the focused row of the tree (only parents fold).
func (v *p2View) fold(key string) {
	if v.display != p2Tree {
		return
	}
	r, ok := v.cur()
	if !ok {
		return
	}
	has := false
	for i, x := range v.tree {
		if x.Path == r.Path && i+1 < len(v.tree) && v.tree[i+1].Depth > x.Depth {
			has = true
		}
	}
	if !has {
		return
	}
	switch key {
	case "zo":
		delete(v.folded, r.Path)
	case "zc":
		v.folded[r.Path] = true
	default:
		if v.folded[r.Path] {
			delete(v.folded, r.Path)
		} else {
			v.folded[r.Path] = true
		}
	}
}

var p2GroupNames = []i18n.Key{i18n.P2GroupStatus, i18n.P2GroupFlat, i18n.P2GroupProject, i18n.P2GroupType, i18n.P2GroupCycle, i18n.P2GroupParent}

func (v *p2View) groupName() string {
	return i18n.T(p2GroupNames[clamp(v.group, 0, p2GroupCount-1)])
}

// p2GroupPicker is `s g` (§7): a small picker of the groupings
// (categoria · nenhum · projeto · tipo · ciclo · pai) instead of cycling.
// Grouping applies to Lista; elsewhere the picker still sets it and says
// so ("agrupar: só na Lista").
func (m *Model) p2GroupPicker(v *p2View) {
	pop := &popup{title: i18n.T(i18n.P2GroupTitle), picker: true, cur: clamp(v.group, 0, p2GroupCount-1)}
	for i, k := range p2GroupNames {
		pop.items = append(pop.items, popItem{label: i18n.T(k), value: strconv.Itoa(i)})
	}
	if v.display != p2List {
		m.statusMsg = i18n.T(i18n.P2GroupListOnly)
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		g, _ := strconv.Atoi(it.value)
		if g != p.group {
			if isGroupStop(p.focus) {
				p.focus = p.shared
			}
			p.group = clamp(g, 0, p2GroupCount-1)
			p.fixFocus()
		}
		m.statusMsg = i18n.T(i18n.P2GroupedBy, p.groupName())
		if p.display != p2List {
			m.statusMsg = i18n.T(i18n.P2GroupListOnly)
		}
		return m, nil
	}
	m.openPopup(pop)
}

// p2SaveFilter is `s s` (§7): the current filter becomes the project's
// default, one note.meta.set of the project note's `filter` (an empty
// filter removes it; the server checks note.write).
func (m Model) p2SaveFilter(v *p2View) (Model, tea.Cmd) {
	q := strings.TrimSpace(v.query)
	if q == "" && noteFilterKey(m.absOf(v.projPath)) == "" {
		m.statusMsg = i18n.T(i18n.P2FilterCleared)
		return m, nil
	}
	args := map[string]any{"set": map[string]any{"filter": q}, NoteArg: v.projPath}
	note := i18n.T(i18n.P2FilterSaved)
	if q == "" {
		args = map[string]any{"unset": []any{"filter"}, NoteArg: v.projPath}
		note = i18n.T(i18n.P2FilterCleared)
	}
	return m.p2Write(v, note, "", func(do p2Op) (string, error) {
		_, cs, err := do("note.meta.set", args)
		return cs, err
	})
}

// --- views ------------------------------------------------------------------------

// p2SetView switches the screen to view id (SPEC-NAVEGACAO-PROJETOS §2):
// the cursor issue, filter, lens, grouping and the open panel survive;
// the view is remembered per project on this device and the pane's
// history entry is updated, never pushed (§5). Ciclo and Relatórios show
// their "em breve" body until N3.
func (m Model) p2SetView(v *p2View, id projnav.View) (Model, tea.Cmd) {
	tab, display := p2TabOf(id, v.display)
	if tab == v.tab && display == v.display {
		return m, nil
	}
	v.tab, v.display, v.visual = tab, display, false
	if tab != p2TabIssues {
		v.panel.focus = false // no panel there: the body keeps the keys
	}
	key, s := v.displayKey(), string(id)
	if m.cfg != nil {
		m.cfg.SetProjectDisplay(key, s)
	}
	m.persist(func(c *config.Config) { c.SetProjectDisplay(key, s) })
	switch {
	case tab == p2TabRoadmap:
		v.roadEnter = true
		return m, m.loadP2(v)
	case tab != p2TabIssues:
		return m, nil // the issue rows stay for the way back
	case !v.loaded || v.shape != map[bool]string{true: "tree", false: "flat"}[display == p2Tree]:
		return m, m.loadP2(v)
	}
	v.fixFocus()
	return m, nil // the same rows, another arrangement
}

func (m Model) p2Lens(v *p2View, lens string) (Model, tea.Cmd) {
	v.lens = lens
	m.statusMsg = i18n.T(i18n.P2LensIs, lens)
	return m, m.loadP2(v)
}

// --- opening an issue -------------------------------------------------------------

// p2Open is Enter / o: the issue note here, or beside.
func (m Model) p2Open(v *p2View, split bool) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		m.statusMsg = i18n.T(i18n.ProjNothingToOpen)
		return m, nil
	}
	note, _ := filesystem.ReadNote(m.absOf(r.Path)) // a note with broken frontmatter still opens
	if note == nil {
		return m, m.showToast(i18n.T(i18n.ProjNoteNotFound, r.Path), ToastError, 3*time.Second)
	}
	m.syncFocusOut()
	if split {
		cmd := m.splitWith(note, "vsplit")
		m.ws.focus.proj, m.ws.focus.cal, m.ws.focus.p2 = nil, nil, nil
		return m, tea.Batch(cmd, m.shapeCmd())
	}
	return m, tea.Batch(m.openNoteIn(note, "replace"), m.shapeCmd())
}

// --- writes ------------------------------------------------------------------------

// p2Write runs fn off the UI thread and reloads; the changeset ids it
// returns (comma-joined) are what `u` reverts.
func (m Model) p2Write(v *p2View, note, focus string, fn func(do p2Op) (string, error)) (Model, tea.Cmd) {
	do := v.opFn()
	return m, func() tea.Msg {
		cs, err := fn(do)
		return p2DoneMsg{v: v, changeset: cs, focus: focus, err: err, note: note}
	}
}

// joinCS collects the changeset ids of a batch of writes.
func joinCS(ids []string) string {
	var out []string
	for _, id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	return strings.Join(out, ",")
}

// p2Each applies one write per selected issue.
func (m Model) p2Each(v *p2View, note string, rows []p2Row, op string, args func(r p2Row) map[string]any) (Model, tea.Cmd) {
	if len(rows) == 0 {
		return m, nil
	}
	focus := v.focus
	return m.p2Write(v, note, focus, func(do p2Op) (string, error) {
		var ids []string
		for _, r := range rows {
			if r.Ghost {
				continue
			}
			_, cs, err := do(op, args(r))
			if err != nil {
				return joinCS(ids), err
			}
			ids = append(ids, cs)
		}
		return joinCS(ids), nil
	})
}

// p2Shift is H / L: the status n places back / forward in the registry.
func (m Model) p2Shift(v *p2View, d int) (Model, tea.Cmd) {
	rows := v.selection()
	return m.p2Each(v, "", rows, "issue.move", func(r p2Row) map[string]any {
		i := v.statusIndex(r.Status)
		if i < 0 {
			i = 0
		}
		return map[string]any{"issue": r.ref(), "status": v.statuses[clamp(i+d, 0, len(v.statuses)-1)].ID}
	})
}

// p2Reorder is J / K: one place down / up among the neighbours of the
// same group (the column on the board, the status group in the list).
func (m Model) p2Reorder(v *p2View, d int) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	rows := v.shown()
	var peers []int
	l := v.layout()
	if v.display == p2Board {
		for _, c := range l.cols {
			for _, i := range c.rows {
				if rows[i].Path == r.Path {
					peers = c.rows
				}
			}
		}
	} else {
		for _, i := range l.order {
			if rows[i].Status == r.Status {
				peers = append(peers, i)
			}
		}
	}
	k := -1
	for i, x := range peers {
		if rows[x].Path == r.Path {
			k = i
		}
	}
	if k < 0 || k+d < 0 || k+d >= len(peers) {
		return m, nil
	}
	other := rows[peers[k+d]]
	arg := "after"
	if d < 0 {
		arg = "before"
	}
	return m.p2Write(v, "", r.Path, func(do p2Op) (string, error) {
		_, cs, err := do("issue.move", map[string]any{"issue": r.ref(), arg: other.ref()})
		return cs, err
	})
}

// p2Toggle is x: done, or reopened.
func (m Model) p2Toggle(v *p2View) (Model, tea.Cmd) {
	return m.p2Each(v, "", v.selection(), "issue.move", func(r p2Row) map[string]any {
		return map[string]any{"issue": r.ref(), "status": v.toggleStatus(r)}
	})
}

// toggleStatus is the status x moves r to: the first done status, or the
// default open one when r is closed.
func (v *p2View) toggleStatus(r p2Row) string {
	if r.Category == "done" || r.Category == "canceled" {
		for _, s := range v.statuses {
			if s.Default {
				return s.ID
			}
		}
		for _, s := range v.statuses {
			if s.Category != "done" && s.Category != "canceled" {
				return s.ID
			}
		}
	}
	return v.firstOf("done")
}

// firstOf is the first status of a category ("" none).
func (v *p2View) firstOf(cat string) string {
	for _, s := range v.statuses {
		if s.Category == cat {
			return s.ID
		}
	}
	return ""
}

// p2Cancel is dd (after the confirm): the first canceled status; the file
// is never deleted.
func (m Model) p2Cancel(v *p2View) (Model, tea.Cmd) {
	to := v.firstOf("canceled")
	if to == "" {
		m.statusMsg = i18n.T(i18n.P2NoCanceled)
		return m, nil
	}
	v.visual = false
	return m.p2Each(v, "", v.selection(), "issue.move", func(r p2Row) map[string]any {
		return map[string]any{"issue": r.ref(), "status": to}
	})
}

// p2SetField is one issue.set on every selected issue.
func (m Model) p2SetField(v *p2View, field string, value any) (Model, tea.Cmd) {
	return m.p2Each(v, "", v.selection(), "issue.set", func(r p2Row) map[string]any {
		return map[string]any{"issue": r.ref(), "field": field, "value": value}
	})
}

// p2StatusPick is m / gS: the registry's statuses in a picker.
func (m Model) p2StatusPick(v *p2View) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		m.statusMsg = i18n.T(i18n.ProjGSPickIssue)
		return m, nil
	}
	if !v.visual {
		// SPEC-QUADRO-VIVO §4.3: the flow-aware "mover para"
		return m.p2MovePicker(v, r, nil)
	}
	pop := &popup{title: i18n.T(i18n.ProjStatusTitle, r.ref())}
	for i, s := range v.statuses {
		k := ""
		if i < 9 {
			k = strconv.Itoa(i + 1)
		}
		pop.items = append(pop.items, popItem{key: k, label: s.Name, value: s.ID})
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		return m.p2Each(p, "", p.selection(), "issue.move", func(r p2Row) map[string]any {
			return map[string]any{"issue": r.ref(), "status": it.value}
		})
	}
	m.openPopup(pop)
	return m, nil
}

// p2TypePick is t: the registry's types in a picker.
func (m Model) p2TypePick(v *p2View) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	pop := &popup{title: i18n.T(i18n.P2TypeTitle, r.ref())}
	for i, t := range v.types {
		k := ""
		if i < 9 {
			k = strconv.Itoa(i + 1)
		}
		pop.items = append(pop.items, popItem{key: k, label: t.Name, value: t.ID, glyph: strings.TrimRight(iconGlyph(v.typeStyle(t.ID).Icon), " ")})
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedP2()
		if p == nil {
			return m, nil
		}
		return m.p2SetField(p, "type", it.value)
	}
	m.openPopup(pop)
	return m, nil
}

// focusedP2 is the project screen taking keys (nil none).
func (m Model) focusedP2() *p2View {
	if m.ws != nil && m.ws.focus != nil {
		return m.ws.focus.p2
	}
	return nil
}

// p2Prompt opens the edit prompt of a field, with its current value.
func (m Model) p2Prompt(v *p2View, field, label string) Model {
	r, ok := v.cur()
	if !ok {
		return m
	}
	val := ""
	switch field {
	case "projects":
		var ps []string
		for _, p := range r.Projects {
			ps = append(ps, linkLabel(p))
		}
		val = strings.Join(ps, ", ")
	case "parent":
		val = linkLabel(r.Parent)
	case "cycle":
		val = linkLabel(r.Cycle)
	case "release":
		val = linkLabel(r.Release)
	}
	m.showInput, m.inputMode, m.inputValue = true, "p2set:"+field, val
	return m
}

// p2Yank is yy: the issue's link on the clipboard.
func (m Model) p2Yank(v *p2View) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	name := strings.TrimSuffix(linkLabel(r.Path), ".md")
	link := "[[" + name + "]]"
	if m.linkStyle() != "wiki" {
		link = "[" + name + "](<" + r.Path + ">)"
	}
	if err := projClipboard(link); err != nil {
		return m, m.showToast(i18n.T(i18n.ProjCopyErr, err.Error()), ToastError, 3*time.Second)
	}
	m.statusMsg = i18n.T(i18n.ProjLinkCopied, link)
	return m, nil
}

// p2Undo is u / ⌃r: the last write's changesets reverted (redone).
func (m Model) p2Undo(v *p2View, redo bool) (Model, tea.Cmd) {
	from, to := &v.undo, &v.redo
	if redo {
		from, to = &v.redo, &v.undo
	}
	if len(*from) == 0 {
		m.statusMsg = i18n.T(map[bool]i18n.Key{false: i18n.ProjNothingUndo, true: i18n.ProjNothingRedo}[redo])
		return m, nil
	}
	group := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	undo := Services.Undo
	bookID, root := v.bookID, v.root
	return m, func() tea.Msg {
		if undo == nil {
			return p2DoneMsg{v: v, err: fmt.Errorf("%s", i18n.T(i18n.P2Unavailable))}
		}
		ids := strings.Split(group, ",")
		var back []string
		for i := len(ids) - 1; i >= 0; i-- {
			id, err := undo(bookID, root, ids[i])
			if err != nil {
				*from = append(*from, group)
				return p2DoneMsg{v: v, err: err}
			}
			back = append(back, id)
		}
		*to = append(*to, joinCS(back))
		return p2DoneMsg{v: v, undo: true}
	}
}

// --- prompts ------------------------------------------------------------------------

// p2Submit handles the screen's prompts.
func (m Model) p2Submit(mode, value string) (tea.Model, tea.Cmd) {
	v := m.focusedP2()
	if v == nil {
		return m, nil
	}
	value = strings.TrimSpace(value)
	switch {
	case mode == "p2filter":
		v.query = value
		return m, m.loadP2(v)
	case mode == "p2add" || mode == "p2addchild":
		if value == "" {
			return m, nil
		}
		parent := ""
		if mode == "p2addchild" {
			if r, ok := v.cur(); ok {
				parent = r.ref()
			}
		}
		return m.p2Create(v, value, parent)
	case mode == "p2edit":
		if value == "" {
			return m, nil
		}
		return m.p2SetField(v, "title", value)
	case mode == "p2cmd":
		return m.p2Command(v, value)
	case strings.HasPrefix(mode, "p2link:"):
		return m.p2LinkSubmit(v, mode, value)
	case strings.HasPrefix(mode, "p2set:"):
		field := strings.TrimPrefix(mode, "p2set:")
		var val any
		switch low := strings.ToLower(value); {
		case value == "" || value == "-" || low == "nenhum" || low == "none":
			val = nil
		case field == "projects":
			var l []any
			for _, x := range strings.Split(value, ",") {
				if x = strings.TrimSpace(x); x != "" {
					l = append(l, x)
				}
			}
			val = l
		default:
			val = value
		}
		return m.p2SetField(v, field, val)
	}
	return m, nil
}

// p2Create is quick capture: the line of SPEC-PROJECTS-V2 §6.1 parsed by
// the shared ParseCapture, created after the cursor's issue.
func (m Model) p2Create(v *p2View, line, parent string) (Model, tea.Cmd) {
	cap := ops.ParseCapture(line, v.types)
	if strings.TrimSpace(cap.Title) == "" {
		return m, nil
	}
	a := map[string]any{"title": cap.Title}
	projects := []any{}
	for _, p := range cap.Projects {
		projects = append(projects, p)
	}
	if v.overview && len(projects) == 0 {
		m.statusMsg = i18n.T(i18n.P2NeedProject)
		return m, nil
	}
	if !v.overview && len(projects) == 0 {
		projects = append(projects, strings.TrimSuffix(v.projPath, ".md"))
	}
	a["projects"] = projects
	set := func(k, s string) {
		if s != "" {
			a[k] = s
		}
	}
	set("type", cap.Type)
	set("assignee", cap.Assignee)
	set("priority", cap.Priority)
	set("parent", firstNonEmptyStr(cap.Parent, parent))
	if len(cap.Labels) > 0 {
		ls := []any{}
		for _, l := range cap.Labels {
			ls = append(ls, l)
		}
		a["labels"] = ls
	}
	if cap.Est != nil {
		a["est"] = *cap.Est
	}
	if r, ok := v.cur(); ok && parent == "" {
		a["after"] = r.ref()
	}
	note := ""
	if len(cap.Warnings) > 0 {
		note = strings.Join(cap.Warnings, "; ")
	}
	return m.p2Write(v, note, "", func(do p2Op) (string, error) {
		_, cs, err := do("issue.create", a)
		return cs, err
	})
}

func firstNonEmptyStr(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// p2Command is `:`: `filter <q>`, `display list|board|tree`, `issue new <line>`.
func (m Model) p2Command(v *p2View, line string) (tea.Model, tea.Cmd) {
	// the shared command words (§6.3, §8): :ciclo / :cycle, :nota / :note,
	// :regras / :rules, :adotar / :adopt
	if c, ok := projnav.ParseCommand(line); ok {
		switch c.ID {
		case "project.note":
			return m.p2NoteSource()
		case "project.tab":
			return m.p2SetView(v, projnav.ViewCycle)
		}
		mm, cmd := m.p2CycleSoon(v)
		if c.ID == "project.rules" || c.ID == "project.adopt" {
			word, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ":")), " ")
			mm.statusMsg = i18n.T(i18n.PnavSoon, ":"+word)
		}
		return mm, cmd
	}
	word, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(word) {
	case "filter", "filtro":
		v.query = rest
		return m, m.loadP2(v)
	case "display", "exibir", "lista", "quadro", "arvore", "árvore", "board", "tree", "list":
		name := strings.ToLower(firstNonEmptyStr(rest, word))
		for id, alias := range map[projnav.View][]string{projnav.ViewList: {"list", "lista"}, projnav.ViewBoard: {"board", "quadro"}, projnav.ViewTree: {"tree", "arvore", "árvore"}} {
			for _, a := range alias {
				if name == a {
					return m.p2SetView(v, id)
				}
			}
		}
	case "issue", "i":
		sub, text, _ := strings.Cut(rest, " ")
		if sub == "new" || sub == "nova" {
			return m.p2Create(v, strings.TrimSpace(text), "")
		}
	}
	m.statusMsg = i18n.T(i18n.CoreUnknownCommand, line)
	return m, nil
}

// p2NoteSource is `Space v s` / `:nota`: the project note's source in the
// pane (the screen steps aside; q in the note's reader brings it back
// through the project keys as before).
func (m Model) p2NoteSource() (Model, tea.Cmd) {
	if m.ws == nil || m.ws.focus == nil || m.ws.focus.p2 == nil {
		return m, nil
	}
	p := m.ws.focus
	p.p2, p.projOff = nil, true
	m.setView(p, viewSource)
	return m, nil
}

// --- hint mode -------------------------------------------------------------------------

// hintTargets are the rows the screen shows, in screen order.
func (v *p2View) hintTargets() []int {
	l := v.layout()
	if v.tab == p2TabRoadmap {
		return nil
	}
	return l.order
}

func (v *p2View) hintTag(row int) string {
	if !v.hints.on {
		return ""
	}
	ts := v.hintTargets()
	for k, r := range ts {
		if r == row {
			return v.hints.tag(k, len(ts))
		}
	}
	return ""
}

// p2HintKey runs a key in hint mode: a full label focuses the issue and
// opens its note (here, or beside after F).
func (m Model) p2HintKey(v *p2View, key string) (Model, tea.Cmd) {
	split := v.hints.split
	ts := v.hintTargets()
	k, done := v.hints.feed(key, len(ts))
	if !done || k < 0 {
		return m, nil
	}
	v.focus = v.shown()[ts[k]].Path
	return m.p2Open(v, split)
}

// --- the Roadmap tab ------------------------------------------------------------------------

type p2RoadItem struct {
	kind, path, title, start, end string
	parent                        string // an issue's parent path
}

// roadItems are the roadmap's rows: releases, cycles, dated issues.
func (v *p2View) roadItems() []p2RoadItem {
	var out []p2RoadItem
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	list := func(k string) []map[string]any {
		var l []map[string]any
		if xs, ok := v.roadmap[k].([]any); ok {
			for _, x := range xs {
				if mm, ok := x.(map[string]any); ok {
					l = append(l, mm)
				}
			}
		}
		return l
	}
	for _, r := range list("releases") {
		out = append(out, p2RoadItem{kind: "release", path: str(r, "path"), title: str(r, "title"), end: str(r, "due")})
	}
	for _, c := range list("cycles") {
		out = append(out, p2RoadItem{kind: "cycle", path: str(c, "path"), title: str(c, "title"), start: str(c, "start"), end: str(c, "end")})
	}
	for _, i := range list("issues") {
		out = append(out, p2RoadItem{kind: "issue", path: str(i, "path"), title: firstNonEmptyStr(str(i, "key")+" "+str(i, "title"), str(i, "title")),
			start: str(i, "start"), end: str(i, "due"), parent: str(i, "parent")})
	}
	return out
}

// syncRoad puts the Roadmap cursor after a read (§2, the shared cursor):
// entering the view, on the cursor issue's bar, else its nearest
// ancestor's bar (an epic), else the first bar (projnav.CursorIn); a
// reload keeps the bar it was on.
func (v *p2View) syncRoad(prev string) {
	items := v.roadItems()
	if !v.roadEnter && prev != "" {
		for i, it := range items {
			if it.path == prev {
				v.rcur = i
				return
			}
		}
	}
	v.roadEnter = false
	visible := make([]string, 0, len(items))
	parent := map[string]string{}
	for _, it := range items {
		visible = append(visible, it.path)
		if it.parent != "" {
			parent[it.path] = it.parent
		}
	}
	for _, r := range append(append([]p2Row(nil), v.rows...), v.tree...) {
		if r.Parent != "" && parent[r.Path] == "" {
			parent[r.Path] = r.Parent
		}
	}
	var ancestors []string
	seen := map[string]bool{v.shared: true}
	for p := parent[v.shared]; p != "" && !seen[p]; p = parent[p] {
		seen[p] = true
		ancestors = append(ancestors, p)
	}
	at := projnav.CursorIn(projnav.ViewRoadmap, v.shared, visible, ancestors)
	v.rcur = 0
	for i, x := range visible {
		if x == at && at != "" {
			v.rcur = i
			break
		}
	}
}

// roadPath is the path of the Roadmap bar under the cursor ("" none).
func (v *p2View) roadPath() string {
	if items := v.roadItems(); v.rcur >= 0 && v.rcur < len(items) {
		return items[v.rcur].path
	}
	return ""
}

// roadMoved: the person moved the Roadmap cursor; an issue bar becomes
// the pane's cursor issue (§2), a release or cycle bar leaves it.
func (v *p2View) roadMoved() {
	if items := v.roadItems(); v.rcur >= 0 && v.rcur < len(items) && items[v.rcur].kind == "issue" && items[v.rcur].path != "" {
		v.shared, v.focus = items[v.rcur].path, items[v.rcur].path
	}
}

func (m Model) p2RoadmapKey(v *p2View, key string, n int) (Model, tea.Cmd, bool) {
	items := v.roadItems()
	switch key {
	case "j", "down", "J":
		v.rcur = clamp(v.rcur+n, 0, max(0, len(items)-1))
		v.roadMoved()
	case "k", "up", "K":
		v.rcur = clamp(v.rcur-n, 0, max(0, len(items)-1))
		v.roadMoved()
	case "G":
		v.rcur = max(0, len(items)-1)
		v.roadMoved()
	case "g":
		v.prefix = "g"
	case "h", "l", "H", "L":
		if v.rcur >= len(items) || items[v.rcur].kind != "issue" {
			m.statusMsg = i18n.T(i18n.ProjNoDates)
			return m, nil, true
		}
		d := n
		if key == "h" || key == "H" {
			d = -n
		}
		mm, cmd := m.p2ShiftDates(v, items[v.rcur], key == "H" || key == "L", d)
		return mm, cmd, true
	case "+", "=":
		v.zoom = 1
		m.statusMsg = i18n.T(i18n.ProjZoomWeeks)
	case "-":
		v.zoom = 0
		m.statusMsg = i18n.T(i18n.ProjZoomMonths)
	case "t":
		v.rcur = 0
		v.roadMoved()
		m.statusMsg = i18n.T(i18n.DayToday)
	case "v":
		return m, nil, true // Roadmap has no displays: v does nothing
	case "enter", "o":
		if v.rcur < len(items) && items[v.rcur].path != "" {
			note, _ := filesystem.ReadNote(m.absOf(items[v.rcur].path))
			if note != nil {
				m.syncFocusOut()
				if key == "o" {
					cmd := m.splitWith(note, "vsplit")
					m.ws.focus.p2 = nil
					return m, cmd, true
				}
				return m, m.openNoteIn(note, "replace"), true
			}
		}
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "p2filter", v.query
	case "q":
		m.ws.focus.p2, m.ws.focus.projOff = nil, true
	case "R":
		return m, m.loadP2(v), true
	default:
		return m, nil, false
	}
	return m, nil, true
}

// p2ShiftDates moves a dated issue's start and due (or only due) by d days.
func (m Model) p2ShiftDates(v *p2View, it p2RoadItem, endOnly bool, d int) (Model, tea.Cmd) {
	shift := func(s string) any {
		t, err := time.ParseInLocation("2006-01-02", s, time.Local)
		if err != nil {
			return nil
		}
		return t.AddDate(0, 0, d).Format("2006-01-02")
	}
	return m.p2Write(v, "", "", func(do p2Op) (string, error) {
		var ids []string
		fields := []struct{ f, val string }{{"due", it.end}}
		if !endOnly {
			fields = append([]struct{ f, val string }{{"start", it.start}}, fields...)
		}
		for _, f := range fields {
			if f.val == "" {
				continue
			}
			_, cs, err := do("issue.set", map[string]any{"issue": strings.TrimSuffix(it.path, ".md"), "field": f.f, "value": shift(f.val)})
			if err != nil {
				return joinCS(ids), err
			}
			ids = append(ids, cs)
		}
		return joinCS(ids), nil
	})
}

// --- the project picker (Space P p) ---------------------------------------------------------------

// openProject2 is `Space P …` on a model 2 book: the project at a display
// (here, or beside), picked when there is no current one.
func (m Model) openProject2(view string, split bool) (tea.Model, tea.Cmd) {
	if !m.hasBook() {
		return m, m.showToast(i18n.T(i18n.ProjOpenBookFirst), ToastInfo, 3*time.Second)
	}
	list, err := m.p2Projects()
	if err != nil || len(list) == 0 {
		return m, m.showToast(i18n.T(i18n.ProjNoProject), ToastInfo, 3*time.Second)
	}
	pick := func(m Model, pr p2Project) (tea.Model, tea.Cmd) { return m.showP2(pr, view, split) }
	if view == "overview" {
		for _, pr := range list {
			if pr.Overview {
				return pick(m, pr)
			}
		}
		m.statusMsg = i18n.T(i18n.P2NoOverview)
		return m, nil
	}
	if view != "pick" {
		if cur := m.focusedP2(); cur != nil {
			for _, pr := range list {
				if pr.Path == cur.projPath {
					return pick(m, pr)
				}
			}
		}
		if len(list) == 1 {
			return pick(m, list[0])
		}
	}
	pop := &popup{title: i18n.T(i18n.ProjWhichProject)}
	for i, pr := range list {
		k := ""
		if i < 9 {
			k = strconv.Itoa(i + 1)
		}
		pop.items = append(pop.items, popItem{key: k, label: pr.Title, value: pr.Path})
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		for _, pr := range list {
			if pr.Path == it.value {
				return m.showP2(pr, view, split)
			}
		}
		return m, nil
	}
	m.openPopup(pop)
	return m, nil
}

// p2Projects reads the book's projects (project.list), non-archived first.
func (m Model) p2Projects() ([]p2Project, error) {
	if Services.ProjectOp == nil {
		return nil, fmt.Errorf("%s", i18n.T(i18n.P2Unavailable))
	}
	res, _, err := Services.ProjectOp(m.activeBookID, m.rootDir, "project.list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var l struct {
		Projects []p2Project `json:"projects"`
	}
	if !reJSONInto(res, &l) {
		return nil, nil
	}
	sort.SliceStable(l.Projects, func(i, j int) bool {
		return (l.Projects[i].Status == "archived") != (l.Projects[j].Status == "archived") && l.Projects[j].Status == "archived"
	})
	return l.Projects, nil
}

// showP2 opens project pr in the focused pane (or beside) at view: a
// view id, "pick" / "overview" for the remembered view (else Quadro,
// Lista for the overview). Opening the project the pane already shows is
// a view change, not a navigation: the rest and the panel stay (§5).
func (m Model) showP2(pr p2Project, view string, split bool) (tea.Model, tea.Cmd) {
	id, explicit := projnav.Parse(view, "")
	if cur := m.focusedP2(); cur != nil && !split && cur.projPath == pr.Path && m.viewMode == ViewFullNote {
		if m.floatExp {
			m.closeOverlay()
		}
		if !explicit {
			return m, nil
		}
		return m.p2SetView(cur, id)
	}
	note, err := filesystem.ReadNote(m.absOf(pr.Path))
	if err != nil || note == nil {
		return m, m.showToast(i18n.T(i18n.ProjMdNotFound), ToastError, 3*time.Second)
	}
	if m.floatExp {
		m.closeOverlay()
	}
	m.solo, m.showPalette, m.showHelp = nil, false, false
	if m.ws == nil {
		m.ws = &workspace{bufs: map[string]*noteBuffer{}}
	}
	m.syncFocusOut()
	how := "replace"
	if split && m.ws.root != nil {
		how = "vsplit"
	}
	cmd := m.openNoteIn(note, how)
	m.viewMode = ViewFullNote
	p := m.ws.focus
	if p.p2 == nil {
		p.proj = nil
		if !m.attachProjectV2(p) {
			return m, cmd
		}
	}
	v := p.p2
	if explicit {
		v.tab, v.display = p2TabOf(id, v.display)
	}
	return m, tea.Batch(cmd, m.loadP2(v), m.shapeCmd())
}
