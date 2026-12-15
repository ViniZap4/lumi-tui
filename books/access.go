package books

import (
	"strings"
	"unicode"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Access is a book's enterprise access as the server reports it
// (docs/SPEC-ENTERPRISE.md §5.5, §6.6): the book kind, its owning group
// and the "access" object. Servers without an organization send none of
// it; a nil *Access then means "direct membership" (§2).
type Access struct {
	Kind      string   // standard | personal | group | org ("" = unknown)
	GroupSlug string   // group books
	GroupName string   // group books
	Level     string   // admin | edit | comment | read ("" = unknown)
	ReadOnly  bool     // note.read without note.edit: the seal shows
	Via       []string // owner, direct, group:<slug>, group-owner:<slug>, org
	Ceilings  []string // archived, read_only_book, mirror, agent
}

// HasCeiling reports whether c is among the ceilings.
func (a *Access) HasCeiling(c string) bool {
	if a == nil {
		return false
	}
	for _, x := range a.Ceilings {
		if x == c {
			return true
		}
	}
	return false
}

// ViaText is the "via …" phrase in the interface language ("via grupo
// engenharia, direto"), or "" when the only source is direct membership
// or ownership (nothing worth saying).
func (a *Access) ViaText() string {
	if a == nil || len(a.Via) == 0 {
		return ""
	}
	var parts []string
	plain := true
	for _, v := range a.Via {
		v = clean(v)
		switch {
		case v == "direct":
			parts = append(parts, i18n.T(i18n.EntAccessViaDirect))
		case v == "owner":
			parts = append(parts, i18n.T(i18n.EntAccessViaOwner))
		case v == "org":
			plain = false
			parts = append(parts, i18n.T(i18n.EntAccessViaOrg))
		case strings.HasPrefix(v, "group-owner:"):
			plain = false
			parts = append(parts, i18n.T(i18n.EntAccessViaGrpOwn, strings.TrimPrefix(v, "group-owner:")))
		case strings.HasPrefix(v, "group:"):
			plain = false
			parts = append(parts, i18n.T(i18n.EntAccessViaGroup, strings.TrimPrefix(v, "group:")))
		case v != "":
			plain = false
			parts = append(parts, v)
		}
	}
	if plain || len(parts) == 0 {
		return ""
	}
	return i18n.T(i18n.EntAccessVia, strings.Join(parts, ", "))
}

// KindText names the book kind ("livro de grupo Engenharia" is built by
// the caller); "" for standard or unknown kinds.
func (a *Access) KindText() string {
	if a == nil {
		return ""
	}
	switch a.Kind {
	case "personal":
		return i18n.T(i18n.EntKindPersonal)
	case "group":
		if n := clean(a.GroupName); n != "" {
			return i18n.T(i18n.EntKindGroup) + " " + n
		}
		return i18n.T(i18n.EntKindGroup)
	case "org":
		return i18n.T(i18n.EntKindOrg)
	}
	return ""
}

// CeilingsText names the ceilings that removed something ("" if none).
func (a *Access) CeilingsText() string {
	if a == nil {
		return ""
	}
	var out []string
	for _, c := range a.Ceilings {
		switch c {
		case "archived":
			out = append(out, i18n.T(i18n.EntCeilingArchived))
		case "read_only_book":
			out = append(out, i18n.T(i18n.EntCeilingReadOnly))
		case "mirror":
			out = append(out, i18n.T(i18n.EntCeilingMirror))
		case "agent":
			out = append(out, i18n.T(i18n.EntCeilingAgent))
		}
	}
	return strings.Join(out, ", ")
}

// clean drops control and format characters from a server string before
// it reaches a terminal, and caps its length.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 64 {
		s = string(r[:64]) + "…"
	}
	return strings.TrimSpace(s)
}
