// Package theme holds the active colours: the built-in catalogue
// (catalog_gen.go, generated from spec/themes), the person's theme files
// (files.go) and what a tone looks like in the theme in use
// (docs/SPEC-THEMES.md). Parsing, derivation and contrast are the shared
// reference's, lumi-spec/go/themes.
package theme

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

// Theme is a resolved theme: every slot of SPEC-THEMES §4.
type Theme struct {
	// ID is what the settings store; never shown, see Info.Name.
	ID string
	// IsDark: light text on a dark page.
	IsDark     bool
	Primary    lipgloss.Color
	Secondary  lipgloss.Color
	Accent     lipgloss.Color
	Muted      lipgloss.Color
	Background lipgloss.Color
	SelectedBg lipgloss.Color
	OverlayBg  lipgloss.Color
	Text       lipgloss.Color
	TextDim    lipgloss.Color
	// Ink is Text for what sits on a painted band (SelectedBg and the
	// tints). It stays set when Text is left to the terminal's own
	// foreground, which only suits the terminal's own background.
	Ink lipgloss.Color
	// Ink4 is the faintest text, 2.2:1 on the page (§5.2); Separator and
	// Border are for lines only.
	Ink4      lipgloss.Color
	Border    lipgloss.Color
	Separator lipgloss.Color
	Error     lipgloss.Color
	// Success is the `success` tone, never Primary (§6.1).
	Success    lipgloss.Color
	Warning    lipgloss.Color
	Info       lipgloss.Color
	LogoColors [6]lipgloss.Color
	// FillBackground: the theme asks to paint its Background over the
	// whole screen (theme files only). Without it lumi draws on the
	// terminal's own background.
	FillBackground bool

	// tones are the text colours of §6.1 by tone name; inks are the
	// candidates for text on a fill (§6.3), in order.
	tones map[string]lipgloss.Color
	inks  []string
	// fromFile: a file of the person's, even when its ID is a built-in's.
	fromFile bool
	rev      int
}

// Current is the active theme, set by Resolve().
var Current Theme

// Key names the look for render caches: a file edited in place keeps its
// ID and changes its Key.
func (t *Theme) Key() string { return fmt.Sprintf("%s\x00%d", t.ID, t.rev) }

// BuiltinID is the ID of a theme of the catalogue, "" for a theme file.
func (t *Theme) BuiltinID() string {
	if t.fromFile {
		return ""
	}
	return t.ID
}
