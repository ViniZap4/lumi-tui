package theme

// Task status icons and tones (docs/SPEC-PROJECTS.md §2). A book's
// status registry names an icon token and a tone token per status; the
// TUI draws the token as one terminal cell and colours it with the theme.

// taskGlyphs maps icon tokens to single-cell glyphs (ASCII fallbacks in
// taskGlyphsASCII for terminals that cannot draw them).
var taskGlyphs = map[string]string{
	"circle": "☐", "check": "☑", "half": "◐", "cancel": "☒", "forward": "»", "calendar": "◷",
	"alert": "!", "question": "?", "star": "★", "quote": "❝", "info": "ℹ", "bookmark": "⚑",
	"idea": "✦", "thumbs-up": "+", "thumbs-down": "−", "pin": "⌖", "eye": "◉",
}

var taskGlyphsASCII = map[string]string{
	"circle": "[ ]", "check": "[x]", "half": "[/]", "cancel": "[-]", "forward": "[>]", "calendar": "[<]",
	"alert": "[!]", "question": "[?]", "star": "[*]", "quote": "[\"]", "info": "[i]", "bookmark": "[b]",
	"idea": "[I]", "thumbs-up": "[p]", "thumbs-down": "[c]", "pin": "[l]", "eye": "[o]",
}

// TaskGlyph is the glyph of an icon token ("•" for an unknown token).
func TaskGlyph(icon string, ascii bool) string {
	if ascii {
		if g, ok := taskGlyphsASCII[icon]; ok {
			return g
		}
		return "[·]"
	}
	if g, ok := taskGlyphs[icon]; ok {
		return g
	}
	return "•"
}

// TaskGlyphs lists every glyph TaskGlyph can return (reader task mapping).
func TaskGlyphs() []string {
	out := []string{"•", "[·]"}
	for _, g := range taskGlyphs {
		out = append(out, g)
	}
	for _, g := range taskGlyphsASCII {
		out = append(out, g)
	}
	return out
}
