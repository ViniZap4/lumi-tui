package theme

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/themes"
	"github.com/charmbracelet/lipgloss"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/settings"
)

// lastResolved is Current before the interface adapts it (NO_COLOR, the
// terminal's own background), to tell a real change.
var lastResolved Theme

// Resolve makes Current the theme of the mode in use: "light", "auto"
// (the terminal's background decides) or "dark". A setting that names a
// theme this device does not have gets the default of the same setting and
// is not rewritten (SPEC-THEMES §8.2).
func Resolve(mode, darkName, lightName string) Theme {
	dark, id := true, darkName
	if mode == "light" || mode == "auto" && !lipgloss.HasDarkBackground() {
		dark, id = false, lightName
	}
	t, _ := choose(dark, id)
	t.rev = lastResolved.rev
	if !reflect.DeepEqual(t, lastResolved) {
		t.rev++
		lastResolved = t
	}
	Current = t
	return t
}

// choose is the theme a setting names: the person's file, the built-in by
// id or alias, else the default. from says which ("file", "builtin",
// "fallback").
func choose(dark bool, id string) (t Theme, from string) {
	def := DefaultLight
	if dark {
		def = DefaultDark
	}
	if id == "" {
		id = def
	}
	if e := files().find(id); e != nil {
		return *e.load(), "file"
	}
	if b := builtinByID(id); b != nil {
		return b.theme(), "builtin"
	}
	return builtinByID(def).theme(), "fallback"
}

// Info is a theme one can pick.
type Info struct {
	ID    string // what the settings store
	Name  string // in the interface language, safe to print
	Other string // the name in the other language (search only)
	Desc  string
	// Family is the section: a catalogue family, or "yours" for a file.
	Family     string
	FamilyName string
	Search     []string
	Dark       bool
	File       string // "" for a built-in
	Replaces   string // the name of the built-in a file stands in for
}

// FamilyYours is the section of the person's own files.
const FamilyYours = "yours"

// List is every theme in the order the pickers show them: the person's
// files by name, then the catalogue. A built-in that a file replaces is
// not listed twice.
func List() []Info {
	var mine []Info
	taken := map[string]bool{}
	for _, s := range Files() {
		if s.ID == "" || s.Shadowed != "" {
			continue
		}
		in := Info{ID: s.ID, Name: s.Name, Dark: s.Dark, File: s.File, Family: FamilyYours, FamilyName: i18n.T(i18n.ThemeFamilyYours)}
		if b := builtinByID(s.ID); b != nil && b.ID == s.ID {
			in.Replaces = b.Name.String()
		}
		taken[s.ID] = true
		mine = append(mine, in)
	}
	slices.SortStableFunc(mine, func(a, b Info) int { return strings.Compare(settings.Fold(a.Name), settings.Fold(b.Name)) })
	out := mine
	for i := range builtins {
		b := &builtins[i]
		if taken[b.ID] {
			continue
		}
		in := Info{ID: b.ID, Name: b.Name.String(), Desc: b.Description.String(), Other: b.Name.En, Family: b.Family, Search: b.Search, Dark: b.Dark}
		if !i18n.IsPT() {
			in.Other = b.Name.PtBR
		}
		for _, fam := range families {
			if fam.ID == b.Family {
				in.FamilyName = fam.Name.String()
			}
		}
		out = append(out, in)
	}
	return out
}

// Find is the listed theme a stored id names, following aliases; ok is
// false when this device does not have it.
func Find(id string) (Info, bool) {
	list := List()
	for _, in := range list {
		if in.ID == id {
			return in, true
		}
	}
	if b := builtinByID(id); b != nil {
		for _, in := range list {
			if in.ID == b.ID {
				return in, true
			}
		}
	}
	return Info{}, false
}

// Export is a theme as the text of a lumi-theme/1 file; ok is false when
// there is none with this id.
func Export(id string) (text string, ok bool) {
	if e := files().find(id); e != nil {
		f := *e.file
		if f.Legacy {
			// the older format's id was its name; the logo's default
			// differs between the formats
			if f.ID = themes.Slug(f.Name); f.ID == "" {
				f.ID = "theme"
			}
			f.Legacy = false
			if r, _, _ := themes.Resolve(e.file); r != nil {
				f.Logo, f.Appearance = r.Logo, r.Appearance
				// an export has to load, and the format refuses text
				// that this one only corrects (SPEC-THEMES §7)
				if _, errs, _ := themes.Resolve(&f); len(errs) > 0 {
					f.Slots = maps.Clone(f.Slots)
					f.Slots["text"] = r.Slots["text"]
				}
			}
		}
		return themes.Write(&f), true
	}
	if b := builtinByID(id); b != nil {
		return themes.Write(b.file()), true
	}
	return "", false
}
