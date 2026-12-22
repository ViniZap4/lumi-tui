package ui

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/theme"
	"golang.org/x/term"
)

var (
	// Color aliases (updated by ApplyTheme)
	primaryColor   lipgloss.Color
	secondaryColor lipgloss.Color
	accentColor    lipgloss.Color
	mutedColor     lipgloss.Color
	bgColor        lipgloss.Color
	selectedBg     lipgloss.Color

	// Computed highlight colors (updated by ApplyTheme)
	visualSelBg lipgloss.Color // visual selection background (blended)
	yankFlashBg lipgloss.Color // yank flash background (blended)
	// codeBlockBg is the background painted behind fenced markdown
	// code blocks in the read view. Previously this used t.SelectedBg
	// directly, which on tokyo-night / catppuccin / dracula produces
	// loud horizontal bands every time the user scrolls past a code
	// block — the read view looked stippled. Blending the background
	// with a tiny bit of primary gives a subtle tint that reads as
	// "code" without dominating the page.
	codeBlockBg lipgloss.Color
	barCursorBg lipgloss.Color // the character under a bar cursor (blended)

	// Borders
	ActiveBorder   = lipgloss.RoundedBorder()
	InactiveBorder = lipgloss.Border{}

	// Panel styles
	ActivePanelStyle   lipgloss.Style
	InactivePanelStyle lipgloss.Style

	// Title styles
	TitleStyle lipgloss.Style

	// Item styles
	SelectedItemStyle lipgloss.Style
	NormalItemStyle   lipgloss.Style
	DimItemStyle      lipgloss.Style

	// Help styles
	HelpStyle    lipgloss.Style
	HelpKeyStyle lipgloss.Style

	// Preview styles
	PreviewTitleStyle   lipgloss.Style
	PreviewMetaStyle    lipgloss.Style
	PreviewContentStyle lipgloss.Style
	PreviewLinkStyle    lipgloss.Style

	// Status bar
	StatusBarStyle lipgloss.Style

	// Toast notification styles
	ToastSuccessStyle lipgloss.Style
	ToastErrorStyle   lipgloss.Style
	ToastInfoStyle    lipgloss.Style
)

// Terminal-native drawing (owner 2026-12-04). By default lumi draws on
// the terminal's own background with the terminal's own foreground for
// body text, like less, git or lazygit: no full-screen fill, floating
// boxes drawn by their borders. A theme may ask to fill the screen
// (FillBackground) and the `background` setting can force either way.
// Colours go through lipgloss/termenv, so a 256- or 16-colour terminal
// gets the nearest colours and NO_COLOR gets none: highlighted rows
// then use reverse video, which needs no colour.
var (
	backgroundMode = config.BackgroundAuto
	// paintBg: the theme's Background fills the screen and surfaces.
	paintBg bool
	// mono: NO_COLOR — no colours, attributes only (a pipe or a dumb
	// terminal gets neither: lipgloss's Ascii profile).
	mono bool
	// surfaceBg / overlaySurface are the floating boxes' backgrounds
	// (NoColor on the terminal's background).
	surfaceBg      lipgloss.TerminalColor = lipgloss.NoColor{}
	overlaySurface lipgloss.TerminalColor = lipgloss.NoColor{}
)

// SetBackgroundMode applies the `background` setting (auto, terminal,
// theme); ApplyTheme reads it.
func SetBackgroundMode(mode string) {
	switch mode {
	case config.BackgroundTerminal, config.BackgroundTheme:
		backgroundMode = mode
	default:
		backgroundMode = config.BackgroundAuto
	}
}

// colorProfile is the output's colour profile (TERM, COLORTERM;
// lipgloss detects it once).
func colorProfile() termenv.Profile { return lipgloss.ColorProfile() }

// noColorEnv: NO_COLOR is set (https://no-color.org): no colours, but
// bold, underline and reverse video stay.
func noColorEnv() bool { return os.Getenv("NO_COLOR") != "" }

// keepAttributesWithoutColour: termenv drops every attribute under
// NO_COLOR (its Ascii profile), which would leave the cursor row
// invisible. On a terminal, lumi keeps the 16-colour profile for the
// attributes and blanks every theme colour instead (monochrome).
func keepAttributesWithoutColour() {
	if noColorEnv() && term.IsTerminal(int(os.Stdout.Fd())) {
		lipgloss.SetColorProfile(termenv.ANSI)
	}
}

// onSelected is a theme colour as text on the selected background. On 16
// colours that is grey, where the terminal's dark hues and the quiet grey itself
// do not read: a dark theme takes the bright ones.
// Text left to the terminal is the theme's ink there: the terminal's own
// foreground does not read on a light theme's band on a dark terminal.
func onSelected(c lipgloss.Color) lipgloss.Color {
	if c == "" {
		return theme.Current.Ink
	}
	if theme.Current.IsDark && !mono && colorProfile() == termenv.ANSI {
		if c == "8" {
			return "15"
		}
		return theme.Bright(c)
	}
	return c
}

// selStyle is ink on the selected background (reverse video under
// NO_COLOR): the base of every selected row.
func selStyle() lipgloss.Style {
	return lipgloss.NewStyle().Background(theme.Current.SelectedBg).Reverse(mono).Foreground(theme.Current.Ink)
}

// washed is st on a selection background (reverse video under NO_COLOR),
// its own colour kept readable there.
func washed(st lipgloss.Style, bg lipgloss.Color) lipgloss.Style {
	c, _ := st.GetForeground().(lipgloss.Color) // "" when it sets none
	st = st.Foreground(onSelected(c))
	return st.Background(bg).Reverse(mono)
}

// ApplyTheme rebuilds all package-level style vars from theme.Current.
func ApplyTheme() {
	switch backgroundMode {
	case config.BackgroundTheme:
		paintBg = true
	case config.BackgroundTerminal:
		paintBg = false
	default:
		paintBg = theme.Current.FillBackground
	}
	mono = noColorEnv()
	// the tints are mixed from the theme's own colours, whatever the
	// terminal then makes of them
	full := theme.Current
	if colorProfile() == termenv.ANSI && !mono {
		theme.Current = theme.Current.ANSI16()
	}
	if mono {
		full = theme.Theme{}
		theme.Current = theme.Current.Monochrome()
		paintBg = false
	}
	surfaceBg, overlaySurface = lipgloss.NoColor{}, lipgloss.NoColor{}
	if paintBg {
		surfaceBg, overlaySurface = theme.Current.Background, theme.Current.OverlayBg
	} else {
		// body text in the terminal's own foreground: readable on any
		// terminal background, whatever the theme
		theme.Current.Text = ""
	}
	t := theme.Current

	primaryColor = t.Primary
	secondaryColor = t.Secondary
	accentColor = t.Accent
	mutedColor = t.Muted
	bgColor = t.Background
	selectedBg = t.SelectedBg

	// Compute highlight backgrounds by blending theme colors.
	visualSelBg = blendHex(full.Background, full.Primary, 0.28)
	yankFlashBg = blendHex(full.Background, full.Warning, 0.35)
	// Code-block tint: very subtle (12%) so the band reads as "this
	// is code" without becoming the dominant visual feature of the
	// note. Compare to visualSelBg's 28% — selection wants to grab
	// the eye, code-block backgrounds want to fade.
	codeBlockBg = blendHex(full.Background, full.Primary, 0.12)
	barCursorBg = blendHex(full.Accent, full.Background, 0.55)
	if colorProfile() == termenv.ANSI && !mono {
		// 16 colours have no tints: the mixes land on black or on a hue
		visualSelBg, yankFlashBg, barCursorBg, codeBlockBg = t.SelectedBg, t.SelectedBg, t.SelectedBg, ""
	}

	ActivePanelStyle = lipgloss.NewStyle().
		Border(ActiveBorder).
		BorderForeground(primaryColor).
		Padding(0, 1)

	InactivePanelStyle = lipgloss.NewStyle().
		Border(InactiveBorder).
		BorderForeground(mutedColor).
		Padding(0, 1)

	TitleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(primaryColor).
		Padding(0, 1)

	// Selected rows use the *inverted* color pattern — accent as
	// background + theme-background as foreground. This guarantees high
	// contrast on every theme (the alternative — accent foreground on a
	// selectedBg background — produced unreadable pink-on-pink on
	// catppuccin / tokyo-night where accent and selectedBg both sit in
	// the warm side of the palette). Matches yazi / lazygit / ranger
	// convention.
	SelectedItemStyle = lipgloss.NewStyle().
		Foreground(t.On(accentColor)).
		Background(accentColor).
		Reverse(mono).
		Bold(true).
		Padding(0, 1)

	NormalItemStyle = lipgloss.NewStyle().
		Foreground(t.Text).
		Padding(0, 1)

	DimItemStyle = lipgloss.NewStyle().
		Foreground(mutedColor).
		Padding(0, 1)

	HelpStyle = lipgloss.NewStyle().
		Foreground(mutedColor).
		Padding(0, 1)

	HelpKeyStyle = lipgloss.NewStyle().
		Foreground(secondaryColor).
		Bold(true)

	PreviewTitleStyle = lipgloss.NewStyle().
		Foreground(primaryColor).
		Bold(true).
		Underline(true).
		MarginBottom(1)

	PreviewMetaStyle = lipgloss.NewStyle().
		Foreground(mutedColor).
		Italic(true)

	PreviewContentStyle = lipgloss.NewStyle().
		Foreground(t.Text)

	PreviewLinkStyle = lipgloss.NewStyle().
		Foreground(secondaryColor).
		Underline(true)

	StatusBarStyle = lipgloss.NewStyle().
		Background(t.SelectedBg).
		Foreground(onSelected(t.Primary)).
		Bold(true).
		Padding(0, 1)

	ToastSuccessStyle = lipgloss.NewStyle().
		Background(t.SelectedBg).
		Foreground(onSelected(t.Success)).
		Bold(true).
		Padding(0, 2)

	ToastErrorStyle = lipgloss.NewStyle().
		Background(t.SelectedBg).
		Foreground(onSelected(t.Error)).
		Bold(true).
		Padding(0, 2)

	ToastInfoStyle = lipgloss.NewStyle().
		Background(t.SelectedBg).
		Foreground(onSelected(t.Info)).
		Bold(true).
		Padding(0, 2)
}

// blendHex linearly blends two hex lipgloss.Colors. ratio=0 returns c1, ratio=1 returns c2.
// Falls back to c2 if either color isn't a valid #rrggbb hex string.
func blendHex(c1, c2 lipgloss.Color, ratio float64) lipgloss.Color {
	r1, g1, b1, ok1 := parseHex(string(c1))
	r2, g2, b2, ok2 := parseHex(string(c2))
	if !ok1 || !ok2 {
		return c2
	}
	r := uint8(float64(r1) + ratio*(float64(r2)-float64(r1)))
	g := uint8(float64(g1) + ratio*(float64(g2)-float64(g1)))
	b := uint8(float64(b1) + ratio*(float64(b2)-float64(b1)))
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r, g, b))
}

func parseHex(s string) (uint8, uint8, uint8, bool) {
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return 0, 0, 0, false
	}
	r, err1 := strconv.ParseUint(s[1:3], 16, 8)
	g, err2 := strconv.ParseUint(s[3:5], 16, 8)
	b, err3 := strconv.ParseUint(s[5:7], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return uint8(r), uint8(g), uint8(b), true
}

func init() {
	keepAttributesWithoutColour()
	// Set defaults before theme is resolved, so styles are never nil
	theme.Current = theme.Theme{
		Primary:    lipgloss.Color("99"),
		Secondary:  lipgloss.Color("141"),
		Accent:     lipgloss.Color("212"),
		Muted:      lipgloss.Color("241"),
		Background: lipgloss.Color("235"),
		SelectedBg: lipgloss.Color("237"),
		OverlayBg:  lipgloss.Color("0"),
		Text:       lipgloss.Color("252"),
		Ink:        lipgloss.Color("252"),
		TextDim:    lipgloss.Color("240"),
		Border:     lipgloss.Color("62"),
		Separator:  lipgloss.Color("236"),
		Error:      lipgloss.Color("196"),
		Warning:    lipgloss.Color("226"),
		Info:       lipgloss.Color("81"),
		LogoColors: [6]lipgloss.Color{"99", "105", "111", "141", "147", "183"},
	}
	ApplyTheme()
}
