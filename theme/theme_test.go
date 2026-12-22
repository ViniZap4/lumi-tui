package theme

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/themes"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kindstyle"
	"github.com/vinizap/lumi/tui-client/settings"
)

// Every test reads themes from a temporary home, never the real one.
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "lumi-theme-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", tmp)
	os.Setenv("USERPROFILE", tmp)
	i18n.Set(i18n.PtBR)
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

// specFile reads a file of the spec checkout ($LUMI_SPEC, this repo's
// spec/ or the umbrella's).
func specFile(t *testing.T, name string) []byte {
	t.Helper()
	dirs := []string{"../spec", "../../spec"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		dirs = append([]string{s}, dirs...)
	}
	for _, d := range dirs {
		if b, err := os.ReadFile(filepath.Join(d, name)); err == nil {
			return b
		}
	}
	t.Skip("spec checkout not found: " + name)
	return nil
}

func sameCatalog(t *testing.T, from string, c *themes.Catalog) {
	t.Helper()
	regen := " (go generate ./theme)"
	if c.Defaults.Dark != DefaultDark || c.Defaults.Light != DefaultLight || len(c.Themes) != len(builtins) || len(c.Families) != len(families) {
		t.Fatalf("%s: defaults or counts drifted%s", from, regen)
	}
	for i, f := range c.Families {
		if families[i] != (Family{f.ID, Text(struct{ PtBR, En string }{f.Name.PtBR, f.Name.En})}) {
			t.Errorf("%s: family %s drifted%s", from, f.ID, regen)
		}
	}
	for i := range c.Themes {
		w, g := &c.Themes[i], &builtins[i]
		f := w.File()
		if w.Pair != nil {
			f.Pair = *w.Pair
		}
		desc := Text{}
		if w.Description != nil {
			desc = Text{w.Description.PtBR, w.Description.En}
		}
		if !reflect.DeepEqual(f, g.file()) || g.Name != (Text{w.Name.PtBR, w.Name.En}) || g.Description != desc ||
			g.Family != w.Family || g.Group != w.Group || !slices.Equal(g.Search, w.Search) || !slices.Equal(g.Aliases, w.Aliases) {
			t.Errorf("%s: %s drifted%s", from, w.ID, regen)
		}
	}
}

// The generated table is the shared catalogue, field by field, and so is
// the copy the pinned reference uses for `extends`.
func TestCatalogMatchesSpec(t *testing.T) {
	sameCatalog(t, "pinned lumi-spec", themes.Default())
	c, err := themes.ParseCatalog(specFile(t, "themes/catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	sameCatalog(t, "spec/themes/catalog.json", c)
	if credits != string(specFile(t, "themes/CREDITS.md")) || licenses != string(specFile(t, "themes/LICENSES.md")) {
		t.Error("the credits drifted (go generate ./theme)")
	}
}

// near: the same colour within 1 per channel (vectors/themes/README.md).
func near(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) != 7 || len(b) != 7 {
		return false
	}
	for i := 1; i < 7; i += 2 {
		x, e1 := strconv.ParseInt(a[i:i+2], 16, 32)
		y, e2 := strconv.ParseInt(b[i:i+2], 16, 32)
		if e1 != nil || e2 != nil || x-y > 1 || y-x > 1 {
			return false
		}
	}
	return true
}

func (t *Theme) slots() map[string]lipgloss.Color {
	return map[string]lipgloss.Color{"background": t.Background, "overlay": t.OverlayBg, "selected": t.SelectedBg, "text": t.Text,
		"text-dim": t.TextDim, "muted": t.Muted, "border": t.Border, "separator": t.Separator, "primary": t.Primary,
		"secondary": t.Secondary, "accent": t.Accent, "success": t.Success, "warning": t.Warning, "error": t.Error, "info": t.Info}
}

// Vectors: ink-4 and the tones of every built-in, as drawn here.
func TestBuiltinVectors(t *testing.T) {
	var f struct {
		Themes []struct {
			ID    string
			Ink4  string `json:"ink-4"`
			Tones map[string]themes.Tone
		}
	}
	if err := json.Unmarshal(specFile(t, "vectors/themes/builtin.json"), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Themes) != len(builtins) {
		t.Fatalf("%d vectors, %d built-ins", len(f.Themes), len(builtins))
	}
	for i, w := range f.Themes {
		th := builtins[i].theme()
		if th.ID != w.ID || !near(string(th.Ink4), w.Ink4) {
			t.Errorf("%s: ink-4 %s, want %s", w.ID, th.Ink4, w.Ink4)
		}
		for tone, c := range w.Tones {
			if !near(string(th.tones[tone]), c.Text) {
				t.Errorf("%s: tone %s = %s, want %s", w.ID, tone, th.tones[tone], c.Text)
			}
			if !near(string(th.On(lipgloss.Color(c.Icon))), c.On) || !near(string(th.On(lipgloss.Color(c.Strong))), c.OnStrong) {
				t.Errorf("%s: ink on %s", w.ID, tone)
			}
		}
		for i, k := range slotNames {
			if string(th.slots()[k]) != builtins[slices.IndexFunc(builtins, func(b Builtin) bool { return b.ID == w.ID })].Slots[i] {
				t.Errorf("%s: %s was changed when drawn", w.ID, k)
			}
		}
	}
}

// The ids people have in their settings keep giving their own theme.
func TestOldIDsKeepResolving(t *testing.T) {
	for _, id := range []string{"tokyo-night", "tokyo-day", "catppuccin-mocha", "catppuccin-latte", "dracula", "lgbt-dark",
		"lgbt-light", "trans-dark", "trans-light", "transfem", "transmasc", "obsidian"} {
		if got := Resolve("dark", id, "lumi-dia"); got.ID != id {
			t.Errorf("%s draws %s", id, got.ID)
		}
	}
}

// Success is the theme's own slot on every theme, and every tone reads as
// text (4.5:1) on the page and on what floats over it.
func TestTonesFollowTheTheme(t *testing.T) {
	for i := range builtins {
		Current = builtins[i].theme()
		if !near(string(Current.Success), builtins[i].Slots[11]) || slotNames[11] != "success" {
			t.Errorf("%s: success", Current.ID)
		}
		for _, tone := range []string{"primary", "secondary", "accent", "success", "warning", "danger", "info", "1", "2", "3", "4", "5", "6"} {
			for _, on := range []lipgloss.Color{Current.Background, Current.OverlayBg} {
				if r := themes.Contrast(string(Tone(tone)), string(on)); r < 4.5 {
					t.Errorf("%s: %s is %.2f:1", Current.ID, tone, r)
				}
			}
			if tone[0] > '9' {
				if r := themes.Contrast(string(Tone(tone+"-strong")), string(Current.Background)); r < 3 {
					t.Errorf("%s: %s-strong is %.2f:1", Current.ID, tone, r)
				}
			}
		}
	}
	if Tone("ink") != Current.Text || Tone("nope") != Current.Text || Tone("muted") != Current.TextDim {
		t.Error("ink, muted or an unknown tone")
	}
}

// 16 colours take the fixed column of SPEC-CORES-TIPOS §2, and what was
// quiet or an error never lands on the page's colour.
func TestSixteenColours(t *testing.T) {
	for i := range builtins {
		Current = builtins[i].theme().ANSI16()
		for _, tone := range []string{"primary", "secondary", "accent", "success", "warning", "danger", "info", "muted", "danger-strong", "info-strong", "1", "6"} {
			if want := strconv.Itoa(kindstyle.ANSI16(tone)); string(Tone(tone)) != want {
				t.Fatalf("%s: %s = %s, want %s", Current.ID, tone, Tone(tone), want)
			}
		}
		for k, c := range Current.slots() {
			page := k == "background" || k == "overlay"
			if n, err := strconv.Atoi(string(c)); err != nil || n > 15 || !page && c == Current.Background {
				t.Fatalf("%s: %s = %q", Current.ID, k, c)
			}
		}
	}
	m := builtins[0].theme().Monochrome()
	for k, c := range m.slots() {
		if c != "" {
			t.Errorf("NO_COLOR: %s = %q", k, c)
		}
	}
	if m.On("") != "" || m.ID != builtins[0].ID {
		t.Error("NO_COLOR: ink on a fill, id")
	}
}

type vectorCase struct {
	Name, Stem, Text string
	Pad              int
	Expect           struct {
		File             *themes.File
		Theme            *themes.Theme
		Errors, Warnings []Diag
	}
}

func textCases(t *testing.T, name string) []vectorCase {
	var f struct{ Cases []vectorCase }
	if err := json.Unmarshal(specFile(t, "vectors/themes/"+name+".cases.json"), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) == 0 {
		t.Fatal("no cases")
	}
	return f.Cases
}

// load writes the case as a file and reads it the way the app does.
func (c vectorCase) load(t *testing.T) *fileEntry {
	if c.Stem == "" {
		c.Stem = "case"
	}
	p := filepath.Join(t.TempDir(), "x.yaml")
	if err := os.WriteFile(p, []byte(c.Text+strings.Repeat("#", max(0, c.Pad-len(c.Text)))), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := ReadFile(p)
	return newEntry(c.Stem+".yaml", "", data, err)
}

func sameDiags(a, b []Diag) bool {
	return slices.EqualFunc(a, b, func(x, y Diag) bool {
		ok := near(x.To, y.To) && math.Abs(x.Ratio-y.Ratio) <= 0.0101
		x.To, y.To, x.Ratio, y.Ratio = "", "", 0, 0
		return ok && x == y
	})
}

func TestParseVectors(t *testing.T) {
	for _, c := range textCases(t, "parse") {
		e := c.load(t)
		g, _ := json.Marshal(e.file)
		w, _ := json.Marshal(c.Expect.File)
		if string(g) != string(w) || !sameDiags(e.errs, c.Expect.Errors) || !sameDiags(e.warns, c.Expect.Warnings) {
			t.Errorf("%s:\n got  %s %v %v\n want %s %v %v", c.Name, g, e.errs, e.warns, w, c.Expect.Errors, c.Expect.Warnings)
		}
	}
}

func TestResolveVectors(t *testing.T) {
	for _, c := range textCases(t, "resolve") {
		e := c.load(t)
		th := e.load()
		if !sameDiags(e.errs, c.Expect.Errors) || !sameDiags(e.warns, c.Expect.Warnings) || (th == nil) != (c.Expect.Theme == nil) {
			t.Errorf("%s: %v %v", c.Name, e.errs, e.warns)
			continue
		}
		if w := c.Expect.Theme; w != nil {
			for k, v := range w.Slots {
				if !near(string(th.slots()[k]), v) {
					t.Errorf("%s: %s = %s, want %s", c.Name, k, th.slots()[k], v)
				}
			}
			for i, v := range w.Logo {
				if !near(string(th.LogoColors[i]), v) {
					t.Errorf("%s: logo %d", c.Name, i)
				}
			}
			for tone, v := range w.Tones {
				if !near(string(th.tones[tone]), v.Text) {
					t.Errorf("%s: tone %s = %s, want %s", c.Name, tone, th.tones[tone], v.Text)
				}
			}
			if !near(string(th.Ink4), w.Ink4) || th.FillBackground != w.Fill || e.state().Dark != (w.Appearance == "dark") || e.file.ID != w.ID {
				t.Errorf("%s: ink-4, fill, appearance or id", c.Name)
			}
		}
	}
}

// Older terminal files: the same warnings as everywhere, the derived slots
// of the vectors, and what the file writes drawn as written.
func TestLegacyVectors(t *testing.T) {
	for _, c := range textCases(t, "legacy") {
		e := c.load(t)
		th := e.load()
		if !sameDiags(e.errs, c.Expect.Errors) || !sameDiags(e.warns, c.Expect.Warnings) || (th == nil) != (c.Expect.Theme == nil) {
			t.Errorf("%s: %v %v", c.Name, e.errs, e.warns)
			continue
		}
		if th == nil {
			continue
		}
		for k, v := range c.Expect.Theme.Slots {
			got := string(th.slots()[k])
			ansi, written := e.raw[k]
			switch {
			case ansi != "":
				if got != ansi {
					t.Errorf("%s: %s = %s, the file writes ANSI %s", c.Name, k, got, ansi)
				}
			case written:
				if got != e.file.Slots[k] {
					t.Errorf("%s: %s = %s, the file writes %s", c.Name, k, got, e.file.Slots[k])
				}
			case !near(got, v):
				t.Errorf("%s: %s = %s, want %s", c.Name, k, got, v)
			}
		}
	}
}

func TestLegacyDrawnAsWritten(t *testing.T) {
	src := "# mine\nname: \"Meu Tema\"\nis_dark: true\n  background: #101010\nprimary: 5\nprimary: '4'\ntext_dim: #333\nerror: vermelho\nsecondary: 300\nlogo_colors:\n  - \"208\"\n  - nope\n  - #112233\n"
	e := newEntry("x.yaml", "", []byte(src), nil)
	th := e.load()
	if th == nil || e.file.ID != "Meu Tema" || !th.IsDark {
		t.Fatalf("%+v", e.errs)
	}
	if th.Primary != "4" || th.tones["primary"] != "4" || th.TextDim != "#333333" || th.LogoColors[0] != "208" ||
		th.LogoColors[1] != "#112233" || th.LogoColors[2] != "208" || th.tones["2"] != "#112233" {
		t.Errorf("not as written: %+v", th)
	}
	for _, c := range []lipgloss.Color{th.Error, th.Secondary} {
		if len(c) != 7 {
			t.Errorf("an unusable colour is derived, got %q", c)
		}
	}
	if th.On("4") != "15" || th.On("208") != "#101010" {
		t.Errorf("ink on ANSI fills: %q %q", th.On("4"), th.On("208"))
	}
	if d := newEntry("y.yaml", "", []byte("name: x\nprimary: 1\nprimary: #abcdef\n"), nil).load(); d.Primary != "#abcdef" {
		t.Errorf("the last value wins: %s", d.Primary)
	}
}

// Every code has the shared text in both languages.
func TestMessagesMatchSpec(t *testing.T) {
	var m struct {
		Errors, Warnings, Notices []struct {
			Code string
			En   string
			Pt   string `json:"pt-BR"`
		}
	}
	if err := json.Unmarshal(specFile(t, "vectors/themes/messages.json"), &m); err != nil {
		t.Fatal(err)
	}
	notes := map[string]i18n.Key{"shadowed": i18n.ThemeNoteShadowed, "replaces": i18n.ThemeNoteReplaces, "missing": i18n.ThemeNoteMissing}
	for _, g := range []struct {
		list []struct {
			Code string
			En   string
			Pt   string `json:"pt-BR"`
		}
		keys map[string]i18n.Key
	}{{m.Errors, errorKeys}, {m.Warnings, warningKeys}, {m.Notices, notes}} {
		if len(g.list) != len(g.keys) {
			t.Errorf("%d codes, %d here", len(g.list), len(g.keys))
		}
		for _, x := range g.list {
			k, ok := g.keys[x.Code]
			if !ok || i18n.TIn(i18n.PtBR, k) != x.Pt || i18n.TIn(i18n.En, k) != x.En {
				t.Errorf("%s: drifted from the spec", x.Code)
			}
		}
	}
	if s := ErrorText(Diag{Code: "bad_color", Line: 7, Key: "primary", Value: "{key}\x1b[31m"}); s != "Linha 7: \"{key}\ufffd[31m\" não é uma cor para primary. Use #rrggbb." {
		t.Error(s)
	}
	if s := ErrorText(Diag{Code: "bad_value", Key: "logo", Value: "7"}); s != "\"7\" não serve para logo." {
		t.Error(s)
	}
	if s := ErrorText(Diag{Code: "bad_id", Value: "7"}); !strings.HasPrefix(s, "O id só") {
		t.Error(s)
	}
}

// With the registry's version 5 the defaults of the settings are the
// catalogue's (SPEC-THEMES §8.0).
func TestRegistryDefaultsAreTheCatalogues(t *testing.T) {
	reg := settings.Default()
	if reg.Version < 5 {
		t.Skipf("registry version %d: the new defaults come with 5", reg.Version)
	}
	if d, l := reg.ByID["appearance.theme-dark"].Default, reg.ByID["appearance.theme-light"].Default; d != DefaultDark || l != DefaultLight {
		t.Errorf("%v / %v, want %s / %s", d, l, DefaultDark, DefaultLight)
	}
}
