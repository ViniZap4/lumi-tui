package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	if got, _ := os.ReadFile(filepath.Join(d, "config.yaml")); string(got) != asCopy(old) {
		t.Errorf("Load only marks config.yaml as a copy:\n%s", got)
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
	if err := c.Save(); !errors.Is(err, ErrUnreadable) || !errors.Is(c.LoadError(), ErrUnreadable) {
		t.Fatal(err, c.LoadError())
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
	var rejected *RejectedError
	if err := c.Save(); !errors.As(err, &rejected) || len(rejected.IDs) != 1 || rejected.IDs[0] != "general.books-dir" || c.BooksDir != "~/lumi" {
		t.Errorf("a refused value must be reported and put back: %v, %q", err, c.BooksDir)
	}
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
	if err := c.Save(); !errors.Is(err, ErrUnreadable) {
		t.Fatal(err)
	}
	if c = Load(); c.DarkTheme != "nord" {
		t.Errorf("lost: %s", c.DarkTheme)
	}
}

func write(t *testing.T, p, text string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

const storeHead = "version: 1\nregistry: 1\nsettings:\n"

// asCopy is a config.yaml once this lumi has moved its values.
func asCopy(text string) string { return rewriteLegacy(text, nil) }

// L1: after an upgrade both files hold the theme. The first start removes
// the old line, so a reset on the Mac is final even when lumi never saved.
func TestMacResetAfterAnUpgradeStaysReset(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	old := "# Theme\ntheme_mode: dark\ndark_theme: dracula\n# mine\nlight_theme: gruvbox-light\nmouse: true\n"
	write(t, p, storeHead+"  appearance.theme-dark: dracula\n  general.mouse: false\n", at.Add(time.Minute))
	write(t, legacy, old, at)
	if c := Load(); c.DarkTheme != "dracula" || c.LightTheme != "gruvbox-light" || c.Mouse {
		t.Fatalf("%s %s %v", c.DarkTheme, c.LightTheme, c.Mouse)
	}
	if got := readFile(t, legacy); got != asCopy(strings.Replace(old, "dark_theme: dracula\n", "", 1)) {
		t.Errorf("only that line goes:\n%s", got)
	}
	if st, _ := os.Stat(legacy); !st.ModTime().Equal(at) || st.Mode().Perm() != 0o644 {
		t.Errorf("time %v, mode %v: a newer config.yaml would win over settings.yaml", st.ModTime(), st.Mode())
	}
	// the Mac resets the theme
	write(t, p, storeHead+"  general.mouse: false\n", at.Add(2*time.Minute))
	for range 2 {
		if c := Load(); c.DarkTheme != Defaults().DarkTheme || c.ThemeChosen(true) || c.LightTheme != "gruvbox-light" {
			t.Errorf("the reset did not stay: %s, light %s", c.DarkTheme, c.LightTheme)
		}
	}
	// a line written by hand later is a choice again, and moves over a row
	write(t, p, storeHead+"  appearance.theme-dark: nord\n", at.Add(3*time.Minute))
	write(t, legacy, "dark_theme: monokai\n", at.Add(4*time.Minute))
	if c := Load(); c.DarkTheme != "monokai" || !strings.Contains(readFile(t, p), "theme-dark: monokai") || readFile(t, legacy) != asCopy("") {
		t.Errorf("%s\n%s\n%s", c.DarkTheme, readFile(t, p), readFile(t, legacy))
	}
}

// L3: a value settings.yaml cannot hold does not stop the other lines
// written by hand from moving over, and stays out of its legacy section.
func TestUnstorableLineDoesNotLoseNewerHandEdits(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	at := time.Now().Add(-time.Hour)
	for _, bad := range []string{"cursor_style: a\x1b[31m", "books_dir: a\u009bb", "books_dir: \xff\xfe", "escape_sequences: j\x01,kk", "language: \x7f"} {
		write(t, p, storeHead+"  editor.escape-timeout: 300\n  general.mouse: true\n", at)
		write(t, legacy, bad+"\nescape_timeout_ms: 450\nmouse: false\n", at.Add(time.Minute))
		c := Load()
		s := readFile(t, p)
		if c.EscapeTimeoutMs != 450 || c.Mouse || !strings.Contains(s, "editor.escape-timeout: 450") || strings.Contains(s, "legacy:") {
			t.Errorf("%q: %d %v\n%s", bad, c.EscapeTimeoutMs, c.Mouse, s)
		}
		c.Zen = true
		mustSave(t, c)
		if c = Load(); c.EscapeTimeoutMs != 450 || c.Mouse || !c.Zen {
			t.Errorf("%q: lost after a save: %+v", bad, c)
		}
	}
}

// L3, L4: settings.yaml holds older rows and cannot be written. What the
// person wrote or picks since stays in config.yaml, is reported, and moves
// over when the file can be written again.
func TestUnwritableSettingsFileLosesNothing(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	t.Cleanup(func() { renameStore = os.Rename })
	// no permissions involved, so that it also fails for root
	ways := map[string]struct{ fail, mend func() }{
		"the write": {func() { renameStore = func(string, string) error { return errors.New("disk full") } }, func() { renameStore = os.Rename }},
		"the lock": {func() { // a folder where the lock file should be
			_ = os.Remove(p + ".lock")
			if err := os.Mkdir(p+".lock", 0o755); err != nil {
				t.Fatal(err)
			}
		}, func() { _ = os.Remove(p + ".lock") }},
	}
	for name, way := range ways {
		if name == "the lock" && runtime.GOOS == "windows" {
			continue // there is no lock file there
		}
		at := time.Now().Add(-time.Hour)
		write(t, p, storeHead+"  appearance.theme-dark: dracula\n  editor.escape-timeout: 300\n", at)
		write(t, legacy, "dark_theme: nord\nescape_timeout_ms: 450\n", at.Add(time.Minute))
		way.fail()
		c := Load()
		if c.LoadError() == nil {
			t.Errorf("%s: the failed start is not reported", name)
		}
		if c.DarkTheme != "nord" || c.EscapeTimeoutMs != 450 {
			t.Fatalf("%s %d", c.DarkTheme, c.EscapeTimeoutMs)
		}
		c.Zen = true
		if err := c.Save(); err == nil {
			t.Error("the failure is not reported")
		}
		if c = Load(); c.DarkTheme != "nord" || c.EscapeTimeoutMs != 450 || !c.Zen {
			t.Errorf("lost after an unrelated save: %s %d %v", c.DarkTheme, c.EscapeTimeoutMs, c.Zen)
		}
		if err := c.PickTheme(true, "monokai"); err != nil {
			t.Fatal(err)
		}
		if err := c.Save(); err == nil {
			t.Error("the failure is not reported")
		}
		if c = Load(); c.DarkTheme != "monokai" {
			t.Errorf("the pick is lost: %s", c.DarkTheme)
		}
		c.ResetTheme(true)
		if err := c.Save(); err == nil {
			t.Error("a reset that did not happen is not reported")
		}
		if s := readFile(t, legacy); strings.Contains(s, "\ndark_theme:") {
			t.Errorf("the pick before the reset is still there:\n%s", s)
		}
		if c = Load(); c.ThemeChosen(true) || c.DarkTheme != Defaults().DarkTheme {
			t.Errorf("the reset is lost at the next start: %s", c.DarkTheme)
		}
		// writable again: the pending reset goes through, and so do the edits
		way.mend()
		mustSave(t, c)
		noThemes(t, d, "after the reset")
		if c = Load(); c.EscapeTimeoutMs != 450 || !c.Zen || c.ThemeChosen(true) {
			t.Errorf("%d %v", c.EscapeTimeoutMs, c.Zen)
		}
	}
}

// L5: a start that has something to migrate waits for a save in progress
// and works on what that save wrote.
func TestStartUpMigrationTakesTheLockAndRereads(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	at := time.Now().Add(-time.Hour)
	write(t, p, storeHead+"  general.mouse: true\n", at)
	write(t, legacy, "escape_timeout_ms: 450\n", at.Add(-time.Minute))
	home := os.Getenv("HOME")
	unlock, err := lockStore(home)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := os.OpenFile(p+".lock", os.O_RDWR, 0); err != nil {
		unlock()
		t.Skip("no lock file on this system")
	} else {
		again.Close()
	}
	loaded := make(chan *Config, 1)
	go func() { loaded <- Load() }()
	select {
	case <-loaded:
		unlock()
		t.Fatal("the start did not wait for the lock")
	case <-time.After(200 * time.Millisecond):
	}
	if s := readFile(t, p); strings.Contains(s, "escape-timeout") {
		t.Errorf("written without the lock:\n%s", s)
	}
	write(t, p, storeHead+"  general.mouse: false\n  appearance.density: compact\n", at.Add(time.Minute))
	unlock()
	c := <-loaded
	s := readFile(t, p)
	if c.Mouse || c.EscapeTimeoutMs != 450 || !strings.Contains(s, "general.mouse: false") || !strings.Contains(s, "density: compact") || !strings.Contains(s, "escape-timeout: 450") {
		t.Errorf("the other save was undone: %v %d\n%s", c.Mouse, c.EscapeTimeoutMs, s)
	}
}

// S1: a settings.yaml that is there and cannot be read is not a missing
// one: it is never replaced, and the person is told.
func TestSettingsFileThatCannotBeReadIsNeverReplaced(t *testing.T) {
	for name, put := range map[string]func(p string) error{
		"a link to itself": func(p string) error { return os.Symlink(p, p) }, // a rename would replace it
		"a folder":         func(p string) error { return os.Mkdir(p, 0o755) },
	} {
		t.Run(name, func(t *testing.T) {
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			if err := put(p); err != nil {
				t.Skip(err)
			}
			before, err := os.Lstat(p)
			if err != nil {
				t.Fatal(err)
			}
			write(t, legacy, "escape_timeout_ms: 450\n", time.Now())
			c := Load()
			if c.EscapeTimeoutMs != 450 || !errors.Is(c.LoadError(), ErrUnreadable) {
				t.Errorf("%d, %v", c.EscapeTimeoutMs, c.LoadError())
			}
			c.Zen = true
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Errorf("save: %v", err)
			}
			if after, err := os.Lstat(p); err != nil || !os.SameFile(before, after) {
				t.Errorf("settings.yaml was replaced (%v)", err)
			}
			if c := Load(); !c.Zen || c.EscapeTimeoutMs != 450 {
				t.Error("the change is not in config.yaml")
			}
			// readable again, with rows this process never saw: they stay
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			write(t, p, storeHead+"  editor.escape-timeout: 700\n  general.mouse: false\n", time.Now())
			mustSave(t, c)
			if s := readFile(t, p); !strings.Contains(s, "escape-timeout: 700") || !strings.Contains(s, "general.mouse: false") || !strings.Contains(s, "appearance.zen: true") {
				t.Errorf("settings.yaml:\n%s", s)
			}
		})
	}
}

// breakStore makes settings.yaml unreadable; the result puts back
// the text given (rows the Mac app changed meanwhile) and the time it had.
func breakStore(t *testing.T, p string) (mend func(text string)) {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	write(t, p, "version: 9\n", st.ModTime())
	return func(text string) { t.Helper(); write(t, p, text, st.ModTime()) }
}

// A theme picked, or reset, while settings.yaml cannot be read goes there
// with the next Save that works.
func TestThemeActIsRetriedOnceSettingsCanBeRead(t *testing.T) {
	d := cfgDir(t)
	p := filepath.Join(d, "settings.yaml")
	text := storeHead + "  appearance.theme-dark: dracula\n  appearance.theme-light: gruvbox-light\n"
	write(t, p, text, time.Now().Add(-time.Hour))
	c := Load()
	mend := breakStore(t, p)
	if err := c.PickTheme(true, "nord"); err != nil {
		t.Fatal(err)
	}
	c.ResetTheme(false)
	if err := c.Save(); !errors.Is(err, ErrUnreadable) {
		t.Fatal(err)
	}
	mend(text)
	mustSave(t, c)
	if s := readFile(t, p); !strings.Contains(s, "theme-dark: nord") || strings.Contains(s, "theme-light") {
		t.Errorf("settings.yaml:\n%s", s)
	}
}

// After a Save that only reached config.yaml, the next start takes from it
// what was changed here and nothing else: the Mac's rows stay, although
// config.yaml is the newer file. The same for a Save by another process.
func TestOnlyWhatChangedHereWinsAfterAnUnreadableFile(t *testing.T) {
	text := storeHead + "  appearance.theme-dark: dracula\n  appearance.theme-light: gruvbox-light\n  editor.escape-timeout: 300\n  general.mouse: true\n"
	mac := strings.NewReplacer("300", "700", "mouse: true", "mouse: false").Replace(text)
	for _, way := range []string{"start", "older file", "second save", "other process"} {
		t.Run(way, func(t *testing.T) {
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			write(t, p, text, time.Now().Add(-time.Hour))
			mustSave(t, Load()) // config.yaml spells out 300 and true
			other := Load()
			c := Load()
			mend := breakStore(t, p)
			c.Zen = true
			if err := c.PickTheme(true, "nord"); err != nil {
				t.Fatal(err)
			}
			c.ResetTheme(false)
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
			if way == "second save" { // a new start, still unreadable
				c = Load()
				if !c.Zen || c.DarkTheme != "nord" {
					t.Fatalf("%v %s", c.Zen, c.DarkTheme)
				}
				c.PreviewLines = 20
				if err := c.Save(); !errors.Is(err, ErrUnreadable) {
					t.Fatal(err)
				}
			}
			mend(mac)
			if way == "older file" {
				at := time.Now().Add(-2 * time.Hour)
				_ = os.Chtimes(legacy, at, at)
			}
			if way == "other process" {
				mustSave(t, other)
			}
			for range 2 {
				c = Load()
				if c.LoadError() != nil || !c.Zen || c.DarkTheme != "nord" || c.ThemeChosen(false) || c.EscapeTimeoutMs != 700 || c.Mouse {
					t.Errorf("%v zen %v, %s, light chosen %v, escape %d, mouse %v", c.LoadError(), c.Zen, c.DarkTheme, c.ThemeChosen(false), c.EscapeTimeoutMs, c.Mouse)
				}
				if way == "second save" && c.PreviewLines != 20 {
					t.Error("the second change is lost")
				}
			}
			if s := readFile(t, p); !strings.Contains(s, "appearance.zen: true") || !strings.Contains(s, "theme-dark: nord") || strings.Contains(s, "theme-light") {
				t.Errorf("settings.yaml:\n%s", s)
			}
			if s := readFile(t, legacy); strings.Contains(s, unsavedPrefix) || strings.Contains(s, unsavedComment[0]) {
				t.Error("still listed as unsaved")
			}
		})
	}
}

// other is a value b takes that is not v.
func other(t *testing.T, b binding, v any) any {
	t.Helper()
	row := settings.Default().ByID[b.id]
	try := []any{"nvim -n", "https://a.example=https://b.example", "~/outro: lugar", "/tmp/x"}
	switch row.Type {
	case "bool":
		return v != true
	case "list":
		return []any{"jj", "kj"}
	case "int", "float":
		f, _ := v.(float64)
		try = []any{f + 5, f + 1, f - 1, f + 100, f - 100}
	case "enum":
		try, _ = row.Values.([]any)
	}
	for _, x := range try {
		c := Defaults()
		if b.set(c, x); row.Valid(x) && !settings.Equal(x, v) && settings.Equal(b.get(c), x) {
			return x
		}
	}
	t.Fatalf("no other value for %s", b.id)
	return nil
}

// Every setting outlives a Save that settings.yaml did not take, also the
// ones without a key of their own in config.yaml: with a second Save here,
// at the next start, and at a start that still cannot read the file.
func TestEverySettingSurvivesAFailedSave(t *testing.T) {
	for _, b := range bindings {
		if isThemeRow(b.id) {
			continue // TestThemeActIsRetriedOnceSettingsCanBeRead
		}
		for _, way := range []string{"save again", "start", "start twice"} {
			d := cfgDir(t)
			p := filepath.Join(d, "settings.yaml")
			write(t, p, storeHead+"  editor.autosave-ms: 900\n", time.Now().Add(-time.Hour))
			c := Load()
			want := other(t, b, b.get(c))
			mend := breakStore(t, p)
			b.set(c, want)
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
			if way == "start twice" {
				if c = Load(); !settings.Equal(b.get(c), want) {
					t.Errorf("%s: %v at a start without settings.yaml", b.id, b.get(c))
				}
				if err := c.Save(); !errors.Is(err, ErrUnreadable) {
					t.Fatal(err)
				}
			}
			mend(storeHead + "  editor.autosave-ms: 900\n")
			if way == "save again" {
				mustSave(t, c)
			}
			if c = Load(); !settings.Equal(b.get(c), want) {
				t.Errorf("%s, %s: %v, want %v", b.id, way, b.get(c), want)
			}
			if f, _, _ := readStore(p); !settings.Equal(f.Settings[b.id], want) && !settings.Equal(want, settings.Default().ByID[b.id].Default) {
				t.Errorf("%s, %s: settings.yaml has %v", b.id, way, f.Settings[b.id])
			}
		}
	}
}

// Once config.yaml has them, what this process did is history: another
// lumi delivers it, the Mac goes on, and a later Save here brings neither
// the theme nor the value back.
func TestFailedSaveIsNotRepeatedOverLaterChanges(t *testing.T) {
	d := cfgDir(t)
	p := filepath.Join(d, "settings.yaml")
	text := storeHead + "  appearance.theme-light: gruvbox-light\n"
	write(t, p, text, time.Now().Add(-time.Hour))
	c := Load()
	mend := breakStore(t, p)
	c.EscapeTimeoutMs = 450
	if err := c.PickTheme(true, "nord"); err != nil {
		t.Fatal(err)
	}
	c.ResetTheme(false)
	if err := c.Save(); !errors.Is(err, ErrUnreadable) {
		t.Fatal(err)
	}
	if !c.ThemeChosen(true) || c.ThemeChosen(false) {
		t.Error("the acts are forgotten here")
	}
	mend(text)
	if o := Load(); o.DarkTheme != "nord" || o.EscapeTimeoutMs != 450 || o.ThemeChosen(false) {
		t.Fatalf("not delivered: %s %d", o.DarkTheme, o.EscapeTimeoutMs)
	}
	write(t, p, storeHead+"  appearance.theme-dark: dracula\n  appearance.theme-light: catppuccin-latte\n  editor.escape-timeout: 700\n", time.Now())
	c.Zen = true
	mustSave(t, c)
	if s := readFile(t, p); !strings.Contains(s, "theme-dark: dracula") || !strings.Contains(s, "theme-light: catppuccin-latte") || !strings.Contains(s, "escape-timeout: 700") || !strings.Contains(s, "zen: true") {
		t.Errorf("settings.yaml:\n%s", s)
	}
}

// A line edited by hand after the failed save is newer than the list.
func TestHandEditAfterAFailedSaveWins(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	text := storeHead + "  appearance.theme-dark: dracula\n  appearance.zen: false\n  editor.escape-timeout: 300\n"
	write(t, p, text, time.Now().Add(-time.Hour))
	c := Load()
	mend := breakStore(t, p)
	c.Zen, c.EscapeTimeoutMs = true, 450
	if err := c.PickTheme(true, "nord"); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(); !errors.Is(err, ErrUnreadable) {
		t.Fatal(err)
	}
	edited := strings.NewReplacer("\nescape_timeout_ms: 450", "\nescape_timeout_ms: 600", "\ndark_theme: nord", "\ndark_theme: monokai").Replace(readFile(t, legacy))
	if !strings.Contains(edited, unsavedComment[0]) || !strings.Contains(edited, "600") || !strings.Contains(edited, "monokai") {
		t.Fatalf("config.yaml:\n%s", edited)
	}
	for _, again := range []bool{false, true} { // a failed save in between
		write(t, legacy, edited, time.Now())
		mend("version: 9\n")
		if again {
			c = Load()
			c.PreviewLines = 20
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
		}
		mend(text)
		if c = Load(); !c.Zen || c.EscapeTimeoutMs != 600 || c.DarkTheme != "monokai" {
			t.Errorf("again %v: %v %d %s", again, c.Zen, c.EscapeTimeoutMs, c.DarkTheme)
		}
	}
}

// Going back to the old value before the file can be read is a change too.
func TestChangeTakenBackWhileUnreadable(t *testing.T) {
	d := cfgDir(t)
	p := filepath.Join(d, "settings.yaml")
	text := storeHead + "  appearance.zen: false\n"
	write(t, p, text, time.Now().Add(-time.Hour))
	c := Load()
	mend := breakStore(t, p)
	for _, v := range []bool{true, false} {
		c.Zen = v
		if err := c.Save(); !errors.Is(err, ErrUnreadable) {
			t.Fatal(err)
		}
	}
	mend(text)
	if c := Load(); c.Zen {
		t.Error("the change taken back is there again")
	}
}

// S2: removing the old theme line at start waits for the same lock.
func TestDroppingAThemeLineTakesTheLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no lock file")
	}
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	at := time.Now().Add(-time.Hour)
	write(t, p, storeHead+"  appearance.theme-dark: dracula\n", at)
	write(t, legacy, "dark_theme: dracula\n", at.Add(-time.Minute))
	unlock, err := lockStore(os.Getenv("HOME"))
	if err != nil {
		t.Fatal(err)
	}
	loaded := make(chan struct{})
	go func() { Load(); close(loaded) }()
	select {
	case <-loaded:
		unlock()
		t.Fatal("the start did not wait for the lock")
	case <-time.After(200 * time.Millisecond):
	}
	s := readFile(t, legacy)
	unlock()
	<-loaded
	if s != "dark_theme: dracula\n" || readFile(t, legacy) != asCopy("") {
		t.Errorf("rewritten without the lock, or not at all: %q, %q", s, readFile(t, legacy))
	}
}

// S3: a start with nothing to change writes nothing. config.yaml spells out
// every default, settings.yaml does not, and either can be the newer one.
func TestStartWithNothingToChangeWritesNothing(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	c := Load()
	c.Zen, c.EscapeTimeoutMs, c.Mouse = true, 450, !c.Mouse
	for dark, id := range map[bool]string{true: "dracula", false: "gruvbox-light"} {
		if err := c.PickTheme(dark, id); err != nil {
			t.Fatal(err)
		}
	}
	mustSave(t, c)
	Load() // copies over, once, the rows only config.yaml has (SPEC-SETTINGS §5.2)
	store, full := readFile(t, p), readFile(t, legacy)
	if !strings.Contains(store, "\nregistry: 1\n") || !strings.Contains(full, "books_dir: ") {
		t.Fatalf("not the pair this is about:\n%s\n%s", store, full)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	for name, ages := range map[string][2]time.Time{
		"settings.yaml newer": {at, at.Add(-time.Minute)},
		"config.yaml newer":   {at.Add(-time.Minute), at},
	} {
		for _, lines := range []string{"", "dark_theme: dracula\nlight_theme: gruvbox-light\n"} {
			write(t, p, store, ages[0])
			write(t, legacy, lines+full, ages[1])
			for i := 1; i <= 2; i++ {
				if c := Load(); c.LoadError() != nil || c.DarkTheme != "dracula" || c.EscapeTimeoutMs != 450 {
					t.Fatalf("%s: %v %s %d", name, c.LoadError(), c.DarkTheme, c.EscapeTimeoutMs)
				}
				// only the theme lines an older lumi left go, once
				for f, want := range map[string]string{p: store, legacy: full} {
					if got := readFile(t, f); got != want {
						t.Errorf("%s, start %d: %s is now\n%s", name, i, filepath.Base(f), got)
					}
				}
				for j, f := range []string{p, legacy} {
					if st, err := os.Stat(f); err != nil || !st.ModTime().Equal(ages[j]) {
						t.Errorf("%s, start %d: %s has a new time", name, i, filepath.Base(f))
					}
				}
			}
		}
	}
}

// L2: a value set by hand that the registry does not know is not an error
// of every later save.
func TestUnchangedUnknownValueIsNotReported(t *testing.T) {
	d := cfgDir(t)
	write(t, filepath.Join(d, "config.yaml"), "cursor_style: wobbly\n", time.Now())
	c := Load()
	c.Zen = true
	mustSave(t, c)
	if !Load().Zen {
		t.Error("not saved")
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

// What a newer lumi put in settings.yaml outside the parts this one knows
// stays when a setting is saved.
func TestSettingsKeysOfANewerLumiAreKept(t *testing.T) {
	d := cfgDir(t)
	path := filepath.Join(d, "settings.yaml")
	extra := "profiles:\n  - name: work\n    size: 2\nsynced_at: 2026-12-01\n"
	if err := os.WriteFile(path, []byte("version: 1\nregistry: 1\nsettings:\n  appearance.theme-mode: light\n"+extra), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Load()
	if c.LoadError() != nil || c.ThemeMode != "light" {
		t.Fatalf("%v %q", c.LoadError(), c.ThemeMode)
	}
	c.EscapeTimeoutMs = 400
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "400") || !strings.HasSuffix(string(got), extra) {
		t.Fatalf("got\n%s", got)
	}
}
