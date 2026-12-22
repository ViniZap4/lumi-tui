// tui-client/config/config.go
package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/projnav"
)

type Config struct {
	Editor     string
	EditorArgs []string

	// Theme settings
	ThemeMode  string // "dark", "light", "auto"
	DarkTheme  string
	LightTheme string
	// Background is who paints the screen: "auto" (default: the
	// terminal's own background unless the theme asks to fill it),
	// "terminal" (never fill) or "theme" (always fill with the theme's).
	Background string

	// TUI settings
	ShowLineNumbers bool
	CursorStyle     string // "block", "underline", "bar"
	PreviewLines    int
	SearchType      string // "filename" or "content"

	// Explorer (web/Apple parity)
	ShowPreview   bool // preview column (zp toggles it for the session)
	KindTones     bool // colours by kind (appearance.kind-tones)
	LinkKindIcons bool // kind icon before internal links (appearance.link-kind-icons)
	ShowLegend    bool // one-line command legend above the status line
	PaneNav       bool // Ctrl-h/j/k/l pane focus
	Mouse         bool // click / wheel / double-click
	ShowHidden    bool // dot files and folders in listings (`.`)
	// ShowProjectFolders lists Issues/Ciclos/Releases at a model 2
	// book's root (hidden by default, SPEC-PROJECTS-V2 §3.5).
	ShowProjectFolders bool
	Zen                bool // Modo zen: no legend / status line at rest

	// Notes (web/Apple parity, SPEC-PARTE2 §9)
	DefaultEditor   string   // "internal" (built-in vim) | "external" ($VISUAL/$EDITOR or Editor)
	OpenIn          string   // "reader" | "source": what Enter on a note opens
	EscapeSequences []string // insert-mode sequences acting as <Esc> ("jj", "jk")
	EscapeTimeoutMs int      // ms between the keys of a sequence
	Vimrc           bool     // apply ~/.config/lumi/vimrc (safe subset)
	Autosave        bool     // debounced save of built-in edits
	AutosaveMs      int
	ClipboardSync   bool // yank/delete also go to the system clipboard
	ReduceMotion    bool // no spring animations (also NO_MOTION / REDUCE_MOTION)
	// WebOrigins maps a server URL to its web client origin, for
	// `lumi open --web` (default: lumi-api.<host> → lumi.<host>).
	WebOrigins map[string]string
	store      *storeState         // settings.yaml bookkeeping (store.go); nil for Defaults()
	unsaved    unsavedList         // changes settings.yaml lacks (unsaved.go)
	loadErr    error               // LoadError
	copyTold   bool                // ErrCopyNotWritten was reported
	own        ownValues           // what only config.yaml keeps, as that file has it
	ownTold    ownValues           // the same as last given to Save
	themeActs  map[string]themeAct // picked or reset since the last save (themes.go)
	themeLines map[string]string   // theme rows that live in config.yaml, by id
	// BooksDir is where clone-in-place proposes new book folders
	// (`<books_dir>/<slug>`); `~` is expanded at use.
	BooksDir string
	// LinkFormat is how lumi writes links (links contract 2026-12-02):
	// "markdown" (default, `[Título](<rel/path.md>)`) or "wiki" (the
	// shortest unambiguous `[[…]]`). Ops get it as ctx.link_style.
	LinkFormat string
	// CommentsAuthor is the name comments are signed with on local books
	// (SPEC-QUADRO-VIVO §10.2, `comments.author`); empty = the OS login.
	CommentsAuthor string
	// OnLaunch is what `lumi` with no arguments opens (HOME.md, owner
	// 2026-12-03): "home" (Início, default) or "last" (the book picker /
	// last book and its last note, the older behaviour).
	OnLaunch string
	// OnBookOpen is where opening a book lands (HOME.md "Opening a BOOK",
	// owner 2026-12-03): "root" (default: the explorer at the book root),
	// "last_folder" (the explorer in the last note's folder, that note
	// selected) or "last_note" (the last note and its pane layout).
	OnBookOpen string
	// Language is the UI language (owner i18n glossary 2026-12-04):
	// "auto" (default: pt-BR when the locale starts with pt, else
	// English), "pt-BR" or "en".
	Language string
	// Icons is the explorer/row icon set (SPEC-NAVEGACAO §6): "auto"
	// (Nerd Font glyphs only when LUMI_NERD_FONT=1, else the built-in
	// glyphs), "nerd" or "ascii". Each icon takes 2 cells in every mode.
	Icons string
	// ProjectDisplay remembers the view (board | list | tree | cycle |
	// roadmap | reports) of each project on this device
	// (`project_display: book/project=board …`, SPEC-NAVEGACAO-PROJETOS
	// §2); a view preference, never in the project note.
	ProjectDisplay map[string]string
	// PanelProps: the issue panel opens with its properties grid instead
	// of the quiet line (SPEC-QUADRO-VIVO §11.1; `panel_props: grid`).
	PanelProps bool
	// NoticesSeen are the one-time transition notices this device has
	// shown (`notices_seen: pnav.v`, SPEC-NAVEGACAO-PROJETOS §8: the `v`
	// notice fires once per device).
	NoticesSeen []string
}

// Icon sets (config `icons`).
const (
	IconsAuto  = "auto"
	IconsNerd  = "nerd"
	IconsASCII = "ascii"
)

// Who paints the screen background (config `background`).
const (
	BackgroundAuto     = "auto"
	BackgroundTerminal = "terminal"
	BackgroundTheme    = "theme"
)

// What `lumi` opens with no arguments (config `on_launch`).
const (
	OnLaunchHome = "home"
	OnLaunchLast = "last"
)

// Where opening a book lands (config `on_book_open`).
const (
	OnBookOpenRoot       = "root"
	OnBookOpenLastFolder = "last_folder"
	OnBookOpenLastNote   = "last_note"
)

// UI languages (config `language`).
const (
	LanguageAuto = "auto"
	LanguagePtBR = "pt-BR"
	LanguageEn   = "en"
)

// Link formats (config `link_format`, ops ctx.link_style).
const (
	LinkFormatMarkdown = "markdown"
	LinkFormatWiki     = "wiki"
)

// VimrcPath is where the built-in editor reads the user's vimrc.
func VimrcPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "lumi", "vimrc")
}

// Defaults is the configuration with nothing set: what Load returns
// without a config.yaml, and what the settings screen resets to.
func Defaults() *Config {
	c := &Config{
		Editor:          "nvim",
		EditorArgs:      []string{},
		ThemeMode:       "dark",
		DarkTheme:       "lumi-noite", // the registry's default wins (below)
		LightTheme:      "lumi-dia",
		Background:      BackgroundAuto,
		ShowLineNumbers: false,
		CursorStyle:     "block",
		PreviewLines:    10,
		SearchType:      "filename",
		ShowPreview:     true,
		ShowLegend:      true,
		KindTones:       true,
		LinkKindIcons:   true,
		PaneNav:         true,
		Mouse:           true,
		DefaultEditor:   "internal",
		OpenIn:          "reader",
		EscapeTimeoutMs: 300,
		Vimrc:           true,
		Autosave:        true,
		AutosaveMs:      1000,
		ClipboardSync:   true,
		WebOrigins:      map[string]string{},
		BooksDir:        "~/lumi",
		LinkFormat:      LinkFormatMarkdown,
		OnLaunch:        OnLaunchHome,
		OnBookOpen:      OnBookOpenRoot,
		Language:        LanguageAuto,
		Icons:           IconsAuto,
		ProjectDisplay:  map[string]string{},
	}
	applyRegistryDefaults(c)
	return c
}

// Path is ~/.config/lumi/config.yaml ("" without a home directory).
func Path() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "lumi", "config.yaml")
}

// Load reads the settings: settings.yaml (the shared device scope,
// SPEC-SETTINGS §6) over the legacy config.yaml, migrating any config.yaml
// value the new file does not hold yet (§5.2). See store.go.
func Load() *Config {
	// UserHomeDir falls back to $HOME on Unix and the registry on
	// Windows. Older code used os.Getenv("HOME") directly, which
	// silently produced paths like "/.config/lumi/..." when the env
	// was unset: a clearer failure mode is to skip loading and
	// return the defaults.
	home, err := os.UserHomeDir()
	if err != nil {
		return Defaults()
	}
	cfg, pending := load(home, lookOnly)
	if !pending {
		return cfg
	}
	// something to migrate: once more, on what the files hold under the
	// lock, so that another process's save in between is not undone
	unlock, err := lockStore(home)
	if err != nil {
		cfg, _ = load(home, cannotWrite)
		cfg.loadErr = err
		return cfg
	}
	defer unlock()
	cfg, _ = load(home, migrate)
	return cfg
}

// parseLegacy applies config.yaml's flat `key: value` lines to cfg and
// returns the unquoted raw values by key.
func parseLegacy(cfg *Config, data string) map[string]string {
	raw := map[string]string{}
	// Simple YAML parsing
	lines := strings.Split(data, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := unquoteValue(parts[1])
		if !storableText(value) {
			continue // no setting takes it, and settings.yaml could not hold it
		}
		raw[key] = value

		switch key {
		case "editor":
			editorParts := strings.Fields(value)
			if len(editorParts) > 0 {
				cfg.Editor = editorParts[0]
				if len(editorParts) > 1 {
					cfg.EditorArgs = editorParts[1:]
				}
			}
		case "theme_mode":
			if value == "dark" || value == "light" || value == "auto" {
				cfg.ThemeMode = value
			}
		case "dark_theme":
			cfg.DarkTheme = value
		case "light_theme":
			cfg.LightTheme = value
		// Legacy: map old "theme" field to theme_mode
		case "theme":
			if value == "dark" || value == "light" || value == "auto" {
				cfg.ThemeMode = value
				if _, ok := raw["theme_mode"]; !ok {
					raw["theme_mode"] = value
				}
			}
		case "show_line_numbers":
			cfg.ShowLineNumbers = value == "true"
		case "cursor_style":
			cfg.CursorStyle = value
		case "preview_lines":
			if value == "5" || value == "10" || value == "15" || value == "20" {
				cfg.PreviewLines = parseInt(value)
			}
		case "default_search_type":
			if value == "filename" || value == "content" {
				cfg.SearchType = value
			}
		case "show_preview":
			cfg.ShowPreview = value != "false"
		case "show_legend":
			cfg.ShowLegend = value != "false"
		case "pane_nav":
			cfg.PaneNav = value != "false"
		case "mouse":
			cfg.Mouse = value != "false"
		case "show_hidden":
			cfg.ShowHidden = value == "true"
		case "show_project_folders":
			cfg.ShowProjectFolders = value == "true"
		case "zen":
			cfg.Zen = value == "true"
		case "default_editor":
			if value == "internal" || value == "external" {
				cfg.DefaultEditor = value
			}
		case "open_in":
			if value == "reader" || value == "source" {
				cfg.OpenIn = value
			}
		case "escape_sequences":
			cfg.EscapeSequences = nil
			for _, s := range strings.Split(value, ",") {
				s = strings.TrimSpace(s)
				if r := []rune(s); len(r) >= 2 && len(r) <= 4 && !strings.ContainsAny(s, " <") && len(cfg.EscapeSequences) < 8 {
					cfg.EscapeSequences = append(cfg.EscapeSequences, s)
				}
			}
		case "escape_timeout_ms":
			if n, err := strconv.Atoi(value); err == nil && n >= 100 && n <= 1000 {
				cfg.EscapeTimeoutMs = n
			}
		case "vimrc":
			cfg.Vimrc = value != "false"
		case "autosave":
			cfg.Autosave = value != "false"
		case "autosave_ms":
			if n, err := strconv.Atoi(value); err == nil && n >= 200 && n <= 10000 {
				cfg.AutosaveMs = n
			}
		case "clipboard_sync":
			cfg.ClipboardSync = value != "false"
		case "reduce_motion":
			cfg.ReduceMotion = value == "true"
		case "background":
			if value == BackgroundAuto || value == BackgroundTerminal || value == BackgroundTheme {
				cfg.Background = value
			}
		case "books_dir":
			if value != "" {
				cfg.BooksDir = value
			}
		case "comments.author", "comments_author":
			cfg.CommentsAuthor = strings.Trim(value, `"'`)
		case "link_format":
			if value == LinkFormatMarkdown || value == LinkFormatWiki {
				cfg.LinkFormat = value
			}
		case "on_launch":
			if value == OnLaunchHome || value == OnLaunchLast {
				cfg.OnLaunch = value
			}
		case "on_book_open":
			switch value {
			case OnBookOpenRoot, OnBookOpenLastFolder, OnBookOpenLastNote:
				cfg.OnBookOpen = value
			}
		case "language":
			switch strings.ToLower(value) {
			case "auto":
				cfg.Language = LanguageAuto
			case "pt-br", "pt_br", "pt":
				cfg.Language = LanguagePtBR
			case "en", "en-us", "en_us":
				cfg.Language = LanguageEn
			}
		case "web_origins":
			cfg.addWebOrigins(value)
		case "icons":
			switch strings.ToLower(value) {
			case IconsAuto, IconsNerd, IconsASCII:
				cfg.Icons = strings.ToLower(value)
			}
		case "project_display":
			cfg.ProjectDisplay = parseProjectDisplay(value)
		case "panel_props":
			cfg.PanelProps = value == "grid"
		case "notices_seen":
			cfg.NoticesSeen = strings.Fields(value)
		}
	}
	return raw
}

// betweenFiles lets a test look between the two writes of Save.
var betweenFiles = func() {}

// Save writes the config back to ~/.config/lumi/config.yaml.
func (c *Config) Save() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate home dir: %w", err)
	}
	configDir := filepath.Join(home, ".config", "lumi")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return err
	}
	// A value neither file can hold is put back and reported, after the
	// others are saved.
	rejected := c.rejectUnstorable()
	// One lock for both files: config.yaml, written last, is the newer one
	// and would win at the next start over a change made in between.
	unlock, lockErr := lockStore(home)
	if lockErr == nil {
		defer unlock()
	}
	before := *c // what the person did here, for each try
	var saveErr error
	for range 5 { // an editor saved config.yaml meanwhile: with its text again
		*c = before
		c.themeLines = maps.Clone(before.themeLines)
		if saveErr = c.save(home, lockErr); !errors.Is(saveErr, errChanged) {
			break
		}
	}
	c.ownTold = c.ownNow()
	if errors.Is(saveErr, ErrCopyNotWritten) { // the change itself is stored
		if c.copyTold || rejected != nil {
			return rejected
		}
		c.copyTold = true
	}
	if saveErr != nil {
		return saveErr
	}
	return rejected
}

// save writes settings.yaml first (the new store), then config.yaml: dual
// write for one release so an older lumi on this machine keeps working
// (SPEC-SETTINGS §5.2 rule 3).
func (c *Config) save(home string, storeErr error) error {
	path := filepath.Join(home, ".config", "lumi", "config.yaml")
	l, readErr := readLegacy(path)
	if readErr == nil {
		c.takeThemeLines(l)
		c.takeOwn(l)
	}
	resetFails := false // a theme line that stays undoes the reset
	for _, r := range themeRows {
		resetFails = resetFails || c.themeActs[r.id] == themeReset && c.themeLines[r.id] != ""
	}
	if storeErr == nil {
		storeErr = c.saveStore(home, l)
	}
	if readErr != nil {
		return readErr // never written over what could not be read
	}
	c.unsaved = nil
	if storeErr != nil {
		c.unsaved = c.listUnsaved(l)
		c.themesToLines()
	}
	// a file from an older lumi whose values did not reach settings.yaml
	// still has to be moved there: it is not a copy yet
	mirror := storeErr == nil || l == nil || l.copied != nil
	betweenFiles()
	if err := c.saveLegacy(path, l, mirror); err != nil {
		switch {
		case storeErr != nil || errors.Is(err, errChanged) || resetFails:
			return err
		case c.ownNow() != c.own && c.ownNow() != c.ownTold: // told once
			return err
		case l.stale(c.store.file):
			return fmt.Errorf("%w: %w", ErrCopyNotWritten, err)
		}
		return nil // settings.yaml has the change, and the old copy is harmless
	}
	c.own = c.ownNow()
	if storeErr != nil {
		c.keptUnsaved()
	}
	return storeErr
}

// ownValues is what only config.yaml keeps, as text.
type ownValues [5]string

func (c *Config) ownNow() ownValues {
	return ownValues{orDefault(c.Icons, IconsAuto), c.projectDisplay(), c.CommentsAuthor,
		strconv.FormatBool(c.PanelProps), strings.Join(c.NoticesSeen, " ")}
}

// takeOwn follows config.yaml (l) in what only it keeps, for each value
// that was not changed here since it was read. c.own is then what l says.
func (c *Config) takeOwn(l *legacyFile) {
	if l == nil {
		return
	}
	base, now := c.own, c.ownNow()
	if base == (ownValues{}) { // not from Load
		base = Defaults().ownNow()
	}
	for i, take := range [...]func(){
		func() { c.Icons = l.there.Icons },
		func() { c.ProjectDisplay = l.there.ProjectDisplay },
		func() { c.CommentsAuthor = l.there.CommentsAuthor },
		func() { c.PanelProps = l.there.PanelProps },
		func() { c.NoticesSeen = l.there.NoticesSeen },
	} {
		if now[i] == base[i] {
			take()
		}
	}
	c.own = l.there.ownNow()
}

// saveLegacy writes config.yaml over l, what was read there. One that is
// no copy yet (not mirror) keeps its time: its old values must not win
// over newer rows of settings.yaml.
func (c *Config) saveLegacy(path string, l *legacyFile, mirror bool) error {
	editorCmd := c.Editor
	if len(c.EditorArgs) > 0 {
		editorCmd += " " + strings.Join(c.EditorArgs, " ")
	}

	b := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	showLn := b(c.ShowLineNumbers)

	content := fmt.Sprintf(`# Lumi Configuration

# Editor command with args
editor: %s

# Theme
theme_mode: %s
%s# Screen background: auto (the terminal's own, unless the theme fills
# it), terminal or theme
background: %s

# TUI Settings
show_line_numbers: %s
cursor_style: %s
preview_lines: %d
default_search_type: %s

# Explorer
show_preview: %s
show_legend: %s
pane_nav: %s
mouse: %s
show_hidden: %s
zen: %s

# Notes and the built-in editor
default_editor: %s
open_in: %s
escape_sequences: %s
escape_timeout_ms: %d
vimrc: %s
autosave: %s
autosave_ms: %d
clipboard_sync: %s
reduce_motion: %s
web_origins: %s

# Books: where clone-in-place proposes new book folders
books_dir: %s

# Links lumi writes: markdown (explicit path, recommended) or wiki (Obsidian style)
link_format: %s

# What lumi opens with no arguments: home (Início) or last (the last book and note)
on_launch: %s

# Opening a book: root (explorer at the book root), last_folder (explorer
# in the last note's folder) or last_note (the last note and its layout)
on_book_open: %s

# Interface language: auto (pt-BR when the system locale is pt, else English), pt-BR or en
language: %s

# Icons: auto (Nerd Font glyphs only with LUMI_NERD_FONT=1), nerd or ascii
icons: %s

# The Issues display each project opens in: list, board or tree
project_display: %s
`, editorCmd, c.ThemeMode, c.themeText(), orDefault(c.Background, BackgroundAuto), showLn, c.CursorStyle, c.PreviewLines, c.SearchType,
		b(c.ShowPreview), b(c.ShowLegend), b(c.PaneNav), b(c.Mouse), b(c.ShowHidden), b(c.Zen),
		orDefault(c.DefaultEditor, "internal"), orDefault(c.OpenIn, "reader"), strings.Join(c.EscapeSequences, ","),
		c.EscapeTimeoutMs, b(c.Vimrc), b(c.Autosave), c.AutosaveMs, b(c.ClipboardSync), b(c.ReduceMotion), c.webOrigins(),
		orDefault(c.BooksDir, "~/lumi"), orDefault(c.LinkFormat, LinkFormatMarkdown), orDefault(c.OnLaunch, OnLaunchHome), orDefault(c.OnBookOpen, OnBookOpenRoot), orDefault(c.Language, LanguageAuto), orDefault(c.Icons, IconsAuto), c.projectDisplay())

	if c.ShowProjectFolders {
		content += "\n# List Issues, Ciclos and Releases at a model 2 book's root\nshow_project_folders: true\n"
	}
	if c.PanelProps {
		content += "\n# The issue panel opens with its properties grid (else the line)\npanel_props: grid\n"
	}
	if len(c.NoticesSeen) > 0 {
		content += "\n# One-time notices already shown on this device\nnotices_seen: " + strings.Join(c.NoticesSeen, " ") + "\n"
	}
	if c.CommentsAuthor != "" {
		content += "\n# The name comments are signed with on local books (empty = the login name)\ncomments.author: " + c.CommentsAuthor + "\n"
	}
	content += c.unsaved.text()
	if mirror {
		content = rewriteLegacy(content, nil)
	}
	if l == nil {
		return createLegacy(path, content)
	}
	return replaceLegacy(path, l.text, content, !mirror)
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// validWebOrigins reports whether addWebOrigins takes all of value.
func validWebOrigins(value string) bool {
	for _, pair := range strings.Fields(value) {
		c := Config{WebOrigins: map[string]string{}}
		if c.addWebOrigins(pair); len(c.WebOrigins) == 0 {
			return false
		}
	}
	return true
}

func (c *Config) addWebOrigins(value string) {
	for _, pair := range strings.Fields(value) {
		if k, v, ok := strings.Cut(pair, "="); ok && strings.HasPrefix(v, "http") {
			c.WebOrigins[strings.TrimRight(k, "/")] = strings.TrimRight(v, "/")
		}
	}
}

// projectDisplay is project_display as "key=display …" (sorted); keys
// are "<book>/<project>" with spaces turned into "%20".
func (c *Config) projectDisplay() string {
	keys := make([]string, 0, len(c.ProjectDisplay))
	for k := range c.ProjectDisplay {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, strings.ReplaceAll(k, " ", "%20")+"="+c.ProjectDisplay[k])
	}
	return strings.Join(parts, " ")
}

func parseProjectDisplay(v string) map[string]string {
	out := map[string]string{}
	for _, f := range strings.Fields(v) {
		k, d, ok := strings.Cut(f, "=")
		// the six view ids (SPEC-NAVEGACAO-PROJETOS §2; stored values
		// list|board|tree|roadmap keep their meaning)
		if ok && projnav.Digit(projnav.View(d)) > 0 {
			out[strings.ReplaceAll(k, "%20", " ")] = d
		}
	}
	return out
}

// NoticeSeen: the one-time notice id was shown on this device.
func (c *Config) NoticeSeen(id string) bool {
	for _, s := range c.NoticesSeen {
		if s == id {
			return true
		}
	}
	return false
}

// MarkNotice remembers that the one-time notice id was shown.
func (c *Config) MarkNotice(id string) {
	if !c.NoticeSeen(id) {
		c.NoticesSeen = append(c.NoticesSeen, id)
	}
}

// ProjectDisplayFor is the remembered Issues display of key ("" none).
func (c *Config) ProjectDisplayFor(key string) string { return c.ProjectDisplay[key] }

// SetProjectDisplay remembers key's Issues display on this device.
func (c *Config) SetProjectDisplay(key, display string) {
	if c.ProjectDisplay == nil {
		c.ProjectDisplay = map[string]string{}
	}
	c.ProjectDisplay[key] = display
}

func (c *Config) webOrigins() string {
	keys := make([]string, 0, len(c.WebOrigins))
	for k := range c.WebOrigins {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+c.WebOrigins[k])
	}
	return strings.Join(parts, " ")
}

func parseInt(s string) int {
	switch s {
	case "5":
		return 5
	case "10":
		return 10
	case "15":
		return 15
	case "20":
		return 20
	default:
		return 10
	}
}

// WebOriginsText is the web_origins setting as "server=origin ..." text
// (the settings screen edits it as one string).
func (c *Config) WebOriginsText() string { return c.webOrigins() }

// SetWebOriginsText replaces the web origins with a "server=origin ..."
// text; entries that are not http(s) origins are dropped.
func (c *Config) SetWebOriginsText(s string) {
	c.WebOrigins = map[string]string{}
	c.addWebOrigins(s)
}
