package canvas

// Geometry for the terminal canvas (SPEC-PARTE2 §6, TUI): reading
// order, spatial focus, edge sides and bounds, in world units (JSON
// Canvas pixels). Pure: the ui package maps world to cells and draws.

import (
	"math"
	"net/url"
	"sort"
	"strings"
)

// Rect is a world rectangle.
type Rect struct{ X, Y, W, H float64 }

// Rect is the node's box (a zero or negative size counts as 1).
func (n Node) Rect() Rect {
	return Rect{float64(n.X), float64(n.Y), math.Max(1, float64(n.Width)), math.Max(1, float64(n.Height))}
}

// Center is the box centre.
func (r Rect) Center() (float64, float64) { return r.X + r.W/2, r.Y + r.H/2 }

// Contains reports whether o lies inside r.
func (r Rect) Contains(o Rect) bool {
	return o.X >= r.X && o.Y >= r.Y && o.X+o.W <= r.X+r.W && o.Y+o.H <= r.Y+r.H
}

// Bounds is the box around every node (ok=false with no node).
func Bounds(nodes []Node) (Rect, bool) {
	if len(nodes) == 0 {
		return Rect{}, false
	}
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, n := range nodes {
		r := n.Rect()
		x0, y0 = math.Min(x0, r.X), math.Min(y0, r.Y)
		x1, y1 = math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, true
}

// ReadingOrder is the Tab order: top to bottom (rows of 40 units),
// then left to right; groups last (web canvas-view.ts readingOrder).
// It returns node indexes.
func ReadingOrder(nodes []Node) []int {
	idx := make([]int, len(nodes))
	for i := range idx {
		idx[i] = i
	}
	row := func(y int) int { return int(math.Round(float64(y) / 40)) }
	sort.SliceStable(idx, func(i, j int) bool {
		a, b := nodes[idx[i]], nodes[idx[j]]
		if (a.Type == "group") != (b.Type == "group") {
			return b.Type == "group"
		}
		if ra, rb := row(a.Y), row(b.Y); ra != rb {
			return ra < rb
		}
		if a.X != b.X {
			return a.X < b.X
		}
		return a.Y < b.Y
	})
	return idx
}

// Nearest is the node a spatial move from node `from` lands on in
// direction dir (h, j, k or l), -1 when there is none. Distances are
// measured between centres with y halved (a terminal cell is about
// twice as tall as wide, so this is what the eye sees); the cross-axis
// offset weighs double so a move stays in its lane, and a node inside
// the 45° cone of the direction beats any node outside it. A group that holds
// the node is never a target (it is "around", not "beside").
func Nearest(nodes []Node, from int, dir byte) int {
	if from < 0 || from >= len(nodes) {
		return -1
	}
	fr := nodes[from].Rect()
	fx, fy := fr.Center()
	best, bestScore := -1, math.Inf(1)
	for i, n := range nodes {
		if i == from {
			continue
		}
		r := n.Rect()
		if n.Type == "group" && r.Contains(fr) {
			continue
		}
		if nodes[from].Type == "group" && fr.Contains(r) {
			continue
		}
		cx, cy := r.Center()
		dx, dy := cx-fx, (cy-fy)/2
		var along, across float64
		switch dir {
		case 'l':
			along, across = dx, dy
		case 'h':
			along, across = -dx, dy
		case 'j':
			along, across = dy, dx
		case 'k':
			along, across = -dy, dx
		default:
			return -1
		}
		if along <= 0.5 {
			continue
		}
		score := along + 2*math.Abs(across)
		if math.Abs(across) > along {
			score += 1e6 // outside the 45° cone: only when nothing is inside
		}
		if score < bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// AutoSides are the facing sides for an edge that names none.
func AutoSides(a, b Rect) (string, string) {
	ax, ay := a.Center()
	bx, by := b.Center()
	dx, dy := bx-ax, by-ay
	if math.Abs(dx) >= math.Abs(dy) {
		if dx >= 0 {
			return "right", "left"
		}
		return "left", "right"
	}
	if dy >= 0 {
		return "bottom", "top"
	}
	return "top", "bottom"
}

// EdgeSides are the sides an edge leaves and enters by: the ones it
// names, else the facing ones.
func EdgeSides(e Edge, a, b Rect) (string, string) {
	fs, ts := AutoSides(a, b)
	if validSide(e.FromSide) {
		fs = e.FromSide
	}
	if validSide(e.ToSide) {
		ts = e.ToSide
	}
	return fs, ts
}

func validSide(s string) bool { return s == "top" || s == "right" || s == "bottom" || s == "left" }

// ArrowAtEnd / ArrowAtStart: JSON Canvas defaults are toEnd "arrow" and
// fromEnd "none".
func (e Edge) ArrowAtEnd() bool   { return e.ToEnd != "none" }
func (e Edge) ArrowAtStart() bool { return e.FromEnd == "arrow" }

// Host is a link node's host ("example.com"), the URL when unparsable.
func Host(u string) string {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil || p.Host == "" {
		return u
	}
	return strings.TrimPrefix(p.Host, "www.")
}

// Index is the index of node id, -1 when absent.
func (c *Canvas) Index(id string) int {
	for i, n := range c.Nodes {
		if n.ID == id {
			return i
		}
	}
	return -1
}

// Degree counts the edges touching node id.
func (c *Canvas) Degree(id string) int {
	n := 0
	for _, e := range c.Edges {
		if e.FromNode == id || e.ToNode == id {
			n++
		}
	}
	return n
}

// Children are the nodes whose smallest enclosing group is g (by
// geometric containment, as in Outline), in reading order.
func (c *Canvas) Children(g int) []int {
	if g < 0 || g >= len(c.Nodes) || c.Nodes[g].Type != "group" {
		return nil
	}
	gr := c.Nodes[g].Rect()
	var out []int
	for _, i := range ReadingOrder(c.Nodes) {
		if i == g {
			continue
		}
		r := c.Nodes[i].Rect()
		if !gr.Contains(r) {
			continue
		}
		// a smaller group in between owns it
		owned := false
		for j, o := range c.Nodes {
			if j == g || j == i || o.Type != "group" {
				continue
			}
			or := o.Rect()
			if or.Contains(r) && gr.Contains(or) && or.W*or.H < gr.W*gr.H {
				owned = true
				break
			}
		}
		if !owned {
			out = append(out, i)
		}
	}
	return out
}
