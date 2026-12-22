package config

import (
	"errors"
	"strings"

	"github.com/vinizap/lumi/tui-client/settings"
)

// The two theme rows are written only by an explicit act on them
// (docs/SPEC-THEMES.md §8.0): settings.yaml is shared with the Mac app, so
// a default saved there as a side effect would become a choice for both.
//
//   - settings.yaml gets a row when the person picks a theme, also when it
//     is the default, and loses it when they reset it. No other save, and
//     no start, adds or removes one.
//   - config.yaml never gains a theme line of its own. A line already there
//     counts as a choice and stays while settings.yaml has no row for it;
//     lumi uses it here and does not copy it to the shared file. Once
//     settings.yaml has a row, the line is removed.

// ErrThemeID: the theme's id cannot be stored.
var ErrThemeID = errors.New("the theme id cannot be stored")

type themeAct int

const (
	themePicked themeAct = iota + 1
	themeReset
)

// themeRows is the registry id and the config.yaml key of each row.
var themeRows = []struct{ id, key string }{
	{"appearance.theme-dark", "dark_theme"},
	{"appearance.theme-light", "light_theme"},
}

func isThemeRow(id string) bool { return id == themeRows[0].id || id == themeRows[1].id }

func themeRow(dark bool) string {
	if dark {
		return themeRows[0].id
	}
	return themeRows[1].id
}

func (c *Config) themeField(id string) *string {
	if id == themeRows[0].id {
		return &c.DarkTheme
	}
	return &c.LightTheme
}

// storable reports whether settings.yaml can hold a theme id.
func storable(id, v string) bool { return v != "" && storableValue(settings.Default().ByID[id], v) }

// PickTheme is the person choosing a theme for the dark or light setting;
// the next Save writes it. The setting is unchanged on an error.
func (c *Config) PickTheme(dark bool, theme string) error {
	id := themeRow(dark)
	if !storable(id, theme) {
		return ErrThemeID
	}
	*c.themeField(id) = theme
	c.actOnTheme(id, themePicked)
	return nil
}

// ResetTheme is the person going back to having no choice: the next Save
// removes the row from both files.
func (c *Config) ResetTheme(dark bool) {
	id := themeRow(dark)
	*c.themeField(id) = *Defaults().themeField(id)
	c.actOnTheme(id, themeReset)
}

// ThemeChosen reports whether the person's files hold a theme for the
// setting (else it follows the default).
func (c *Config) ThemeChosen(dark bool) bool {
	id := themeRow(dark)
	if a := c.themeActs[id]; a != 0 {
		return a == themePicked
	}
	if c.themeLines[id] != "" {
		return true
	}
	if c.store == nil {
		return false
	}
	_, ok := c.store.file.Settings[id]
	return ok
}

func (c *Config) actOnTheme(id string, a themeAct) {
	if c.themeActs == nil {
		c.themeActs = map[string]themeAct{}
	}
	c.themeActs[id] = a
}

func (c *Config) setThemeLine(id, theme string) {
	if c.themeLines == nil {
		c.themeLines = map[string]string{}
	}
	c.themeLines[id] = theme
}

// readThemeLines notes the theme lines of config.yaml (raw) and puts the
// default back where one cannot be used.
func (c *Config) readThemeLines(raw map[string]string) {
	for _, r := range themeRows {
		if v, ok := raw[r.key]; ok {
			if storable(r.id, v) {
				c.setThemeLine(r.id, v)
			} else {
				*c.themeField(r.id) = *Defaults().themeField(r.id)
			}
		}
	}
}

// staleThemeKeys is the theme lines of config.yaml whose row f has. Left
// there, one would come back as a choice after a reset on the Mac.
func staleThemeKeys(raw map[string]string, f settings.File) (keys []string) {
	for _, r := range themeRows {
		_, line := raw[r.key]
		if _, row := f.Settings[r.id]; line && row {
			keys = append(keys, r.key)
		}
	}
	return keys
}

// saveThemes applies the acts to the shared file; without one a row stays
// as it is on disk, present or absent.
func (c *Config) saveThemes(f *settings.File) {
	for _, r := range themeRows {
		switch c.themeActs[r.id] {
		case themePicked:
			f.Settings[r.id] = *c.themeField(r.id)
		case themeReset:
			delete(f.Settings, r.id)
			delete(f.Unknown, r.id)
		}
	}
}

// adoptThemes follows the shared file f once it is on disk: a row there
// takes the place of a config.yaml line, and one removed there (by the Mac
// app) is the default again. Before that the lines stay, being the only
// record of a choice.
func (c *Config) adoptThemes(f settings.File) {
	for _, r := range themeRows {
		_, row := f.Settings[r.id]
		if row || c.themeActs[r.id] == themeReset {
			c.setThemeLine(r.id, "")
		}
		if !row && c.themeLines[r.id] == "" {
			*c.themeField(r.id) = *Defaults().themeField(r.id)
		}
	}
	c.themeActs = nil
}

// themesToLines puts the acts in config.yaml when the shared file could
// not be written: a pick is a line, a reset is none, and the list of what
// is unsaved (unsaved.go) tells the next start and Save about both.
func (c *Config) themesToLines() {
	for id, a := range c.themeActs {
		if a == themePicked {
			c.setThemeLine(id, *c.themeField(id))
		} else {
			c.setThemeLine(id, "")
		}
	}
}

// themeText is the theme lines of config.yaml.
func (c *Config) themeText() string {
	var b strings.Builder
	for _, r := range themeRows {
		if v := c.themeLines[r.id]; v != "" {
			b.WriteString(r.key + ": " + v + "\n")
		}
	}
	if b.Len() == 0 {
		return "# dark_theme and light_theme are kept in settings.yaml\n"
	}
	return b.String()
}
