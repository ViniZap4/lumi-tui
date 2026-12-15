package kindstyle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// vectors reads spec/vectors/kindstyle/<name> into v, skipping when the
// spec checkout is absent (standalone clone of lumi-tui).
func vectors(t *testing.T, name string, v any) {
	t.Helper()
	cands := []string{"../spec/vectors/kindstyle", "../../spec/vectors/kindstyle"}
	if d := os.Getenv("LUMI_SPEC"); d != "" {
		cands = append([]string{filepath.Join(d, "vectors", "kindstyle")}, cands...)
	}
	for _, d := range cands {
		b, err := os.ReadFile(filepath.Join(d, name))
		if err != nil {
			continue
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return
	}
	t.Skip("spec/vectors/kindstyle not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
}

type jItem struct {
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Meta  Meta   `json:"meta"`
}

type jBook struct {
	TemplatesFolder string      `json:"templates_folder"`
	DailyFolder     string      `json:"daily_folder"`
	IssueTypes      []IssueType `json:"issue_types"`
	Folders         []Folder    `json:"folders"`
}

func (b jBook) book() Book {
	return Book{TemplatesFolder: b.TemplatesFolder, DailyFolder: b.DailyFolder, IssueTypes: b.IssueTypes, Folders: b.Folders}
}

type jStyle struct {
	Kind         string `json:"kind"`
	Type         string `json:"type"`
	Icon         string `json:"icon"`
	Tone         string `json:"tone"`
	Unregistered bool   `json:"unregistered"`
}

func TestTonesVectors(t *testing.T) {
	var f struct {
		Tones []struct {
			Tone   string  `json:"tone"`
			ANSI16 *int    `json:"ansi16"`
			NoCol  *string `json:"no_color"`
		} `json:"tones"`
		Strong struct {
			AppliesTo []string       `json:"applies_to"`
			ANSI16    map[string]int `json:"ansi16"`
			NoColor   string         `json:"no_color"`
		} `json:"strong"`
		Palette struct {
			ANSI16 map[string]int `json:"ansi16"`
		} `json:"palette"`
		Validate []struct {
			V  string `json:"v"`
			OK bool   `json:"ok"`
		} `json:"validate"`
	}
	vectors(t, "tones.json", &f)
	for _, c := range f.Validate {
		if ValidTone(c.V) != c.OK {
			t.Errorf("ValidTone(%q) = %v, want %v", c.V, !c.OK, c.OK)
		}
	}
	for _, x := range f.Tones {
		want := -1
		if x.ANSI16 != nil {
			want = *x.ANSI16
		}
		if got := ANSI16(x.Tone); got != want {
			t.Errorf("ANSI16(%s) = %d, want %d", x.Tone, got, want)
		}
		wantNC := ""
		if x.NoCol != nil {
			wantNC = *x.NoCol
		}
		if got := NoColorAttr(x.Tone); got != wantNC {
			t.Errorf("NoColorAttr(%s) = %q, want %q", x.Tone, got, wantNC)
		}
	}
	for _, b := range f.Strong.AppliesTo {
		if got := ANSI16(b + "-strong"); got != f.Strong.ANSI16[b] {
			t.Errorf("ANSI16(%s-strong) = %d, want %d", b, got, f.Strong.ANSI16[b])
		}
		if NoColorAttr(b+"-strong") != f.Strong.NoColor {
			t.Errorf("NoColorAttr(%s-strong)", b)
		}
	}
	for k, v := range f.Palette.ANSI16 {
		if ANSI16(k) != v {
			t.Errorf("ANSI16(%s) = %d, want %d", k, ANSI16(k), v)
		}
	}
}

func TestKindsVectors(t *testing.T) {
	var f struct {
		Kinds []struct {
			Kind, Icon, SF, Nerd, ASCII, Tone string
		} `json:"kinds"`
		IssueTypes []struct {
			ID, Name, Icon, Tone, Registry string
		} `json:"issue_types"`
		NewIcons []struct {
			ID, SF, Nerd, ASCII string
		} `json:"new_icons"`
		FolderIcons []struct {
			ID, SF, Nerd, ASCII string
		} `json:"folder_icons"`
	}
	vectors(t, "kinds.json", &f)
	hex := func(r rune) string { return strconv.FormatInt(int64(r), 16) }
	if len(f.Kinds) != len(Kinds) {
		t.Fatalf("%d kinds, vectors %d", len(Kinds), len(f.Kinds))
	}
	for i, v := range f.Kinds {
		d := Kinds[i]
		if d.Kind != v.Kind || d.Icon != v.Icon || d.SF != v.SF || hex(d.Nerd) != v.Nerd || d.ASCII != v.ASCII || d.Tone != v.Tone {
			t.Errorf("kind %d: %+v, vectors %+v", i, d, v)
		}
	}
	if len(f.IssueTypes) != len(IssueDefaults) {
		t.Fatalf("%d issue defaults, vectors %d", len(IssueDefaults), len(f.IssueTypes))
	}
	for i, v := range f.IssueTypes {
		d := IssueDefaults[i]
		if d.ID != v.ID || d.Name != v.Name || d.Icon != v.Icon || d.Tone != v.Tone || d.Registry != v.Registry {
			t.Errorf("issue type %d: %+v, vectors %+v", i, d, v)
		}
	}
	check := func(name string, got []IconDef, want []struct{ ID, SF, Nerd, ASCII string }) {
		if len(got) != len(want) {
			t.Fatalf("%s: %d, vectors %d", name, len(got), len(want))
		}
		for i, v := range want {
			d := got[i]
			if d.ID != v.ID || d.SF != v.SF || hex(d.Nerd) != v.Nerd || d.ASCII != v.ASCII {
				t.Errorf("%s %d: %+v, vectors %+v", name, i, d, v)
			}
		}
	}
	check("new_icons", NewIssueIcons, f.NewIcons)
	check("folder_icons", FolderIcons, f.FolderIcons)
}

func TestResolveVectors(t *testing.T) {
	var f struct {
		Cases []struct {
			Name   string `json:"name"`
			Item   jItem  `json:"item"`
			Book   jBook  `json:"book"`
			Expect jStyle `json:"expect"`
		} `json:"cases"`
	}
	vectors(t, "resolve.cases.json", &f)
	for _, c := range f.Cases {
		got := KindOf(Item{Path: c.Item.Path, IsDir: c.Item.IsDir, Meta: c.Item.Meta}, c.Book.book())
		want := Style{Kind: c.Expect.Kind, Type: c.Expect.Type, Icon: c.Expect.Icon, Tone: c.Expect.Tone, Unregistered: c.Expect.Unregistered}
		if got != want {
			t.Errorf("%s: %+v, want %+v", c.Name, got, want)
		}
	}
}

func TestToneCasesVectors(t *testing.T) {
	var f struct {
		Issue []struct {
			Name     string      `json:"name"`
			Type     string      `json:"type"`
			Registry []IssueType `json:"registry"`
			Expect   jStyle      `json:"expect"`
		} `json:"issue"`
		Folder []struct {
			Name    string   `json:"name"`
			Path    string   `json:"path"`
			Folders []Folder `json:"folders"`
			Expect  jStyle   `json:"expect"`
		} `json:"folder"`
		Validate []struct {
			Name    string           `json:"name"`
			Folders []map[string]any `json:"folders"`
			OK      bool             `json:"ok"`
		} `json:"validate_folders"`
		Rewrite []struct {
			Name    string   `json:"name"`
			Folders []Folder `json:"folders"`
			From    string   `json:"from"`
			To      *string  `json:"to"`
			Expect  []Folder `json:"expect"`
		} `json:"rewrite"`
	}
	vectors(t, "tone.cases.json", &f)
	for _, c := range f.Issue {
		got := IssueStyle(c.Type, c.Registry)
		want := Style{Icon: c.Expect.Icon, Tone: c.Expect.Tone, Unregistered: c.Expect.Unregistered}
		if got != want {
			t.Errorf("issue %s: %+v, want %+v", c.Name, got, want)
		}
	}
	for _, c := range f.Folder {
		icon, tone := FolderStyle(c.Path, c.Folders)
		if icon != c.Expect.Icon || tone != c.Expect.Tone {
			t.Errorf("folder %s: %s %s, want %s %s", c.Name, icon, tone, c.Expect.Icon, c.Expect.Tone)
		}
	}
	for _, c := range f.Validate {
		if msg := ValidateFolderStyles(c.Folders); (msg == "") != c.OK {
			t.Errorf("validate %s: %q, want ok=%v", c.Name, msg, c.OK)
		}
	}
	for _, c := range f.Rewrite {
		got, _ := json.Marshal(RewriteFolders(c.Folders, c.From, c.To))
		want, _ := json.Marshal(c.Expect)
		if string(got) != string(want) {
			t.Errorf("rewrite %s: %s, want %s", c.Name, got, want)
		}
	}
}

func TestLinkIconVectors(t *testing.T) {
	var f struct {
		Book struct {
			Files []jItem `json:"files"`
			jBook
		} `json:"book"`
		Cases []struct {
			Name string `json:"name"`
			From string `json:"from"`
			Link struct {
				T         string `json:"t"`
				Href      string `json:"href"`
				Target    string `json:"target"`
				Heading   string `json:"heading"`
				Embed     bool   `json:"embed"`
				InCode    bool   `json:"in_code"`
				ImageOnly bool   `json:"image_only"`
			} `json:"link"`
			Resolution *struct {
				Path      string `json:"path"`
				Ambiguous bool   `json:"ambiguous"`
				KindKnown *bool  `json:"kind_known"`
			} `json:"resolution"`
			Settings *struct {
				LinkKindIcons *bool `json:"link_kind_icons"`
				KindTones     *bool `json:"kind_tones"`
			} `json:"settings"`
			Expect *struct {
				Icon  string `json:"icon"`
				Tone  string `json:"tone"`
				Style string `json:"style"`
				Dash  bool   `json:"dash"`
			} `json:"expect"`
		} `json:"cases"`
	}
	vectors(t, "linkicon.cases.json", &f)
	idx := map[string]Item{}
	for _, it := range f.Book.Files {
		idx[it.Path] = Item{Path: it.Path, IsDir: it.IsDir, Meta: it.Meta}
	}
	lookup := func(p string) (Item, bool) { it, ok := idx[p]; return it, ok }
	book := f.Book.book()
	for _, c := range f.Cases {
		var res *Resolution
		if c.Resolution != nil {
			res = &Resolution{Path: c.Resolution.Path, Ambiguous: c.Resolution.Ambiguous, KindKnown: c.Resolution.KindKnown}
		}
		var set LinkSettings
		if s := c.Settings; s != nil {
			set.LinkKindIconsOff = s.LinkKindIcons != nil && !*s.LinkKindIcons
			set.KindTonesOff = s.KindTones != nil && !*s.KindTones
		}
		l := c.Link
		got := LinkIconFor(c.From, Link{T: l.T, Href: l.Href, Target: l.Target, Heading: l.Heading, Embed: l.Embed, InCode: l.InCode, ImageOnly: l.ImageOnly}, res, lookup, book, set)
		switch {
		case c.Expect == nil && got != nil:
			t.Errorf("%s: %+v, want none", c.Name, *got)
		case c.Expect != nil && got == nil:
			t.Errorf("%s: none, want %+v", c.Name, *c.Expect)
		case c.Expect != nil && (got.Icon != c.Expect.Icon || got.Tone != c.Expect.Tone || got.Style != c.Expect.Style || got.Dash != c.Expect.Dash):
			t.Errorf("%s: %+v, want %+v", c.Name, *got, *c.Expect)
		}
	}
}

// SPEC-ENTERPRISE §8: a restricted folder is the lock, whatever its style;
// the match is the folder itself, case-folded.
func TestRestrictedFolderKind(t *testing.T) {
	b := Book{Restricted: []string{"RH"}, Folders: []Folder{{Path: "RH", Icon: "folder.star", Tone: "danger"}}}
	if got := KindOf(Item{Path: "rh/", IsDir: true}, b); got != Restricted {
		t.Fatalf("RH: %+v", got)
	}
	if got := KindOf(Item{Path: "RH/Sub", IsDir: true}, b); got.Kind != "folder" {
		t.Fatalf("a sub-folder of RH: %+v", got)
	}
	if got := KindOf(Item{Path: "RH2", IsDir: true}, b); got.Kind != "folder" {
		t.Fatalf("RH2: %+v", got)
	}
}
