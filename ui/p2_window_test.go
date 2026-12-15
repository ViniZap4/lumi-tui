package ui

import (
	"strings"
	"testing"
)

// N2 (SPEC-NAVEGACAO-PROJETOS §3.2, §4): the docked panel is a window.

func p2Window(t *testing.T, w int) (Model, *p2View) {
	t.Helper()
	m, _, _ := p2Book(t, 4)
	m.width = w
	m = p2Open(t, m, "App")
	m = keys(t, m, "2") // Lista: the panel insets every issue view
	m = p2Settle(t, m, nil)
	// the grid's open state is remembered per device: start closed
	m.cfg.PanelProps, m.ws.focus.p2.panel.grid = false, false
	return m, m.ws.focus.p2
}

func TestP2PanelWindowTwoPanes(t *testing.T) {
	m, v := p2Window(t, 2*p2NarrowCols+20)
	left := m.ws.focus
	m = keys(t, m, "ctrl+w", "v") // a pane to the right
	if m.ws.focus == left {
		m.moveFocusDir("l")
	}
	right := m.ws.focus
	m.moveFocusDir("h")
	if m.ws.focus != left {
		t.Fatal("could not return to the project pane")
	}
	m = keys(t, m, "shift+tab") // S-Tab = Tab: open and focus
	if !v.panel.open || !v.panel.focus {
		t.Fatalf("S-Tab: open=%v focus=%v", v.panel.open, v.panel.focus)
	}
	m = keys(t, m, "shift+tab")
	if v.panel.focus || !v.panel.open {
		t.Fatal("S-Tab in the panel did not hand the keys back to the body")
	}
	m = keys(t, m, "ctrl+w", "l")
	if m.ws.focus != left || !v.panel.focus {
		t.Fatal("Ctrl-w l from the body did not reach the right-docked panel")
	}
	m = keys(t, m, "ctrl+h")
	if v.panel.focus {
		t.Fatal("Ctrl-h from the panel did not come back to the body")
	}
	m = keys(t, m, "ctrl+l", "ctrl+w", "l")
	if m.ws.focus != right {
		t.Fatal("Ctrl-w l from the panel did not reach the pane beyond it")
	}
	m.moveFocusDir("h")
	if v.panel.focus {
		t.Fatal("arriving back must land on the body (§3.1)")
	}
	// docked left: the mirror
	m = keys(t, m, "ctrl+w", "H")
	if v.panel.dock != "left" {
		t.Fatalf("Ctrl-w H docked %q", v.panel.dock)
	}
	m = keys(t, m, "ctrl+w", "h")
	if !v.panel.focus {
		t.Fatal("Ctrl-w h from the body did not reach the left-docked panel")
	}
	lines := strings.Split(stripAnsi(m.View()), "\n")
	box := false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimLeft(l, " "), "╭") && strings.Index(l, "╭") < 10 {
			box = true
		}
	}
	if !box {
		t.Fatalf("the left-docked panel is not on the left:\n%s", strings.Join(lines, "\n"))
	}
}

func TestP2PanelZoomRefuses(t *testing.T) {
	m, v := p2Window(t, 120)
	m = keys(t, m, "tab", "ctrl+w", "z")
	if !v.panel.zoom {
		t.Fatal("Ctrl-w z in the panel is not full screen")
	}
	if strings.Contains(stripAnsi(m.View()), "Tarefa 3") {
		t.Fatal("the zoomed panel left the body on screen")
	}
	for _, k := range []string{"h", "l"} {
		before := v.refused
		m = keys(t, m, "ctrl+w", k)
		if v.refused != before+1 || m.statusMsg != "sem janela ao lado" || !v.panel.focus {
			t.Fatalf("Ctrl-w %s while zoomed: refused %d→%d, notice %q", k, before, v.refused, m.statusMsg)
		}
	}
	m = keys(t, m, "ctrl+w", "z")
	if v.panel.zoom {
		t.Fatal("Ctrl-w z did not leave full screen")
	}
	_ = m
}

func TestP2PanelBottomWhenNarrow(t *testing.T) {
	m, v := p2Window(t, 90)
	if v.dockAt(m.p2PaneWidth()) != "bottom" {
		t.Fatalf("a 90-column pane docks %q", v.dockAt(m.p2PaneWidth()))
	}
	m = keys(t, m, "tab", "tab") // open, then back to the body
	m = keys(t, m, "ctrl+w", "j")
	if !v.panel.focus {
		t.Fatal("Ctrl-w j did not reach the bottom panel")
	}
	m = keys(t, m, "ctrl+w", "k")
	if v.panel.focus {
		t.Fatal("Ctrl-w k did not come back to the body")
	}
	golden(t, "p2-list-panel-bottom-90x30", m.View())
}

func TestP2PanelInsetList(t *testing.T) {
	m, v := p2Window(t, 120)
	m = keys(t, m, "tab")
	if !v.panel.open {
		t.Fatal("no panel")
	}
	out := stripAnsi(m.View())
	if !strings.Contains(out, "Tarefa 1") || !strings.Contains(out, "╭") {
		t.Fatalf("Lista did not make room for the panel:\n%s", out)
	}
	golden(t, "p2-list-panel-120x30", m.View())
	m = keys(t, m, "tab", "3") // the body has the keys again; Árvore keeps the panel
	if v.display != p2Tree || !v.panel.open {
		t.Fatalf("display %d, panel %v", v.display, v.panel.open)
	}
	golden(t, "p2-tree-panel-120x30", m.View())
}

// With pane navigation off, Ctrl-hjkl that does not reach the panel is
// not the screen's: p2Spatial leaves it to the host (ok=false).
func TestP2PanelCtrlHJKLWithoutPaneNav(t *testing.T) {
	m, v := p2Window(t, 120)
	m.paneNav = false
	m = keys(t, m, "tab", "tab") // open, back to the body
	if _, _, ok := m.p2Spatial(v, "h", m.paneNav); ok {
		t.Fatal("Ctrl-h away from the panel was swallowed with pane navigation off")
	}
	if _, _, ok := m.p2Spatial(v, "l", m.paneNav); !ok || !v.panel.focus {
		t.Fatal("Ctrl-l still reaches the docked panel")
	}
	if _, _, ok := m.p2Spatial(v, "j", m.paneNav); ok {
		t.Fatal("Ctrl-j from the panel was swallowed with pane navigation off")
	}
}
