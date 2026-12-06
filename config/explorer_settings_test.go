package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExplorerSettingsRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c := Load()
	if !c.ShowPreview || !c.ShowLegend || !c.PaneNav || !c.Mouse || c.ShowHidden {
		t.Fatalf("defaults = %+v", c)
	}
	c.ShowPreview, c.ShowLegend, c.PaneNav, c.Mouse, c.ShowHidden = false, false, false, false, true
	c.Editor, c.EditorArgs = "hx", []string{"--vsplit"}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	r := Load()
	if r.ShowPreview || r.ShowLegend || r.PaneNav || r.Mouse || !r.ShowHidden || r.Editor != "hx" || len(r.EditorArgs) != 1 {
		t.Fatalf("reloaded = %+v", r)
	}
}

func TestNoteSettingsRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c := Load()
	if c.DefaultEditor != "internal" || c.OpenIn != "reader" || !c.Autosave || !c.ClipboardSync || c.ReduceMotion || c.EscapeTimeoutMs != 200 {
		t.Fatalf("defaults = %+v", c)
	}
	c.DefaultEditor, c.OpenIn = "external", "source"
	c.EscapeSequences = []string{"jj", "ff"}
	c.ReduceMotion, c.Autosave = true, false
	c.WebOrigins["https://lumi-api.example.com"] = "https://notes.example.com"
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	r := Load()
	if r.DefaultEditor != "external" || r.OpenIn != "source" || len(r.EscapeSequences) != 2 || r.EscapeSequences[1] != "ff" ||
		!r.ReduceMotion || r.Autosave || r.WebOrigins["https://lumi-api.example.com"] != "https://notes.example.com" {
		t.Fatalf("reloaded = %+v", r)
	}
}

func TestLinkFormatRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if c := Load(); c.LinkFormat != LinkFormatMarkdown {
		t.Fatalf("default %q", c.LinkFormat)
	}
	c := Load()
	c.LinkFormat = LinkFormatWiki
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if got := Load().LinkFormat; got != LinkFormatWiki {
		t.Fatalf("saved %q", got)
	}
}

func TestOnLaunchParseAndRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if c := Load(); c.OnLaunch != OnLaunchHome {
		t.Fatalf("default %q", c.OnLaunch)
	}
	c := Load()
	c.OnLaunch = OnLaunchLast
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if got := Load().OnLaunch; got != OnLaunchLast {
		t.Fatalf("saved %q", got)
	}
	// an unknown value keeps the default
	p := filepath.Join(home, ".config", "lumi", "config.yaml")
	if err := os.WriteFile(p, []byte("on_launch: banana\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(SettingsPath()) // the new store would otherwise keep "last"
	if got := Load().OnLaunch; got != OnLaunchHome {
		t.Fatalf("bogus value → %q", got)
	}
}

func TestLanguageParseAndRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if c := Load(); c.Language != LanguageAuto {
		t.Fatalf("default %q", c.Language)
	}
	for _, v := range []string{LanguageEn, LanguagePtBR, LanguageAuto} {
		c := Load()
		c.Language = v
		if err := c.Save(); err != nil {
			t.Fatal(err)
		}
		if got := Load().Language; got != v {
			t.Fatalf("saved %q, got %q", v, got)
		}
	}
}
