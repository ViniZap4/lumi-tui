package config

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/vinizap/lumi/tui-client/settings"
)

// When settings.yaml cannot be written, a change is kept in config.yaml.
// That file spells out every setting, so by its time alone it would also
// bring back old values over what the Mac app changed since. So it lists
// what was changed here and is not in settings.yaml yet, one line per
// setting with its registry id and value (JSON; null is a theme that was
// reset). At the next start or the next Save that works only these win,
// whichever file is newer.
//
// A line counts while the setting's own line in config.yaml still says the
// same: one edited by hand since then is newer than the list (mirror.go).
const unsavedPrefix = "not_in_settings_yaml."

var unsavedComment = []string{
	"# Changed while settings.yaml could not be written. lumi moves these lines",
	"# there by itself and then removes them",
}

type unsavedList map[string]any // registry id -> value, nil for a reset

// readUnsaved reads the list in the text of a config.yaml.
func readUnsaved(text string) unsavedList {
	out := unsavedList{}
	for _, l := range strings.Split(text, "\n") {
		l, ok := strings.CutPrefix(strings.TrimSpace(l), unsavedPrefix)
		id, val, colon := strings.Cut(l, ":")
		id = strings.TrimSpace(id)
		row := settings.Default().ByID[id]
		if !ok || !colon || row == nil {
			continue
		}
		var v any
		if json.Unmarshal([]byte(val), &v) != nil || v == nil && !isThemeRow(id) || v != nil && !storableValue(row, v) {
			continue
		}
		out[id] = v
	}
	return out
}

func (u unsavedList) text() string {
	if len(u) == 0 {
		return ""
	}
	var lines []string
	for id, v := range u {
		b, _ := json.Marshal(v)
		lines = append(lines, unsavedPrefix+id+": "+string(b))
	}
	slices.Sort(lines)
	return "\n" + strings.Join(append(slices.Clone(unsavedComment), lines...), "\n") + "\n"
}

// lines is what dropLines takes to remove the list.
func (u unsavedList) lines() []string {
	keys := slices.Clone(unsavedComment)
	for id := range u {
		keys = append(keys, unsavedPrefix+id)
	}
	return keys
}

// legacyKey is the config.yaml key of a registry id, "" without one.
func legacyKey(id string) string {
	if row := settings.Default().ByID[id]; row != nil {
		return row.Legacy["tui"]
	}
	return ""
}

// split tells the values of the list that still hold from those whose own
// line in config.yaml (parsed: raw and there) was edited since. A setting
// without such a line is only in the list.
func (u unsavedList) split(raw map[string]string, there *Config) (hold, edited unsavedList) {
	hold, edited = unsavedList{}, unsavedList{}
	for _, b := range bindings {
		v, ok := u[b.id]
		if !ok {
			continue
		}
		k := legacyKey(b.id)
		line, has := raw[k]
		var same bool
		switch {
		case k == "":
			same = true
		case v == nil:
			same = line == ""
		case isThemeRow(b.id):
			same = settings.Equal(v, line)
		default:
			same = has && settings.Equal(v, b.get(there))
		}
		if same {
			hold[b.id] = v
		} else {
			edited[b.id] = v
		}
	}
	return hold, edited
}

// listUnsaved is the list for the config.yaml that keeps what settings.yaml
// did not take: what changed here, and what the config.yaml there (l) has
// that is not in settings.yaml either, maybe from another lumi. c takes the
// latter over.
func (c *Config) listUnsaved(l *legacyFile) unsavedList {
	out := unsavedList{}
	def := Defaults()
	for _, b := range bindings {
		var held, line any
		var isHeld, byHand bool
		if l != nil {
			held, isHeld = l.hold[b.id]
			line, byHand = l.line(b)
			byHand = byHand && l.edited(b)
		}
		if isThemeRow(b.id) {
			switch act := c.themeActs[b.id]; {
			case act == themePicked:
				out[b.id] = *c.themeField(b.id)
			case act == themeReset:
				out[b.id] = nil
			case byHand || isHeld && held != nil:
				if !byHand {
					line = held
				}
				out[b.id] = line
				*c.themeField(b.id) = line.(string)
			case isHeld:
				out[b.id] = nil
				*c.themeField(b.id) = *def.themeField(b.id)
			}
			continue
		}
		switch {
		case c.changed(b, def):
		case isHeld:
			b.set(c, held)
		case byHand:
			b.set(c, line)
		default:
			continue
		}
		out[b.id] = b.get(c)
	}
	return out
}

// changed reports whether b's value is not the one read or last saved.
func (c *Config) changed(b binding, def *Config) bool {
	if c.store != nil {
		return !settings.Equal(b.get(c), c.store.base[b.id])
	}
	return !settings.Equal(b.get(c), b.get(def))
}

// keptUnsaved is called once config.yaml holds what settings.yaml did not
// take: from here on the file is the record, and an old act or change of
// this process does not come back over what others do next.
func (c *Config) keptUnsaved() {
	if c.store != nil {
		c.store.base = c.snapshot()
		rows := make(map[string]any, len(c.store.file.Settings))
		for id, v := range c.store.file.Settings {
			if c.themeActs[id] != themeReset {
				rows[id] = v
			}
		}
		c.store.file.Settings = rows
	}
	c.themeActs = nil
}

// apply writes the values that hold into f.
func (u unsavedList) apply(f *settings.File) {
	for id, v := range u {
		delete(f.Unknown, id)
		delete(f.Legacy, "tui/"+legacyKey(id))
		if v == nil {
			delete(f.Settings, id)
		} else {
			f.Settings[id] = v
		}
	}
}
