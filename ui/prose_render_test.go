package ui

import (
	"strings"
	"testing"

	"github.com/muesli/termenv"

	"github.com/vinizap/lumi/tui-client/config"
)

func plainLines(s string) []string {
	var out []string
	for _, l := range strings.Split(stripAnsi(s), "\n") {
		out = append(out, strings.TrimRight(l, " "))
	}
	return out
}

func md(t *testing.T, src string, width int) []string {
	t.Helper()
	s, _, _ := renderMarkdown(src, width, proseOpts{})
	return plainLines(s)
}

// Inline code is compact (no padding) and its background never sits on
// a blank at a line's start or end, whatever the width.
func TestInlineCodeCompactNoOrphanBackground(t *testing.T) {
	withProfile(t, termenv.TrueColor, config.BackgroundAuto)
	src := "Use `attachments/` (veja `#page=1`), `x`, e `:imgalign left|center|right|none` no fim."
	bg := palette().code.sgr()
	for w := 12; w <= 60; w++ {
		s, _, _ := renderMarkdown(src, w, proseOpts{})
		for _, l := range strings.Split(s, "\n") {
			if strings.Contains(l, bg+" ") || strings.HasSuffix(strings.TrimSuffix(l, "\x1b[0m"), " ") {
				t.Fatalf("w=%d: a styled blank at the edge of %q", w, l)
			}
			if pw := strW(stripAnsi(l)); pw > w {
				t.Fatalf("w=%d: line %q is %d wide", w, stripAnsi(l), pw)
			}
		}
	}
	if got := md(t, src, 200)[0]; !strings.Contains(got, "(veja #page=1), x, e") {
		t.Fatalf("code is padded: %q", got)
	}
}

// List items, tasks and quotes hang their wrapped lines under their text.
func TestHangingIndents(t *testing.T) {
	got := md(t, "- **Imagens:** uma linha longa o bastante para quebrar\n- [ ] tarefa longa o bastante para quebrar\n\n> citação longa o bastante para quebrar", 24)
	want := []string{
		"• Imagens: uma linha",
		"  longa o bastante para",
		"  quebrar",
		"☐ tarefa longa o",
		"  bastante para quebrar",
		"",
		"│ citação longa o",
		"│ bastante para quebrar",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
}

// Soft breaks are line breaks (LFM §3.1).
func TestSoftBreakIsALineBreak(t *testing.T) {
	if got := md(t, "um\ndois", 40); len(got) != 2 || got[1] != "dois" {
		t.Fatalf("%q", got)
	}
}

// Tables take the width of their content and align within the column.
func TestTableSizedToContent(t *testing.T) {
	got := md(t, "| a | n |\n|:--|--:|\n| x | 1 |\n| yy | 100 |", 80)
	want := []string{"a  │   n", "───┼────", "x  │   1", "yy │ 100"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	cols := tableColumns([]int{5, 60}, []int{5, 9}, 40)
	if cols[0] != 5 || cols[1] != 35 {
		t.Fatalf("cols %v", cols)
	}
}

// The heading ramp: H1 over a rule, H2 with a trailing rule; the reader
// finds both by their text.
func TestHeadingRamp(t *testing.T) {
	got := md(t, "# Um\n\ntexto\n\n## Dois\n\n### Três", 20)
	if got[0] != "Um" || strings.Trim(got[1], "━") != "" || headingText(got[6]) != "Dois" || !strings.HasSuffix(got[6], "─") {
		t.Fatalf("%q", got)
	}
	if got[2] != "" || got[3] != "texto" || got[4] != "" || got[5] != "" {
		t.Fatalf("two blank rows above an H2: %q", got)
	}
}

// Wikilinks show their alias / target, inline embeds a chip, external
// links their host.
func TestLinksAndChips(t *testing.T) {
	got := md(t, "[[a|Alias]] [[b#H]] ![[c.png|400]] [t](https://www.example.com/x) <https://x.org>", 200)[0]
	if got != "Alias b › H ▣ c.png t (example.com) https://x.org" {
		t.Fatalf("%q", got)
	}
}
