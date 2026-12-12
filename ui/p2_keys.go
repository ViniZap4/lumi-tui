package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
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

// updateP2Pane routes a key to the focused pane's project screen.
func (m Model) updateP2Pane(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
		if mm, cmd, ok := m.p2PanelKey(v, key); ok {
			return mm, cmd, true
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
		pre := v.prefix
		v.prefix = ""
		switch pre + key {
		case "gg":
			v.count = ""
			v.focusEnd(false)
			return m, nil, true
		case "gS":
			mm, cmd := m.p2StatusPick(v)
			return mm, cmd, true
		case "gt":
			mm, cmd := m.p2Advance(v)
			return mm, cmd, true
		case "]v", "[v":
			d := 1
			if pre == "[" {
				d = -1
			}
			mm, cmd := m.p2Step(v, d)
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
			v.group = (v.group + 1) % p2GroupCount
			m.statusMsg = i18n.T(i18n.P2GroupedBy, v.groupName())
			return m, nil, true
		}
		if pre == "g" {
			m.notePrefix = "g"
			mm, cmd, ok := m.commonNoteKey(key)
			return mm, cmd, ok
		}
		return m, nil, true // an unknown second key drops the prefix
	}
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		if v.count != "" {
			if len(v.count) < 4 {
				v.count += key
			}
			return m, nil, true
		}
		switch {
		case key[0] >= '1' && key[0] <= '4':
			mm, cmd := m.p2Tab(v, int(key[0]-'1'))
			return mm, cmd, true
		case key[0] >= '5':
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
	roadmap := v.tab == p2TabRoadmap
	if roadmap {
		return m.p2RoadmapKey(v, key, n)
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
	case "h", "left":
		switch v.display {
		case p2Board:
			for i := 0; i < n; i++ {
				v.moveCol(-1)
			}
		case p2Tree:
			v.fold("zc")
		}
	case "l", "right":
		switch v.display {
		case p2Board:
			for i := 0; i < n; i++ {
				v.moveCol(1)
			}
		case p2Tree:
			v.fold("zo")
		}
	case "g", "]", "[", "d", "y", "z", "s":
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
	case "v":
		mm, cmd := m.p2SetDisplay(v, (v.display+1)%p2DisplayCount)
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
	case "tab":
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
	case "R":
		v.drawer = !v.drawer
	case "u":
		mm, cmd := m.p2Undo(v, false)
		return mm, cmd, true
	case "ctrl+r":
		mm, cmd := m.p2Undo(v, true)
		return mm, cmd, true
	case ":":
		m.showInput, m.inputMode, m.inputValue = true, "p2cmd", ""
	case "esc":
		switch {
		case v.visual:
			v.visual = false
		case v.query != "":
			v.query = ""
			return m, m.loadP2(v), true
		case v.panel.open:
			v.panel.open, v.panel.focus = false, false
		}
	case "q":
		m.ws.focus.p2, m.ws.focus.projOff = nil, true
		m.statusMsg = i18n.T(i18n.ProjViewIs, m.ws.focus.modeLabel())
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

func (v *p2View) groupName() string {
	return i18n.T([]i18n.Key{i18n.P2GroupStatus, i18n.P2GroupFlat, i18n.P2GroupProject, i18n.P2GroupType, i18n.P2GroupCycle}[v.group])
}

// --- tabs and displays -----------------------------------------------------------

// p2Tab is `1`…`4`: Lista, Quadro, Árvore, Roadmap.
func (m Model) p2Tab(v *p2View, i int) (Model, tea.Cmd) {
	if i == 3 {
		return m.p2SetTab(v, p2TabRoadmap, v.display)
	}
	return m.p2SetTab(v, p2TabIssues, i)
}

// p2Step is `]v` / `[v`: the next / previous of the four views.
func (m Model) p2Step(v *p2View, d int) (Model, tea.Cmd) {
	cur := v.display
	if v.tab == p2TabRoadmap {
		cur = 3
	}
	return m.p2Tab(v, (cur+d+4)%4)
}

func (m Model) p2SetDisplay(v *p2View, d int) (Model, tea.Cmd) {
	return m.p2SetTab(v, p2TabIssues, d)
}

func (m Model) p2SetTab(v *p2View, tab, display int) (Model, tea.Cmd) {
	if tab == v.tab && display == v.display {
		return m, nil
	}
	treeChanged := (display == p2Tree) != (v.display == p2Tree)
	v.tab, v.display, v.visual = tab, display, false
	if tab == p2TabIssues {
		key, id := v.displayKey(), p2DisplayIDs[display]
		if m.cfg != nil {
			m.cfg.SetProjectDisplay(key, id)
		}
		m.persist(func(c *config.Config) { c.SetProjectDisplay(key, id) })
		m.statusMsg = i18n.T(i18n.P2IssuesDisplay, i18n.T([]i18n.Key{i18n.P2DisplayList, i18n.P2DisplayBoard, i18n.P2DisplayTree}[display]))
	}
	if tab == p2TabIssues && !treeChanged && v.loaded && v.roadmap == nil {
		return m, nil // the same rows, another arrangement
	}
	return m, m.loadP2(v)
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
	word, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(word) {
	case "filter", "filtro":
		v.query = rest
		return m, m.loadP2(v)
	case "display", "exibir", "lista", "quadro", "arvore", "árvore", "board", "tree", "list":
		name := strings.ToLower(firstNonEmptyStr(rest, word))
		for i, alias := range [][]string{{"list", "lista"}, {"board", "quadro"}, {"tree", "arvore", "árvore"}} {
			for _, a := range alias {
				if name == a {
					return m.p2SetDisplay(v, i)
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
		out = append(out, p2RoadItem{"release", str(r, "path"), str(r, "title"), "", str(r, "due")})
	}
	for _, c := range list("cycles") {
		out = append(out, p2RoadItem{"cycle", str(c, "path"), str(c, "title"), str(c, "start"), str(c, "end")})
	}
	for _, i := range list("issues") {
		out = append(out, p2RoadItem{"issue", str(i, "path"), firstNonEmptyStr(str(i, "key")+" "+str(i, "title"), str(i, "title")), str(i, "start"), str(i, "due")})
	}
	return out
}

func (m Model) p2RoadmapKey(v *p2View, key string, n int) (Model, tea.Cmd, bool) {
	items := v.roadItems()
	switch key {
	case "j", "down", "J":
		v.rcur = clamp(v.rcur+n, 0, max(0, len(items)-1))
	case "k", "up", "K":
		v.rcur = clamp(v.rcur-n, 0, max(0, len(items)-1))
	case "G":
		v.rcur = max(0, len(items)-1)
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
				if view == "pick" {
					return m.showP2(pr, "list", split)
				}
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

// showP2 opens project pr in the focused pane (or beside) at view.
func (m Model) showP2(pr p2Project, view string, split bool) (tea.Model, tea.Cmd) {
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
	switch view {
	case "board":
		v.tab, v.display = p2TabIssues, p2Board
	case "tree":
		v.tab, v.display = p2TabIssues, p2Tree
	case "roadmap":
		v.tab = p2TabRoadmap
	case "backlog":
		v.tab, v.display, v.lens = p2TabIssues, p2List, "backlog"
	default:
		v.tab, v.display = p2TabIssues, p2List
	}
	return m, tea.Batch(cmd, m.loadP2(v), m.shapeCmd())
}
