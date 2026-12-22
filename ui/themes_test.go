package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/muesli/termenv"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

const pitanga = "lumi-theme: 1\nname: Pitanga\ncolors:\n  background: \"#1b1416\"\n  text: \"#f0e4e1\"\n  primary: \"#ff7a6b\"\n"

var themeTick int

// putTheme writes a theme file in the test's home, each time with a later
// modification time.
func putTheme(t *testing.T, name, text string) {
	t.Helper()
	if !strings.HasPrefix(theme.Dir(), os.TempDir()) && !strings.Contains(theme.Dir(), "lumi-ui-test-") {
		t.Fatalf("not a temporary home: %s", theme.Dir())
	}
	if err := os.MkdirAll(theme.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(theme.Dir(), name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	themeTick++
	at := time.Now().Add(time.Duration(themeTick) * time.Second)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func themesChanged(t *testing.T, m Model) Model {
	t.Helper()
	if !theme.Refresh() {
		t.Fatal("the change was not seen")
	}
	nx, _ := m.Update(ThemesChangedMsg{})
	return nx.(Model)
}

// savedTheme is the theme row of settings.yaml ("" when there is none).
func savedTheme(t *testing.T, dark bool) string {
	t.Helper()
	b, _ := os.ReadFile(config.SettingsPath())
	key := "  appearance.theme-light: "
	if dark {
		key = "  appearance.theme-dark: "
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, key); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

func entryIDs(es []paletteEntry) string {
	var ids []string
	for _, e := range es {
		ids = append(ids, e.id)
	}
	return strings.Join(ids, " ")
}

// `:tema` lists the person's files and the catalogue, grouped by family in
// one stable order, and filters by both names, the id, the family and the
// search words, without accents. A pick is the theme of its own mode.
func TestThemeScopeListsFilesAndFilters(t *testing.T) {
	m := settingsAt(t, 100, 30)
	putTheme(t, "pitanga.yaml", pitanga)
	m = themesChanged(t, m)
	all := themeEntries("")
	if len(all) != 74 || all[0].label != "Pitanga" || all[0].detail != "Seus temas · escuro" || all[1].id != "lumi-noite" {
		t.Fatalf("%d rows, first %+v %+v", len(all), all[0], all[1])
	}
	seen, last := map[string]bool{}, ""
	for _, e := range all {
		fam, _, _ := strings.Cut(e.detail, " · ")
		if fam != last && seen[fam] {
			t.Errorf("the family %q is split", fam)
		}
		seen[fam], last = true, fam
	}
	for q, want := range map[string]string{
		"pitanga": "pitanga", "late afternoon": "lumi-tarde", "crepusculo": "lumi-crepusculo", "DRACULA": "dracula alucard",
		"trans claro": "trans-light transfem-light transmasc-light", "nada disso": "",
	} {
		if got := entryIDs(themeEntries(q)); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
	if n := len(themeEntries("orgulho")); n != 26 {
		t.Errorf("the family name filters: %d", n)
	}
	m = barModel(t, 100, 30)
	m = typeText(t, m, ":tema ")
	res, total := m.barResults()
	if len(res) != 74 || total != 74 {
		t.Fatalf("the bar shows %d of %d themes", len(res), total)
	}
	nx, _ := m.barApplyTheme("pitanga")
	m = nx.(Model)
	if theme.Current.ID != "pitanga" || savedTheme(t, true) != "pitanga" || m.statusMsg != "Tema escuro: Pitanga" {
		t.Errorf("draws %s, says %q", theme.Current.ID, m.statusMsg)
	}
	nx, _ = m.barApplyTheme("lumi-dia")
	if nx.(Model).statusMsg != "Tema claro: Lumi Dia" || theme.Current.ID != "pitanga" {
		t.Error("a light theme goes to the light setting")
	}
}

// The settings row steps through the same list, shows names, and says when
// the theme is not here; the setting is never rewritten.
func TestThemeRowOfAMissingTheme(t *testing.T) {
	m := settingsAt(t, 120, 40)
	nx, _ := m.barApplyTheme("dracula")
	m = nx.(Model)
	cfg := config.Load()
	if err := cfg.PickTheme(true, "sumiu"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	m = keys(t, m, "esc", "esc", ",")
	m.applyTheme(m.configCfg)
	if theme.Current.ID != theme.DefaultDark {
		t.Errorf("draws %s", theme.Current.ID)
	}
	m = focusKey(t, m, "dark_theme")
	v := stripAnsi(m.View())
	for _, want := range []string{"‹ sumiu ›", "sumiu não está neste aparelho. Em uso: Lumi Noite."} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q in\n%s", want, v)
		}
	}
	if savedTheme(t, true) != "sumiu" {
		t.Error("the setting was rewritten")
	}
	m = keys(t, m, "l")
	if focused(m).Value != "lumi-noite" {
		t.Errorf("l from a missing theme → %s", focused(m).Value)
	}
}

// Live reload in the interface: the edit repaints, cached prose included;
// a broken save keeps the look and says why, with no dialog.
func TestThemeFileEditedWhileOpen(t *testing.T) {
	m := settingsAt(t, 120, 40)
	putTheme(t, "pitanga.yaml", pitanga)
	m = themesChanged(t, m)
	nx, _ := m.barApplyTheme("pitanga")
	m = nx.(Model)
	look := proseLook()
	putTheme(t, "pitanga.yaml", strings.Replace(pitanga, "#ff7a6b", "#6bffb0", 1))
	m = themesChanged(t, m)
	if theme.Current.Primary != "#6bffb0" || primaryColor != "#6bffb0" || proseLook() == look {
		t.Errorf("not repainted: %s", theme.Current.Primary)
	}
	putTheme(t, "pitanga.yaml", strings.Replace(pitanga, "#ff7a6b", "salmon", 1))
	m = themesChanged(t, m)
	if theme.Current.Primary != "#6bffb0" {
		t.Error("a broken save changed the look")
	}
	m = focusKey(t, m, "dark_theme")
	if v := stripAnsi(m.View()); !strings.Contains(v, "pitanga.yaml: Linha 6: \"salmon\" não é uma cor") {
		t.Errorf("the error is not shown:\n%s", v)
	}
}

// Through the interface: other settings write no theme, a pick does even
// when it is the default, and a reset forgets the choice, undo included.
func TestThemeIsSavedOnlyWhenChosen(t *testing.T) {
	m := settingsAt(t, 100, 30)
	def := config.Defaults().DarkTheme
	m = focusKey(t, m, "zen")
	m = keys(t, m, "l")
	if !strings.Contains(savedConfig(t), "zen: true") || savedTheme(t, true) != "" || savedTheme(t, false) != "" {
		t.Fatal("zen wrote a theme")
	}
	nx, _ := m.barApplyTheme(def)
	m = nx.(Model)
	if savedTheme(t, true) != def || savedTheme(t, false) != "" {
		t.Fatalf("picking the default saved %q", savedTheme(t, true))
	}
	m = focusKey(t, m, "dark_theme")
	m = keys(t, m, "R", "y")
	if savedTheme(t, true) != "" || focused(m).Value != def {
		t.Fatalf("the reset left %q", savedTheme(t, true))
	}
	m = keys(t, m, "u")
	if savedTheme(t, true) != def {
		t.Error("u brings the choice back")
	}
	m = keys(t, m, "ctrl+r")
	if savedTheme(t, true) != "" {
		t.Error("ctrl+r resets again")
	}
	m = keys(t, m, "l")
	if v := savedTheme(t, true); v == "" || v != focused(m).Value {
		t.Errorf("l saved %q", v)
	}
	m = keys(t, m, "u")
	if savedTheme(t, true) != "" || focused(m).Value != def {
		t.Error("undoing the first pick is having no choice again")
	}
}

// A file whose name cannot be stored never gets into the settings, so the
// next change still saves.
func TestThemeWithControlCharactersNeverBlocksTheSettings(t *testing.T) {
	m := settingsAt(t, 100, 30)
	const id = "mau\x1b[31m"
	putTheme(t, "mau.yaml", "name: "+id+"\nis_dark: true\nprimary: #ff7a6b\n")
	m = themesChanged(t, m)
	for _, in := range theme.List() {
		if in.File != "" {
			t.Errorf("listed: %q", in.ID)
		}
	}
	nx, _ := m.barApplyTheme(id)
	m = nx.(Model)
	if strings.Contains(m.statusMsg, "\x1b") {
		t.Errorf("%q", m.statusMsg)
	}
	if _, err := m.applyConfigChange("dark_theme", id); err == nil {
		t.Error("an id the settings reject was accepted")
	}
	m = focusKey(t, m, "mouse")
	was := focused(m).Value
	m = keys(t, m, "l")
	if focused(m).Value == was || m.set.flashErr {
		t.Fatalf("mouse %s, %q", focused(m).Value, m.set.flash)
	}
	c := config.Load()
	if c.Mouse == (was == "on") || c.DarkTheme != config.Defaults().DarkTheme {
		t.Errorf("after a restart: mouse %v, theme %q", c.Mouse, c.DarkTheme)
	}
}

var reSGR = regexp.MustCompile(`\x1b\[([0-9;]*)m([^\x1b]*)`)

// badText is the first text that sits on its own colour, or on a painted
// band without a colour of its own: the terminal's foreground only suits
// the terminal's background.
func badText(v string) string {
	fg, bg, rev := "", "", false
	for _, r := range reSGR.FindAllStringSubmatch(v, -1) {
		ps := strings.Split(r[1], ";")
		for i := 0; i < len(ps); i++ {
			n, _ := strconv.Atoi(ps[i])
			switch {
			case n == 0:
				fg, bg, rev = "", "", false
			case n == 7:
				rev = true
			case n == 38 || n == 48:
				end := i + 3 // 38;5;n
				if i+1 < len(ps) && ps[i+1] == "2" {
					end = i + 5
				}
				end = min(end, len(ps))
				if c := strings.Join(ps[i+1:end], ";"); n == 38 {
					fg = c
				} else {
					bg = c
				}
				i = end - 1
			case n == 39:
				fg = ""
			case n == 49:
				bg = ""
			case n >= 30 && n <= 37:
				fg = strconv.Itoa(n - 30)
			case n >= 90 && n <= 97:
				fg = strconv.Itoa(n - 82)
			case n >= 40 && n <= 47:
				bg = strconv.Itoa(n - 40)
			case n >= 100 && n <= 107:
				bg = strconv.Itoa(n - 92)
			}
		}
		if bg != "" && fg == bg || bg != "" && fg == "" && !rev {
			if strings.TrimSpace(r[2]) != "" {
				return r[0]
			}
		}
	}
	return ""
}

func TestBadTextSeesAnUncolouredBand(t *testing.T) {
	for v, bad := range map[string]bool{"\x1b[1;47mx\x1b[0m": true, "\x1b[30;47mx\x1b[0m": false, "\x1b[37;47mx": true, "\x1b[1;47m  \x1b[0mx": false,
		"\x1b[48;2;1;2;3mx": true, "\x1b[38;2;9;9;9;48;2;1;2;3mx": false, "\x1b[7mx": false} {
		if (badText(v) != "") != bad {
			t.Errorf("%q: %v", v, !bad)
		}
	}
}

// Every painted band carries its own text colour, in 16 colours and in
// truecolor, whatever the terminal's own background is.
func TestPaintedRowsAlwaysHaveATextColour(t *testing.T) {
	m := settingsAt(t, 120, 40)
	m = focusKey(t, m, "zen")
	bar := barModel(t, 120, 40)
	note := keys(t, codeNoteModel(t, termenv.ANSI, config.BackgroundAuto), "esc")
	check := func(p termenv.Profile, bg string, in theme.Info) {
		mode := "light"
		if in.Dark {
			mode = "dark"
		}
		withProfile(t, p, bg)
		theme.Resolve(mode, in.ID, in.ID)
		ApplyTheme()
		tree := keys(t, m, "esc", "esc", "-")
		quiet := tree
		quiet.pane = PaneList + 1
		for name, v := range map[string]string{"settings": m.View(), "bar": typeText(t, bar, "o").View(), "themes": typeText(t, bar, ":tema ").View(),
			"text": barRunPreview(t, barRunSearch(t, typeText(t, bar, `"busca`))).View(), "explorer": tree.View(), "quiet explorer": quiet.View(),
			"note": note.View(), "note selection": keys(t, note, "V", "j").View()} {
			if bad := badText(v); bad != "" {
				t.Fatalf("%s, %s, profile %d, background %s: %q", in.ID, name, p, bg, bad)
			}
			if p == termenv.ANSI && (strings.Contains(v, "[38;") || strings.Contains(v, ";48;")) {
				t.Fatalf("%s, %s: more than 16 colours", in.ID, name)
			}
		}
	}
	// on 16 colours the catalogue comes down to one dark and one light
	// look (theme.TestSixteenColours covers every theme's colours)
	for _, id := range []string{"lumi-dia", "lumi-noite", "catppuccin-latte", "dracula"} {
		in, _ := theme.Find(id)
		for _, p := range []termenv.Profile{termenv.ANSI, termenv.TrueColor} {
			check(p, config.BackgroundAuto, in)
			check(p, config.BackgroundTheme, in)
		}
	}
}

// No band is painted by hand: selStyle and washed keep the text colour.
func TestSelectedBandsUseTheSharedStyle(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "styles.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, "SelectedBg)") && strings.Contains(l, "Background(") && !strings.Contains(l, "Foreground(onSelected(") && !strings.Contains(l, "Foreground(t.Ink)") {
				t.Errorf("%s:%d: use selStyle()", f, i+1)
			}
		}
	}
}

// The bar's preview renders in the background: swapping the theme meanwhile
// is no race (run with -race), and the render keeps the look it began with.
func TestPreviewRenderDoesNotRaceWithAThemeSwap(t *testing.T) {
	m := settingsAt(t, 120, 30)
	withProfile(t, termenv.TrueColor, config.BackgroundAuto)
	dir := t.TempDir()
	body := "---\nk: v\n---\n# T\n\n> [!tip] a\n> b\n\n```go\nfunc a() {}\n```\n\n```mermaid\ngraph TD\nA-->B\n```\n\n![[foto.png]]\n\n![[outra]]\n\n==m== `c` [l](outra.md)[^1]\n\n[^1]: n\n"
	barWrite(t, filepath.Join(dir, "a.md"), body)
	barWrite(t, filepath.Join(dir, "outra.md"), "# Outra\n\n- [ ] x\n")
	m.rootDir = dir
	m.width, m.height = 140, 40
	m.openPalette("")
	m = typeText(t, m, "/a.md")
	m.prose.forget()
	if m.barPreviewCmd() == nil {
		t.Fatal("nothing to preview")
	}
	path := filepath.Join(dir, "a.md")
	n, err := filesystem.ReadNote(path)
	if err != nil {
		t.Fatal(err)
	}
	alone := m
	alone.prose, alone.trans = newProseCache(), newTransCache()
	want := strings.Join(alone.renderNoteBody(n.Content, path, m.barGeometry(m.barParse()).pvW-2), "\n")
	m.trans = newTransCache()
	cmd := m.barPreviewCmd()
	done := make(chan struct{})
	go func() { cmd(); close(done) }()
	ids := []string{"dracula", "nord", "gruvbox-dark"}
	for i := 0; ; i++ {
		theme.Resolve("dark", ids[i%len(ids)], "")
		ApplyTheme()
		select {
		case <-done:
			if len(m.trans.out) != 1 {
				t.Fatalf("%d renders kept", len(m.trans.out))
			}
			for _, o := range m.trans.out {
				if got := strings.Join(o.lines, "\n"); got != want {
					t.Errorf("the look changed half way:\n%q\nwant\n%q", got, want)
				}
			}
			return
		default:
		}
	}
}

// A value the files cannot hold is refused while typing and, if it gets
// further, is reported by name instead of shown as saved.
func TestRejectedSettingIsNotReportedAsSaved(t *testing.T) {
	m := settingsAt(t, 100, 30)
	m = focusKey(t, m, "books_dir")
	was := focused(m).Value
	for _, v := range []string{"~/a\x01b", "~/a\nmouse: false", "~/a\u009bb", "~/\xff"} {
		if _, err := validateSetting(focused(m), v); err == nil {
			t.Errorf("%q was accepted", v)
		}
		if strings.Contains(v, "\n") {
			continue
		}
		nx, _ := m.settingsCommit(m.configCursor, v, "salvo")
		n := nx.(Model)
		if !n.set.flashErr || !strings.Contains(n.set.flash, "valor não aceito em ") || strings.Contains(n.set.flash, "general.books-dir") || len(n.set.undo) != 0 {
			t.Errorf("%q: flash %q", v, n.set.flash)
		}
		if focused(n).Value != was || config.Load().BooksDir != was {
			t.Errorf("%q: shows %q, stored %q", v, focused(n).Value, config.Load().BooksDir)
		}
	}
}

// Settings files that cannot be read or updated at start are told, and so
// is a change that only reached config.yaml.
func TestSettingsProblemAtStartIsShown(t *testing.T) {
	m := settingsAt(t, 100, 30)
	if settingsProblem(m.cfg) != nil {
		t.Fatal("a problem without one")
	}
	_ = os.Remove(config.SettingsPath())
	if err := os.MkdirAll(config.SettingsPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	root := newYaziVault(t)
	forgetLastNote(t, root)
	m = NewModelWithInitialNote(root, "")
	m.width, m.height = 140, 30
	found := false
	for _, msg := range drainFast(m.Init()) {
		if p, ok := msg.(settingsProblemMsg); ok {
			nx, _ := m.Update(p)
			m, found = nx.(Model), true
		}
	}
	if !found || !strings.Contains(m.toastMsg, "o settings.yaml não pôde ser lido e não foi alterado") || !strings.Contains(stripAnsi(m.View()), "settings.yaml") {
		t.Fatalf("told: %v, %q", found, m.toastMsg)
	}
	m = keys(t, m, ",")
	m = focusKey(t, m, "zen")
	m = keys(t, m, "l")
	if !m.set.flashErr || !strings.Contains(m.set.flash, "config.yaml") {
		t.Errorf("flash %q", m.set.flash)
	}
	withLang(t, i18n.En)
	if s := loadProblemText(os.ErrPermission); s != "could not update the settings files: permission denied" {
		t.Error(s)
	}
}

// A config.yaml of an older lumi that cannot be written is told at the
// start, in the interface language, and not again with every change.
func TestReadOnlyConfigYamlIsToldOnce(t *testing.T) {
	settingsAt(t, 100, 30) // its own home
	if err := os.WriteFile(config.Path(), []byte("escape_timeout_ms: 450\nlanguage: pt-BR\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(config.Path(), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(config.Path(), 0o644) })
	root := newYaziVault(t)
	forgetLastNote(t, root)
	m := NewModelWithInitialNote(root, "")
	m.width, m.height = 140, 30
	told := 0
	for _, msg := range drainFast(m.Init()) {
		if p, ok := msg.(settingsProblemMsg); ok {
			nx, _ := m.Update(p)
			m = nx.(Model)
			told++
		}
	}
	if told != 1 || !strings.Contains(m.toastMsg, "voltar ao padrão no Mac") {
		t.Fatalf("told %d times: %q", told, m.toastMsg)
	}
	m = keys(t, m, ",")
	m = focusKey(t, m, "zen")
	for range 2 {
		if m = keys(t, m, "l"); m.set.flashErr {
			t.Errorf("told again: %q", m.set.flash)
		}
	}
	withLang(t, i18n.En)
	if s := loadProblemText(config.ErrCopyNotWritten); !strings.Contains(s, "back to its default on the Mac") {
		t.Error(s)
	}
}

func TestThemeListGoldens(t *testing.T) {
	settingsAt(t, 100, 30) // its own home
	putTheme(t, "pitanga.yaml", pitanga)
	theme.Refresh()
	m := barModel(t, 100, 30)
	m = typeText(t, m, ":tema ")
	golden(t, "theme-scope-100x30", m.View())
	golden(t, "theme-scope-filter-100x30", typeText(t, m, "trans").View())
	withLang(t, i18n.En)
	golden(t, "theme-scope-en-100x30", m.View())
}
