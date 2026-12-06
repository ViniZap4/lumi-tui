// Ported from spec/go/settings/ui.go; vectors_test.go holds it to the shared vectors.
package settings

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Reference implementation of the S2 screen contract (docs/SPEC-SETTINGS.md
// §7.1 search and §7.8 deep links). Clients port it and are held to
// vectors/settings/{search,deeplink}.cases.json.

// SectionLabels are the taxonomy labels of SPEC-SETTINGS §2.
var SectionLabels = map[string]map[string]string{
	"general":    {"pt-BR": "Geral", "en": "General"},
	"appearance": {"pt-BR": "Aparência", "en": "Appearance"},
	"editor":     {"pt-BR": "Editor", "en": "Editor"},
	"keyboard":   {"pt-BR": "Teclado", "en": "Keyboard"},
	"books":      {"pt-BR": "Livros", "en": "Books"},
	"accounts":   {"pt-BR": "Contas e servidores", "en": "Accounts & servers"},
	"ai":         {"pt-BR": "IA", "en": "AI"},
	"sync":       {"pt-BR": "Sincronização", "en": "Sync"},
	"privacy":    {"pt-BR": "Privacidade", "en": "Privacy"},
	"about":      {"pt-BR": "Sobre", "en": "About"},
}

var foldMap = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// Fold is the search and link normalisation: lower case, the Latin accents
// of pt-BR/es/en removed (same result as NFD without combining marks),
// whitespace runs collapsed, ends trimmed.
func Fold(s string) string {
	return strings.Join(strings.Fields(foldMap.Replace(strings.ToLower(s))), " ")
}

func (r *Row) onPlatform(p string) bool {
	if p == "" || len(r.Platforms) == 0 {
		return true
	}
	for _, x := range r.Platforms {
		if x == p {
			return true
		}
	}
	return false
}

func (r *Registry) sectionVisible(sec, platform string) bool {
	for _, row := range r.Rows {
		if row.Section == sec && !row.Hidden && row.onPlatform(platform) {
			return true
		}
	}
	return false
}

func (r *Registry) sectionIndex(sec string) int {
	for i, s := range r.Sections {
		if s == sec {
			return i
		}
	}
	return len(r.Sections)
}

// Search returns the ids that match query, in display order: by section
// (taxonomy order), then match tier, then registry order. Only rows on the
// platform ("" = all) are searched. Tier 0: the folded query is a substring
// of the folded label or id. Tier 1: every query word is in label+id.
// Tier 2: every query word is in label+id+help. Label and help are in lang
// ("pt-BR" or "en"); the other language is never searched. An empty query
// returns every row of the platform in registry order.
func Search(reg *Registry, query, lang, platform string) []string {
	q := Fold(query)
	words := strings.Fields(q)
	type hit struct {
		id        string
		sec, tier int
		idx       int
	}
	var hits []hit
	for i, row := range reg.Rows {
		if row.Hidden || !row.onPlatform(platform) {
			continue
		}
		label := Fold(row.Label[lang])
		id := Fold(row.ID)
		help := Fold(row.Help[lang])
		tier := 0
		if q != "" {
			head := label + " " + id
			switch {
			case strings.Contains(label, q) || strings.Contains(id, q):
				tier = 0
			case allIn(words, head):
				tier = 1
			case allIn(words, head+" "+help):
				tier = 2
			default:
				continue
			}
		}
		hits = append(hits, hit{row.ID, reg.sectionIndex(row.Section), tier, i})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].sec != hits[j].sec {
			return hits[i].sec < hits[j].sec
		}
		if hits[i].tier != hits[j].tier {
			return hits[i].tier < hits[j].tier
		}
		return hits[i].idx < hits[j].idx
	})
	out := []string{}
	for _, h := range hits {
		out = append(out, h.id)
	}
	return out
}

func allIn(words []string, hay string) bool {
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// Link is the result of resolving a settings deep link.
type Link struct {
	Target  string `json:"target"`            // root | section | row | invalid
	Section string `json:"section,omitempty"` // section id (section, row, and a fallback to a section)
	ID      string `json:"id,omitempty"`      // row id (row)
	Notice  string `json:"notice,omitempty"`  // "unknown-setting" when the argument matched nothing
}

var argRe = regexp.MustCompile(`^[\p{L}\p{N} .\-]{1,64}$`)

// ResolveLink resolves an ex command (":settings [arg]"), a lumi:// URL
// ("lumi://settings[/arg]") or a web hash ("#/settings[/arg]") against the
// registry on platform. See SPEC-SETTINGS §7.8.
func ResolveLink(reg *Registry, input, platform string) Link {
	var arg string
	switch {
	case strings.HasPrefix(input, ":settings") && (len(input) == 9 || input[9] == ' '):
		arg = strings.TrimSpace(input[9:])
	case strings.HasPrefix(input, "lumi://"):
		u, err := url.Parse(input)
		if err != nil || u.Scheme != "lumi" || u.Host != "settings" || u.RawQuery != "" || u.Fragment != "" ||
			u.User != nil || u.ForceQuery || strings.Contains(input, "#") || strings.Contains(input, "?") {
			return Link{Target: "invalid"}
		}
		p := strings.TrimPrefix(u.Path, "/")
		if strings.Contains(p, "/") {
			return Link{Target: "invalid"}
		}
		arg = p
	case input == "#/settings" || strings.HasPrefix(input, "#/settings/"):
		p := strings.TrimPrefix(strings.TrimPrefix(input, "#/settings"), "/")
		if strings.Contains(p, "/") {
			return Link{Target: "invalid"}
		}
		dec, err := url.PathUnescape(p)
		if err != nil {
			return Link{Target: "invalid"}
		}
		arg = dec
	default:
		return Link{Target: "invalid"}
	}
	if arg == "" {
		return Link{Target: "root"}
	}
	if !argRe.MatchString(arg) {
		return Link{Target: "invalid"}
	}
	a := Fold(arg)
	// 1. exact row id
	if row, ok := reg.ByID[a]; ok && row.onPlatform(platform) {
		return Link{Target: "row", Section: row.Section, ID: row.ID}
	}
	// 2. section id or label (either language)
	for _, sec := range reg.Sections {
		l := SectionLabels[sec]
		if a == sec || a == Fold(l["pt-BR"]) || a == Fold(l["en"]) {
			if reg.sectionVisible(sec, platform) {
				return Link{Target: "section", Section: sec}
			}
			return Link{Target: "root", Notice: "unknown-setting"}
		}
	}
	// 3. unique id suffix ("vim" is not unique: editor.vim wins as exact
	// suffix only when one row ends with ".vim"; "editor.vim.block-cursor"
	// does not).
	var found *Row
	n := 0
	for _, row := range reg.Rows {
		if row.onPlatform(platform) && strings.HasSuffix(row.ID, "."+a) {
			found = row
			n++
		}
	}
	if n == 1 {
		return Link{Target: "row", Section: found.Section, ID: found.ID}
	}
	// 4. unknown: fall back to the section named by the id's prefix, else root
	if i := strings.Index(a, "."); i > 0 {
		if _, ok := SectionLabels[a[:i]]; ok && reg.sectionVisible(a[:i], platform) {
			return Link{Target: "section", Section: a[:i], Notice: "unknown-setting"}
		}
	}
	return Link{Target: "root", Notice: "unknown-setting"}
}

// OnPlatform reports whether the row ships on platform ("" = all).
func (r *Row) OnPlatform(p string) bool { return r.onPlatform(p) }

// SectionVisible reports whether the section has a row on platform.
func (r *Registry) SectionVisible(sec, platform string) bool { return r.sectionVisible(sec, platform) }
