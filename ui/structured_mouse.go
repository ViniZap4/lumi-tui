package ui

// Mouse on the board and canvas views: a click focuses the card / node
// under it (a double-click opens it), a card dragged to another lane
// moves there (one card.move, Reading too: SPEC-PARTE2 §5a), a drag on
// the canvas's empty space pans the view and the wheel scrolls it
// (Shift: sideways, Ctrl: zoom).

import (
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) canvasWheel(p *notePane, msg tea.MouseMsg, wheel int) {
	cs := &p.cv
	switch {
	case msg.Ctrl:
		f := canvasZoomStep
		if wheel > 0 {
			f = 1 / f
		}
		cs.zoomBy(f)
	case msg.Shift:
		cs.panCells(wheel*4, 0)
	default:
		cs.panCells(0, wheel*2)
	}
}

// canvasClick: row is the body row (0 under the pane header).
func (m Model) canvasClick(p *notePane, r rect, msg tea.MouseMsg, row int, dbl bool, how string) (tea.Model, tea.Cmd) {
	cs := &p.cv
	if cs.outline {
		rows, c, _ := m.canvasRows(p)
		if c != nil && row >= 0 && row < len(rows) {
			if i := c.Index(rows[row].NodeID); i >= 0 {
				p.focusNode(i)
				if dbl || how != "replace" {
					return m.openCanvasNode(p, how)
				}
			}
		}
		return m, nil
	}
	x := msg.X - r.x
	if _, _, warn := p.canvasDoc(); warn != "" {
		row-- // the warning line
	}
	if i := p.canvasHitAt(x, row); i >= 0 {
		p.focusNode(i)
		if how != "replace" {
			return m.openCanvasNode(p, how)
		}
		if dbl {
			return m.canvasActivate(p)
		}
		return m, nil
	}
	cs.drag = &canvasDrag{x: msg.X, y: msg.Y, vx: cs.vx, vy: cs.vy}
	return m, nil
}

// boardClick focuses the card (or lane) under the pointer and picks the
// card up for a drag; a double-click opens it (⏎).
func (m Model) boardClick(p *notePane, r rect, msg tea.MouseMsg, row int, dbl bool) (tea.Model, tea.Cmd) {
	x := msg.X - r.x
	b := p.board()
	for _, h := range p.bv.hits {
		if x < h.x0 || x >= h.x1 || row < h.y0 || row >= h.y1 {
			continue
		}
		if h.vis == -2 {
			continue // empty lane space: a card hit wins when both match
		}
		p.bcol = h.col
		if h.vis >= 0 {
			p.bcard = h.vis
			if dbl {
				p.bv.drag = nil
				if p.bedit {
					return m.updateBoard(keyFor("enter"))
				}
				return m.boardPeek(p, b, true)
			}
			p.bv.drag = &boardDrag{col: h.col, card: h.vis}
		} else {
			p.bcard = clamp(p.bcard, 0, max(0, len(visibleCards(b, p.bcol, p.bfilter))-1))
			if dbl && p.laneCollapsed(b, h.col) {
				return m.boardFold(p, b)
			}
		}
		return m, nil
	}
	for _, h := range p.bv.hits {
		if h.vis == -2 && x >= h.x0 && x < h.x1 && row >= h.y0 && row < h.y1 {
			p.bcol = h.col
			p.bcard = clamp(p.bcard, 0, max(0, len(visibleCards(b, p.bcol, p.bfilter))-1))
		}
	}
	return m, nil
}

// structuredDrag: motion with the button held, and the release.
func (m Model) structuredDrag(p *notePane, r rect, msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	release := msg.Action == tea.MouseActionRelease
	switch p.view {
	case viewCanvas:
		cs := &p.cv
		if d := cs.drag; d != nil && cs.zoom > 0 {
			cs.vx = d.vx - float64(msg.X-d.x)/cs.zoom
			cs.vy = d.vy - float64(msg.Y-d.y)*2/cs.zoom
			if release {
				cs.drag = nil
			}
		}
	case viewBoard:
		d := p.bv.drag
		if d == nil || !release {
			return m, nil
		}
		p.bv.drag = nil
		x, row := msg.X-r.x, msg.Y-r.y-1
		b := p.board()
		for _, h := range p.bv.hits {
			if x < h.x0 || x >= h.x1 || row < h.y0 || row >= h.y1 || h.col == d.col {
				continue
			}
			// dropped on another lane: move there (at the card under the
			// pointer, else at the end)
			vis := visibleCards(b, d.col, p.bfilter)
			if d.card >= len(vis) {
				return m, nil
			}
			ci := vis[d.card]
			ti := len(b.Columns[h.col].Cards)
			if h.vis >= 0 {
				if tv := visibleCards(b, h.col, p.bfilter); h.vis < len(tv) {
					ti = tv[h.vis]
				}
			}
			if proj, rel, ok := m.projectOfBuffer(p.buf); ok {
				p.bcol = d.col
				if mm, cmd, done := m.projectMoveCard(p, proj, rel, b, ci, h.col, ti); done {
					return mm, cmd
				}
			}
			cmd := m.applyBoard(p, b.Move(d.col, ci, h.col, ti))
			p.bcol, p.bfilter, p.bcard = h.col, "", ti
			return m, cmd
		}
	}
	return m, nil
}
