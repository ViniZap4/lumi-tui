package ui

// The docked issue panel as a window (docs/SPEC-NAVEGACAO-PROJETOS.md
// §3.2 D3, §4; wave N2): the panel docks inside the pane that owns the
// project view, on its right (default) or left in a pane of 100 columns
// or more, at the bottom in a narrower one. It counts as the window on
// its docked side: `Ctrl-w h/j/k/l` and `Ctrl-h/j/k/l` from the body
// reach it when it lies that way, from the panel they come back to the
// body when it lies that way, and every other direction goes to the
// neighbour pane, as before. Full screen (`Ctrl-w z` in the panel) has
// no window beside it: `Ctrl-w h/l` refuse there.

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// p2NarrowCols: under this pane width the panel is a bottom region (§4).
const p2NarrowCols = 100

// dockAt is the panel's side in a pane w columns wide: left | right |
// bottom.
func (v *p2View) dockAt(w int) string {
	if w < p2NarrowCols {
		return "bottom"
	}
	if v.panel.dock == "left" {
		return "left"
	}
	return "right"
}

// p2PaneWidth is the focused pane's width (the terminal's when the
// layout has no rectangle for it yet).
func (m Model) p2PaneWidth() int {
	if m.ws != nil && m.ws.focus != nil {
		if r, ok := m.layoutRects()[m.ws.focus]; ok && r.w > 0 {
			return r.w
		}
	}
	return m.width
}

// panelUp: the panel is on screen and can take or give the focus.
func (v *p2View) panelUp() bool { return v.tab == p2TabIssues && v.panel.open }

// p2Toward maps a dock side to the direction key that reaches it from
// the body, and the one that comes back from the panel.
var p2Toward = map[string][2]string{"right": {"l", "h"}, "left": {"h", "l"}, "bottom": {"j", "k"}}

// p2Spatial moves the focus one window toward d (h/j/k/l) from the body
// or the panel. ok=false: the panel is not up, the host moves panes as
// before. pane: a move to a neighbour pane is allowed (Ctrl-hjkl only
// move panes with the pane-navigation setting on).
func (m Model) p2Spatial(v *p2View, d string, pane bool) (Model, tea.Cmd, bool) {
	if !v.panelUp() {
		return m, nil, false
	}
	dirs := p2Toward[v.dockAt(m.p2PaneWidth())]
	if v.panel.focus {
		if v.panel.zoom && (d == "h" || d == "l") {
			m.p2Refuse(v, i18n.T(i18n.PnavNoWindow))
			return m, nil, true
		}
		if d == dirs[1] && !v.panel.zoom {
			v.panel.focus = false // back to the body (the panel stays open)
			return m, nil, true
		}
	} else if d == dirs[0] {
		v.panel.focus = true
		return m, nil, true
	}
	// beyond the panel (or away from it): the neighbour pane; the pane
	// left behind lands on its body when focus comes back (§3.1). With
	// pane navigation off (Ctrl-hjkl) the key is not ours: the host has it.
	if !pane {
		return m, nil, false
	}
	from := m.ws.focus
	m.moveFocusDir(d)
	if m.ws.focus != from {
		v.panel.focus, v.panel.zoom = false, false
	}
	return m, nil, true
}

// p2WindowKey is `Ctrl-w <key>` on a project screen: the panel's window
// keys; ok=false leaves the key to the host's window commands.
func (m Model) p2WindowKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	if v.tab != p2TabIssues || v.prefix != "" || v.hints.on {
		return m, nil, false
	}
	switch key {
	case "h", "j", "k", "l", "left", "down", "up", "right", "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l":
		d := map[string]string{"left": "h", "down": "j", "up": "k", "right": "l"}[key]
		if d == "" {
			d = key[len(key)-1:]
		}
		return m.p2Spatial(v, d, true)
	case "z", "ctrl+z":
		if !v.panel.open || !v.panel.focus {
			return m, nil, false // the pane's own zoom
		}
		v.panel.zoom = !v.panel.zoom
		return m, nil, true
	case "P":
		// panel.toggle: open on the cursor issue (focused), or close
		if v.panel.open {
			v.panel.open, v.panel.focus, v.panel.zoom = false, false, false
			return m, nil, true
		}
		mm, cmd := m.p2PanelToggle(v)
		return mm, cmd, true
	case "H", "L":
		// panel.dock: the side it docks to in a wide pane
		if !v.panel.open {
			return m, nil, false
		}
		v.panel.dock = map[string]string{"H": "left", "L": "right"}[key]
		return m, nil, true
	}
	return m, nil, false
}
