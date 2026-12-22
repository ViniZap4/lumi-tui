package ui

// The theme rows of the settings, the `:tema` scope of the command bar and
// live reload (docs/SPEC-THEMES.md §8). The themes themselves, built-in
// and by file, are package theme's.

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/settings"
	"github.com/vinizap/lumi/tui-client/theme"
)

// themeOptions is the ids and names a theme row steps through, in list
// order. The value in use is always one of them, even when its theme is
// gone or is of the other appearance; def is named so that the row can
// show its default.
func themeOptions(dark bool, cur, def string) ([]string, map[string]string) {
	var ids []string
	labels := map[string]string{}
	for _, in := range theme.List() {
		if in.Dark == dark {
			ids = append(ids, in.ID)
			labels[in.ID] = in.Name
		}
	}
	for _, id := range []string{cur, def} {
		if labels[id] == "" {
			labels[id] = theme.Printable(id)
			if in, ok := theme.Find(id); ok {
				labels[id] = in.Name
			}
		}
	}
	if indexOfStr(ids, cur) < 0 {
		ids = append([]string{cur}, ids...)
	}
	return ids, labels
}

func indexOfStr(xs []string, x string) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}

// themeRowDesc explains the theme row's value: what is wrong with it, or
// where it sits in the list.
func themeRowDesc(id string, dark bool) string {
	find := " " + i18n.T(i18n.ThemeRowFind)
	in, ok := theme.Find(id)
	if !ok {
		def := theme.DefaultLight
		if dark {
			def = theme.DefaultDark
		}
		s := theme.MissingText(id)
		if d, ok := theme.Find(def); ok {
			s += " " + i18n.T(i18n.ThemeRowUsing, d.Name)
		}
		return s + find
	}
	if msg := themeFileProblem(in.File); msg != "" {
		return msg
	}
	n, at := 0, 0
	for _, x := range theme.List() {
		if x.Dark == dark {
			n++
			if x.ID == in.ID {
				at = n
			}
		}
	}
	s := in.FamilyName
	if at > 0 {
		s = i18n.T(i18n.ThemeRowPlace, in.FamilyName, at, n)
	}
	s += "."
	switch {
	case in.Replaces != "":
		s += " " + theme.ReplacesText(in.Replaces)
	case in.Desc != "":
		s += " " + in.Desc
	}
	return s + find
}

// themeFileProblem is the first error of a file whose last good version is
// in use ("" when there is none).
func themeFileProblem(file string) string {
	if file == "" {
		return ""
	}
	for _, f := range theme.Files() {
		if f.File == file && len(f.Errors) > 0 {
			return i18n.T(i18n.ThemeFileProblem, theme.Printable(file), theme.ErrorText(f.Errors[0])) + " " + i18n.T(i18n.ThemeFileKept)
		}
	}
	return ""
}

// themeEntries are the rows of `:tema`, grouped by family in list order;
// a term keeps the themes in which every word is in a name (either
// language), the id, the family or the search words, ignoring case and
// accents. The order never changes, so the groups stay together.
func themeEntries(term string) []paletteEntry {
	words := strings.Fields(settings.Fold(term))
	var out []paletteEntry
next:
	for _, in := range theme.List() {
		mode := i18n.T(i18n.ThemeLight)
		if in.Dark {
			mode = i18n.T(i18n.ThemeDark)
		}
		hay := settings.Fold(strings.Join(append([]string{in.Name, in.Other, in.ID, in.FamilyName, mode}, in.Search...), " "))
		for _, w := range words {
			if !strings.Contains(hay, w) {
				continue next
			}
		}
		out = append(out, paletteEntry{kind: palTheme, label: in.Name, detail: in.FamilyName + " · " + mode, id: in.ID})
	}
	return out
}

// ThemesChangedMsg reports that a file in the themes folder changed and
// was read again (package main's one-second loop).
type ThemesChangedMsg struct{}

func (m Model) onThemesChanged() (tea.Model, tea.Cmd) {
	was := theme.Current.Key()
	m.applyTheme(m.cfg)
	if m.viewMode == ViewConfig && m.configCursor < len(m.configItems) {
		key := m.configItems[m.configCursor].Key
		m.rebuildConfigItems(key)
	}
	// the theme on screen broke: it stays as it was, and says why
	if in, ok := theme.Find(theme.Current.ID); ok && was == theme.Current.Key() {
		if msg := themeFileProblem(in.File); msg != "" {
			return m, m.showToast(msg, ToastError, 6*time.Second)
		}
	}
	return m, nil
}
