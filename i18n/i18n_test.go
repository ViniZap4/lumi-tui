package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

var verbRe = regexp.MustCompile(`%(\[\d+\])?[-+# 0]*\d*(\.\d+)?[a-zA-Z%]`)

func verbs(s string) []string {
	v := verbRe.FindAllString(s, -1)
	// %[2]s and %s count as the same verb; order may differ between languages.
	for i := range v {
		v[i] = regexp.MustCompile(`\[\d+\]`).ReplaceAllString(v[i], "")
	}
	sort.Strings(v)
	return v
}

// TestCatalogParity: the same keys in both catalogs, no empty values,
// the same format verbs, no key registered twice.
func TestCatalogParity(t *testing.T) {
	if len(dupes) > 0 {
		t.Fatalf("keys registered twice: %v", dupes)
	}
	for k, pt := range catalogs[PtBR] {
		en, ok := catalogs[En][k]
		if !ok {
			t.Errorf("%s: missing in en", k)
			continue
		}
		if strings.TrimSpace(pt) == "" || strings.TrimSpace(en) == "" {
			t.Errorf("%s: empty value (pt %q, en %q)", k, pt, en)
		}
		if a, b := verbs(pt), verbs(en); strings.Join(a, " ") != strings.Join(b, " ") {
			t.Errorf("%s: format verbs differ: pt %v en %v", k, a, b)
		}
	}
	for k := range catalogs[En] {
		if _, ok := catalogs[PtBR][k]; !ok {
			t.Errorf("%s: missing in pt-BR", k)
		}
	}
	for k, pt := range plurals[PtBR] {
		en, ok := plurals[En][k]
		if !ok {
			t.Errorf("%s: plural missing in en", k)
			continue
		}
		want := verbs(pt[1])
		for _, f := range []string{pt[0], en[0], en[1]} {
			if strings.TrimSpace(f) == "" {
				t.Errorf("%s: empty plural form", k)
			}
			// a "one" form may spell the count out ("uma nota"), so it
			// may drop the count's verb but never add one.
			if got := verbs(f); len(got) > len(want) {
				t.Errorf("%s: plural form %q has verbs %v, other has %v", k, f, got, want)
			}
		}
		if a, b := verbs(pt[1]), verbs(en[1]); strings.Join(a, " ") != strings.Join(b, " ") {
			t.Errorf("%s: plural verbs differ: pt %v en %v", k, a, b)
		}
	}
}

// TestEveryKeyRegistered parses this package and checks every declared
// Key constant has a message, so a key cannot ship without copy.
func TestEveryKeyRegistered(t *testing.T) {
	fset := token.NewFileSet()
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				id, ok := vs.Type.(*ast.Ident)
				if !ok || id.Name != "Key" {
					continue
				}
				for i, v := range vs.Values {
					lit, ok := v.(*ast.BasicLit)
					if !ok {
						continue
					}
					k := Key(strings.Trim(lit.Value, "\"`"))
					n++
					if !Has(k) {
						t.Errorf("%s (%s) has no message", vs.Names[i].Name, k)
					}
				}
			}
		}
	}
	if n < 10 {
		t.Fatalf("found only %d keys: parser broken?", n)
	}
}

// noSystemLanguages pins SystemLanguages for one test (the real one
// reads the developer's macOS settings).
func noSystemLanguages(t *testing.T, langs ...string) {
	t.Helper()
	old := SystemLanguages
	SystemLanguages = func() []string { return langs }
	t.Cleanup(func() { SystemLanguages = old })
}

func TestDetect(t *testing.T) {
	noSystemLanguages(t)
	t.Setenv("LUMI_LANG", "")
	for _, c := range []struct {
		all, msgs, lang string
		want            Lang
	}{
		{"", "", "pt_BR.UTF-8", PtBR},
		{"", "", "pt_PT", PtBR},
		{"", "", "en_US.UTF-8", En},
		{"", "", "es_AR.UTF-8", En},
		{"", "", "", En},
		{"C", "", "pt_BR.UTF-8", En},
		{"", "pt_BR", "en_US", PtBR},
		{"pt_BR.UTF-8", "en_US", "en_US", PtBR},
	} {
		t.Setenv("LC_ALL", c.all)
		t.Setenv("LC_MESSAGES", c.msgs)
		t.Setenv("LANG", c.lang)
		if got := Detect(); got != c.want {
			t.Errorf("LC_ALL=%q LC_MESSAGES=%q LANG=%q: %s, want %s", c.all, c.msgs, c.lang, got, c.want)
		}
	}
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "pt_BR.UTF-8")
	if Resolve("en") != En || Resolve("pt-BR") != PtBR || Resolve("auto") != PtBR || Resolve("") != PtBR {
		t.Fatal("Resolve")
	}
	if NormalizeSetting("PT-br") != SettingPtBR || NormalizeSetting("xx") != SettingAuto {
		t.Fatal("NormalizeSetting")
	}
}

// LUMI-99: on macOS the terminal's LANG / LC_ALL say en_US whatever the
// system speaks; Automático follows the system's first preferred language
// (as the Lumi app does), LUMI_LANG and the config still win.
func TestDetectFollowsSystemLanguagesBeforeLANG(t *testing.T) {
	t.Setenv("LUMI_LANG", "")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("LANG", "en_US.UTF-8")
	noSystemLanguages(t, "pt-BR", "en-BR")
	if Detect() != PtBR || Resolve("auto") != PtBR {
		t.Fatal("pt-BR first in AppleLanguages: pt-BR over LANG=en_US")
	}
	if Resolve("en") != En {
		t.Fatal("the config's language wins over the system")
	}
	t.Setenv("LUMI_LANG", "en")
	if Detect() != En {
		t.Fatal("LUMI_LANG wins over the system")
	}
	t.Setenv("LUMI_LANG", "")
	noSystemLanguages(t, "en-BR", "fr-BR", "pt-BR")
	t.Setenv("LC_ALL", "pt_BR.UTF-8")
	if Detect() != En {
		t.Fatal("only the first preferred language counts (the app's rule)")
	}
	noSystemLanguages(t)
	if Detect() != PtBR {
		t.Fatal("without a system list, the POSIX variables decide")
	}
}

func TestParseAppleLanguages(t *testing.T) {
	got := parseAppleLanguages("(\n    \"en-BR\",\n    \"pt-BR\"\n)\n")
	if len(got) != 2 || got[0] != "en-BR" || got[1] != "pt-BR" {
		t.Fatalf("%q", got)
	}
	if parseAppleLanguages("") != nil {
		t.Fatal("empty output")
	}
}

func TestPlurals(t *testing.T) {
	defer Set(Current())
	Set(PtBR)
	if N(DurDays, 0) != "0 dias" || N(DurDays, 1) != "1 dia" || N(DurDays, 2) != "2 dias" {
		t.Fatalf("pt: %q %q %q", N(DurDays, 0), N(DurDays, 1), N(DurDays, 2))
	}
	Set(En)
	if N(DurDays, 0) != "0 days" || N(DurDays, 1) != "1 day" || N(DurDays, 2) != "2 days" {
		t.Fatalf("en: %q %q %q", N(DurDays, 0), N(DurDays, 1), N(DurDays, 2))
	}
	// the CLDR categories themselves
	if !PluralOne(PtBR, 0) || !PluralOne(PtBR, 1) || PluralOne(PtBR, 2) || PluralOne(En, 0) || !PluralOne(En, 1) {
		t.Fatal("CLDR one category")
	}
}

func TestDates(t *testing.T) {
	defer Set(Current())
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	cases := []struct {
		at     time.Time
		pt, en string
	}{
		{now.Add(-20 * time.Second), "agora", "just now"},
		{now.Add(-2 * time.Minute), "há 2 min", "2 min ago"},
		{now.Add(-3 * time.Hour), "há 3 h", "3 h ago"},
		{now.Add(-24 * time.Hour), "ontem", "yesterday"},
		{now.Add(-72 * time.Hour), "há 3 dias", "3 days ago"},
		{now.Add(-20 * 24 * time.Hour), "14 nov", "Nov 14"},
	}
	for _, c := range cases {
		Set(PtBR)
		if got := Relative(c.at, now); got != c.pt {
			t.Errorf("pt %v: %q want %q", c.at, got, c.pt)
		}
		Set(En)
		if got := Relative(c.at, now); got != c.en {
			t.Errorf("en %v: %q want %q", c.at, got, c.en)
		}
	}
	Set(PtBR)
	if LongDate(now) != "sexta-feira, 4 de dezembro de 2026" || DayMonthYear(now) != "4 dez 2026" || Since(2*time.Minute) != "há 2 min" {
		t.Fatalf("pt: %q %q %q", LongDate(now), DayMonthYear(now), Since(2*time.Minute))
	}
	Set(En)
	if LongDate(now) != "Friday, December 4, 2026" || DayMonthYear(now) != "Dec 4, 2026" || Since(2*time.Minute) != "2 min ago" {
		t.Fatalf("en: %q %q %q", LongDate(now), DayMonthYear(now), Since(2*time.Minute))
	}
}
