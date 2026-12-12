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
	var plain [][]rune
	for _, l := range strings.Split(out, "\n") {
		plain = append(plain, []rune(l))
	}
	got := mapTasks(plain, md, nil)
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
