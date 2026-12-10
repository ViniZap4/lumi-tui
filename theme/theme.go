package theme

import "github.com/charmbracelet/lipgloss"

// Theme defines the complete color palette for the TUI.
type Theme struct {
	Name       string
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
	Border     lipgloss.Color
	Separator  lipgloss.Color
	Error      lipgloss.Color
	// Success is the `success` tone (docs/SPEC-CORES-TIPOS.md §2, C3):
	// the theme's green, never Primary. Custom themes may leave it
	// unset: Tone then falls back to ANSI green.
	Success    lipgloss.Color
	Warning    lipgloss.Color
	Info       lipgloss.Color
	LogoColors [6]lipgloss.Color
	// FillBackground: the theme asks to paint its Background over the
	// whole screen (custom themes, `fill_background: true`). Without
	// it lumi draws on the terminal's own background.
	FillBackground bool
}

// Current is the active theme, set by Resolve().
var Current Theme
