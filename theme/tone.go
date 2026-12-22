package theme

import (
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/themes"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// toneSlot is the slot a tone draws with (SPEC-THEMES §6.1).
var toneSlot = map[string]string{"primary": "primary", "secondary": "secondary", "accent": "accent",
	"success": "success", "warning": "warning", "danger": "error", "info": "info"}

// build turns a resolved theme into terminal colours. The terminal draws
// tones as text, so they take the text column of §6.1.
func build(r *themes.Theme) Theme {
	s := r.Slots
	c := func(k string) lipgloss.Color { return lipgloss.Color(s[k]) }
	bg, text := s["background"], s["text"]
	t := Theme{
		ID: r.ID, IsDark: themes.Contrast(text, "#000000") > themes.Contrast(bg, "#000000"),
		Primary: c("primary"), Secondary: c("secondary"), Accent: c("accent"), Muted: c("muted"),
		Background: c("background"), SelectedBg: c("selected"), OverlayBg: c("overlay"),
		Text: c("text"), Ink: c("text"), TextDim: c("text-dim"), Ink4: lipgloss.Color(r.Ink4), Border: c("border"), Separator: c("separator"),
		Error: c("error"), Success: c("success"), Warning: c("warning"), Info: c("info"),
		FillBackground: r.Fill,
		tones:          map[string]lipgloss.Color{},
		inks:           []string{bg, text, "#000000", "#ffffff"},
	}
	ink := text
	if !t.IsDark {
		ink = themes.Mix(text, "#000000", 0.45)
	}
	page := []string{bg, s["overlay"]}
	for tone := range toneSlot {
		t.tones[tone] = lipgloss.Color(r.Tones[tone].Text)
		// -strong has no floor as a fill; the terminal draws it as an
		// icon, which is pulled when drawn (§6.2)
		t.tones[tone+"-strong"] = pull(r.Tones[tone].Strong, ink, 3, page)
	}
	for i, l := range r.Logo {
		t.LogoColors[i] = lipgloss.Color(l)
		t.tones[strconv.Itoa(i+1)] = pull(l, ink, 4.5, page)
	}
	return t
}

// pull is §5.1: c moved toward ink in 4 % steps until it holds floor on
// every surface.
func pull(c, ink string, floor float64, on []string) lipgloss.Color {
next:
	for k := 0; k <= 25; k++ {
		m := themes.Mix(c, ink, 1-float64(k)*0.04)
		for _, s := range on {
			if themes.Contrast(m, s) < floor {
				continue next
			}
		}
		return lipgloss.Color(m)
	}
	return lipgloss.Color(ink)
}

// Tone is the theme's text colour of a tone token
// (docs/SPEC-CORES-TIPOS.md §2): ink, muted, primary, secondary, accent,
// success, warning, danger, info, their `-strong` variants (callers add
// bold) and the palette slots 1–6. Anything else is the text colour.
func Tone(tone string) lipgloss.Color { return Current.Tone(tone) }

// Tone is the same for a theme that is not the one in use.
func (t *Theme) Tone(tone string) lipgloss.Color {
	if tone == "muted" {
		return t.TextDim
	}
	if c, ok := t.tones[tone]; ok {
		return c
	}
	return t.Text
}

// On is the ink for text on a fill of colour c: the first of the page,
// the text, black and white that reads at 4.5:1 on it (§6.3).
func (t *Theme) On(c lipgloss.Color) lipgloss.Color {
	hex := string(c)
	if n, err := strconv.Atoi(hex); err == nil && n >= 0 && n < 256 {
		if n < 16 {
			// the terminal's own palette: dark blue and red take white
			if n == 1 || n == 4 {
				return "15"
			}
			return "0"
		}
		hex = termenv.ANSI256Color(n).String()
	}
	if len(hex) != 7 || hex[0] != '#' || len(t.inks) == 0 {
		return t.Background
	}
	for _, ink := range t.inks {
		if themes.Contrast(ink, hex) >= 4.5 {
			return lipgloss.Color(ink)
		}
	}
	return t.Background
}

// Monochrome is t with every colour unset (NO_COLOR: the terminal's own).
func (t Theme) Monochrome() Theme {
	return Theme{ID: t.ID, IsDark: t.IsDark, fromFile: t.fromFile, rev: t.rev}
}

// ANSI16 is t on a 16-colour terminal: the fixed column of
// SPEC-CORES-TIPOS §2 instead of the nearest match, which turns quiet
// greys green, errors black and success yellow depending on the theme.
// The terminal's own palette decides how each one looks.
func (t Theme) ANSI16() Theme {
	o := Theme{ID: t.ID, IsDark: t.IsDark, FillBackground: t.FillBackground, fromFile: t.fromFile, rev: t.rev,
		Primary: "4", Secondary: "5", Accent: "6", Success: "2", Warning: "3", Error: "1", Info: "12",
		Muted: "8", TextDim: "8", Ink4: "8", Border: "8", Separator: "8",
		LogoColors: [6]lipgloss.Color{"1", "2", "3", "4", "5", "6"},
		Background: "15", OverlayBg: "15", Text: "0", Ink: "0", SelectedBg: "7",
	}
	if t.IsDark {
		o.Background, o.OverlayBg, o.Text, o.Ink, o.SelectedBg = "0", "0", "15", "15", "8"
	}
	o.tones = map[string]lipgloss.Color{}
	for tone, c := range map[string]lipgloss.Color{"primary": o.Primary, "secondary": o.Secondary, "accent": o.Accent,
		"success": o.Success, "warning": o.Warning, "danger": o.Error, "info": o.Info} {
		o.tones[tone] = c
		o.tones[tone+"-strong"] = Bright(c)
	}
	for i, c := range o.LogoColors {
		o.tones[strconv.Itoa(i+1)] = c
	}
	return o
}

// Bright is the bright variant of one of the terminal's first eight
// colours; any other colour is itself.
func Bright(c lipgloss.Color) lipgloss.Color {
	if len(c) == 1 && strings.Contains("01234567", string(c)) {
		return lipgloss.Color(strconv.Itoa(int(c[0]-'0') + 8))
	}
	return c
}
