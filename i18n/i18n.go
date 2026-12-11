// Package i18n holds the TUI's user-facing copy in pt-BR and English
// (owner glossary 2026-12-04): typed message keys, one catalog per
// language, a tiny CLDR plural rule and locale-aware dates.
//
// Messages are registered in pairs, pt-BR first, by the msg_*.go files:
//
//	const HomeTitle Key = "home.title"
//	func init() { def(map[Key][2]string{HomeTitle: {"Início", "Home"}}) }
//
// and read at display time with T (or N for counts), so switching the
// language applies on the next frame. Not translated: note content,
// command ids, keymap keys, file formats, frontmatter keys, op names,
// server error codes and log lines.
package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// Lang is a supported UI language.
type Lang string

const (
	PtBR Lang = "pt-BR"
	En   Lang = "en"
)

// Setting values for config `language`.
const (
	SettingAuto = "auto"
	SettingPtBR = "pt-BR"
	SettingEn   = "en"
)

// Key names one message.
type Key string

var (
	catalogs = map[Lang]map[Key]string{PtBR: {}, En: {}}
	plurals  = map[Lang]map[Key][2]string{PtBR: {}, En: {}}
	dupes    []Key
)

// def registers messages: value[0] is pt-BR, value[1] English.
func def(m map[Key][2]string) {
	for k, v := range m {
		if _, ok := catalogs[PtBR][k]; ok {
			dupes = append(dupes, k)
		}
		catalogs[PtBR][k] = v[0]
		catalogs[En][k] = v[1]
	}
}

// defN registers plural messages: value[0] is pt-BR {one, other},
// value[1] English {one, other}.
func defN(m map[Key][2][2]string) {
	for k, v := range m {
		if _, ok := plurals[PtBR][k]; ok {
			dupes = append(dupes, k)
		}
		plurals[PtBR][k] = v[0]
		plurals[En][k] = v[1]
	}
}

var current atomic.Value // Lang

func init() { current.Store(Detect()) }

// Set makes lang the language of every later T/N call.
func Set(lang Lang) {
	if lang != PtBR && lang != En {
		lang = En
	}
	current.Store(lang)
}

// Current is the language in use.
func Current() Lang { return current.Load().(Lang) }

// IsPT reports whether the UI speaks pt-BR.
func IsPT() bool { return Current() == PtBR }

// Detect resolves the language from the environment: LUMI_LANG (lumi's
// own override, also what tests pin), then, on macOS, the system's
// preferred languages (AppleLanguages, the first entry: what the Lumi app
// follows, LUMI-99; a terminal's LANG / LC_ALL there is set by the
// terminal app and often says en_US whatever the system speaks), then
// LC_ALL, LC_MESSAGES and LANG (the first one set wins, POSIX order). A
// value starting with "pt" gives pt-BR; anything else (unset, C, POSIX,
// es…) gives English.
func Detect() Lang {
	if s := os.Getenv("LUMI_LANG"); s != "" {
		return FromLocale(s)
	}
	if l := SystemLanguages(); len(l) > 0 {
		return FromLocale(l[0])
	}
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return FromLocale(s)
		}
	}
	return En
}

// SystemLanguages is the OS's ordered preferred languages ("en-BR",
// "pt-BR", …; nil where the OS has no such list, off macOS). Tests swap
// it.
var SystemLanguages = systemLanguages

// FromLocale maps a locale string ("pt_BR.UTF-8", "pt-PT", "en_US") to a Lang.
func FromLocale(s string) Lang {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "pt") {
		return PtBR
	}
	return En
}

// Resolve maps a `language` setting (auto | pt-BR | en) to a Lang.
func Resolve(setting string) Lang {
	switch NormalizeSetting(setting) {
	case SettingPtBR:
		return PtBR
	case SettingEn:
		return En
	}
	return Detect()
}

// NormalizeSetting canonicalises a `language` value ("" and unknown
// values are auto).
func NormalizeSetting(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "pt-br", "pt_br", "pt":
		return SettingPtBR
	case "en", "en-us", "en_us", "english":
		return SettingEn
	}
	return SettingAuto
}

var forced atomic.Bool

// Force pins the language for the rest of the process (`--lang`): later
// Apply calls from config.yaml no longer change it.
func Force(setting string) Lang {
	l := Resolve(setting)
	Set(l)
	forced.Store(true)
	return l
}

// Apply resolves a `language` setting and makes it current, unless a
// --lang flag forced the language.
func Apply(setting string) Lang {
	if forced.Load() {
		return Current()
	}
	l := Resolve(setting)
	Set(l)
	return l
}

// T is the message k in the current language, formatted with args
// (fmt verbs) when there are any. An unknown key returns the key
// itself, so a slip shows up on screen and in the parity test.
func T(k Key, args ...any) string {
	return TIn(Current(), k, args...)
}

// TIn is T in a given language.
func TIn(l Lang, k Key, args ...any) string {
	s, ok := catalogs[l][k]
	if !ok {
		s, ok = catalogs[PtBR][k]
		if !ok {
			return string(k)
		}
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// N is the plural message k for count n. Without args the count itself
// fills the format ("%d notas"); with args they do.
func N(k Key, n int, args ...any) string {
	return NIn(Current(), k, n, args...)
}

// NIn is N in a given language.
func NIn(l Lang, k Key, n int, args ...any) string {
	forms, ok := plurals[l][k]
	if !ok {
		return string(k)
	}
	s := forms[pluralForm(l, n)]
	if len(args) == 0 {
		if !strings.Contains(s, "%") {
			return s
		}
		return fmt.Sprintf(s, n)
	}
	return fmt.Sprintf(s, args...)
}

// PluralOne is the CLDR "one" category for an integer count: pt (Brazil)
// is one for i = 0,1, English for exactly 1. Everything else is "other".
func PluralOne(l Lang, n int) bool {
	if l == PtBR {
		return n == 0 || n == 1
	}
	return n == 1
}

// pluralForm picks the form N uses: CLDR's category, with zero always
// taking the plural form, like an ICU explicit "=0" selector applied to
// every message (pt-BR copy reads "0 notas", "0 itens", not "0 nota").
func pluralForm(l Lang, n int) int {
	if n != 0 && PluralOne(l, n) {
		return 0
	}
	return 1
}

// Has reports whether k is a registered message (single or plural).
func Has(k Key) bool {
	if _, ok := catalogs[PtBR][k]; ok {
		return true
	}
	_, ok := plurals[PtBR][k]
	return ok
}
