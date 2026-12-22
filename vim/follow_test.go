package vim

import (
	"strings"
	"testing"
)

// at takes the cursor (|) out of s.
func at(t *testing.T, s string) (string, Pos) {
	t.Helper()
	before, after, ok := strings.Cut(s, "|")
	if !ok {
		t.Fatalf("no cursor in %q", s)
	}
	return before + after, Pos{Line: strings.Count(before, "\n"), Col: len([]rune(before[strings.LastIndex(before, "\n")+1:]))}
}

func TestFollow(t *testing.T) {
	for name, c := range map[string][2]string{
		"line above":             {"um\ndo|is", "novo\num\ndo|is"},
		"line above, same start": {"- [ ] a\n|- [ ] b", "- [ ] a\n- [ ] x\n|- [ ] b"},
		"line right above":       {"um\n|\ntres", "um\nnovo\n|\ntres"},
		"line gone above":        {"um\ndois\ntr|es", "dois\ntr|es"},
		"line below":             {"u|m\ndois", "u|m\nnovo\ndois"},
		"at the end":             {"um\ndois|", "um\ndois|\nnovo"},
		"same line, before":      {"ação do|is", "a ação do|is"},
		"same line, after":       {"um| dois", "um| dois tres"},
		"word at the end":        {"um|", "um|, deles"},
		"space at the end gone":  {"um\ndois |", "um\ndois|"},
		"its line is gone":       {"um\ndo|is\ntres", "um\n|tres"},
		"all gone":               {"um\ndo|is", "|"},
		"between two changes":    {"um\n\ntext|o\n\nfim", "UM\nnovo\n\ntext|o\n\nFIM"},
		"blank, between two":     {"um\n\ntexto\n|\nfim", "UM\n\nnovo\n\ntexto\n|\nFIM"},
		"its line, among others": {"a\n- [ ] foo| bar\nz", "A\nnovo\n- [x] foo| bar\nZ"},
	} {
		old, from := at(t, c[0])
		now, want := at(t, c[1])
		if got := Follow(old, now)(from); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// Typing goes on in the line it was in, with the window, the marks and the last
// selection.
func TestReplaceKeepsTheCursorOnItsWords(t *testing.T) {
	e := New("um\ndois\ntres\nquatro", DefaultOptions())
	e.FeedKeys("jmajvl<Esc>A, meu")
	e.Top = 1
	e.Replace("novo\num\ndois\ntres, meu\nquatro")
	if e.Top != 2 {
		t.Fatalf("top %d", e.Top)
	}
	e.FeedKeys("!<Esc>'aAx<Esc>gvd")
	if got := e.Text(); got != "novo\num\ndoisx\nes, meu!\nquatro" {
		t.Fatalf("%q", got)
	}
}
