package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/settings"
)

func cfgDir(t *testing.T) string {
	home := t.TempDir() // never the real ~/.config
	t.Setenv("HOME", home)
	d := filepath.Join(home, ".config", "lumi")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestOldConfigYamlMigratesAndStillWorks(t *testing.T) {
	d := cfgDir(t)
	old := "editor: hx --vsplit\ntheme_mode: light\nescape_sequences: jk,jj\nescape_timeout_ms: 400\nvimrc: false\non_book_open: last_folder\ndefault_editor: external\nweb_origins: https://a=https://b\nsecret_token: abc\n"
	if err := os.WriteFile(filepath.Join(d, "config.yaml"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	c := Load()
	if c.Editor != "hx" || c.ThemeMode != "light" || len(c.EscapeSequences) != 2 || c.EscapeTimeoutMs != 400 || c.Vimrc ||
		c.OnBookOpen != OnBookOpenLastFolder || c.DefaultEditor != "external" || c.WebOrigins["https://a"] != "https://b" {
		t.Fatalf("loaded %+v", c)
	}
	b, err := os.ReadFile(filepath.Join(d, "settings.yaml"))
	if err != nil {
		t.Fatal("settings.yaml not written: ", err)
	}
	s := string(b)
	for _, want := range []string{"editor.vim: false", "appearance.theme-mode: light", "general.on-book-open: last-folder", "editor.external-command: \"hx --vsplit\""} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "secret_token") || strings.Contains(s, "abc") {
		t.Errorf("unmapped key leaked:\n%s", s)
	}
	if fi, _ := os.Stat(filepath.Join(d, "settings.yaml")); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if got, _ := os.ReadFile(filepath.Join(d, "config.yaml")); string(got) != old {
		t.Error("Load must not touch config.yaml")
	}
}

func TestSaveDualWritesAndKeepsForeignKeys(t *testing.T) {
	d := cfgDir(t)
	foreign := "# ~/.config/lumi/settings.yaml — lumi device settings. Format: SPEC-SETTINGS §6.\nversion: 1\nregistry: 1\nsettings:\n  appearance.density: compact\nunknown:\n  future.thing: 3\n"
	if err := os.WriteFile(filepath.Join(d, "settings.yaml"), []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Load()
	c.ThemeMode = "dark"
	c.Mouse = false
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	s, _ := os.ReadFile(filepath.Join(d, "settings.yaml"))
	for _, want := range []string{"appearance.density: compact", "future.thing: 3", "appearance.theme-mode: dark", "general.mouse: false"} {
		if !strings.Contains(string(s), want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	legacy, _ := os.ReadFile(filepath.Join(d, "config.yaml"))
	if !strings.Contains(string(legacy), "theme_mode: dark") || !strings.Contains(string(legacy), "mouse: false") {
		t.Errorf("config.yaml not dual-written:\n%s", legacy)
	}
	// a second Load sees the same values, and an untouched key from another
	// client edited meanwhile is not clobbered by a stale Save
	c2 := Load()
	other := strings.Replace(string(s), "general.mouse: false", "general.mouse: true", 1)
	if err := os.WriteFile(filepath.Join(d, "settings.yaml"), []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	c2.ZenToggleForTest()
	if err := c2.Save(); err != nil {
		t.Fatal(err)
	}
	if got := Load(); !got.Mouse || !got.Zen {
		t.Errorf("mouse=%v zen=%v", got.Mouse, got.Zen)
	}
}

func TestUnreadableSettingsFileIsLeftAlone(t *testing.T) {
	d := cfgDir(t)
	p := filepath.Join(d, "settings.yaml")
	if err := os.WriteFile(p, []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Load()
	c.Zen = true
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "version: 9\n" {
		t.Errorf("rewritten: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "config.yaml")); !strings.Contains(string(b), "zen: true") {
		t.Error("config.yaml should still be written")
	}
}

func TestNoFilesCreatedByPlainLoad(t *testing.T) {
	d := cfgDir(t)
	Load()
	if _, err := os.Stat(filepath.Join(d, "settings.yaml")); err == nil {
		t.Error("settings.yaml created without any config")
	}
}

const (
	darkRow  = "appearance.theme-dark"
	lightRow = "appearance.theme-light"
)

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// noThemes fails when either file holds a theme row.
func noThemes(t *testing.T, d, when string) {
	t.Helper()
	if s := readFile(t, filepath.Join(d, "settings.yaml")); strings.Contains(s, "theme-dark") || strings.Contains(s, "theme-light") {
		t.Errorf("%s: a theme in settings.yaml:\n%s", when, s)
	}
	for _, l := range strings.Split(readFile(t, filepath.Join(d, "config.yaml")), "\n") {
		if strings.HasPrefix(l, "dark_theme:") || strings.HasPrefix(l, "light_theme:") {
			t.Errorf("%s: config.yaml has %q", when, l)
		}
	}
}

func mustSave(t *testing.T, c *Config) {
	t.Helper()
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
}

// The Mac app reads the same settings.yaml: another setting saved here must
// not become a choice of theme there.
func TestTogglingZenWritesNoTheme(t *testing.T) {
	d := cfgDir(t)
	for _, when := range []string{"first save", "after a restart", "again"} {
		c := Load()
		c.Zen = !c.Zen
		mustSave(t, c)
		noThemes(t, d, when)
	}
	if c := Load(); c.ThemeChosen(true) || c.ThemeChosen(false) || !c.Zen {
		t.Errorf("%+v", c)
	}
	noThemes(t, d, "after a start")
}

func TestPickingTheDefaultThemeWritesIt(t *testing.T) {
	d := cfgDir(t)
	reg := settings.Default()
	dark := reg.ByID[darkRow]
	old := dark.Default
	t.Cleanup(func() { dark.Default = old })
	c := Load()
	if err := c.PickTheme(true, old.(string)); err != nil {
		t.Fatal(err)
	}
	mustSave(t, c)
	s := readFile(t, filepath.Join(d, "settings.yaml"))
	if !strings.Contains(s, darkRow+": "+old.(string)) || strings.Contains(s, lightRow) {
		t.Fatalf("one pick is one row:\n%s", s)
	}
	// a later default does not move it, another save does not lose it
	dark.Default = "another-dark"
	c = Load()
	c.Zen = true
	mustSave(t, c)
	if c = Load(); c.DarkTheme != old || !c.ThemeChosen(true) || c.ThemeChosen(false) {
		t.Errorf("the choice moved to %s", c.DarkTheme)
	}
}

func TestResettingAThemeRemovesItEverywhere(t *testing.T) {
	d := cfgDir(t)
	if err := os.WriteFile(filepath.Join(d, "config.yaml"), []byte("light_theme: catppuccin-latte\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := Load()
	if err := c.PickTheme(true, "dracula"); err != nil {
		t.Fatal(err)
	}
	mustSave(t, c)
	if c = Load(); c.DarkTheme != "dracula" || c.LightTheme != "catppuccin-latte" {
		t.Fatalf("%s %s", c.DarkTheme, c.LightTheme)
	}
	c.ResetTheme(true)
	c.ResetTheme(false)
	mustSave(t, c)
	noThemes(t, d, "after the reset")
	if c = Load(); c.DarkTheme != Defaults().DarkTheme || c.LightTheme != Defaults().LightTheme || c.ThemeChosen(true) || c.ThemeChosen(false) {
		t.Errorf("%s %s", c.DarkTheme, c.LightTheme)
	}
}

// A row the Mac app removed stays removed: no save and no start here puts
// it back, whether lumi was open at the time or not.
func TestThemeRemovedByTheMacStaysRemoved(t *testing.T) {
	d := cfgDir(t)
	p := filepath.Join(d, "settings.yaml")
	remove := func() {
		var keep []string
		for _, l := range strings.Split(readFile(t, p), "\n") {
			if !strings.Contains(l, darkRow) {
				keep = append(keep, l)
			}
		}
		if err := os.WriteFile(p, []byte(strings.Join(keep, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, open := range []bool{true, false} {
		c := Load()
		if err := c.PickTheme(true, "dracula"); err != nil {
			t.Fatal(err)
		}
		mustSave(t, c)
		remove()
		if !open {
			c = Load()
		}
		c.Zen = !c.Zen
		mustSave(t, c)
		noThemes(t, d, "after the Mac removed it")
		if c.DarkTheme != Defaults().DarkTheme || Load().DarkTheme != Defaults().DarkTheme {
			t.Errorf("open %v: still %s", open, c.DarkTheme)
		}
	}
}

// A line already in config.yaml is a choice and stays, the old default
// too; it is used here and not copied to the shared file.
func TestThemeLinesInConfigYamlStayAndAreNotShared(t *testing.T) {
	d := cfgDir(t)
	if err := os.WriteFile(filepath.Join(d, "config.yaml"), []byte("dark_theme: tokyo-night\nlight_theme: gruvbox-light\nmouse: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		c := Load()
		if c.DarkTheme != "tokyo-night" || c.LightTheme != "gruvbox-light" || c.Mouse || !c.ThemeChosen(true) {
			t.Fatalf("%+v", c)
		}
		if s := readFile(t, filepath.Join(d, "settings.yaml")); strings.Contains(s, "theme-dark") || !strings.Contains(s, "general.mouse: false") {
			t.Fatalf("settings.yaml:\n%s", s)
		}
		c.Zen = !c.Zen
		mustSave(t, c)
		if s := readFile(t, filepath.Join(d, "config.yaml")); !strings.Contains(s, "\ndark_theme: tokyo-night\nlight_theme: gruvbox-light\n") {
			t.Fatalf("the lines are gone:\n%s", s)
		}
	}
	// a row in the shared file takes over
	c := Load()
	if err := c.PickTheme(true, "nord"); err != nil {
		t.Fatal(err)
	}
	mustSave(t, c)
	if s := readFile(t, filepath.Join(d, "config.yaml")); strings.Contains(s, "\ndark_theme:") || !strings.Contains(s, "\nlight_theme: gruvbox-light\n") {
		t.Errorf("config.yaml:\n%s", s)
	}
	if c = Load(); c.DarkTheme != "nord" || c.LightTheme != "gruvbox-light" {
		t.Errorf("%s %s", c.DarkTheme, c.LightTheme)
	}
}

// An id settings.yaml cannot hold is refused, and one that got into
// config.yaml neither stops the other settings from being saved nor stays.
func TestThemeIDWithControlCharactersNeverBlocksSaving(t *testing.T) {
	d := cfgDir(t)
	c := Load()
	for _, id := range []string{"a\x1b[31m", "x\x7f", ""} {
		if err := c.PickTheme(true, id); err == nil || c.DarkTheme != Defaults().DarkTheme {
			t.Errorf("%q was accepted", id)
		}
	}
	if err := os.WriteFile(filepath.Join(d, "config.yaml"), []byte("dark_theme: a\x1b[31m\nescape_timeout_ms: 400\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c = Load()
	if c.DarkTheme != Defaults().DarkTheme {
		t.Errorf("uses %q", c.DarkTheme)
	}
	c.Mouse = false
	c.BooksDir = "bad\x01dir" // any other value the file refuses
	mustSave(t, c)
	if c = Load(); c.Mouse || c.EscapeTimeoutMs != 400 || strings.Contains(c.BooksDir, "\x01") {
		t.Errorf("mouse %v, timeout %d, dir %q", c.Mouse, c.EscapeTimeoutMs, c.BooksDir)
	}
	if s := readFile(t, filepath.Join(d, "settings.yaml")); !strings.Contains(s, "general.mouse: false") || strings.Contains(s, "\x1b") {
		t.Errorf("settings.yaml:\n%s", s)
	}
}

// With a settings.yaml that cannot be written over, a pick goes to
// config.yaml instead of getting lost.
func TestPickedThemeSurvivesAnUnreadableSettingsFile(t *testing.T) {
	d := cfgDir(t)
	if err := os.WriteFile(filepath.Join(d, "settings.yaml"), []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Load()
	if err := c.PickTheme(true, "nord"); err != nil {
		t.Fatal(err)
	}
	mustSave(t, c)
	if c = Load(); c.DarkTheme != "nord" {
		t.Errorf("lost: %s", c.DarkTheme)
	}
}

// Without a stored theme the registry's default is used, and a stored one
// always wins, even an older default.
func TestThemeDefaultsComeFromTheRegistry(t *testing.T) {
	d := cfgDir(t)
	reg := settings.Default()
	if c := Load(); c.DarkTheme != reg.ByID["appearance.theme-dark"].Default || c.LightTheme != reg.ByID["appearance.theme-light"].Default {
		t.Errorf("%s %s", c.DarkTheme, c.LightTheme)
	}
	if err := os.WriteFile(filepath.Join(d, "config.yaml"), []byte("dark_theme: tokyo-night\nlight_theme: catppuccin-latte\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c := Load(); c.DarkTheme != "tokyo-night" || c.LightTheme != "catppuccin-latte" {
		t.Errorf("%s %s", c.DarkTheme, c.LightTheme)
	}
}

// ZenToggleForTest flips a bound field (test helper kept next to its use).
func (c *Config) ZenToggleForTest() { c.Zen = !c.Zen }
