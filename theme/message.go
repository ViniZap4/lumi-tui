package theme

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// errorKeys and warningKeys are the messages of SPEC-THEMES §3.3. A code
// can be in both with another text.
var (
	errorKeys = map[string]i18n.Key{
		"too_large": i18n.ThemeErrTooLarge, "not_text": i18n.ThemeErrNotText, "unreadable": i18n.ThemeErrUnreadable,
		"syntax": i18n.ThemeErrSyntax, "version": i18n.ThemeErrVersion, "missing_key": i18n.ThemeErrMissingKey,
		"duplicate_key": i18n.ThemeErrDuplicateKey, "bad_color": i18n.ThemeErrBadColor, "bad_name": i18n.ThemeErrBadName,
		"bad_id": i18n.ThemeErrBadId, "bad_value": i18n.ThemeErrBadValue, "extends_unknown": i18n.ThemeErrExtendsUnknown,
		"text_unreadable": i18n.ThemeErrTextUnreadable,
	}
	warningKeys = map[string]i18n.Key{
		"contrast": i18n.ThemeWarnContrast, "surface": i18n.ThemeWarnSurface, "unknown_key": i18n.ThemeWarnUnknownKey,
		"bad_value": i18n.ThemeWarnBadValue, "bad_color": i18n.ThemeWarnBadColor, "legacy_format": i18n.ThemeWarnLegacyFormat,
	}
)

// ErrorText and WarningText are a diagnostic in the interface language,
// safe to print: what came from the file has no control characters.
func ErrorText(d Diag) string   { return message(errorKeys[d.Code], d) }
func WarningText(d Diag) string { return message(warningKeys[d.Code], d) }

func message(k i18n.Key, d Diag) string {
	s := i18n.T(k)
	if d.Line == 0 && strings.Contains(s, "{line}: ") {
		_, s, _ = strings.Cut(s, "{line}: ")
		r, n := utf8.DecodeRuneInString(s)
		s = string(unicode.ToUpper(r)) + s[n:]
	}
	return strings.NewReplacer("{line}", strconv.Itoa(d.Line), "{key}", Printable(d.Key), "{value}", Printable(d.Value), "{to}", d.To,
		"{ratio}", strconv.FormatFloat(d.Ratio, 'f', -1, 64)).Replace(s)
}

// MissingText is the quiet line of a setting whose theme is not here.
func MissingText(id string) string {
	return strings.ReplaceAll(i18n.T(i18n.ThemeNoteMissing), "{id}", Printable(id))
}

// ReplacesText and ShadowedText are the notices of §3.3 about the list.
func ReplacesText(name string) string {
	return strings.ReplaceAll(i18n.T(i18n.ThemeNoteReplaces), "{name}", name)
}
func ShadowedText(file string) string {
	return strings.ReplaceAll(i18n.T(i18n.ThemeNoteShadowed), "{file}", Printable(file))
}

// Printable is text from a file or a file name made safe for a terminal:
// control and bidirectional characters become U+FFFD, and it is cut at 40
// characters (§3.3).
func Printable(s string) string {
	out := make([]rune, 0, 40)
	for _, r := range s {
		if len(out) == 40 {
			out[39] = '…'
			break
		}
		if unicode.IsControl(r) || r == 0x2028 || r == 0x2029 || r == 0x200b || r == 0xfeff || r == 0x200e || r == 0x200f ||
			r == 0x061c || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			r = '\ufffd'
		}
		out = append(out, r)
	}
	return string(out)
}
