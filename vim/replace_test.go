package vim

import (
	"strings"
	"testing"
)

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

// addLine is a merge for texts where theirs is base with a line on top.
func addLine(base, ours, theirs string) (string, bool) {
	top, ok := strings.CutSuffix(theirs, base)
	return top + ours, ok && !strings.HasPrefix(ours, "não")
}

// Every step, back and forth, gets what came from outside; the cursor of a step
// goes along.
func TestRebaseKeepsTheHistory(t *testing.T) {
	e := New("um\ndois", DefaultOptions())
	e.FeedKeys("jAa<Esc>Ab<Esc>Ac<Esc>u") // dois, doisa, doisab; redo: doisabc
	if kept, dropped := e.Rebase("deles\num\ndoisab", addLine); kept != 2 || dropped {
		t.Fatalf("kept %d, dropped %v", kept, dropped)
	}
	for _, c := range [][2]string{{"<C-r>", "doisabc"}, {"u", "doisab"}, {"u", "doisa"}, {"u", "dois"}, {"u", "dois"}, {"3<C-r>", "doisabc"}} {
		e.FeedKeys(c[0])
		if got := e.Text(); got != "deles\num\n"+c[1] || e.Cursor().Line != 2 {
			t.Fatalf("after %s: %q, at %v", c[0], got, e.Cursor())
		}
	}
}

// A step that cannot have it goes, with all behind it.
func TestRebaseDropsFromTheFirstThatFails(t *testing.T) {
	e := New("um", DefaultOptions())
	for _, s := range []string{"não", "dois", "tres"} {
		e.SetText(s)
	}
	if kept, dropped := e.Rebase("deles\ntres", addLine); kept != 1 || !dropped {
		t.Fatalf("kept %d, dropped %v", kept, dropped)
	}
	e.FeedKeys("uuu")
	if got := e.Text(); got != "deles\ndois" {
		t.Fatalf("%q", got)
	}
	none := func(string, string, string) (string, bool) { return "", false }
	if kept, dropped := e.Rebase("outro", none); kept != 0 || !dropped {
		t.Fatalf("kept %d, dropped %v", kept, dropped)
	}
	if kept, dropped := New("um", DefaultOptions()).Rebase("dois", none); kept != 0 || dropped {
		t.Fatal("no history, and some was dropped")
	}
}

// A long history of a long note is cut short instead of holding up the keys.
func TestRebaseHasALimit(t *testing.T) {
	long := strings.Repeat("x", maxRebase/4)
	e := New(long, DefaultOptions())
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		e.SetText(long + s)
	}
	if kept, dropped := e.Rebase("deles\n"+long+"e", addLine); kept != 3 || !dropped {
		t.Fatalf("kept %d, dropped %v", kept, dropped)
	}
}

func BenchmarkRebaseLongNote(b *testing.B) {
	long := strings.Repeat("uma linha de texto qualquer\n", 10000)
	for range b.N {
		b.StopTimer()
		e := New(long, DefaultOptions())
		for i := range 20 {
			e.SetText(long + strings.Repeat("x", i+1))
		}
		b.StartTimer()
		e.Rebase("deles\n"+e.Text(), addLine)
	}
}
