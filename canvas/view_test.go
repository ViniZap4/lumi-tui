package canvas

import (
	"reflect"
	"testing"
)

func grid() []Node {
	return []Node{
		{ID: "g", Type: "group", X: 0, Y: 0, Width: 1000, Height: 600},
		{ID: "a", Type: "text", X: 20, Y: 20, Width: 200, Height: 100},
		{ID: "b", Type: "text", X: 400, Y: 30, Width: 200, Height: 100},
		{ID: "c", Type: "text", X: 20, Y: 300, Width: 200, Height: 100},
		{ID: "d", Type: "text", X: 420, Y: 320, Width: 200, Height: 100},
	}
}

func TestReadingOrderGroupsLast(t *testing.T) {
	if got := ReadingOrder(grid()); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 0}) {
		t.Fatalf("order %v", got)
	}
}

func TestNearestIsSpatial(t *testing.T) {
	n := grid()
	for _, c := range []struct {
		from int
		dir  byte
		want int
	}{{1, 'l', 2}, {1, 'j', 3}, {2, 'h', 1}, {2, 'j', 4}, {4, 'k', 2}, {4, 'h', 3}, {1, 'k', -1}, {1, 'h', -1}} {
		if got := Nearest(n, c.from, c.dir); got != c.want {
			t.Errorf("%s %c → %d, want %d", n[c.from].ID, c.dir, got, c.want)
		}
	}
}

func TestEdgeSidesAndChildren(t *testing.T) {
	n := grid()
	c := &Canvas{Nodes: n}
	if f, to := EdgeSides(Edge{}, n[1].Rect(), n[2].Rect()); f != "right" || to != "left" {
		t.Fatalf("auto %s %s", f, to)
	}
	if f, to := EdgeSides(Edge{FromSide: "bottom", ToSide: "top"}, n[1].Rect(), n[2].Rect()); f != "bottom" || to != "top" {
		t.Fatalf("named %s %s", f, to)
	}
	if got := c.Children(0); !reflect.DeepEqual(got, []int{1, 2, 3, 4}) {
		t.Fatalf("children %v", got)
	}
	if Host("https://www.example.com/a") != "example.com" || !(Edge{}).ArrowAtEnd() || (Edge{}).ArrowAtStart() {
		t.Fatal("host / arrows")
	}
}
