package vim

import "testing"

func TestReplaceStartsUndoAgain(t *testing.T) {
	e := New("um\ndois", DefaultOptions())
	e.FeedKeys("xxu") // one step to undo, one to redo
	if !e.Replace("deles\ndois") || e.Replace("deles\ndois") {
		t.Fatal("dropped is wrong")
	}
	e.FeedKeys("uu<C-r><C-r>")
	if got := e.Text(); got != "deles\ndois" {
		t.Fatalf("%q", got)
	}
}

// What is typed after it is one step; a block insert whose lines are gone does
// not reach for them.
func TestReplaceWhileInserting(t *testing.T) {
	e := New("um\ndois\ntres", DefaultOptions())
	e.FeedKeys("j<C-v>jIa")
	e.Replace("deles")
	e.FeedKeys("b<Esc>")
	if e.Text() == "deles" {
		t.Fatal("not typed")
	}
	e.FeedKeys("uu")
	if got := e.Text(); got != "deles" {
		t.Fatalf("%q", got)
	}
}
