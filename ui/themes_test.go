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
	if theme.Current.ID != "pitanga" || !strings.Contains(savedConfig(t), "dark_theme: pitanga") || m.statusMsg != "Tema escuro: Pitanga" {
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
	cfg.DarkTheme = "sumiu"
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
	if !strings.Contains(savedConfig(t), "dark_theme: sumiu") {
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

var sgrRun = regexp.MustCompile(`\x1b\[([0-9;]*)m([^\x1b]*)`)

// On 16 colours no text sits on its own colour, in any built-in theme, on
// the settings, the bar and the explorer.
func TestSixteenColoursNeverHideText(t *testing.T) {
	m := settingsAt(t, 120, 40)
	m = focusKey(t, m, "zen")
	for _, in := range theme.List() {
		mode := "light"
		if in.Dark {
			mode = "dark"
		}
		for _, bg := range []string{config.BackgroundAuto, config.BackgroundTheme} {
			withProfile(t, termenv.ANSI, bg)
			theme.Resolve(mode, in.ID, in.ID)
			ApplyTheme()
			for name, v := range map[string]string{"settings": m.View(), "bar": keys(t, m, " ", " ").View(), "explorer": keys(t, m, "esc", "esc", "-").View()} {
				for _, r := range sgrRun.FindAllStringSubmatch(v, -1) {
					fg, back, reverse := -1, -1, false
					for _, p := range strings.Split(r[1], ";") {
						n, _ := strconv.Atoi(p)
						switch {
						case n == 7:
							reverse = true
						case n >= 30 && n <= 37:
							fg = n - 30
						case n >= 90 && n <= 97:
							fg = n - 82
						case n >= 40 && n <= 47:
							back = n - 40
						case n >= 100 && n <= 107:
							back = n - 92
						case n == 38 || n == 48:
							t.Fatalf("%s, %s: more than 16 colours: %q", in.ID, name, r[0])
						}
					}
					if fg >= 0 && fg == back && !reverse && strings.TrimSpace(r[2]) != "" {
						t.Fatalf("%s, %s: %q is drawn on its own colour", in.ID, name, r[2])
					}
				}
			}
		}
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
