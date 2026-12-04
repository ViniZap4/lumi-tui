package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/theme"
)

// withProfile renders under a colour profile (and background mode),
// restoring the test default (Ascii, auto) afterwards.
func withProfile(t *testing.T, p termenv.Profile, bg string) {
	t.Helper()
	lipgloss.SetColorProfile(p)
	SetBackgroundMode(bg)
	theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
	ApplyTheme()
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		SetBackgroundMode(config.BackgroundAuto)
		theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
		ApplyTheme()
	})
}

// codeNoteModel opens a note with a fenced code block in the reader,
// with the explorer open over it, drawn under profile p and background
// mode bg (set after the model, which applies the saved settings).
func codeNoteModel(t *testing.T, p termenv.Profile, bg string) Model {
	t.Helper()
	dir := notesVault(t)
	mustWrite(t, filepath.Join(dir, "code.md"), "---\ntitle: Code\n---\n\n# Code\n\n```go\nfunc main() { println(\"oi\") }\n```\n\n> [!note] Nota\n> corpo\n")
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	withProfile(t, p, bg)
	m = openNamed(t, m, "Code")
	return keys(t, m, "-")
}

var (
	reTrueColor = regexp.MustCompile(`\x1b\[[0-9;]*[34]8;2;`)
	reAnyColor  = regexp.MustCompile(`\x1b\[[0-9;]*(3[0-7]|9[0-7]|4[0-7]|10[0-7]|[34]8;[25];)[0-9;]*m`)
)

// hasSGR reports whether out sets the SGR parameter seq, alone or
// merged with others ("1;48;2;…" after compactSGR).
func hasSGR(out, seq string) bool {
	return regexp.MustCompile(`\x1b\[([0-9;]*;)?` + regexp.QuoteMeta(seq) + `(;[0-9;]*)?m`).MatchString(out)
}

// By default lumi draws on the terminal's own background: no frame
// paints the theme's Background, and body text has no forced colour.
// The `background: theme` setting (or a theme with fill_background)
// paints it again.
func TestDrawsOnTheTerminalBackgroundByDefault(t *testing.T) {
	m := codeNoteModel(t, termenv.TrueColor, config.BackgroundAuto)
	bg := termenv.TrueColor.Color(string(theme.Current.Background)).Sequence(true)
	if v := m.View(); hasSGR(v, bg) {
		t.Fatal("the theme background is painted by default")
	}
	if theme.Current.Text != "" {
		t.Fatal("body text should take the terminal's foreground")
	}

	m = codeNoteModel(t, termenv.TrueColor, config.BackgroundTheme)
	if v := m.View(); !hasSGR(v, bg) {
		t.Fatal("background: theme paints the theme background")
	}

	withProfile(t, termenv.TrueColor, config.BackgroundAuto)
	theme.Current.FillBackground = true
	ApplyTheme()
	if !paintBg {
		t.Fatal("a theme that asks to fill the background gets it")
	}
}

// A 256-colour terminal never receives a truecolor escape, prose and
// code blocks included.
func TestANSI256GetsNoTruecolorEscapes(t *testing.T) {
	m := codeNoteModel(t, termenv.ANSI256, config.BackgroundTheme)
	if loc := reTrueColor.FindStringIndex(m.View()); loc != nil {
		t.Fatalf("truecolor escape on a 256-colour terminal: %q", m.View()[loc[0]:min(loc[1]+12, len(m.View()))])
	}
}

// NO_COLOR: no colour escape anywhere (prose and code included), and
// the explorer's cursor row is still visible, in reverse video.
func TestNoColorHasNoColoursAndReverseSelection(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	defer func() { // leave the shared theme in colour for the next tests
		os.Unsetenv("NO_COLOR")
		theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
		ApplyTheme()
	}()
	m := codeNoteModel(t, termenv.ANSI, config.BackgroundTheme)
	if paintBg {
		t.Fatal("no background fill without colours")
	}
	v := m.View()
	if loc := reAnyColor.FindStringIndex(v); loc != nil {
		t.Fatalf("colour escape under NO_COLOR: %q", v[loc[0]:min(loc[1]+8, len(v))])
	}
	if !hasSGR(v, "7") {
		t.Fatal("the selection needs reverse video without colours")
	}
}
