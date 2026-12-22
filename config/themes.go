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
//     lumi uses it here and does not copy it to the shared file.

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
func storable(id, v string) bool { return v != "" && settings.Default().ByID[id].Valid(v) }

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
	if c.themeLines[id] {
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

// keepThemeLine marks a row that lives in config.yaml only.
func (c *Config) keepThemeLine(id string, keep bool) {
	if c.themeLines == nil {
		c.themeLines = map[string]bool{}
	}
	c.themeLines[id] = keep
}

// readThemeLines notes the theme lines of config.yaml (raw) and puts the
// default back where one cannot be used.
func (c *Config) readThemeLines(raw map[string]string) {
	for _, r := range themeRows {
		if v, ok := raw[r.key]; ok {
			if c.keepThemeLine(r.id, storable(r.id, v)); !c.themeLines[r.id] {
				*c.themeField(r.id) = *Defaults().themeField(r.id)
			}
		}
	}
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
			c.keepThemeLine(r.id, false)
		}
	}
}

// adoptThemes follows the shared file as just written: a row there takes
// the place of a config.yaml line, and one removed there (by the Mac app)
// is the default again.
func (c *Config) adoptThemes(f settings.File) {
	for _, r := range themeRows {
		if _, ok := f.Settings[r.id]; ok {
			c.keepThemeLine(r.id, false)
		} else if !c.themeLines[r.id] {
			*c.themeField(r.id) = *Defaults().themeField(r.id)
		}
	}
	c.themeActs = nil
}

// themesToLines sends the acts to config.yaml when the shared file could
// not be written, so that a choice is not lost.
func (c *Config) themesToLines() {
	for id, a := range c.themeActs {
		c.keepThemeLine(id, a == themePicked)
	}
}

// themeText is the theme lines of config.yaml.
func (c *Config) themeText() string {
	var b strings.Builder
	for _, r := range themeRows {
		if c.themeLines[r.id] {
			b.WriteString(r.key + ": " + *c.themeField(r.id) + "\n")
		}
	}
	if b.Len() == 0 {
		return "# dark_theme and light_theme are kept in settings.yaml\n"
	}
	return b.String()
}
