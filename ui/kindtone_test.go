package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/muesli/termenv"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/theme"
)

// C3 (SPEC-CORES-TIPOS §12): `success` follows the theme in every built-in
// (some lamps are green too, so it may equal the primary); -strong is a
// colour of its own and the palette tones resolve.
func TestSuccessToneFollowsTheTheme(t *testing.T) {
	defer theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
	for _, in := range theme.List() {
		theme.Resolve("dark", in.ID, in.ID)
		if theme.Current.ID != in.ID || theme.Current.Success == "" || theme.Tone("success") == "" {
			t.Errorf("%s: drew %s, success = %q", in.ID, theme.Current.ID, theme.Current.Success)
		}
		if s := theme.Tone("danger-strong"); s == "" || s == theme.Tone("danger") || theme.Tone("3") == "" {
			t.Errorf("%s: danger-strong %q / danger %q / palette 3 %q", in.ID, s, theme.Tone("danger"), theme.Tone("3"))
		}
	}
}

// A 16-colour terminal takes the §2 ANSI column; NO_COLOR keeps only the
// attributes (muted dim, -strong bold).
func TestToneStyleProfiles(t *testing.T) {
	withProfile(t, termenv.ANSI, config.BackgroundAuto)
	for tone, sgr := range map[string]string{"primary": "34", "danger": "31", "success": "32", "warning": "33", "info": "94", "muted": "90", "4": "34"} {
		if out := toned(tone, "x"); !hasSGR(out, sgr) {
			t.Errorf("%s on 16 colours: %q, want SGR %s", tone, out, sgr)
		}
	}
	if out := toned("danger-strong", "x"); !hasSGR(out, "1") || !hasSGR(out, "91") {
		t.Errorf("danger-strong: %q", out)
	}
	if out := toned("ink", "x"); reAnyColor.MatchString(out) {
		t.Errorf("ink is uncoloured: %q", out)
	}

	t.Setenv("NO_COLOR", "1")
	defer func() {
		os.Unsetenv("NO_COLOR")
		theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
		ApplyTheme()
	}()
	withProfile(t, termenv.ANSI, config.BackgroundAuto)
	if out := toned("danger", "x"); reAnyColor.MatchString(out) {
		t.Errorf("colour under NO_COLOR: %q", out)
	}
	if !hasSGR(toned("muted", "x"), "2") || !hasSGR(toned("danger-strong", "x"), "1") {
		t.Error("NO_COLOR: muted dim, -strong bold")
	}
}

// kindVault is a book with one note of several kinds.
func kindVault(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "proj.md"), "---\ntitle: Proj\nlumi: project\n---\n\nSee [[bug]], [the board](board.md), [[nada]] and [site](https://example.com).\n")
	mustWrite(t, filepath.Join(dir, "bug.md"), "---\ntitle: Bug\nlumi: issue\ntype: bug\n---\n\nbody\n")
	mustWrite(t, filepath.Join(dir, "board.md"), "---\ntitle: Board\nkanban-plugin: board\n---\n\n## Todo\n\n- [ ] a\n")
	mustWrite(t, filepath.Join(dir, "plain.md"), "---\ntitle: Plain\n---\n\nx\n")
	return dir
}

// Explorer rows: the icon cell carries the kind's shape and tone; names
// stay ink; NO_COLOR keeps the shapes.
func TestExplorerKindTones(t *testing.T) {
	dir := kindVault(t)
	withProfile(t, termenv.ANSI, config.BackgroundAuto)
	m := newTreeModel(t, dir)
	m.width, m.height = 120, 34
	setIcons(config.IconsNerd)
	defer setIcons(config.IconsAuto)
	m = moveTo(t, keys(t, m, "g", "g"), "Plain")
	v := m.View()
	for name, sgr := range map[string]string{"Bug": "31", "Board": "33"} {
		id := map[string]string{"Bug": "issue.bug", "Board": "board"}[name]
		re := regexp.MustCompile(`\x1b\[[0-9;]*;` + sgr + `m` + regexp.QuoteMeta(iconGlyph(id)))
		if !re.MatchString(v) {
			t.Errorf("%s: icon not in SGR %s:\n%q", name, sgr, v)
		}
	}
	plain := stripAnsi(v)
	for _, want := range []string{iconGlyph("issue.bug") + " Bug", iconGlyph("project") + " Proj", iconGlyph("board") + " Board"} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q:\n%s", want, plain)
		}
	}
	// NO_COLOR: no colour, the shapes stay
	t.Setenv("NO_COLOR", "1")
	defer func() {
		os.Unsetenv("NO_COLOR")
		theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
		ApplyTheme()
	}()
	withProfile(t, termenv.ANSI, config.BackgroundAuto)
	v = m.View()
	if loc := reAnyColor.FindStringIndex(v); loc != nil {
		t.Fatalf("colour under NO_COLOR: %q", v[loc[0]:min(loc[1]+8, len(v))])
	}
	if !strings.Contains(stripAnsi(v), iconGlyph("issue.bug")+" Bug") {
		t.Error("NO_COLOR keeps the kind shapes")
	}
}

// §8: in nerd mode the kind glyph precedes internal links (unresolved:
// link.note); external links and ASCII mode get none.
func TestPreviewLinkKindIcons(t *testing.T) {
	dir := kindVault(t)
	body, _ := os.ReadFile(filepath.Join(dir, "proj.md"))
	_, md, _ := splitFrontmatter(string(body))
	render := func() string {
		return stripAnsi(strings.Join(renderBody(nil, md, filepath.Join(dir, "proj.md"), 100, false), "\n"))
	}
	setKindRoot(dir)
	defer setKindRoot("")
	setIcons(config.IconsNerd)
	defer setIcons(config.IconsAuto)
	out := render()
	for _, want := range []string{iconGlyph("issue.bug") + " bug", iconGlyph("board") + " the board", iconGlyph("link.note") + " nada"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, iconGlyph("note")+" site") {
		t.Errorf("external link got a kind icon: %q", out)
	}
	setIcons(config.IconsASCII)
	if out := render(); strings.Contains(out, "! bug") || strings.Contains(out, "K the board") {
		t.Errorf("ascii mode adds no link glyph: %q", out)
	}
}

// Lista/Árvore: the type column takes the type's tone (§5.3); an
// unregistered type is muted.
func TestP2TypeCellTone(t *testing.T) {
	withProfile(t, termenv.ANSI, config.BackgroundAuto)
	v := &p2View{}
	line := "  LUMI-1  título  " + v.typeCell("bug")
	if out := v.toneTypeCell(line, "bug"); !hasSGR(out, "31") || !strings.HasPrefix(out, "  LUMI-1  título  ") {
		t.Errorf("bug: %q", out)
	}
	if out := v.toneTypeCell("x "+v.typeCell("spike"), "spike"); !hasSGR(out, "90") {
		t.Errorf("unregistered: %q", out)
	}
}
