package ui

import (
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/theme"
)

// Task statuses render as the theme's glyphs (SPEC-PROJECTS §2) and stay
// mapped to their source lines for the reader's toggle.
func TestProseTaskStatuses(t *testing.T) {
	md := "# Lista\n\n- [ ] abrir\n- [/] andando\n- [-] largado\n- [x!] feito importante\n- [i] nota\n\n```\n- [/] em código\n```\n"
	out := stripAnsi(newProseCache().render(md, 60))
	g := func(icon string) string { return theme.TaskGlyph(icon, asciiOnly()) }
	for _, want := range []string{"☐ abrir", g("half") + " andando", g("cancel") + " largado", g("check") + "! feito importante", g("info") + " nota", "- [/] em código"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	got := mapTasks(strings.Split(newProseCache().renderTasks(md, 60, nil), "\n"), md, nil)
	var lines []int
	for _, x := range got {
		if x >= 0 {
			lines = append(lines, x)
		}
	}
	want := []int{2, 3, 4, 5, 6}
	if len(lines) != len(want) {
		t.Fatalf("mapped %v, want %v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("mapped %v, want %v", lines, want)
		}
	}
}

// A drawn task knows its own line, whatever looks like a task before it and is
// not drawn as one, and whatever is drawn like one and is not.
func TestADrawnTaskKnowsItsLine(t *testing.T) {
	for name, before := range map[string]string{
		"HTML comment":         "<!--\n- [ ] oculta\n-->\n\n",
		"comment on one line":  "<!-- x\n- [/] oculta -->\n\n",
		"HTML block":           "<div>\n- [ ] html\n</div>\n\n",
		"dropped HTML":         "<script>\n- [ ] script\n</script>\n\n",
		"indented code":        "texto\n\n    - [ ] codigo\n\n",
		"fence in a fence":     "````\n```\n- [ ] codigo\n````\n\n",
		"a glyph in a text":    "☐ isto é texto\n\n",
		"a glyph in code":      "```\n☑ codigo\n```\n\n",
		"box on the next line": "-\n  [ ] sem op\n\ntexto\n\n",
		"item in an item":      "- - [ ] sem op\n\ntexto\n\n",
		"no space":             "- [ ]colado\n\ntexto\n\n",
		"header":               "---\ntags: [x]\n---\n\n",
		"block id line":        "texto\n^b1\n\n",
		"footnote":             "a[^1]\n\n[^1]: - [ ] nota\n\n",
		"mermaid":              "```mermaid\nflowchart\n- [ ] x\n```\n\n",
		"callout":              "> [!note] T\n>\n>     - [ ] codigo\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			body := before + "- [ ] alvo\n- [/] segundo\n\n> [!tip] T\n> - [x] terceiro\n"
			first := strings.Count(before, "\n")
			rows := strings.Split(newProseCache().renderTasks(body, 60, nil), "\n")
			at := mapTasks(rows, body, nil)
			for text, want := range map[string]int{"alvo": first, "segundo": first + 1, "terceiro": first + 4} {
				got := -2
				for i, l := range rows {
					if strings.Contains(stripAnsi(l), text) {
						got = at[i]
					}
				}
				if got != want {
					t.Errorf("%s is line %d, want %d\n%s", text, got, want, stripAnsi(strings.Join(rows, "\n")))
				}
			}
			for i, l := range rows {
				if s := stripAnsi(l); at[i] >= 0 && at[i] < first {
					t.Errorf("%q is line %d", s, at[i])
				}
			}
			if s := newProseCache().render(body, 60); strings.Contains(s, taskSeq) {
				t.Error("the mark went out")
			}
		})
	}
}

// Rows and tasks that do not pair: no row is a task.
func TestRowsThatDoNotPairAreNoTasks(t *testing.T) {
	if got := mapTasks([]string{taskSeq + "☐ a", taskSeq + "☐ b"}, "- [ ] a\n", nil); got[0] != -1 || got[1] != -1 {
		t.Fatal(got)
	}
}

func TestPrepTaskStatuses(t *testing.T) {
	got, marks := prepTaskStatuses("- [/] a\n- [-] b\n- [x] c\n> - [?*] d\n")
	if got != "- [ ] a\n- [x] ~~b~~\n- [x] c\n> - [ ] d\n" {
		t.Fatalf("%q", got)
	}
	if len(marks) != 4 || marks[1].sym != "-" || marks[3].mod != "*" || !marks[2].plain() {
		t.Fatalf("%+v", marks)
	}
}

func TestCardMark(t *testing.T) {
	if m, _, strike := cardMark("", "", false); m != "☐" || strike {
		t.Fatal(m)
	}
	if m, _, strike := cardMark("x", "", true); m != "☑" || !strike {
		t.Fatal(m)
	}
	if m, _, strike := cardMark("-", "!", true); m != theme.TaskGlyph("cancel", asciiOnly())+"!" || !strike {
		t.Fatal(m)
	}
	if m, _, strike := cardMark("/", "", false); m != theme.TaskGlyph("half", asciiOnly()) || strike {
		t.Fatal(m)
	}
}
