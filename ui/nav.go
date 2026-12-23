package ui

// Back / forward history over the panes (docs/SPEC-NAVEGACAO.md §1).
//
//	Ctrl-o   back            Space [   back        (everywhere the leader works)
//	Ctrl-i   forward         Space ]   forward
//
// A terminal sends Tab for Ctrl-i, so Tab is forward only where it is free:
// in the reader, the split preview and the project view when the pane has a
// newer entry (otherwise Tab keeps cycling links). Each pane (layout node)
// owns a history; a pane that replaces what it shows pushes one entry (the
// observer below), a new split starts with a copy truncated to its current
// entry, and everything lives in memory only.

import (
	"os"
	"path/filepath"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/vim"
)

// navState is the Model's (shared) bookkeeping for the observer.
type navState struct {
	lastNode *layoutNode // the node focused after the previous message
	// win is the window's own history across Início and settings (the
	// screens that are no pane): one entry per surface visited.
	win *paneHist
}

func (m *Model) navSt() *navState {
	if m.nav == nil {
		m.nav = &navState{}
	}
	return m.nav
}

// locOf is where a pane is, as a history entry (cursor and mode current).
func (m *Model) locOf(p *notePane) (histEntry, bool) {
	if p == nil {
		return histEntry{}, false
	}
	e := histEntry{mode: strconv.Itoa(int(p.view))}
	switch {
	case p.cal != nil:
		e.kind, e.id, e.title, e.extra = "calendar", "calendar", "calendar", calModeID(p.cal)
		return e, true
	case p.proj != nil && p.buf != nil:
		e.kind, e.path = "project", p.buf.path
		e.extra = projTabIDs[p.proj.tab]
		e.id = "project:" + p.buf.path + ":" + e.extra
		e.title = termsafe.Name(filepath.Base(filepath.Dir(p.buf.path))) + " · " + e.extra
		return e, true
	case p.p2 != nil && p.buf != nil:
		e.kind, e.path = "project2", p.buf.path
		// SPEC-NAVEGACAO-PROJETOS §5: the key holds no view, so a view
		// change updates the entry (extra) instead of pushing one
		e.extra = p.p2.histExtra()
		e.id = "project2:" + p.buf.path
		e.title = termsafe.Name(filepath.Base(p.buf.path))
		return e, true
	case p.buf != nil:
		e.kind, e.path, e.id = "note", p.buf.path, "note:"+p.buf.path
		e.title = termsafe.Name(filepath.Base(p.buf.path))
		if p.buf.eng != nil {
			e.cursor = p.buf.eng.Cursor().Line
		}
		return e, true
	}
	return histEntry{}, false
}

func calModeID(cv *calView) string {
	if cv.mode == calAgenda {
		return "agenda"
	}
	return "calendar"
}

// observeNav keeps every pane's history in step with what the pane shows:
// it runs after each message. A change of place pushes an entry, a split
// copies the source pane's history, anything else refreshes the entry.
func (m *Model) observeNav() {
	st := m.navSt()
	m.observeWin(st)
	if m.ws == nil || m.ws.root == nil || m.viewMode != ViewFullNote {
		return
	}
	var walk func(n *layoutNode)
	walk = func(n *layoutNode) {
		if n == nil {
			return
		}
		if n.dir != 0 {
			for _, k := range n.kids {
				walk(k)
			}
			return
		}
		e, ok := m.locOf(n.pane)
		if !ok {
			return
		}
		switch cur, has := n.hist.current(); {
		case n.hist == nil:
			if st.lastNode != nil && st.lastNode != n && st.lastNode.hist != nil && m.ws.hasNode(st.lastNode) {
				n.hist = st.lastNode.hist.split()
			} else {
				n.hist = &paneHist{}
			}
			n.hist.push(e)
		case has && cur.id != e.id:
			n.hist.push(e)
		default:
			n.hist.update(e)
		}
	}
	walk(m.ws.root)
	if m.ws.focus != nil {
		st.lastNode = m.ws.nodeOf(m.ws.focus)
	}
}

// winSurface is the screen the window shows: "home", "settings" or "pane".
func (m *Model) winSurface() string {
	switch m.viewMode {
	case ViewStart:
		return "home"
	case ViewConfig:
		return "settings"
	case ViewFullNote:
		return "pane"
	}
	return ""
}

// observeWin pushes a window entry when the screen changes.
func (m *Model) observeWin(st *navState) {
	s := m.winSurface()
	if s == "" {
		return
	}
	if st.win == nil {
		st.win = &paneHist{}
	}
	st.win.push(histEntry{id: s, kind: s, title: s})
}

// hasNode reports whether n is still part of the layout.
func (w *workspace) hasNode(n *layoutNode) bool {
	found := false
	var walk func(x *layoutNode)
	walk = func(x *layoutNode) {
		if x == nil || found {
			return
		}
		if x == n {
			found = true
			return
		}
		for _, k := range x.kids {
			walk(k)
		}
	}
	walk(w.root)
	return found
}

// navGone reports an entry whose target cannot be shown any more.
func navGone(e histEntry) bool {
	switch e.kind {
	case "note", "project", "project2":
		_, err := os.Stat(e.path)
		return err != nil
	}
	return false
}

// navMove is nav.back (dir -1) / nav.forward (+1) on the focused pane.
func (m Model) navMove(dir int) (Model, tea.Cmd) {
	if m.viewMode == ViewStart || m.viewMode == ViewConfig {
		return m.navMoveWin(dir)
	}
	if m.ws == nil || m.ws.focus == nil || m.viewMode != ViewFullNote {
		return m, nil
	}
	p := m.ws.focus
	n := m.ws.nodeOf(p)
	if n == nil {
		return m, nil
	}
	m.observeNav() // the entry being left is current
	h := n.hist
	if h == nil {
		return m, nil
	}
	from := h.cur
	e, ok := h.move(dir, navGone)
	if !ok {
		switch {
		case h.notice == "stale":
			m.statusMsg = i18n.T(i18n.NavStale)
		case h.edge == "start":
			m.statusMsg = i18n.T(i18n.NavStart)
		default:
			m.statusMsg = i18n.T(i18n.NavEnd)
		}
		return m, nil
	}
	cmd, restored := m.navRestore(e)
	if !restored {
		h.cur = from
		for i := range h.entries {
			if h.entries[i].id == e.id {
				h.entries[i].stale = true
			}
		}
		m.statusMsg = i18n.T(i18n.NavStale)
		return m, cmd
	}
	if h.notice == "stale" {
		m.statusMsg = i18n.T(i18n.NavStale)
	}
	if nn := m.ws.nodeOf(m.ws.focus); nn != nil && nn != n {
		nn.hist, n.hist = h, nil // the pane object changed, the history stays
	}
	return m, tea.Batch(cmd, m.shapeCmd())
}

// navRestore shows entry e in the focused pane (without pushing).
func (m *Model) navRestore(e histEntry) (tea.Cmd, bool) {
	switch e.kind {
	case "calendar":
		mm, cmd := m.openCalendar(e.extra, false)
		*m = mm
		return cmd, m.ws.focus.cal != nil
	case "note", "project", "project2":
		note, err := filesystem.ReadNote(e.path)
		if err != nil || note == nil {
			return nil, false
		}
		m.syncFocusOut()
		cmd := m.openNoteIn(note, "replace")
		p := m.ws.focus
		switch e.kind {
		case "project":
			if p.proj != nil {
				for i, id := range projTabIDs {
					if id == e.extra {
						p.proj.tab = i
					}
				}
				m.loadProj(p.proj)
			}
		case "project2":
			if p.p2 != nil {
				p.p2.restore(e.extra)
				cmd = tea.Batch(cmd, m.loadP2(p.p2))
			}
		default:
			if v, err := strconv.Atoi(e.mode); err == nil && paneView(v) != p.view {
				m.setView(p, paneView(v))
			}
			if p.view != viewReader && p.buf.eng != nil {
				p.buf.eng.SetCursor(vim.Pos{Line: e.cursor})
			}
		}
		return cmd, true
	}
	return nil, false
}

// navKey handles the history keys of the focused pane: Ctrl-o back, Tab
// forward where it is free. ok=false lets the key go on.
func (m Model) navKey(key string) (Model, tea.Cmd, bool) {
	if m.ws == nil || m.ws.focus == nil || m.notePrefix != "" || m.winPending {
		return m, nil, false
	}
	p := m.ws.focus
	n := m.ws.nodeOf(p)
	switch key {
	case "ctrl+o":
		if s := m.activeSheet(); s != nil && s.composing {
			return m, nil, false // every key is text in the comment composer (§3.1)
		}
		if p.view != viewReader && p.view != viewBoard && p.view != viewCanvas && p.cal == nil && p.proj == nil && p.p2 == nil {
			if p.buf == nil || p.buf.eng == nil || p.buf.eng.Mode() != vim.ModeNormal {
				return m, nil, false // an insert / visual / command mode keeps its keys
			}
		}
		mm, cmd := m.navMove(-1)
		return mm, cmd, true
	case "tab":
		// projects2 is not free: Tab is its panel (SPEC-QUADRO-VIVO §12)
		freeTab := p.view == viewReader || p.cal == nil && p.proj != nil && p.p2 == nil || p.view == viewSplit && p.previewFocus
		if freeTab && n != nil && n.hist.canForward() {
			mm, cmd := m.navMove(1)
			return mm, cmd, true
		}
	}
	return m, nil, false
}

// navMoveWin is back / forward on Início and settings: the window's own
// history of the screens it showed.
func (m Model) navMoveWin(dir int) (Model, tea.Cmd) {
	st := m.navSt()
	m.observeWin(st)
	h := st.win
	from := h.cur
	e, ok := h.move(dir, func(e histEntry) bool { return e.kind == "pane" && (m.ws == nil || m.ws.root == nil) })
	if !ok {
		m.statusMsg = i18n.T(map[string]i18n.Key{"start": i18n.NavStart, "end": i18n.NavEnd, "": i18n.NavStale}[h.edge])
		return m, nil
	}
	switch e.kind {
	case "home":
		mm, cmd := m.goStart()
		m = mm
		return m, cmd
	case "settings":
		m.enterConfig()
		return m, nil
	case "pane":
		m.closeOverlay()
		m.viewMode = ViewFullNote
		return m, m.shapeCmd()
	}
	h.cur = from
	return m, nil
}
