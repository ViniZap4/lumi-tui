package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"
)

func mouse(t *testing.T, m Model, x, y int, a tea.MouseAction, b tea.MouseButton) Model {
	t.Helper()
	next, cmd := m.Update(tea.MouseMsg{X: x, Y: y + m.topRows(), Action: a, Button: b}) // body coordinates
	return settle(next.(Model), cmd)
}

// Edit: O above, r rename, < > move lanes, za folds, u / ⌃r.
func TestBoardEditLaneKeys(t *testing.T) {
	pinToday(t)
	dir := richVault(t)
	path := filepath.Join(dir, "sprint.md")
	read := func() string { b, _ := os.ReadFile(path); return string(b) }
	m := openNamed(t, sizedModel(t, dir, 120, 30), "Sprint")
	m = keys(t, m, "i", "j", "O")
	m = typeText(t, m, "acima")
	m = keys(t, m, "enter")
	if !strings.Contains(read(), "- [ ] acima\n- [ ] Escrever") {
		t.Fatalf("O adds above:\n%s", read())
	}
	m = keys(t, m, "r", "ctrl+u")
	m = typeText(t, m, "Ideias")
	m = keys(t, m, "enter")
	if !strings.Contains(read(), "## Ideias\n") {
		t.Fatalf("r renames:\n%s", read())
	}
	m = keys(t, m, ">")
	if got := read(); strings.Index(got, "## Fazendo") > strings.Index(got, "## Ideias") || m.ws.focus.bcol != 1 {
		t.Fatalf("> moves the lane right:\n%s", got)
	}
	m = keys(t, m, "u")
	if got := read(); strings.Index(got, "## Fazendo") < strings.Index(got, "## Ideias") {
		t.Fatalf("u undoes:\n%s", got)
	}
	m = keys(t, m, "ctrl+r")
	if got := read(); strings.Index(got, "## Fazendo") > strings.Index(got, "## Ideias") {
		t.Fatalf("⌃r redoes:\n%s", got)
	}
	m = keys(t, m, "z", "a")
	if !m.ws.focus.laneCollapsed(m.ws.focus.board(), m.ws.focus.bcol) || m.ws.focus.cardIndex(m.ws.focus.board()) != -1 {
		t.Fatal("za folds the lane")
	}
	m = keys(t, m, "z", "a")
	if m.ws.focus.laneCollapsed(m.ws.focus.board(), m.ws.focus.bcol) {
		t.Fatal("za unfolds")
	}
}

// The detail card: x toggles in place, i edits, Esc closes.
func TestBoardCardDetail(t *testing.T) {
	pinToday(t)
	dir := richVault(t)
	path := filepath.Join(dir, "sprint.md")
	m := openNamed(t, sizedModel(t, dir, 100, 30), "Sprint")
	m = keys(t, m, "j", "j", "j", "enter") // "Ideia solta": no link → detail
	if m.hover == nil || m.hover.inline == nil || m.hover.inline.title != "Ideia solta" {
		t.Fatalf("⏎ opens the detail: %+v", m.hover)
	}
	m = keys(t, m, "x")
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "- [x] Ideia solta") || !strings.Contains(m.hover.inline.sub, "concluído") {
		t.Fatalf("x in the detail toggles:\n%s", b)
	}
	m = keys(t, m, "i")
	if m.hover != nil || !m.ws.focus.bedit || m.ws.focus.binput != "edit" {
		t.Fatal("i edits the card")
	}
}

// Mouse: a click focuses a card; a drag to another lane moves it.
func TestBoardMouse(t *testing.T) {
	pinToday(t)
	dir := richVault(t)
	path := filepath.Join(dir, "sprint.md")
	m := openNamed(t, sizedModel(t, dir, 120, 30), "Sprint")
	m.mouseOn = true
	_ = m.View()
	var src, dst boardHit
	for _, h := range m.ws.focus.bv.hits {
		if h.col == 0 && h.vis == 3 {
			src = h
		}
		if h.col == 2 && h.vis == -2 {
			dst = h
		}
	}
	// body row 0 is screen row 1 (the pane header above it)
	m = mouse(t, m, src.x0+3, src.y0+1, tea.MouseActionPress, tea.MouseButtonLeft)
	if p := m.ws.focus; p.bcol != 0 || p.bcard != 3 {
		t.Fatalf("click focuses: %d/%d", p.bcol, p.bcard)
	}
	m = mouse(t, m, dst.x0+3, dst.y0+3, tea.MouseActionMotion, tea.MouseButtonLeft)
	m = mouse(t, m, dst.x0+3, dst.y0+3, tea.MouseActionRelease, tea.MouseButtonNone)
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "## Revisão\n\n- [ ] Ideia solta") || m.ws.focus.bcol != 2 {
		t.Fatalf("drag moves:\n%s", b)
	}
}

func TestCanvasNavigationKeys(t *testing.T) {
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 120, 30), "plan")
	p := m.ws.focus
	c, _, _ := p.canvasDoc()
	id := func() string {
		if i := p.canvasFocus(); i >= 0 {
			return c.Nodes[i].ID
		}
		return ""
	}
	if id() != "t1" {
		t.Fatalf("opens on the first node: %s", id())
	}
	for _, s := range []struct{ k, want string }{{"l", "f1"}, {"j", "l1"}, {"h", "t2"}, {"k", "t1"}, {"tab", "f1"}, {"shift+tab", "t1"}, {"G", "g2"}} {
		m = keys(t, m, s.k)
		if id() != s.want {
			t.Fatalf("%s → %s, want %s", s.k, id(), s.want)
		}
	}
	// ⏎ on a group frames it (zoom in)
	z := p.cv.zoom
	m = keys(t, m, "enter")
	if p.cv.zoom <= z {
		t.Fatalf("⏎ on a group frames it: %g → %g", z, p.cv.zoom)
	}
	m = keys(t, m, "0")
	z = p.cv.zoom
	m = keys(t, m, "+")
	if p.cv.zoom <= z {
		t.Fatal("+ zooms in")
	}
	m = keys(t, m, "z", "o", "_")
	if p.cv.zoom >= z {
		t.Fatal("zo _ zoom out")
	}
	vx := p.cv.vx
	m = keys(t, m, "right")
	if p.cv.vx <= vx {
		t.Fatal("→ pans")
	}
	// Esc: nothing selected, hjkl pan
	m = keys(t, m, "g", "g", "esc")
	if p.canvasFocus() != -1 {
		t.Fatal("Esc clears the selection")
	}
	vy := p.cv.vy
	m = keys(t, m, "j")
	if p.cv.vy <= vy || p.canvasFocus() != -1 {
		t.Fatal("j pans with nothing selected")
	}
	m = keys(t, m, "tab")
	if id() == "" {
		t.Fatal("Tab selects again")
	}
	// K on a text node: its own card
	m = keys(t, m, "g", "g", "K")
	if m.hover == nil || m.hover.inline == nil || !strings.Contains(m.hover.inline.body, "legível") {
		t.Fatalf("K on a text node: %+v", m.hover)
	}
	m = keys(t, m, "esc", "l", "enter")
	if m.ws.focus.buf.note.Title != "Two" {
		t.Fatal("⏎ on a file node opens it")
	}
}

func TestCanvasMouse(t *testing.T) {
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 120, 30), "plan")
	m.mouseOn = true
	_ = m.View()
	p := m.ws.focus
	c, _, _ := p.canvasDoc()
	var hit canvasHit
	for _, h := range p.cv.hits {
		if c.Nodes[h.node].ID == "l1" {
			hit = h
		}
	}
	m = mouse(t, m, hit.x0+2, hit.y0+2, tea.MouseActionPress, tea.MouseButtonLeft)
	if i := p.canvasFocus(); i < 0 || c.Nodes[i].ID != "l1" {
		t.Fatal("click selects the node")
	}
	// drag on empty space pans
	vx := p.cv.vx
	m = mouse(t, m, 1, 2, tea.MouseActionPress, tea.MouseButtonLeft)
	m = mouse(t, m, 11, 2, tea.MouseActionMotion, tea.MouseButtonLeft)
	m = mouse(t, m, 11, 2, tea.MouseActionRelease, tea.MouseButtonNone)
	if p.cv.vx >= vx || p.cv.drag != nil {
		t.Fatalf("drag pans: %g → %g", vx, p.cv.vx)
	}
}

// NO_COLOR: the drawing keeps its shape and has no colour.
func TestBoardCanvasNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 120, 30), "plan")
	withProfile(t, termenv.ANSI256, "")
	out := m.View()
	if reAnyColor.MatchString(out) {
		t.Fatal("colours under NO_COLOR")
	}
	if !strings.Contains(stripAnsi(out), "┏") {
		t.Fatal("selection drawn without colour (heavy border)")
	}
	m = openNamed(t, sizedModel(t, dir, 120, 30), "Sprint")
	if out := m.View(); reAnyColor.MatchString(out) || !strings.Contains(stripAnsi(out), "▌") {
		t.Fatal("board under NO_COLOR")
	}
}

// One j / l moves exactly one card / lane.
func TestBoardStepIsOne(t *testing.T) {
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 120, 30), "Sprint")
	p := m.ws.focus
	b := p.board()
	if len(b.Columns) < 2 {
		t.Skip("needs two lanes")
	}
	c0 := p.cardIndex(b)
	m = keys(t, m, "j")
	if c1 := p.cardIndex(p.board()); c1 != c0+1 && len(b.Columns[p.bcol].Cards) > c0+1 {
		t.Fatalf("j: %d -> %d", c0, c1)
	}
	l0 := p.bcol
	m = keys(t, m, "l")
	if p.bcol != l0+1 {
		t.Fatalf("l: %d -> %d", l0, p.bcol)
	}
}
