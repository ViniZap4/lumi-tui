package i18n

import "strings"

// parseAppleLanguages reads `defaults read -g AppleLanguages` output, an
// old-style plist array:
//
//	(
//	    "en-BR",
//	    "pt-BR"
//	)
func parseAppleLanguages(out string) []string {
	var langs []string
	for _, line := range strings.Split(out, "\n") {
		v := strings.Trim(strings.TrimSpace(line), `",`)
		if v == "" || v == "(" || v == ")" {
			continue
		}
		langs = append(langs, v)
	}
	return langs
}
