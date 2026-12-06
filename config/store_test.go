package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// ZenToggleForTest flips a bound field (test helper kept next to its use).
func (c *Config) ZenToggleForTest() { c.Zen = !c.Zen }
