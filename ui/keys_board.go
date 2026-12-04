package ui

import (
	"github.com/vinizap/lumi/tui-client/i18n"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/kanban"
)

// --- kanban board (SPEC-PARTE2 §5, SPEC-KEYMAP §4 Kanban) ---------------

// visibleCards are the card indexes of column c that match the filter.
func visibleCards(b *kanban.Board, c int, filter string) []int {
	if c < 0 || c >= len(b.Columns) {
		return nil
	}
	var out []int
	f := strings.ToLower(filter)
	for i, cd := range b.Columns[c].Cards {
		if f == "" || strings.Contains(strings.ToLower(cd.Title+" "+strings.Join(cd.Body, " ")), f) {
			out = append(out, i)
		}
	}
	return out
}

// cardIndex is the real index of the focused card (-1: none).
func (p *notePane) cardIndex(b *kanban.Board) int {
	if p.laneCollapsed(b, p.bcol) {
		return -1
	}
	vis := visibleCards(b, p.bcol, p.bfilter)
	if p.bcard < 0 || p.bcard >= len(vis) {
		return -1
	}
	return vis[p.bcard]
}

func (m *Model) applyBoard(p *notePane, edits []kanban.Edit) tea.Cmd {
	if len(edits) == 0 {
		return nil
	}
	body := kanban.Apply(p.buf.eng.Text(), edits)
	p.buf.eng.SetText(body)
	return m.saveBuffer(p.buf)
}

// boardColumn moves the focus d lanes (h / l).
func (p *notePane) boardColumn(b *kanban.Board, d int) {
	if c := p.bcol + d; c >= 0 && c < len(b.Columns) {
		p.bcol = c
		p.bcard = clamp(p.bcard, 0, max(0, len(visibleCards(b, p.bcol, p.bfilter))-1))
	}
}

// boardMove moves the focused card one step (H/L: lanes, J/K: within
// the lane): one card.move (issue.move on a project board), one undo
// step. The focus follows the card.
func (m Model) boardMove(p *notePane, b *kanban.Board, dir string) (tea.Model, tea.Cmd) {
	ci := p.cardIndex(b)
	if ci < 0 {
		return m, nil
	}
	tc, ti := p.bcol, ci
	switch dir {
	case "left":
		tc--
	case "right":
		tc++
	case "down":
		ti++
	case "up":
		ti--
	}
	if tc < 0 || tc >= len(b.Columns) {
		return m, nil
	}
	if tc != p.bcol {
		ti = min(ci, len(b.Columns[tc].Cards))
	} else if ti < 0 || ti >= len(b.Columns[tc].Cards) {
		return m, nil
	}
	if proj, rel, ok := m.projectOfBuffer(p.buf); ok {
		if mm, cmd, done := m.projectMoveCard(p, proj, rel, b, ci, tc, ti); done {
			return mm, cmd
		}
	}
	cmd := m.applyBoard(p, b.Move(p.bcol, ci, tc, ti))
	if tc != p.bcol && p.laneCollapsed(b, tc) {
		delete(p.bv.collapsed, b.Columns[tc].Title)
	}
	p.bcol, p.bfilter, p.bcard = tc, "", ti
	return m, cmd
}

// boardToggle flips the focused card's done state (x, gt).
func (m Model) boardToggle(p *notePane, b *kanban.Board) (tea.Model, tea.Cmd) {
	if ci := p.cardIndex(b); ci >= 0 {
		return m, m.applyBoard(p, b.Toggle(p.bcol, ci))
	}
	return m, nil
}

// boardFold folds / unfolds the focused lane (za; the view only).
func (m Model) boardFold(p *notePane, b *kanban.Board) (tea.Model, tea.Cmd) {
	if p.bcol < 0 || p.bcol >= len(b.Columns) {
		return m, nil
	}
	t := b.Columns[p.bcol].Title
	if p.bv.collapsed == nil {
		p.bv.collapsed = map[string]bool{}
	}
	if p.bv.collapsed[t] {
		delete(p.bv.collapsed, t)
		m.statusMsg = i18n.T(i18n.BoardLaneUnfolded)
	} else {
		p.bv.collapsed[t] = true
		m.statusMsg = i18n.T(i18n.BoardLaneFolded)
	}
	return m, nil
}

// boardPeek is ⏎ / K / gh on a card: its link's note (follow or hover
// card), else the card's detail.
func (m Model) boardPeek(p *notePane, b *kanban.Board, follow bool) (tea.Model, tea.Cmd) {
	if ls := p.cardLinks(b); len(ls) > 0 {
		if follow {
			return m.followLink(p, ls[0], "replace")
		}
		return m.openHover(p, ls[0])
	}
	if mm, ok := m.openCardDetail(p, b); ok {
		return mm, nil
	}
	m.statusMsg = i18n.T(i18n.BoardNoCardFocus)
	return m, nil
}

// boardShiftArrow maps Shift-arrows to card moves (Reading and Edit).
var boardShiftArrow = map[string]string{"shift+left": "left", "shift+right": "right", "shift+down": "down", "shift+up": "up"}

func (m Model) updateBoard(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.ws.focus
	key := msg.String()
	b := p.board()
	if p.binput == "" && m.notePrefix != "" {
		pre := m.notePrefix
		switch pre + key {
		case "gp":
			m.notePrefix = ""
			return m.openProjectNote(p)
		case "gS":
			m.notePrefix = ""
			return m.boardStatusPick(p, b)
		case "gt":
			m.notePrefix = ""
			return m.boardToggle(p, b)
		case "gg":
			m.notePrefix = ""
			p.bcard = 0
			return m, nil
		case "gh":
			m.notePrefix = ""
			return m.boardPeek(p, b, false)
		case "za":
			m.notePrefix = ""
			return m.boardFold(p, b)
		}
	}
	if p.binput == "" {
		if dir, ok := boardShiftArrow[key]; ok && m.notePrefix == "" {
			return m.boardMove(p, b, dir)
		}
	}
	if !p.bedit && p.binput != "filter" {
		return m.updateBoardReading(p, b, key)
	}
	if p.binput == "" && m.notePrefix != "" {
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
		return m, nil
	}
	proj, rel, isProject := m.projectOfBuffer(p.buf)
	if p.binput != "" {
		switch key {
		case "esc":
			if p.binput == "filter" {
				p.bfilter = ""
			}
			p.binput, p.bvalue = "", ""
			return m, nil
		case "enter":
			kind, val := p.binput, strings.TrimSpace(p.bvalue)
			p.binput, p.bvalue = "", ""
			switch kind {
			case "filter":
				p.bfilter = val
				p.bcard = 0
			case "card", "cardafter", "cardbefore":
				if val == "" || p.bcol >= len(b.Columns) {
					return m, nil
				}
				at := len(b.Columns[p.bcol].Cards)
				if ci := p.cardIndex(b); ci >= 0 {
					switch kind {
					case "cardafter":
						at = ci + 1
					case "cardbefore":
						at = ci
					}
				}
				if isProject {
					// a project board: the card is a new issue note
					return m.projectAddCard(p, proj, rel, b, p.bcol, at, val)
				}
				cmd := m.applyBoard(p, b.Insert(p.bcol, at, val))
				p.bfilter = ""
				p.bcard = at
				return m, cmd
			case "edit":
				if ci := p.cardIndex(b); ci >= 0 && val != "" {
					return m, m.applyBoard(p, b.SetText(p.bcol, ci, val))
				}
			case "column":
				if val != "" {
					cmd := m.applyBoard(p, b.AddColumn(val))
					p.bcol, p.bcard = len(b.Columns), 0
					return m, cmd
				}
			case "rename":
				if val != "" {
					return m, m.applyBoard(p, b.RenameColumn(p.bcol, val))
				}
			}
			return m, nil
		}
		if v, ok := editLine(p.bvalue, msg); ok {
			p.bvalue = v
			if p.binput == "filter" {
				p.bfilter = v
				p.bcard = 0
			}
		}
		return m, nil
	}
	if p.bconfirm {
		p.bconfirm = false
		if key == "y" || key == "enter" {
			if ci := p.cardIndex(b); ci >= 0 {
				cmd := m.applyBoard(p, b.Delete(p.bcol, ci))
				p.bcard = max(0, p.bcard-1)
				return m, cmd
			}
		}
		m.statusMsg = i18n.T(i18n.BoardCancelled)
		return m, nil
	}
	if p.bpending == "d" {
		p.bpending = ""
		if key == "d" && p.cardIndex(b) >= 0 {
			p.bconfirm = true
		}
		// d is an operator: d + anything but d is nothing (d x does not toggle)
		return m, nil
	}
	ncol := len(b.Columns)
	vis := visibleCards(b, p.bcol, p.bfilter)
	switch key {
	case "h", "left":
		p.boardColumn(b, -1)
		return m, nil
	case "l", "right":
		p.boardColumn(b, 1)
		return m, nil
	case "j", "down":
		if p.bcard < len(vis)-1 {
			p.bcard++
		}
		return m, nil
	case "k", "up":
		if p.bcard > 0 {
			p.bcard--
		}
		return m, nil
	case "G":
		p.bcard = max(0, len(vis)-1)
		return m, nil
	case "H":
		return m.boardMove(p, b, "left")
	case "L":
		return m.boardMove(p, b, "right")
	case "J":
		return m.boardMove(p, b, "down")
	case "K":
		return m.boardMove(p, b, "up")
	case "a", "o", "O":
		if ncol == 0 {
			m.statusMsg = i18n.T(i18n.BoardCreateLaneFirst)
			return m, nil
		}
		p.binput, p.bvalue = map[string]string{"a": "card", "o": "cardafter", "O": "cardbefore"}[key], ""
		return m, nil
	case "A":
		p.binput, p.bvalue = "column", ""
		return m, nil
	case "r":
		if p.bcol < ncol {
			p.binput, p.bvalue = "rename", b.Columns[p.bcol].Title
		}
		return m, nil
	case "<", ">":
		to := p.bcol - 1
		if key == ">" {
			to = p.bcol + 1
		}
		if edits := b.MoveColumn(p.bcol, to); len(edits) > 0 {
			cmd := m.applyBoard(p, edits)
			p.bcol = to
			return m, cmd
		}
		return m, nil
	case "enter", "i":
		if key == "enter" && isProject && len(p.cardLinks(b)) > 0 {
			// a project card is an issue: Enter opens its note (i edits the card)
			return m.openCardLink(p, b, "replace")
		}
		if ci := p.cardIndex(b); ci >= 0 {
			p.binput, p.bvalue = "edit", b.Columns[p.bcol].Cards[ci].Title
		}
		return m, nil
	case "x":
		return m.boardToggle(p, b)
	case "d":
		p.bpending = "d"
		return m, nil
	case "/":
		p.binput, p.bvalue = "filter", p.bfilter
		return m, nil
	case "esc", "q":
		if key == "esc" && p.bfilter != "" {
			p.bfilter = ""
			return m, nil
		}
		// Esc / q with nothing pending: back to Reading
		p.bedit = false
		m.statusMsg = i18n.T(i18n.BoardViewIs, p.modeLabel())
		return m, nil
	case "u", "ctrl+r":
		// undo / redo the last board change (the buffer keeps the history)
		before := p.buf.eng.Gen()
		p.buf.eng.Feed(key)
		if p.buf.eng.Gen() != before {
			m.statusMsg = i18n.T(map[string]i18n.Key{"u": i18n.BoardUndone, "ctrl+r": i18n.BoardRedone}[key])
			return m, m.saveBuffer(p.buf)
		}
		m.statusMsg = i18n.T(map[string]i18n.Key{"u": i18n.BoardNothingUndo, "ctrl+r": i18n.BoardNothingRedo}[key])
		return m, nil
	}
	if mm, cmd, ok := m.commonNoteKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// --- board Reading (SPEC-PARTE2 §5a) ------------------------------------

// modeLabel is the pane header's mode: leitura / fonte / fonte+prévia,
// "quadro · leitura" / "quadro · edição", "canvas · leitura".
func (p *notePane) modeLabel() string {
	switch p.view {
	case viewBoard:
		if p.bedit {
			return i18n.T(i18n.BoardModeEdit)
		}
		return i18n.T(i18n.BoardModeRead)
	case viewCanvas:
		return i18n.T(i18n.CanvasModeRead)
	}
	return p.view.String()
}

// cardLinks are the links in the focused card (title and nested lines).
func (p *notePane) cardLinks(b *kanban.Board) []noteLink {
	ci := p.cardIndex(b)
	if ci < 0 {
		return nil
	}
	cd := b.Columns[p.bcol].Cards[ci]
	return findLinks(cd.Title + "\n" + strings.Join(cd.Body, "\n"))
}

// readOnlyHint is shown when a key would change a board's text in
// Reading (moves and done are explicit gestures and work there).
var readOnlyHint = i18n.BoardReadOnlyHint

// updateBoardReading: the board in Reading — navigate, filter, follow
// links, K cards, and the explicit gestures (owner 2026-12-02): move a
// card (H L J, Shift-arrows) and toggle it (x, gt). Text edits, adds,
// deletes and lane changes stay in Edit.
func (m Model) updateBoardReading(p *notePane, b *kanban.Board, key string) (tea.Model, tea.Cmd) {
	if m.notePrefix == "g" && (key == "f" || key == "x") {
		m.notePrefix = ""
		ls := p.cardLinks(b)
		if len(ls) == 0 {
			m.statusMsg = i18n.T(i18n.BoardNoLinkInCard)
			return m, nil
		}
		if key == "x" {
			for _, l := range ls {
				if l.external {
					openURLFn(l.target)
					return m, nil
				}
			}
			return m, nil
		}
		return m.followLink(p, ls[0], "replace")
	}
	if m.notePrefix != "" {
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
		return m, nil
	}
	vis := visibleCards(b, p.bcol, p.bfilter)
	ncol := len(b.Columns)
	switch key {
	case "h", "left":
		p.boardColumn(b, -1)
		return m, nil
	case "l", "right":
		p.boardColumn(b, 1)
		return m, nil
	case "j", "down":
		if p.bcard < len(vis)-1 {
			p.bcard++
		}
		return m, nil
	case "k", "up":
		if p.bcard > 0 {
			p.bcard--
		}
		return m, nil
	case "tab", "shift+tab":
		// next / previous card across columns
		d := 1
		if key == "shift+tab" {
			d = -1
		}
		c, i := p.bcol, p.bcard+d
		for n := 0; n <= ncol; n++ {
			cv := visibleCards(b, c, p.bfilter)
			if p.laneCollapsed(b, c) {
				cv = nil
			}
			if i >= 0 && i < len(cv) {
				p.bcol, p.bcard = c, i
				return m, nil
			}
			c = (c + d + ncol) % max(1, ncol)
			if d > 0 {
				i = 0
			} else {
				i = len(visibleCards(b, c, p.bfilter)) - 1
			}
		}
		return m, nil
	case "G":
		p.bcard = max(0, len(vis)-1)
		return m, nil
	case "enter":
		return m.boardPeek(p, b, true)
	case "K":
		return m.boardPeek(p, b, false)
	case "x":
		return m.boardToggle(p, b)
	case "H":
		return m.boardMove(p, b, "left")
	case "L":
		return m.boardMove(p, b, "right")
	case "J":
		return m.boardMove(p, b, "down")
	case "i", "e":
		p.bedit = true
		m.statusMsg = i18n.T(i18n.BoardViewEscBack, p.modeLabel())
		return m, nil
	case "/":
		p.binput, p.bvalue = "filter", p.bfilter
		return m, nil
	case "esc":
		if p.bfilter != "" {
			p.bfilter = ""
			return m, nil
		}
	case "o":
		// the card's link (the issue note on a project board) in a vsplit
		return m.openCardLink(p, b, "vsplit")
	case "u":
		// E8: u is not undo in Reading; say where undo lives
		m.statusMsg = i18n.T(i18n.BoardUndoInEdit)
		return m, nil
	case "a", "A", "d", "D", "O", "r", "<", ">":
		// Space is the leader in Reading too (SPEC-KEYMAP §3.1)
		m.statusMsg = i18n.T(readOnlyHint)
		return m, nil
	}
	if mm, cmd, ok := m.commonNoteKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// --- canvas (SPEC-PARTE2 §6, TUI) -----------------------------------------

func (m Model) updateCanvas(key string) (tea.Model, tea.Cmd) {
	p := m.ws.focus
	cs := &p.cv
	c, order, _ := p.canvasDoc()
	p.canvasPlace()
	if m.notePrefix == "z" {
		switch key {
		case "i", "o":
			m.notePrefix = ""
			f := canvasZoomStep
			if key == "o" {
				f = 1 / f
			}
			cs.zoomBy(f)
			p.canvasReveal(p.canvasFocus())
			return m, nil
		case "f":
			m.notePrefix = ""
			p.canvasFit()
			return m, nil
		case "z":
			m.notePrefix = ""
			if i := p.canvasFocus(); i >= 0 {
				x, y := c.Nodes[i].Rect().Center()
				cs.centerOn(x, y)
			}
			return m, nil
		}
	}
	if m.notePrefix == "g" {
		switch key {
		case "g":
			m.notePrefix = ""
			p.crow, cs.nosel = 0, false
			if len(order) > 0 {
				p.canvasReveal(order[0])
			}
			return m, nil
		case "f":
			m.notePrefix = ""
			return m.openCanvasNode(p, "replace")
		case "x":
			m.notePrefix = ""
			if i := p.canvasFocus(); i >= 0 && c.Nodes[i].URL != "" {
				openURLFn(c.Nodes[i].URL)
			}
			return m, nil
		case "h":
			m.notePrefix = ""
			return m.canvasPeek(p)
		case "O":
			m.notePrefix = ""
			cs.outline = !cs.outline
			m.statusMsg = i18n.T(map[bool]i18n.Key{true: i18n.CanvasOutlineOn, false: i18n.CanvasDrawingOn}[cs.outline])
			return m, nil
		}
	}
	if m.notePrefix != "" {
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
		return m, nil
	}
	w, h := cs.viewSize()
	stepX, stepY := max(4, w/4), max(2, h/4)
	cycle := func(d int) {
		if len(order) == 0 {
			return
		}
		if cs.nosel {
			cs.nosel = false
		} else {
			p.crow = (p.crow + d + len(order)) % len(order)
		}
		p.canvasReveal(order[p.crow])
	}
	if cs.outline {
		// the outline walks its own rows
		if key == "j" || key == "k" || key == "down" || key == "up" {
			rows, _, _ := m.canvasRows(p)
			ns := outlineNodes(c, rows)
			cur := p.canvasFocus()
			at := 0
			for k, n := range ns {
				if n == cur {
					at = k
				}
			}
			if key == "j" || key == "down" {
				at = min(len(ns)-1, at+1)
			} else {
				at = max(0, at-1)
			}
			if len(ns) > 0 {
				p.focusNode(ns[at])
			}
			return m, nil
		}
	}
	switch key {
	case "tab":
		cycle(1)
		return m, nil
	case "shift+tab":
		cycle(-1)
		return m, nil
	case "h", "j", "k", "l":
		cur := p.canvasFocus()
		if cur < 0 {
			d := map[string][2]int{"h": {-1, 0}, "l": {1, 0}, "j": {0, 1}, "k": {0, -1}}[key]
			cs.panCells(d[0]*stepX, d[1]*stepY)
			return m, nil
		}
		if n := canvas.Nearest(c.Nodes, cur, key[0]); n >= 0 {
			p.focusNode(n)
		} else {
			m.statusMsg = i18n.T(map[string]i18n.Key{"h": i18n.CanvasNoNodeLeft, "l": i18n.CanvasNoNodeRight, "j": i18n.CanvasNoNodeBelow, "k": i18n.CanvasNoNodeAbove}[key])
		}
		return m, nil
	case "left":
		cs.panCells(-stepX, 0)
		return m, nil
	case "right":
		cs.panCells(stepX, 0)
		return m, nil
	case "up":
		cs.panCells(0, -stepY)
		return m, nil
	case "down":
		cs.panCells(0, stepY)
		return m, nil
	case "ctrl+d":
		cs.panCells(0, max(1, h/2))
		return m, nil
	case "ctrl+u":
		cs.panCells(0, -max(1, h/2))
		return m, nil
	case "+", "=":
		cs.zoomBy(canvasZoomStep)
		p.canvasReveal(p.canvasFocus())
		return m, nil
	case "_":
		cs.zoomBy(1 / canvasZoomStep)
		return m, nil
	case "0":
		p.canvasFit()
		return m, nil
	case "G":
		if len(order) > 0 {
			p.crow, cs.nosel = len(order)-1, false
			p.canvasReveal(order[p.crow])
		}
		return m, nil
	case "enter":
		return m.canvasActivate(p)
	case "K":
		return m.canvasPeek(p)
	case "esc":
		if !cs.nosel && p.canvasFocus() >= 0 {
			cs.nosel = true
			m.statusMsg = i18n.T(i18n.CanvasNoSelection)
			return m, nil
		}
	case "i", "e":
		// Edit is the app / web canvas; the TUI has Reading and Source
		m.statusMsg = i18n.T(i18n.CanvasEditElsewhere)
		return m, nil
	}
	if mm, cmd, ok := m.commonNoteKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// canvasActivate is ⏎: a file node opens its note, a link node its URL,
// a group frames itself, a text node shows its card.
func (m Model) canvasActivate(p *notePane) (tea.Model, tea.Cmd) {
	c, _, _ := p.canvasDoc()
	i := p.canvasFocus()
	if i < 0 {
		m.statusMsg = i18n.T(i18n.CanvasNothingSelected)
		return m, nil
	}
	n := c.Nodes[i]
	switch n.Type {
	case "file", "link":
		return m.openCanvasNode(p, "replace")
	case "group":
		p.cv.placed = true
		p.cv.fit(n.Rect(), canvasZoomMax)
		m.statusMsg = i18n.T(i18n.CanvasGroupFit, p.canvasNodeTitle(n))
		return m, nil
	}
	return m.canvasPeek(p)
}

// canvasPeek is K: the file node's note card, the link's URL card, a
// text node's (or group's) own card.
func (m Model) canvasPeek(p *notePane) (tea.Model, tea.Cmd) {
	c, _, _ := p.canvasDoc()
	i := p.canvasFocus()
	if i < 0 {
		m.statusMsg = i18n.T(i18n.CanvasNothingSelected)
		return m, nil
	}
	n := c.Nodes[i]
	switch n.Type {
	case "file":
		abs := filepath.Join(m.rootDir, filepath.FromSlash(n.File))
		if pathIsInsideVault(m.rootDir, abs) {
			if note, err := filesystem.ReadNote(abs); err == nil {
				m.hover = &hoverCard{note: note, anchor: strings.TrimPrefix(n.Subpath, "#"), from: p}
				return m, nil
			}
		}
		m.statusMsg = i18n.T(i18n.CanvasFileNotFound, n.File)
		return m, nil
	case "link":
		return m.openHover(p, noteLink{target: n.URL, external: true})
	}
	m.openNodeDetail(p, c, i)
	return m, nil
}

// openCanvasNode opens the selected file node's note (or link URL).
func (m Model) openCanvasNode(p *notePane, how string) (Model, tea.Cmd) {
	c, _, _ := p.canvasDoc()
	i := p.canvasFocus()
	if i < 0 {
		return m, nil
	}
	n := c.Nodes[i]
	switch {
	case n.Type == "file" && n.File != "":
		abs := filepath.Join(m.rootDir, filepath.FromSlash(n.File))
		if !pathIsInsideVault(m.rootDir, abs) {
			m.statusMsg = i18n.T(i18n.CanvasFileOutside, n.File)
			return m, nil
		}
		note, err := filesystem.ReadNote(abs)
		if err != nil {
			m.statusMsg = i18n.T(i18n.CanvasFileNotFound, n.File)
			return m, nil
		}
		m.syncFocusOut()
		cmd := m.openNoteIn(note, how)
		if n.Subpath != "" {
			m.jumpToAnchor(m.ws.focus, strings.TrimPrefix(n.Subpath, "#"))
		}
		return m, cmd
	case n.URL != "":
		openURLFn(n.URL)
		m.statusMsg = i18n.T(i18n.CanvasOpenedBrowser)
	default:
		m.statusMsg = i18n.T(i18n.CanvasEnterOpensFiles)
	}
	return m, nil
}

// openCanvasRow is kept for ⌃w f (windowCmd).
func (m Model) openCanvasRow(p *notePane, how string) (Model, tea.Cmd) {
	return m.openCanvasNode(p, how)
}
