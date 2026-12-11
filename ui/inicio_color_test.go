package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/muesli/termenv"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/theme"
)

// NO_COLOR: the chip and Início's books keep their meaning without
// colour (the cursor row in reverse video); on a 16-colour terminal no
// 256 / truecolor escape appears.
func TestInicioBooksNoColorAnd16Colours(t *testing.T) {
	m := newShelfModel(t)
	withProfile(t, termenv.ANSI, config.BackgroundAuto)
	m = keys(t, m, "g", "b")
	v := m.View()
	if regexp.MustCompile(`\x1b\[[0-9;]*[34]8;[25];`).MatchString(v) {
		t.Fatal("256 / truecolor escape on a 16-colour terminal")
	}

	t.Setenv("NO_COLOR", "1")
	defer func() {
		os.Unsetenv("NO_COLOR")
		theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
		ApplyTheme()
	}()
	withProfile(t, termenv.ANSI, config.BackgroundTheme)
	v = m.View()
	if loc := reAnyColor.FindStringIndex(v); loc != nil {
		t.Fatalf("colour escape under NO_COLOR: %q", v[loc[0]:min(loc[1]+8, len(v))])
	}
	if !hasSGR(v, "7") {
		t.Fatal("the cursor row needs reverse video")
	}
	plain := stripAnsi(v)
	if !strings.Contains(plain, "Diário") || !strings.Contains(plain, "Este aparelho") {
		t.Fatalf("Início's books:\n%s", plain)
	}
}
