package vim

import (
	"fmt"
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
	const guess = false
	for name, c := range map[string]struct {
		old, now string
		sure     bool
	}{
		"line above":             {"um\ndo|is", "novo\num\ndo|is", true},
		"line above, same start": {"- [ ] a\n|- [ ] b", "- [ ] a\n- [ ] x\n|- [ ] b", true},
		"line right above":       {"um\n|\ntres", "um\nnovo\n|\ntres", true},
		"line gone above":        {"um\ndois\ntr|es", "dois\ntr|es", true},
		"line below":             {"u|m\ndois", "u|m\nnovo\ndois", true},
		"at the end":             {"um\ndois|", "um\ndois|\nnovo", true},
		"same line, before":      {"ação do|is", "a ação do|is", true},
		"same line, after":       {"um| dois", "um| dois tres", true},
		"word at the end":        {"um|", "um|, deles", guess},
		"space at the end gone":  {"um\ndois |", "um\ndois|", true},
		"its line is gone":       {"um\ndo|is\ntres", "um\n|tres", guess},
		"all gone":               {"um\ndo|is", "|", guess},
		"between two changes":    {"um\n\ntext|o\n\nfim", "UM\nnovo\n\ntext|o\n\nFIM", true},
		"blank, between two":     {"um\n\ntexto\n|\nfim", "UM\n\nnovo\n\ntexto\n|\nFIM", guess},
		"its line, among others": {"a\n- [ ] foo| bar\nz", "A\nnovo\n- [x] foo| bar\nZ", true},
		"task gone, one left":    {"um\n- [ ] |pão\n- [ ] ovo\nfim", "UM\n- [ ] |ovo\nFIM", guess},
		"three the same, above":  {"- [ ] a\n- [ ] |a\n- [ ] a", "- [ ] b\n- [ ] a\n- [ ] |a\n- [ ] a", true},
		"three the same, both":   {"um\n- [ ] a\n- [ ] a|\n- [ ] a\nfim", "UM\n- [ ] a\n- [ ] a|\n- [ ] a\nFIM", guess},
		"one of two gone":        {"um\n|igual\nigual\nfim", "UM\n|igual\nFIM", guess},
		"another became it":      {"um\ntarefa |1\ntarefa 2\nfim", "UM\ntarefa |2, x\nFIM", guess},
	} {
		old, from := at(t, c.old)
		now, want := at(t, c.now)
		if got, sure := Follow(old, now)(from); got != want || sure != c.sure {
			t.Errorf("%s: %v (sure %v), want %v", name, got, sure, want)
		}
	}
}

func TestOpenBlank(t *testing.T) {
	e := New("um\n", DefaultOptions())
	e.FeedKeys("i")
	e.Replace("deles\n\nlá")
	e.OpenBlank()
	e.FeedKeys("meu<Esc>")
	if got := e.Text(); got != "deles\nmeu\n\nlá" {
		t.Fatalf("%q", got)
	}
	e.FeedKeys("jA")
	e.OpenBlank()
	e.FeedKeys("x<Esc>")
	if got := e.Text(); got != "deles\nmeu\nx\nlá" {
		t.Fatalf("an empty line serves: %q", got)
	}
	e.FeedKeys("A")
	e.OpenBlank()
	e.FeedKeys("ab<BS><BS><Esc>")
	if got := e.Text(); got != "deles\nmeu\nx\nlá" || e.Cursor().Line != 2 {
		t.Fatalf("nothing typed: %q at %v", got, e.Cursor())
	}
	for keys, want := range map[string]string{
		"<Up>a":         "aum\ndois",
		"<Down>a":       "um\nadois",
		"x<Up>a":        "uam\nx\ndois",
		"<Left><Up>a":   "aum\ndois",
		"<CR><Up><Esc>": "um\n\n\ndois",
	} {
		e := New("um\ndois", DefaultOptions())
		e.FeedKeys("A")
		e.OpenBlank()
		e.FeedKeys(keys)
		if got := e.Text(); got != want {
			t.Errorf("%s: %q, want %q", keys, got, want)
		}
	}
}

// 10,000 lines that changed on both ends, and 50 marks to move.
func BenchmarkReplaceLongNote(b *testing.B) {
	lines := make([]string, 10_000)
	for i := range lines {
		if i%5 != 0 {
			lines[i] = fmt.Sprintf("- [ ] tarefa %d da lista, com um texto comum", i)
		}
	}
	old := strings.Join(lines, "\n")
	now := "novo\n" + strings.Join(lines[1:len(lines)-1], "\n") + "\nfim"
	for b.Loop() {
		b.StopTimer()
		e := New(old, DefaultOptions())
		for i := range 50 {
			e.marks[rune('A'+i)] = Pos{Line: i * 199}
		}
		b.StartTimer()
		e.Replace(now)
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
