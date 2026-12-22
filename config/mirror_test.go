package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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
	p := filepath.Join(d, "config.yaml")
	l, err := readLegacy(p)
	if err == nil {
		err = c.saveLegacy(p, l, false)
	}
	if err != nil {
		t.Fatal(err)
	}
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

// E1: a line whose text the setting does not take is no edit. The shared
// row stays, and correcting the line later counts.
func TestTypoInTheCopyKeepsTheSharedRow(t *testing.T) {
	good := map[string]any{
		"editor.autosave-ms": 2000.0, "editor.escape-timeout": 450.0, "general.mouse": false, "appearance.zen": true,
		"books.explorer.show-project-folders": true, "books.explorer.preview-lines": 20.0, "general.language": "en",
		"general.on-launch": "last", "editor.vim": false, "editor.escape-sequences": []any{"jj"},
		"general.web-origins": "a=http://a b=http://b",
	}
	typos := map[string]string{
		"autosave_ms": "20000", "escape_timeout_ms": "4x0", "mouse": "fasle", "zen": "ture", "show_project_folders": "yes",
		"preview_lines": "7", "language": "englsh", "on_launch": "lats", "default_editor": "extrenal",
		"escape_sequences": "jj,k", "web_origins": "a=http://a b=htp://b",
	}
	corrected := map[string]string{
		"autosave_ms": "3000", "escape_timeout_ms": "460", "mouse": "true", "zen": "false", "show_project_folders": "false",
		"preview_lines": "5", "language": "pt", "on_launch": "home", "default_editor": "internal",
		"escape_sequences": "jj,kk", "web_origins": "a=http://a",
	}
	swap := func(text string, to map[string]string) string {
		lines := strings.Split(text, "\n")
		n := 0
		for i, s := range lines {
			if k, _, _ := strings.Cut(s, ":"); to[k] != "" {
				lines[i] = k + ": " + to[k]
				n++
			}
		}
		if n != len(to) {
			t.Fatalf("%d of %d lines in\n%s", n, len(to), text)
		}
		return strings.Join(lines, "\n")
	}
	same := func(when string, c *Config) {
		t.Helper()
		for _, b := range bindings {
			if v, ok := good[b.id]; ok && !settings.Equal(b.get(c), v) {
				t.Errorf("%s: %s is %v", when, b.id, b.get(c))
			}
		}
	}
	for _, way := range []string{"start", "older file", "save", "unreadable", "failed save before"} {
		d := cfgDir(t)
		p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
		store(t, p, good)
		c := Load()
		mustSave(t, c)
		text := readFile(t, p)
		if way == "failed save before" { // what waits in the list stays too
			store(t, p, map[string]any{"general.on-launch": "last"})
			other := readFile(t, p)
			c = Load()
			mend := breakStore(t, p)
			for _, b := range bindings {
				if v, ok := good[b.id]; ok {
					b.set(c, v)
				}
			}
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
			mend(other)
		}
		if way == "older file" {
			older(t, d, c, time.Now())
		}
		write(t, legacy, swap(readFile(t, legacy), typos), time.Now().Add(time.Minute))
		switch way {
		case "save":
			c.ShowHidden = true
			mustSave(t, c)
			same(way, c)
		case "unreadable":
			mend := breakStore(t, p)
			same(way, Load())
			mend(text)
		}
		for range 2 {
			c = Load()
			if c.LoadError() != nil {
				t.Error(c.LoadError())
			}
			same(way, c)
		}
		write(t, legacy, swap(readFile(t, legacy), corrected), time.Now().Add(2*time.Minute))
		for range 2 {
			c = Load()
			if c.AutosaveMs != 3000 || c.EscapeTimeoutMs != 460 || !c.Mouse || c.Zen || c.ShowProjectFolders || c.PreviewLines != 5 ||
				c.Language != LanguagePtBR || c.OnLaunch != OnLaunchHome || c.DefaultEditor != "internal" ||
				!slices.Equal(c.EscapeSequences, []string{"jj", "kk"}) || c.webOrigins() != "a=http://a" {
				t.Errorf("%s: the correction does not count: %+v", way, c)
			}
		}
	}
}

// A correction to the default counts too in a file that had the typo
// before it was a copy.
func TestTypoOfAnOlderFileCorrectedToTheDefault(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	store(t, p, map[string]any{"editor.autosave-ms": 2000.0})
	write(t, legacy, "autosave_ms: 20000\n", time.Now())
	for range 2 {
		if c := Load(); c.AutosaveMs != 2000 {
			t.Fatal(c.AutosaveMs)
		}
	}
	write(t, legacy, strings.Replace(readFile(t, legacy), "20000", "1000", 1), time.Now().Add(time.Minute))
	for range 2 {
		if c := Load(); c.AutosaveMs != 1000 {
			t.Error(c.AutosaveMs)
		}
	}
}

// The spellings the parser always took are values, also after the file
// became a copy.
func TestLanguageAliasIsMoved(t *testing.T) {
	d := cfgDir(t)
	store(t, filepath.Join(d, "settings.yaml"), map[string]any{"general.mouse": false})
	write(t, filepath.Join(d, "config.yaml"), "language: pt\n", time.Now())
	for i := range 2 {
		if c := Load(); c.Language != LanguagePtBR {
			t.Errorf("start %d: %s", i+1, c.Language)
		}
	}
}

// E2: each setting is compared on its own, whatever else changed in
// settings.yaml since; the times only decide when both sides changed.
func TestEachSettingIsComparedWithTheCopy(t *testing.T) {
	for _, save := range []bool{false, true} {
		for _, newer := range []bool{false, true} {
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			store(t, p, map[string]any{"editor.autosave-ms": 2000.0, "editor.escape-timeout": 450.0, "general.mouse": false})
			c := Load()
			mustSave(t, c)
			edit := strings.NewReplacer("\nautosave_ms: 2000", "\nautosave_ms: 3000", "\npreview_lines: 10", "\npreview_lines: 20",
				"\nescape_timeout_ms: 450", "\nescape_timeout_ms: 460", "\nmouse: false", "\nmouse: true").Replace(readFile(t, legacy))
			at := time.Now().Add(time.Hour)
			write(t, legacy, edit, at)
			// the Mac: one setting it did not touch, one it changed, one
			// reset, and one only it changed
			store(t, p, map[string]any{"editor.autosave-ms": 2000.0, "editor.escape-timeout": 900.0, "appearance.zen": true})
			_ = os.Chtimes(p, at.Add(time.Minute), at.Add(time.Minute))
			if newer {
				_ = os.Chtimes(p, at.Add(-time.Minute), at.Add(-time.Minute))
			}
			if save {
				c.ShowHidden = true
				mustSave(t, c)
			}
			escape := 900
			if newer {
				escape = 460
			}
			for range 2 {
				if c = Load(); c.AutosaveMs != 3000 || c.PreviewLines != 20 || c.EscapeTimeoutMs != escape || !c.Mouse || !c.Zen {
					t.Errorf("save %v, config.yaml newer %v: autosave %d, preview %d, escape %d, mouse %v, zen %v", save, newer,
						c.AutosaveMs, c.PreviewLines, c.EscapeTimeoutMs, c.Mouse, c.Zen)
				}
			}
		}
	}
}

// E3: a file that is not a copy yet keeps its time when a save fails, or
// its old values would win over newer rows at the next start.
func TestFailedSaveKeepsTheTimeOfAnOlderFile(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	old := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	text := storeHead + "  editor.escape-timeout: 900\n"
	write(t, p, text, old.Add(time.Hour))
	write(t, legacy, "escape_timeout_ms: 450\n", old)
	mend := breakStore(t, p)
	c := Load()
	c.Zen = true
	if err := c.Save(); !errors.Is(err, ErrUnreadable) {
		t.Fatal(err)
	}
	if st, err := os.Stat(legacy); err != nil || !st.ModTime().Equal(old) {
		t.Errorf("a new time: %v %v", st.ModTime(), err)
	}
	mend(text)
	_ = os.Chtimes(p, old.Add(time.Hour), old.Add(time.Hour))
	if c = Load(); c.EscapeTimeoutMs != 900 || !c.Zen {
		t.Errorf("escape %d, zen %v", c.EscapeTimeoutMs, c.Zen)
	}
}

// E4: a config.yaml that cannot be read is told and stays as it is.
func TestUnreadableConfigYamlIsNotWrittenOver(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	text := "escape_timeout_ms: 450\n"
	write(t, legacy, text, time.Now().Add(-time.Hour))
	t.Cleanup(func() { readFileLegacy = os.ReadFile })
	readFileLegacy = func(string) ([]byte, error) { return nil, os.ErrPermission } // also as root
	c := Load()
	if !errors.Is(c.LoadError(), os.ErrPermission) {
		t.Errorf("not told: %v", c.LoadError())
	}
	c.Zen = true
	if err := c.Save(); !errors.Is(err, os.ErrPermission) {
		t.Errorf("not told by Save: %v", err)
	}
	if readFile(t, legacy) != text {
		t.Error("written over")
	}
	// neither file: the change stays in memory for the next Save
	good := readFile(t, p)
	mend := breakStore(t, p)
	c.Mouse = false
	if err := c.Save(); !errors.Is(err, os.ErrPermission) || errors.Is(err, ErrUnreadable) {
		t.Errorf("%v", err)
	}
	mend(good)
	readFileLegacy = os.ReadFile
	mustSave(t, c)
	if c = Load(); !c.Zen || c.Mouse || c.EscapeTimeoutMs != 450 {
		t.Errorf("zen %v, mouse %v, escape %d", c.Zen, c.Mouse, c.EscapeTimeoutMs)
	}
}

// E4: Save replaces config.yaml like the start does: links and mode stay,
// and what an editor saved in between is taken in, not lost.
func TestSaveReplacesConfigYamlSafely(t *testing.T) {
	d := cfgDir(t)
	legacy, dots := filepath.Join(d, "config.yaml"), filepath.Join(t.TempDir(), "dots.yaml")
	c := Load()
	mustSave(t, c)
	write(t, dots, readFile(t, legacy), time.Now())
	_ = os.Remove(legacy)
	if err := os.Symlink(dots, legacy); err != nil {
		t.Skip(err)
	}
	_ = os.Chmod(dots, 0o640)
	n := 0
	t.Cleanup(func() { betweenFiles = func() {} })
	betweenFiles = func() {
		if n++; n == 1 {
			write(t, dots, strings.Replace(readFile(t, dots), "\nautosave_ms: 1000", "\nautosave_ms: 2000", 1), time.Now().Add(time.Minute))
		}
	}
	c.Zen = true
	mustSave(t, c)
	st, err := os.Lstat(legacy)
	if err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link is gone")
	}
	if st, _ := os.Stat(dots); st.Mode().Perm() != 0o640 && runtime.GOOS != "windows" {
		t.Errorf("mode %v", st.Mode())
	}
	if s := readFile(t, dots); n != 2 || !strings.Contains(s, "\nzen: true") || !strings.Contains(s, "\nautosave_ms: 2000") {
		t.Errorf("%d tries:\n%s", n, s)
	}
	if c = Load(); c.AutosaveMs != 2000 || !c.Zen {
		t.Errorf("autosave %d, zen %v", c.AutosaveMs, c.Zen)
	}
	if l, _ := filepath.Glob(filepath.Join(filepath.Dir(dots), ".config-*")); len(l) != 0 {
		t.Error("left behind", l)
	}
}

// Limit 2: a config.yaml with old values that cannot be written keeps
// bringing them back. That is told once, and only when it can happen: a
// harmless copy is left in peace.
func TestReadOnlyConfigYamlIsToldOnceWhenItMatters(t *testing.T) {
	copied := rewriteLegacy("escape_timeout_ms: 450\nautosave_ms: 1000\nicons: ascii\n", nil)
	for text, told := range map[string]bool{
		"escape_timeout_ms: 450\n": true,
		"autosave_ms: 1000\n":      false,
		copied:                     false,
		strings.Replace(copied, "\nautosave_ms: 1000", "\nautosave_ms: 2000", 1): true, // R3: edited by hand
	} {
		for _, mode := range []os.FileMode{0o444, 0o466} { // the second only by trying
			if mode == 0o466 && (os.Geteuid() == 0 || runtime.GOOS == "windows") {
				continue
			}
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			store(t, p, map[string]any{"editor.escape-timeout": 450.0})
			write(t, legacy, text, time.Now())
			if err := os.Chmod(legacy, mode); err != nil {
				t.Fatal(err)
			}
			c := Load()
			if errors.Is(c.LoadError(), ErrCopyNotWritten) != told || !told && c.LoadError() != nil {
				t.Errorf("%o %q at the start: %v", mode, text, c.LoadError())
			}
			for _, zen := range []bool{true, false} {
				c.Zen = zen
				if err := c.Save(); err != nil {
					t.Errorf("%o %q told again: %v", mode, text, err)
				}
				if f, _, _ := readStore(p); f.Settings["appearance.zen"] == true != zen {
					t.Errorf("not saved in settings.yaml: %v", f.Settings)
				}
			}
			if readFile(t, legacy) != text {
				t.Errorf("%o: a read-only file was written", mode)
			}
			_ = os.Chmod(legacy, 0o644)
		}
	}
}

// R4: what only config.yaml keeps is lost when it cannot be written, so
// that change is an error, once, and is written when the file can be.
func TestReadOnlyConfigYamlRefusesWhatOnlyItKeeps(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"icons":        func(c *Config) { c.Icons = IconsASCII },
		"display":      func(c *Config) { c.SetProjectDisplay("b/p", "board") },
		"comment name": func(c *Config) { c.CommentsAuthor = "Ana" },
		"panel":        func(c *Config) { c.PanelProps = true },
		"notice":       func(c *Config) { c.MarkNotice("n1") },
	} {
		d := cfgDir(t)
		legacy := filepath.Join(d, "config.yaml")
		mustSave(t, Load())
		text := readFile(t, legacy)
		_ = os.Chmod(legacy, 0o444)
		c := Load()
		change(c)
		if err := c.Save(); !errors.Is(err, os.ErrPermission) || errors.Is(err, ErrCopyNotWritten) {
			t.Errorf("%s: %v", name, err)
		}
		c.Zen = true
		mustSave(t, c) // another setting is saved, and says so
		if readFile(t, legacy) != text {
			t.Errorf("%s: written", name)
		}
		_ = os.Chmod(legacy, 0o644)
		c.Mouse = false
		mustSave(t, c)
		want, got := Defaults(), Load()
		change(want)
		if got.Icons != want.Icons || got.projectDisplay() != want.projectDisplay() || got.CommentsAuthor != want.CommentsAuthor ||
			got.PanelProps != want.PanelProps || !slices.Equal(got.NoticesSeen, want.NoticesSeen) || !got.Zen {
			t.Errorf("%s: not there later: %+v", name, got)
		}
	}
}

// R1: when an editor saves config.yaml between the two files, the next try
// still knows what the person did here.
func TestRetryKeepsWhatWasDoneHere(t *testing.T) {
	t.Cleanup(func() { betweenFiles = func() {} })
	for _, way := range []string{"theme reset", "theme pick", "setting"} {
		d := cfgDir(t)
		p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
		betweenFiles = func() {}
		store(t, p, map[string]any{"general.mouse": false})
		// a theme that is only in config.yaml, in a file no copy yet
		older(t, d, Load(), time.Now().Add(-2*time.Hour))
		write(t, legacy, "dark_theme: nord\nescape_timeout_ms: 450\n", time.Now().Add(-2*time.Hour))
		c := Load()
		switch way {
		case "theme reset":
			c.ResetTheme(true)
		case "theme pick":
			if err := c.PickTheme(true, "dracula"); err != nil {
				t.Fatal(err)
			}
		default:
			c.EscapeTimeoutMs = 700
		}
		n := 0
		betweenFiles = func() {
			if n++; n == 1 { // an older lumi: no mirror line, and newer
				write(t, legacy, "dark_theme: nord\nescape_timeout_ms: 450\nautosave_ms: 2000\n", time.Now().Add(time.Minute))
			}
		}
		mustSave(t, c)
		dark, escape := "nord", 450
		switch way {
		case "theme reset":
			dark = Defaults().DarkTheme
		case "theme pick":
			dark = "dracula"
		default:
			escape = 700
		}
		for range 2 {
			if n != 2 || c.DarkTheme != dark || c.ThemeChosen(true) != (way != "theme reset") || c.EscapeTimeoutMs != escape || c.AutosaveMs != 2000 || c.Mouse {
				t.Errorf("%s, %d tries: %s (chosen %v), escape %d, autosave %d, mouse %v", way, n, c.DarkTheme, c.ThemeChosen(true), c.EscapeTimeoutMs, c.AutosaveMs, c.Mouse)
			}
			c = Load()
		}
	}
}

// R2: a hand edit of a change that waits in the list is newer than that
// change, which would win whichever file is newer; so it does too.
func TestHandEditOfAListedChangeWins(t *testing.T) {
	for _, mirror := range []bool{true, false} {
		for _, save := range []bool{false, true} {
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			store(t, p, map[string]any{"editor.escape-timeout": 450.0})
			if mirror {
				mustSave(t, Load())
			} else {
				write(t, legacy, "escape_timeout_ms: 450\n", time.Now().Add(-2*time.Hour))
			}
			mend := breakStore(t, p)
			c := Load()
			c.EscapeTimeoutMs = 700
			if err := c.Save(); !errors.Is(err, ErrUnreadable) {
				t.Fatal(err)
			}
			if got := strings.Contains(readFile(t, legacy), mirrorKey); got != mirror {
				t.Fatalf("a copy: %v", got)
			}
			write(t, legacy, strings.Replace(readFile(t, legacy), "\nescape_timeout_ms: 700", "\nescape_timeout_ms: 800", 1), time.Now().Add(-time.Hour))
			mend(storeHead + "  editor.escape-timeout: 900\n") // the newer file
			if save {
				c.Zen = true
				mustSave(t, c)
			}
			for range 2 {
				if c = Load(); c.EscapeTimeoutMs != 800 {
					t.Errorf("mirror %v, save %v: %d", mirror, save, c.EscapeTimeoutMs)
				}
			}
		}
	}
}

// R2: the correction of a typo that never was a copy (null in the mirror)
// has no row to lose against.
func TestCorrectionWithoutARowWins(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	store(t, p, map[string]any{"general.mouse": false})
	write(t, legacy, "autosave_ms: 20000\n", time.Now().Add(-2*time.Hour))
	Load()
	if !strings.Contains(readFile(t, legacy), `"autosave_ms":null`) {
		t.Fatal(readFile(t, legacy))
	}
	write(t, legacy, strings.Replace(readFile(t, legacy), "20000", "3000", 1), time.Now().Add(-time.Hour))
	_ = os.Chtimes(p, time.Now(), time.Now())
	for range 2 {
		if c := Load(); c.AutosaveMs != 3000 || c.Mouse {
			t.Errorf("autosave %d, mouse %v", c.AutosaveMs, c.Mouse)
		}
	}
}

// S1: a theme line that cannot be removed brings the theme back, so that
// reset did not happen. It is an error every time, whatever was told.
func TestThemeResetFailsWithAReadOnlyLine(t *testing.T) {
	for _, mirror := range []bool{false, true} {
		for _, row := range []bool{false, true} {
			d := cfgDir(t)
			p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
			rows := map[string]any{"general.mouse": false}
			if row {
				rows["appearance.theme-dark"] = "dracula"
			}
			store(t, p, rows)
			text := "dark_theme: nord\nescape_timeout_ms: 450\n"
			if mirror {
				text = rewriteLegacy(text, nil)
			}
			write(t, legacy, text, time.Now().Add(-2*time.Hour))
			if err := os.Chmod(legacy, 0o444); err != nil {
				t.Fatal(err)
			}
			c := Load()
			c.Zen = true
			_ = c.Save() // the one notice, if there is one
			for range 2 {
				c.ResetTheme(true)
				if err := c.Save(); !errors.Is(err, os.ErrPermission) || errors.Is(err, ErrCopyNotWritten) {
					t.Errorf("mirror %v, row %v: %v", mirror, row, err)
				}
			}
			c.ResetTheme(false) // has no line: that one works
			mustSave(t, c)
			_ = os.Chmod(legacy, 0o644)
			c.ResetTheme(true)
			mustSave(t, c)
			if c = Load(); c.ThemeChosen(true) {
				t.Errorf("mirror %v, row %v: %s", mirror, row, c.DarkTheme)
			}
		}
	}
}

// S2: what only config.yaml keeps is written from memory only when it was
// changed here; else the file is right, by hand or by another terminal.
func TestOwnValuesOfTheFileStay(t *testing.T) {
	changes := map[string]func(*Config){
		"icons":        func(c *Config) { c.Icons = IconsASCII },
		"display":      func(c *Config) { c.SetProjectDisplay("b/p", "board") },
		"comment name": func(c *Config) { c.CommentsAuthor = "Ana" },
		"panel":        func(c *Config) { c.PanelProps = true },
		"notice":       func(c *Config) { c.MarkNotice("n1") },
	}
	all := func(c *Config) {
		for _, f := range changes {
			f(c)
		}
	}
	check := func(when string, c *Config) {
		t.Helper()
		want := Defaults()
		all(want)
		if c.Icons != want.Icons || c.projectDisplay() != want.projectDisplay() || c.CommentsAuthor != want.CommentsAuthor ||
			c.PanelProps != want.PanelProps || !slices.Equal(c.NoticesSeen, want.NoticesSeen) {
			t.Errorf("%s: icons %s, display %q, author %q, panel %v, notices %v", when, c.Icons, c.projectDisplay(), c.CommentsAuthor, c.PanelProps, c.NoticesSeen)
		}
	}
	t.Cleanup(func() { readFileLegacy = os.ReadFile })

	// not readable at the start
	d := cfgDir(t)
	legacy := filepath.Join(d, "config.yaml")
	first := Load()
	all(first)
	mustSave(t, first)
	readFileLegacy = func(string) ([]byte, error) { return nil, os.ErrPermission }
	c := Load()
	readFileLegacy = os.ReadFile
	c.Zen = true
	mustSave(t, c)
	check("unreadable at the start, here", c)
	check("unreadable at the start", Load())

	// two terminals, each with changes of its own
	for name, change := range changes {
		cfgDir(t)
		mustSave(t, Load())
		a, b := Load(), Load()
		for other, f := range changes {
			if other != name {
				f(b)
			}
		}
		mustSave(t, b)
		change(a)
		mustSave(t, a)
		check("two terminals, "+name, Load())
		// and back: a later change of the other one counts too
		b = Load()
		b.CommentsAuthor = "Bia"
		mustSave(t, b)
		a.Zen = true
		mustSave(t, a)
		if c := Load(); c.CommentsAuthor != "Bia" || !c.Zen {
			t.Errorf("%s: %q", name, c.CommentsAuthor)
		}
	}

	// by hand, with a pending change of this process that could not go there
	d = cfgDir(t)
	legacy = filepath.Join(d, "config.yaml")
	mustSave(t, Load())
	c = Load()
	c.PanelProps = true
	_ = os.Chmod(legacy, 0o444)
	if err := c.Save(); !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	_ = os.Chmod(legacy, 0o644)
	write(t, legacy, strings.Replace(readFile(t, legacy), "\nicons: auto", "\nicons: ascii", 1)+"notices_seen: n1\n", time.Now())
	c.Zen = true
	mustSave(t, c)
	if c = Load(); !c.PanelProps || c.Icons != IconsASCII || !c.NoticeSeen("n1") {
		t.Errorf("by hand: panel %v, icons %s, notices %v", c.PanelProps, c.Icons, c.NoticesSeen)
	}
}

// S2: the same from a file whose values are no defaults, for a Config that
// was not loaded, and when the file can only be read since.
func TestOwnValuesFollowTheFile(t *testing.T) {
	d := cfgDir(t)
	legacy := filepath.Join(d, "config.yaml")
	c := Load()
	c.CommentsAuthor = "Ana"
	mustSave(t, c)
	a, b := Load(), Load()
	b.CommentsAuthor, b.Icons = "Bia", IconsASCII
	mustSave(t, b)
	a.Zen = true
	mustSave(t, a)
	if c = Load(); c.CommentsAuthor != "Bia" {
		t.Errorf("not the default: %q", c.CommentsAuthor)
	}
	c = Defaults()
	c.Mouse = false
	mustSave(t, c)
	b = Load()
	if b.CommentsAuthor != "Bia" || b.Icons != IconsASCII || b.Mouse {
		t.Errorf("not loaded: %q, icons %s, mouse %v", b.CommentsAuthor, b.Icons, b.Mouse)
	}
	a = Load()
	b.CommentsAuthor = "Caio"
	mustSave(t, b)
	_ = os.Chmod(legacy, 0o444)
	defer os.Chmod(legacy, 0o644)
	a.ShowHidden = true
	mustSave(t, a) // nothing of its own to lose
}
