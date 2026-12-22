package theme

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/themes"
	"github.com/charmbracelet/lipgloss"
)

// Terminal files from before SPEC-THEMES (§7): on the terminal the
// colours they write are drawn as written, ANSI numbers included, so an
// existing file looks the same after the update. Only what the file
// leaves out is derived, and nothing written is corrected.

// legacySlot is the older keys and the slot each one is.
var legacySlot = map[string]string{"primary": "primary", "secondary": "secondary", "accent": "accent", "muted": "muted",
	"background": "background", "selected_bg": "selected", "overlay_bg": "overlay", "text": "text", "text_dim": "text-dim",
	"border": "border", "separator": "separator", "error": "error", "success": "success", "warning": "warning", "info": "info"}

// reLegacy is the reference's idea of a colour in an older file.
var reLegacy = regexp.MustCompile(`^(#[0-9a-fA-F]{6}|#[0-9a-fA-F]{3}|[0-9]{1,3})(?:["'].*|\s+#.*)?$`)

// legacyWritten is the slots (and "logo.<n>") an older file sets: the ANSI
// number when it wrote one, which the shared reader turns into hex and the
// terminal draws from the person's own palette, else "".
func legacyWritten(text string) map[string]string {
	out := map[string]string{}
	logo, inLogo := 0, false
	set := func(key, v string) bool {
		m := reLegacy.FindStringSubmatch(v)
		if m == nil {
			return false
		}
		if m[1][0] == '#' {
			out[key] = ""
			return true
		}
		n, _ := strconv.Atoi(m[1])
		if n < 256 {
			out[key] = strconv.Itoa(n)
		}
		return n < 256
	}
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if l == "" || l[0] == '#' {
			inLogo = inLogo && l != ""
			continue
		}
		if inLogo && strings.HasPrefix(l, "- ") {
			if set("logo."+strconv.Itoa(logo), strings.Trim(strings.TrimSpace(l[2:]), `"'`)) {
				logo++
			}
			continue
		}
		inLogo = false
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "logo_colors" {
			for i := range logo {
				delete(out, "logo."+strconv.Itoa(i))
			}
			inLogo, logo = true, 0
		} else if s := legacySlot[k]; s != "" {
			set(s, strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
	return out
}

// drawAsWritten puts the colours an older file writes back over the
// corrected ones. raw is legacyWritten of its text.
func drawAsWritten(t *Theme, f *themes.File, raw map[string]string) {
	written := func(key, hex string) lipgloss.Color {
		if n := raw[key]; n != "" {
			return lipgloss.Color(n)
		}
		return lipgloss.Color(hex)
	}
	slots := map[string]*lipgloss.Color{"primary": &t.Primary, "secondary": &t.Secondary, "accent": &t.Accent, "muted": &t.Muted,
		"background": &t.Background, "selected": &t.SelectedBg, "overlay": &t.OverlayBg, "text": &t.Text, "text-dim": &t.TextDim,
		"border": &t.Border, "separator": &t.Separator, "error": &t.Error, "success": &t.Success, "warning": &t.Warning, "info": &t.Info}
	for k, hex := range f.Slots {
		if _, ok := raw[k]; ok {
			*slots[k] = written(k, hex)
		}
	}
	t.Ink = t.Text
	for tone, slot := range toneSlot {
		if _, ok := raw[slot]; ok {
			t.tones[tone] = *slots[slot]
		}
	}
	logo := func(i int) lipgloss.Color {
		if n := len(f.Logo); n > 0 {
			return written("logo."+strconv.Itoa(i%n), f.Logo[i%n])
		}
		return []lipgloss.Color{t.Primary, t.Secondary, t.Accent}[i%3]
	}
	for i := range t.LogoColors {
		t.LogoColors[i] = logo(i)
		if len(f.Logo) > 0 {
			t.tones[strconv.Itoa(i+1)] = t.LogoColors[i]
		}
	}
}
