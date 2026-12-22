package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vinizap/lumi/tui-client/settings"
)

// When settings.yaml cannot be written, a change is kept in config.yaml.
// That file spells out every setting, so by its time alone it would also
// bring back old values over what the Mac app changed since. unsavedKey
// lists the keys that were changed here and are not in settings.yaml yet:
// only these win, at the next start or the next Save that works, whichever
// file is newer. A listed theme without a line is one that was reset.
const unsavedKey = "not_in_settings_yaml"

func readUnsaved(raw map[string]string) []string { return strings.Fields(raw[unsavedKey]) }

// legacyKey is the config.yaml key of a registry id, "" without one.
func legacyKey(id string) string {
	if row := settings.Default().ByID[id]; row != nil {
		return row.Legacy["tui"]
	}
	return ""
}

// unsavedKeys is what the settings.yaml that could not be written lacks:
// what an earlier Save left, and what changed here.
func (c *Config) unsavedKeys() []string {
	keys := slices.Clone(c.unsaved)
	def := Defaults()
	for _, b := range bindings {
		k := legacyKey(b.id)
		changed := c.changed(b, def)
		if isThemeRow(b.id) {
			changed = c.themeActs[b.id] != 0
		}
		if k != "" && changed && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

// changed reports whether b's value is not the one read or last saved.
func (c *Config) changed(b binding, def *Config) bool {
	if c.store != nil {
		return !settings.Equal(b.get(c), c.store.base[b.id])
	}
	return !settings.Equal(b.get(c), b.get(def))
}

// takeUnsaved adopts what config.yaml lists as unsaved, maybe by another
// lumi, so that this Save delivers it. What changed here wins.
func (c *Config) takeUnsaved(dir string) {
	data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		return
	}
	there := Defaults()
	raw := parseLegacy(there, string(data))
	c.unsaved = readUnsaved(raw)
	def := Defaults()
	for _, b := range bindings {
		k := legacyKey(b.id)
		if !slices.Contains(c.unsaved, k) {
			continue
		}
		if isThemeRow(b.id) {
			if c.themeActs[b.id] != 0 {
				continue
			}
			if v := raw[k]; storable(b.id, v) {
				*c.themeField(b.id) = v
				c.actOnTheme(b.id, themePicked)
			} else {
				*c.themeField(b.id) = *def.themeField(b.id)
				c.actOnTheme(b.id, themeReset)
			}
			continue
		}
		if !c.changed(b, def) {
			b.set(c, b.get(there))
			if c.store != nil {
				c.store.base[b.id] = b.get(c)
			}
		}
	}
}

// preferUnsaved leaves in the config.yaml values (in) only those that may
// win over existing: the unsaved keys, and what settings.yaml has no row
// for. It returns the theme rows that were reset.
func preferUnsaved(in map[string]any, existing settings.File, keys []string, raw map[string]string) (reset []string) {
	for _, row := range settings.Default().Rows {
		k := row.Legacy["tui"]
		if _, has := existing.Settings[row.ID]; k != "" && has && !slices.Contains(keys, k) {
			delete(in, k)
		}
	}
	for _, r := range themeRows {
		if slices.Contains(keys, r.key) && raw[r.key] == "" {
			reset = append(reset, r.id)
		}
	}
	return reset
}
