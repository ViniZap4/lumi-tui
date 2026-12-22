package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/settings"
)

// store writes a settings.yaml with the rows given, as the Mac app or an
// older lumi would, with a time after the one before.
func store(t *testing.T, p string, rows map[string]any) {
	t.Helper()
	f := emptyFile()
	for id, v := range rows {
		f.Settings[id] = v
	}
	text, err := settings.Serialize(settings.Default(), f)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour)
	if st, err := os.Stat(p); err == nil && st.ModTime().After(at) {
		at = st.ModTime()
	}
	write(t, p, text, at.Add(time.Second))
}

// older writes config.yaml like a lumi from before the copy line.
func older(t *testing.T, d string, c *Config, at time.Time) {
	t.Helper()
	c.unsaved = nil
	if err := c.saveLegacy(d, false); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, "config.yaml")
	if strings.Contains(readFile(t, p), mirrorKey) {
		t.Fatal("not an older file")
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

// A setting put back to its default on the Mac, which removes its row,
// stays there: the value config.yaml still has is an old copy.
func TestResetOnTheMacStays(t *testing.T) {
	const other1 = "editor.autosave-ms" // the Mac's other rows stay too
	for _, b := range bindings {
		if isThemeRow(b.id) {
			continue // TestThemeRemovedByTheMacStaysRemoved
		}
		row := settings.Default().ByID[b.id]
		if !slices.Contains(row.Scopes, "device") {
			t.Fatalf("%s is not a device setting", b.id)
		}
		def := b.get(Defaults())
		for _, way := range []string{"upgrade", "saved here", "still running", "older lumi in between"} {
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			v := other(t, b, def)
			rows := map[string]any{b.id: v}
			mac := map[string]any{}
			if b.id != other1 {
				rows[other1], mac[other1] = 900.0, 900.0
			}
			c := Defaults()
			b.set(c, v)
			switch way {
			case "upgrade", "older lumi in between":
				store(t, p, rows)
				if way != "upgrade" {
					first := Load()
					mustSave(t, first)
					if !strings.Contains(readFile(t, legacy), mirrorKey) {
						t.Fatal("no copy line")
					}
				}
				older(t, d, c, time.Now()) // the newer file
				if c = Load(); !settings.Equal(b.get(c), v) {
					t.Fatalf("%s: %v", b.id, b.get(c))
				}
			default:
				store(t, p, mac)
				c = Load()
				b.set(c, v)
				mustSave(t, c)
			}
			store(t, p, mac)
			at := time.Now().Add(time.Minute) // whichever file is newer
			_ = os.Chtimes(legacy, at, at)
			if way == "still running" {
				if b.id == "appearance.zen" { // another change here
					c.ShowHidden = true
				} else {
					c.Zen = true
				}
				mustSave(t, c)
				if !settings.Equal(b.get(c), def) {
					t.Errorf("%s: %v stays in the process", b.id, b.get(c))
				}
			}
			for range 2 {
				if c := Load(); c.LoadError() != nil || !settings.Equal(b.get(c), def) || b.id != other1 && c.AutosaveMs != 900 {
					t.Errorf("%s, %s: %v came back (%v)", b.id, way, b.get(c), c.LoadError())
				}
			}
			if f, _, _ := readStore(p); !settings.Equal(f.Settings[b.id], nil) && !settings.Equal(f.Settings[b.id], row.Default) {
				t.Errorf("%s, %s: settings.yaml has %v again", b.id, way, f.Settings[b.id])
			}
		}
	}
}

// A line edited by hand is no copy: it counts once, with a row in
// settings.yaml or without, and also next to the list of a failed save. A
// reset on the Mac after that stays.
func TestHandEditOfTheCopyCounts(t *testing.T) {
	for _, way := range []string{"start", "save", "failed save", "failed save before"} {
		d := cfgDir(t)
		p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
		rows := map[string]any{"editor.escape-timeout": 450.0, "general.mouse": false}
		store(t, p, rows)
		c := Load()
		mustSave(t, c)
		text := readFile(t, p)
		if way == "failed save before" {
			mend := breakStore(t, p)
			c.Zen = true
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
			mend(text)
		}
		edit := strings.NewReplacer("\nescape_timeout_ms: 450", "\nescape_timeout_ms: 600", "\nautosave_ms: 1000", "\nautosave_ms: 2000").Replace(readFile(t, legacy))
		write(t, legacy, edit, time.Now())
		if way == "save" || way == "failed save" {
			var mend func(string)
			if way == "failed save" {
				mend = breakStore(t, p)
			}
			c.Zen = true
			err := c.Save()
			if mend != nil {
				mend(text)
			} else if err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			if c = Load(); c.EscapeTimeoutMs != 600 || c.AutosaveMs != 2000 || c.Mouse || c.Zen != (way != "start") {
				t.Errorf("%s: escape %d, autosave %d, mouse %v, zen %v", way, c.EscapeTimeoutMs, c.AutosaveMs, c.Mouse, c.Zen)
			}
		}
		store(t, p, map[string]any{"general.mouse": false})
		_ = os.Chtimes(legacy, time.Now().Add(time.Minute), time.Now().Add(time.Minute))
		if c = Load(); c.EscapeTimeoutMs != Defaults().EscapeTimeoutMs || c.AutosaveMs != 1000 || c.Mouse {
			t.Errorf("%s: the reset after the edit did not stay: %d %d %v", way, c.EscapeTimeoutMs, c.AutosaveMs, c.Mouse)
		}
	}
}

// An older config.yaml whose values never reached settings.yaml is not
// taken for a copy by a Save that failed, nor by one that worked.
func TestOlderFileIsMovedOnceEvenAfterAFailedSave(t *testing.T) {
	for _, again := range []bool{false, true} {
		d := cfgDir(t)
		p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
		text := storeHead + "  general.mouse: false\n"
		write(t, p, text, time.Now().Add(-time.Hour))
		write(t, legacy, "escape_timeout_ms: 450\ntheme: dark\n", time.Now().Add(-2*time.Hour))
		mend := breakStore(t, p)
		c := Load()
		c.Zen = true
		if err := c.Save(); !errors.Is(err, ErrUnreadable) {
			t.Fatal(err)
		}
		mend(text)
		if again {
			c.PreviewLines = 20
			mustSave(t, c)
		}
		if c = Load(); c.EscapeTimeoutMs != 450 || !c.Zen || c.Mouse || c.ThemeMode != "dark" {
			t.Errorf("again %v: %d %v %v %s", again, c.EscapeTimeoutMs, c.Zen, c.Mouse, c.ThemeMode)
		}
		if s := readFile(t, p); !strings.Contains(s, "escape-timeout: 450") {
			t.Errorf("not moved:\n%s", s)
		}
	}
}

// N2: a theme line another lumi removed does not come back from memory.
func TestRemovedThemeLineDoesNotComeBack(t *testing.T) {
	for _, fail := range []bool{false, true} {
		d := cfgDir(t)
		p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
		store(t, p, map[string]any{"general.mouse": false})
		write(t, legacy, "dark_theme: monokai\n", time.Now().Add(-2*time.Hour))
		c := Load() // the line is a choice of this terminal
		if c.DarkTheme != "monokai" {
			t.Fatal(c.DarkTheme)
		}
		store(t, p, map[string]any{"general.mouse": false, "appearance.theme-dark": "dracula"})
		Load() // another lumi: the row takes the line's place
		store(t, p, map[string]any{"general.mouse": false})
		text := readFile(t, p)
		c.Zen = true
		if fail {
			mend := breakStore(t, p)
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
			mend(text)
		} else {
			mustSave(t, c)
		}
		if strings.Contains(readFile(t, legacy), "\ndark_theme:") || c.ThemeChosen(true) || c.DarkTheme != Defaults().DarkTheme {
			t.Errorf("fail %v: %s is back", fail, c.DarkTheme)
		}
		if c = Load(); c.ThemeChosen(true) || !c.Zen {
			t.Errorf("fail %v: at the start: %s, zen %v", fail, c.DarkTheme, c.Zen)
		}
	}
}

// The first name theme_mode had is moved too, before the file is a copy.
func TestFirstThemeKeyIsMoved(t *testing.T) {
	d := cfgDir(t)
	write(t, filepath.Join(d, "config.yaml"), "theme: light\n", time.Now())
	for i := range 2 {
		if c := Load(); c.ThemeMode != "light" {
			t.Errorf("start %d: %s", i+1, c.ThemeMode)
		}
	}
}
