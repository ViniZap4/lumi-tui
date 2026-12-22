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

// A selection of lines that are gone: visual mode ends and no key reaches for
// them.
func TestReplaceEndsTheSelection(t *testing.T) {
	for _, sel := range []string{"Gvgg", "GVgg", "G<C-v>gg", "ggvG", "Gvgg<Esc>gv"} {
		for _, key := range []string{"y", "d", "o", "gv", "vgvy"} {
			for _, set := range []func(*Engine, string){func(e *Engine, s string) { e.Replace(s) }, (*Engine).SetText} {
				e := New("um\ndois\ntres\nquatro", DefaultOptions())
				e.FeedKeys(sel)
				set(e, "u")
				if e.Mode() != ModeNormal {
					t.Fatalf("%s: mode %v", sel, e.Mode())
				}
				e.FeedKeys(key + "<Esc>")
				e.Text()
			}
		}
	}
}

// R at the end of a line goes on there.
func TestReplaceInReplaceMode(t *testing.T) {
	e := New("um\ndois", DefaultOptions())
	e.FeedKeys("Rxy")
	at := e.Cursor()
	e.Replace("xy\ndeles")
	e.SetCursor(at)
	e.FeedKeys("z<Esc>")
	if got := e.Text(); got != "xyz\ndeles" {
		t.Fatalf("%q", got)
	}
}
