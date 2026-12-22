package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/vinizap/lumi/tui-client/settings"
)

// config.yaml is a copy of settings.yaml for an older lumi on this machine
// (SPEC-SETTINGS §5.2 rule 3). The files alone do not tell a value nobody
// moved to settings.yaml yet from the old copy of one that went back to its
// default there, since settings.yaml leaves defaults out. So this version
// ends the file with mirrorKey: what each line said when it was a copy
// (the values that are not the default, by config.yaml key, as JSON).
//
//   - With it, a line that still says the same is only a copy: a row that
//     settings.yaml lacks is the default. A line that differs was edited by
//     hand since, and counts.
//   - Without it the file is from an older lumi or a person: its values move
//     to settings.yaml once, and the line is added.
const mirrorKey = "mirror_of_settings_yaml"

var mirrorComment = []string{
	"# lumi reads settings.yaml, and this file is a copy of it. A value you edit",
	"# above still counts. The next line is how lumi notices, please leave it",
}

// legacyFile is a config.yaml as read.
type legacyFile struct {
	text   string
	raw    map[string]string
	there  *Config        // its lines over the defaults
	copied map[string]any // mirrorKey, nil without it
	list   unsavedList    // unsaved.go: all of it, what holds, what does not
	hold   unsavedList
	gone   unsavedList
}

// readLegacy reads config.yaml; nil without an error when there is none.
func readLegacy(path string) (*legacyFile, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseLegacyFile(string(data)), nil
}

func parseLegacyFile(text string) *legacyFile {
	l := &legacyFile{text: text, there: Defaults(), list: readUnsaved(text)}
	l.raw = parseLegacy(l.there, text)
	l.there.sanitize()
	for _, s := range strings.Split(text, "\n") {
		if s, ok := strings.CutPrefix(strings.TrimSpace(s), mirrorKey+":"); ok {
			if json.Unmarshal([]byte(s), &l.copied) != nil {
				l.copied = nil
			}
		}
	}
	l.hold, l.gone = l.list.split(l.raw, l.there)
	for _, b := range bindings {
		if v, ok := l.hold[b.id]; ok && l.differs(b) {
			delete(l.hold, b.id)
			l.gone[b.id] = v
		}
	}
	return l
}

// lineKey is the config.yaml key of a setting, "" when it has no line.
func lineKey(id string) string {
	if id == "books.explorer.show-project-folders" {
		return "show_project_folders" // not in the registry
	}
	return legacyKey(id)
}

// line is what config.yaml says for b.
func (l *legacyFile) line(b binding) (v any, ok bool) {
	raw, ok := l.raw[lineKey(b.id)]
	if !ok {
		return nil, false
	}
	if isThemeRow(b.id) {
		return raw, storable(b.id, raw)
	}
	return b.get(l.there), true
}

// lineDefault is what a line says when it is not in mirrorKey.
func lineDefault(b binding, def *Config) any {
	if isThemeRow(b.id) {
		return ""
	}
	return b.get(def)
}

// differs reports that b's line is not the copy it was.
func (l *legacyFile) differs(b binding) bool {
	v, ok := l.line(b)
	if !ok || l.copied == nil {
		return false
	}
	was, listed := l.copied[lineKey(b.id)]
	if !listed {
		if !settings.Equal(l.copied["registry"], float64(settings.Default().Version)) {
			return false // the default may have been another one
		}
		was = lineDefault(b, Defaults())
	}
	return !settings.Equal(v, was)
}

func (l *legacyFile) edited(b binding) bool {
	_, gone := l.gone[b.id]
	return gone || l.differs(b)
}

// mirrorLine is mirrorKey for the lines of text.
func mirrorLine(text string) string {
	l := parseLegacyFile(text)
	def := Defaults()
	m := map[string]any{"registry": settings.Default().Version}
	for _, b := range bindings {
		if v, ok := l.line(b); ok && !settings.Equal(v, lineDefault(b, def)) {
			m[lineKey(b.id)] = v
		}
	}
	out, _ := json.Marshal(m)
	return mirrorKey + ": " + string(out)
}

// rewriteLegacy is text without the lines drop names (keys, or whole
// comments), ending with an up to date mirrorKey. Nothing else changes.
func rewriteLegacy(text string, drop []string) string {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	var keep []string
	for _, s := range strings.Split(text, "\n") {
		t := strings.TrimSpace(s)
		k, _, ok := strings.Cut(t, ":")
		k = strings.TrimSpace(k)
		if slices.Contains(mirrorComment, t) || slices.Contains(drop, t) || ok && (k == mirrorKey || slices.Contains(drop, k)) {
			continue
		}
		keep = append(keep, s)
	}
	body := strings.TrimRight(strings.Join(keep, "\n"), "\r\n")
	if body != "" {
		body += eol + eol
	}
	return body + strings.Join(append(slices.Clone(mirrorComment), mirrorLine(body)), eol) + eol
}

// merge is what settings.yaml has to hold given this config.yaml: newer
// says that config.yaml is the later of the two. existing is not changed.
func (l *legacyFile) merge(existing settings.File, exists, newer bool) settings.File {
	if !exists {
		existing = emptyFile()
	}
	if l == nil {
		return existing
	}
	mirror := exists && l.copied != nil
	in := map[string]any{}
	if !mirror {
		in = legacyInput(l.raw)
	}
	for _, b := range bindings {
		k := legacyKey(b.id)
		v, line := l.line(b)
		_, has := existing.Settings[b.id]
		switch {
		case isThemeRow(b.id):
			// starting never adds a theme row to the shared file
			delete(in, k)
			if has && line && (!mirror && len(l.list) == 0 || l.edited(b)) {
				in[k] = v
			}
		case !mirror && len(l.list) > 0 && has && !l.edited(b):
			delete(in, k) // an old copy next to the list: the row wins
		}
	}
	var ex *settings.File
	if exists {
		ex = &existing
	}
	merged, _ := settings.Migrate(settings.Default(), "tui-config", in, ex, newer)
	for _, b := range bindings {
		row := settings.Default().ByID[b.id]
		v, line := l.line(b)
		_, has := merged.Settings[b.id]
		if !line || isThemeRow(b.id) || !storableValue(row, v) || has && !newer || !has && settings.Equal(v, row.Default) {
			continue
		}
		if mirror && l.edited(b) || !mirror && legacyKey(b.id) == "" {
			merged.Settings[b.id] = v
			delete(merged.Unknown, b.id)
		}
	}
	l.hold.apply(&merged)
	return merged
}

// newerFile reports whether a was written after b.
func newerFile(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && x.ModTime().After(y.ModTime())
}

// takeThemeLines follows the theme lines config.yaml has now: one that
// another lumi removed, because settings.yaml got the row, must not come
// back from memory after a reset on the Mac.
func (c *Config) takeThemeLines(l *legacyFile) {
	for _, b := range bindings {
		if !isThemeRow(b.id) {
			continue
		}
		line := ""
		if l != nil {
			if v, ok := l.line(b); ok {
				line = v.(string)
			}
		}
		c.setThemeLine(b.id, line)
		if c.themeActs[b.id] != 0 {
			continue
		}
		if c.store != nil {
			if _, row := c.store.file.Settings[b.id]; row {
				continue
			}
		}
		if line == "" {
			line = *Defaults().themeField(b.id)
		}
		*c.themeField(b.id) = line
	}
}
