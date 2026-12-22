package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// unsaved: file holds values from config.yaml that are not on disk yet
	unsaved bool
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

// sameSettings reports whether a and b are the same file once written. The
// values in memory are not enough: config.yaml spells out every default,
// and settings.yaml leaves most of them out.
func sameSettings(a, b settings.File) bool {
	x, errA := settings.Serialize(settings.Default(), a)
	y, errB := settings.Serialize(settings.Default(), b)
	return errA == nil && errB == nil && x == y
}

// ErrUnreadable: settings.yaml is there and lumi cannot read it (another
// version, a syntax error, an I/O error). It is never written over; what
// changes here is kept in config.yaml.
var ErrUnreadable = errors.New("settings.yaml cannot be read")

// LoadError is what went wrong with the files at Load, nil when nothing
// did: ErrUnreadable, or the write that failed. The Config is usable.
func (c *Config) LoadError() error { return c.loadErr }

// readStore reads settings.yaml. Only a file that is not there counts as
// missing: any other failure is ok = false.
func readStore(path string) (f settings.File, exists, ok bool) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return settings.File{}, false, true
	}
	if err != nil {
		return settings.File{}, true, false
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

// What load does with values that belong in the other file.
type loadMode int

const (
	lookOnly    loadMode = iota // report them
	migrate                     // write them; the caller holds the lock
	cannotWrite                 // keep them for the next Save
)

func lockStore(home string) (func(), error) {
	return lockFile(filepath.Join(home, ".config", "lumi", "settings.yaml.lock"))
}

// load reads config.yaml and settings.yaml over it. pending reports that
// config.yaml has values settings.yaml lacks, or a theme line the shared
// row has replaced.
func load(home string, mode loadMode) (cfg *Config, pending bool) {
	cfg = Defaults()
	dir := filepath.Join(home, ".config", "lumi")
	path, legacyPath := filepath.Join(dir, "settings.yaml"), filepath.Join(dir, "config.yaml")
	var raw map[string]string // nil without a config.yaml
	var listed, hold, edited unsavedList
	if data, err := os.ReadFile(legacyPath); err == nil {
		raw = parseLegacy(cfg, string(data))
		there := *cfg
		there.sanitize()
		listed = readUnsaved(string(data))
		hold, edited = listed.split(raw, &there)
		for _, b := range bindings { // some have no other line there
			if v, ok := hold[b.id]; ok && v != nil {
				b.set(cfg, v)
			}
		}
	}
	existing, exists, readable := readStore(path)
	cfg.readThemeLines(raw)
	if !readable {
		// base: once it can be read again, only what changed here is
		// written, not the rows this process never saw
		cfg.sanitize()
		cfg.store = &storeState{file: emptyFile(), base: cfg.snapshot()}
		cfg.loadErr = ErrUnreadable
		return cfg, false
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
				if ci, err := os.Stat(legacyPath); err == nil {
					legacyNewer = ci.ModTime().After(si.ModTime())
				}
			}
		}
		in := legacyInput(raw)
		for _, r := range themeRows {
			// starting never adds a theme row to the shared file
			if _, has := existing.Settings[r.id]; !has || cfg.themeLines[r.id] == "" {
				delete(in, r.key)
			}
		}
		if len(listed) > 0 {
			// the other lines are old copies: a row there wins over them
			for _, row := range settings.Default().Rows {
				_, has := existing.Settings[row.ID]
				if _, byHand := edited[row.ID]; has && !byHand {
					delete(in, row.Legacy["tui"])
				}
			}
		}
		merged, _ = settings.Migrate(settings.Default(), "tui-config", in, ex, legacyNewer)
		hold.apply(&merged)
	}
	for _, b := range bindings {
		if v, ok := merged.Settings[b.id]; ok {
			b.set(cfg, v)
		}
	}
	cfg.sanitize()
	cfg.store = &storeState{file: merged, base: cfg.snapshot()}
	write := (raw != nil && !exists) || (exists && !sameSettings(existing, merged))
	stale := staleThemeKeys(raw, merged)
	if len(listed) > 0 {
		stale = append(stale, listed.lines()...) // written now
	}
	if mode == lookOnly && (write || len(stale) > 0) {
		return cfg, true
	}
	if write {
		if mode == migrate {
			cfg.loadErr = writeStore(dir, path, merged)
		}
		if mode == cannotWrite || cfg.loadErr != nil {
			cfg.keepUnsaved(existing, merged)
			return cfg, true
		}
	}
	if mode == migrate && len(stale) > 0 {
		// a line still there is tried again at the next start
		if err := dropLines(legacyPath, stale); !errors.Is(err, errChanged) {
			cfg.loadErr = err
		}
	}
	cfg.adoptThemes(merged)
	return cfg, false
}

// keepUnsaved makes what the migration could not write count as changed
// here, so that the next Save writes it instead of going back to the older
// rows on disk.
func (c *Config) keepUnsaved(existing, merged settings.File) {
	def := Defaults()
	for _, b := range bindings {
		v, ok := merged.Settings[b.id]
		old, had := existing.Settings[b.id]
		switch {
		case !ok && had && isThemeRow(b.id):
			c.actOnTheme(b.id, themeReset)
		case !ok || had && settings.Equal(v, old):
		case isThemeRow(b.id):
			c.actOnTheme(b.id, themePicked) // written by hand in config.yaml
		case had:
			c.store.base[b.id] = old
		default:
			c.store.base[b.id] = b.get(def)
		}
	}
	c.store.unsaved = true
}

var errChanged = errors.New("config.yaml changed")

// dropLines removes the lines of keys from config.yaml and nothing else.
// The file keeps its time: a newer one would win over settings.yaml.
func dropLines(path string, keys []string) error {
	path, err := filepath.EvalSymlinks(path) // dotfile managers link it
	if err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var keep []string
	for _, l := range strings.Split(string(data), "\n") {
		k, _, ok := strings.Cut(strings.TrimSpace(l), ":")
		if slices.Contains(keys, strings.TrimSpace(l)) {
			continue // a comment
		}
		if !ok || !slices.Contains(keys, strings.TrimSpace(k)) {
			keep = append(keep, l)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(strings.Join(keep, "\n"))
	if err == nil {
		err = tmp.Chmod(st.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chtimes(tmp.Name(), st.ModTime(), st.ModTime()); err != nil {
		return err
	}
	// an editor saved meanwhile: its version stays, for the next start
	if now, err := os.Stat(path); err != nil || !now.ModTime().Equal(st.ModTime()) || now.Size() != st.Size() {
		return errChanged
	}
	return os.Rename(tmp.Name(), path)
}

// renameStore is os.Rename (tests make it fail).
var renameStore = os.Rename

// storableText reports whether settings.yaml can hold s and be read back:
// YAML has no plain form for control characters, and one would make the
// whole file unreadable.
func storableText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r != '\t' && unicode.IsControl(r) || r == '\ufeff' || r == '\ufffe' || r == '\uffff' {
			return false
		}
	}
	return true
}

func storableValue(row *settings.Row, v any) bool {
	if !row.Valid(v) {
		return false
	}
	switch x := v.(type) {
	case string:
		return storableText(x)
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok && !storableText(s) {
				return false
			}
		}
	}
	return true
}

// RejectedError names the settings (registry ids) whose new value cannot
// be stored: they went back to the value before, the others were saved.
type RejectedError struct{ IDs []string }

func (e *RejectedError) Error() string {
	return "value not accepted for " + strings.Join(e.IDs, ", ")
}

// rejectUnstorable puts back every changed value the files cannot hold.
func (c *Config) rejectUnstorable() error {
	reg, def := settings.Default(), Defaults()
	var ids []string
	for _, b := range bindings {
		cur := b.get(c)
		if isThemeRow(b.id) || storableValue(reg.ByID[b.id], cur) {
			continue // PickTheme checks its own
		}
		old := b.get(def)
		if c.store != nil {
			// a config.yaml written by hand can hold a value the registry
			// does not know: unchanged here, it is nobody's mistake now
			if old = c.store.base[b.id]; settings.Equal(cur, old) {
				continue
			}
		}
		b.set(c, old)
		ids = append(ids, b.id)
	}
	if ids == nil {
		return nil
	}
	return &RejectedError{ids}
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

// saveStore merges this process's changes into settings.yaml; the caller
// holds the lock.
func (c *Config) saveStore(home string) error {
	dir := filepath.Join(home, ".config", "lumi")
	path := filepath.Join(dir, "settings.yaml")
	f, exists, readable := readStore(path)
	if !readable {
		c.themesToLines()
		return ErrUnreadable // config.yaml still gets written
	}
	if !exists {
		f = emptyFile()
	}
	reg := settings.Default()
	for _, b := range bindings {
		cur := b.get(c)
		_, present := f.Settings[b.id]
		_, earlier := c.unsaved[b.id]
		if isThemeRow(b.id) {
			continue // only by an explicit act (themes.go)
		}
		if c.store != nil && settings.Equal(cur, c.store.base[b.id]) && !earlier {
			continue // unchanged here: keep whatever is on disk (maybe from the Mac app)
		}
		if !present && settings.Equal(cur, reg.ByID[b.id].Default) {
			continue
		}
		f.Settings[b.id] = cur
	}
	if c.store != nil && c.store.unsaved {
		for k, v := range c.store.file.Legacy {
			if _, ok := f.Legacy[k]; !ok {
				f.Legacy[k] = v
			}
		}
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
	if _, err := settings.Parse(settings.Default(), out); err != nil {
		return err // never replace the file with one we cannot read back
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
	return renameStore(tmp.Name(), path)
}
