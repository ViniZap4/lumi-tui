package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/vinizap/lumi/tui-client/settings"
)

// The TUI's view of the shared settings model (docs/SPEC-SETTINGS.md S1):
// Config keeps its typed fields, and `bindings` maps each one to a
// registry id. Defaults, ranges, enums and legacy spellings come from the
// registry (settings/registry.yaml); nothing here defines its own.

// SettingsPath is ~/.config/lumi/settings.yaml ("" without a home dir).
func SettingsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "lumi", "settings.yaml")
}

type binding struct {
	id  string
	get func(*Config) any // a normalised value (bool, float64, string, []any)
	set func(*Config, any)
}

func bs(id string, p func(*Config) *string) binding {
	return binding{id, func(c *Config) any { return *p(c) }, func(c *Config, v any) {
		if s, ok := v.(string); ok {
			*p(c) = s
		}
	}}
}

func bb(id string, p func(*Config) *bool) binding {
	return binding{id, func(c *Config) any { return *p(c) }, func(c *Config, v any) {
		if b, ok := v.(bool); ok {
			*p(c) = b
		}
	}}
}

func bi(id string, p func(*Config) *int) binding {
	return binding{id, func(c *Config) any { return float64(*p(c)) }, func(c *Config, v any) {
		if f, ok := v.(float64); ok {
			*p(c) = int(f)
		}
	}}
}

// emptyIs maps the TUI's own fallback to the registry's "" default.
func emptyIs(id string, p func(*Config) *string, fallback string) binding {
	return binding{id, func(c *Config) any {
		if s := *p(c); s != fallback {
			return s
		}
		return ""
	}, func(c *Config, v any) {
		if s, ok := v.(string); ok {
			if s == "" {
				s = fallback
			}
			*p(c) = s
		}
	}}
}

var bindings = []binding{
	bs("appearance.background", func(c *Config) *string { return &c.Background }),
	bb("appearance.reduce-motion", func(c *Config) *bool { return &c.ReduceMotion }),
	bs("appearance.theme-dark", func(c *Config) *string { return &c.DarkTheme }),
	bs("appearance.theme-light", func(c *Config) *string { return &c.LightTheme }),
	bs("appearance.theme-mode", func(c *Config) *string { return &c.ThemeMode }),
	bb("appearance.zen", func(c *Config) *bool { return &c.Zen }),
	bi("books.explorer.preview-lines", func(c *Config) *int { return &c.PreviewLines }),
	bs("books.explorer.search-type", func(c *Config) *string { return &c.SearchType }),
	bb("books.explorer.show-hidden", func(c *Config) *bool { return &c.ShowHidden }),
	bb("books.explorer.show-project-folders", func(c *Config) *bool { return &c.ShowProjectFolders }),
	bb("books.explorer.show-preview", func(c *Config) *bool { return &c.ShowPreview }),
	bs("books.link-format", func(c *Config) *string { return &c.LinkFormat }),
	bi("editor.autosave-ms", func(c *Config) *int { return &c.AutosaveMs }),
	bb("editor.autosave", func(c *Config) *bool { return &c.Autosave }),
	bb("editor.clipboard-sync", func(c *Config) *bool { return &c.ClipboardSync }),
	emptyIs("editor.cursor-style", func(c *Config) *string { return &c.CursorStyle }, "block"),
	{"editor.escape-sequences", func(c *Config) any {
		l := make([]any, len(c.EscapeSequences))
		for i, s := range c.EscapeSequences {
			l[i] = s
		}
		return l
	}, func(c *Config, v any) {
		if l, ok := v.([]any); ok {
			c.EscapeSequences = nil
			for _, e := range l {
				if s, ok := e.(string); ok {
					c.EscapeSequences = append(c.EscapeSequences, s)
				}
			}
		}
	}},
	bi("editor.escape-timeout", func(c *Config) *int { return &c.EscapeTimeoutMs }),
	{"editor.external-command", func(c *Config) any {
		if c.Editor == "nvim" && len(c.EditorArgs) == 0 {
			return ""
		}
		return strings.TrimSpace(c.Editor + " " + strings.Join(c.EditorArgs, " "))
	}, func(c *Config, v any) {
		if s, ok := v.(string); ok {
			f := strings.Fields(s)
			if len(f) == 0 {
				f = []string{"nvim"}
			}
			c.Editor, c.EditorArgs = f[0], append([]string{}, f[1:]...)
		}
	}},
	bb("editor.line-numbers", func(c *Config) *bool { return &c.ShowLineNumbers }),
	{"editor.vim", func(c *Config) any { return c.DefaultEditor != "external" }, func(c *Config, v any) {
		if b, ok := v.(bool); ok {
			c.DefaultEditor = map[bool]string{true: "internal", false: "external"}[b]
		}
	}},
	bb("editor.vimrc-enabled", func(c *Config) *bool { return &c.Vimrc }),
	emptyIs("general.books-dir", func(c *Config) *string { return &c.BooksDir }, "~/lumi"),
	bs("general.language", func(c *Config) *string { return &c.Language }),
	bb("general.mouse", func(c *Config) *bool { return &c.Mouse }),
	{"general.on-book-open", func(c *Config) any { return strings.ReplaceAll(c.OnBookOpen, "_", "-") }, func(c *Config, v any) {
		if s, ok := v.(string); ok {
			c.OnBookOpen = strings.ReplaceAll(s, "-", "_")
		}
	}},
	bs("general.on-launch", func(c *Config) *string { return &c.OnLaunch }),
	bs("general.open-in", func(c *Config) *string { return &c.OpenIn }),
	{"general.web-origins", func(c *Config) any { return c.webOrigins() }, func(c *Config, v any) {
		if s, ok := v.(string); ok {
			c.WebOrigins = map[string]string{}
			c.addWebOrigins(s)
		}
	}},
	bb("appearance.kind-tones", func(c *Config) *bool { return &c.KindTones }),
	bb("appearance.link-kind-icons", func(c *Config) *bool { return &c.LinkKindIcons }),
	bb("keyboard.legend", func(c *Config) *bool { return &c.ShowLegend }),
	bb("keyboard.pane-nav", func(c *Config) *bool { return &c.PaneNav }),
}

// applyRegistryDefaults makes the registry's defaults the TUI's (§3.2: a
// client must not define its own). Empty registry defaults keep the TUI's
// own fallback (nvim, block, ~/lumi).
func applyRegistryDefaults(c *Config) {
	reg := settings.Default()
	for _, b := range bindings {
		row := reg.ByID[b.id]
		if row == nil {
			continue
		}
		if s, ok := row.Default.(string); ok && s == "" {
			continue
		}
		if l, ok := row.Default.([]any); ok && len(l) == 0 {
			continue
		}
		b.set(c, row.Default)
	}
}

// storeState is what Load remembers: the file as read (so unknown and
// legacy entries survive a rewrite) and each binding's loaded value (so
// Save writes only what this process changed).
type storeState struct {
	file settings.File
	base map[string]any
}

func (c *Config) snapshot() map[string]any {
	m := make(map[string]any, len(bindings))
	for _, b := range bindings {
		m[b.id] = b.get(c)
	}
	return m
}

// legacyValue decodes one config.yaml value by its registry row's type.
// Anything that does not fit stays a string, so validation rejects it and
// the value is kept under `legacy:` rather than lost.
func legacyValue(row *settings.Row, raw string) any {
	switch row.Type {
	case "bool":
		switch raw {
		case "true":
			return true
		case "false":
			return false
		}
	case "int", "float":
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			return f
		}
	case "enum":
		if vs, _ := row.Values.([]any); len(vs) > 0 {
			if _, numeric := vs[0].(float64); numeric {
				if f, err := strconv.ParseFloat(raw, 64); err == nil {
					return f
				}
			}
		}
	case "list":
		l := []any{}
		for _, s := range strings.Split(raw, ",") {
			if s = strings.TrimSpace(s); s != "" {
				l = append(l, s)
			}
		}
		return l
	}
	return raw
}

// legacyInput is the decoded config.yaml for settings.Migrate: only keys
// with a registry row (credentials-safe), typed by the row.
func legacyInput(raw map[string]string) map[string]any {
	reg := settings.Default()
	byKey := map[string]*settings.Row{}
	for _, row := range reg.Rows {
		if k, ok := row.Legacy["tui"]; ok {
			byKey[k] = row
		}
	}
	out := map[string]any{}
	for k, v := range raw {
		row := byKey[k]
		if row == nil {
			continue
		}
		out[k] = legacyValue(row, v)
	}
	return out
}

func sameSettings(a, b settings.File) bool {
	return reflect.DeepEqual(a.Settings, b.Settings) && reflect.DeepEqual(a.Unknown, b.Unknown) && reflect.DeepEqual(a.Legacy, b.Legacy)
}

func readStore(path string) (f settings.File, exists, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return settings.File{}, false, true
	}
	f, err = settings.Parse(settings.Default(), string(data))
	if err != nil {
		return settings.File{}, true, false // unreadable: leave it untouched
	}
	return f, true, true
}

func emptyFile() settings.File {
	return settings.File{Registry: 1, Settings: map[string]any{}, Unknown: map[string]any{}, Legacy: map[string]any{}}
}

// loadStore overlays settings.yaml on cfg, migrating config.yaml values
// (raw; nil when the file is absent) the new file lacks, and persists the
// migration best-effort.
func loadStore(cfg *Config, home string, raw map[string]string) {
	dir := filepath.Join(home, ".config", "lumi")
	path := filepath.Join(dir, "settings.yaml")
	existing, exists, readable := readStore(path)
	cfg.readThemeLines(raw)
	if !readable {
		cfg.store = nil // never write over a file we cannot parse
		return
	}
	merged := existing
	if !exists {
		merged = emptyFile()
	}
	if raw != nil {
		var ex *settings.File
		if exists {
			ex = &existing
		}
		legacyNewer := false
		if exists {
			if si, err := os.Stat(path); err == nil {
				if ci, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil {
					legacyNewer = ci.ModTime().After(si.ModTime())
				}
			}
		}
		in := legacyInput(raw)
		for _, r := range themeRows {
			// starting never adds a theme row to the shared file
			if _, has := existing.Settings[r.id]; !has || !cfg.themeLines[r.id] {
				delete(in, r.key)
			}
		}
		merged, _ = settings.Migrate(settings.Default(), "tui-config", in, ex, legacyNewer)
	}
	for _, b := range bindings {
		if v, ok := merged.Settings[b.id]; ok {
			b.set(cfg, v)
		}
	}
	cfg.adoptThemes(merged)
	cfg.sanitize()
	cfg.store = &storeState{file: merged, base: cfg.snapshot()}
	if (raw != nil && !exists) || (exists && !sameSettings(existing, merged)) {
		_ = writeStore(dir, path, merged)
	}
}

// sanitize re-applies the limits the hand parser always enforced.
func (c *Config) sanitize() {
	var keep []string
	for _, s := range c.EscapeSequences {
		if r := []rune(s); len(r) >= 2 && len(r) <= 4 && !strings.ContainsAny(s, " <") && len(keep) < 8 {
			keep = append(keep, s)
		}
	}
	c.EscapeSequences = keep
	switch c.PreviewLines {
	case 5, 10, 15, 20:
	default:
		c.PreviewLines = 10
	}
}

// saveStore merges this process's changes into settings.yaml under a lock.
func (c *Config) saveStore(home string) error {
	dir := filepath.Join(home, ".config", "lumi")
	path := filepath.Join(dir, "settings.yaml")
	unlock, err := lockFile(path + ".lock")
	if err != nil {
		c.themesToLines()
		return err
	}
	defer unlock()
	f, exists, readable := readStore(path)
	if !readable {
		c.themesToLines()
		return nil // keep the unreadable file; config.yaml still gets written
	}
	if !exists {
		f = emptyFile()
	}
	reg := settings.Default()
	for _, b := range bindings {
		cur := b.get(c)
		_, present := f.Settings[b.id]
		if isThemeRow(b.id) {
			continue // only by an explicit act (themes.go)
		}
		if c.store != nil && settings.Equal(cur, c.store.base[b.id]) {
			continue // unchanged here: keep whatever is on disk (maybe from the Mac app)
		}
		if !present && settings.Equal(cur, reg.ByID[b.id].Default) {
			continue
		}
		if !reg.ByID[b.id].Valid(cur) {
			// the file cannot hold it, and one bad value must not stop
			// the others from being saved
			if c.store != nil {
				b.set(c, c.store.base[b.id])
			}
			continue
		}
		f.Settings[b.id] = cur
	}
	c.saveThemes(&f)
	if err := writeStore(dir, path, f); err != nil {
		c.themesToLines()
		return err
	}
	// adopt what is on disk (another client's edits to ids we did not
	// change), so the config.yaml dual write below mirrors settings.yaml
	for _, b := range bindings {
		if v, ok := f.Settings[b.id]; ok {
			b.set(c, v)
		}
	}
	c.adoptThemes(f)
	c.store = &storeState{file: f, base: c.snapshot()}
	return nil
}

func writeStore(dir, path string, f settings.File) error {
	out, err := settings.Serialize(settings.Default(), f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
