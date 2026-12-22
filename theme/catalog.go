package theme

import (
	_ "embed"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/themes"

	"github.com/vinizap/lumi/tui-client/i18n"
)

//go:generate go run gen.go

// Credits is who made the palettes and their licence notices, which
// travel with the binary (`lumi theme credits`).
func Credits() string { return credits + "\n" + licenses }

var (
	//go:embed CREDITS.md
	credits string
	//go:embed LICENSES.md
	licenses string
)

// Text is a name in both interface languages.
type Text struct{ PtBR, En string }

func (t Text) String() string {
	if i18n.IsPT() {
		return t.PtBR
	}
	return t.En
}

// Family is a section of the theme list.
type Family struct {
	ID   string
	Name Text
}

// Builtin is a theme of the shared catalogue, colours in slotNames order.
type Builtin struct {
	ID                string
	Aliases           []string
	Name, Description Text
	Family, Group     string
	Dark              bool
	Pair              string
	Search            []string
	Slots             [len(slotNames)]string
	Logo              [6]string
	Tones             [][2]string // "<tone>-strong", colour
}

// builtinByID finds a built-in by id, then by alias.
func builtinByID(id string) *Builtin {
	for i := range builtins {
		if builtins[i].ID == id {
			return &builtins[i]
		}
	}
	for i := range builtins {
		for _, a := range builtins[i].Aliases {
			if a == id {
				return &builtins[i]
			}
		}
	}
	return nil
}

// file is the built-in as a parsed theme file, every slot written.
func (b *Builtin) file() *themes.File {
	f := &themes.File{ID: b.ID, Name: b.Name.En, Appearance: appearance(b.Dark), Pair: b.Pair,
		Slots: map[string]string{}, Logo: b.Logo[:], Strong: map[string]string{}}
	for i, k := range slotNames {
		f.Slots[k] = b.Slots[i]
	}
	for _, t := range b.Tones {
		f.Strong[strings.TrimSuffix(t[0], "-strong")] = t[1]
	}
	return f
}

func (b *Builtin) theme() Theme {
	r, errs, _ := themes.Resolve(b.file())
	if errs != nil { // the catalogue is checked when it is generated
		panic("theme: built-in " + b.ID + ": " + errs[0].Code)
	}
	return build(r)
}

func appearance(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}
