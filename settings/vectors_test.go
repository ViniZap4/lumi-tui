package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// specDir is the spec checkout: $LUMI_SPEC, this repo's spec/ submodule
// or the umbrella's spec/. "" when absent.
func specDir() string {
	cands := []string{"../spec", "../../spec"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{s}, cands...)
	}
	for _, c := range cands {
		if fi, err := os.Stat(filepath.Join(c, "vectors", "settings", "migrate.cases.json")); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

func vectorsDir(t *testing.T) string {
	t.Helper()
	d := specDir()
	if d == "" {
		t.Skip("spec/vectors/settings not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
	}
	return filepath.Join(d, "vectors", "settings")
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryMatchesSpec(t *testing.T) {
	d := specDir()
	if d == "" {
		t.Skip("spec not found")
	}
	want, err := os.ReadFile(filepath.Join(d, "settings", "registry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(embedded) {
		t.Fatal("settings/registry.yaml drifted from spec/settings/registry.yaml: cp ../spec/settings/registry.yaml settings/")
	}
}

func fileFrom(m map[string]any) File {
	f := File{Settings: map[string]any{}, Unknown: map[string]any{}, Legacy: map[string]any{}}
	if m == nil {
		return f
	}
	if r, ok := m["registry"].(float64); ok {
		f.Registry = int(r)
	}
	for k, dst := range map[string]map[string]any{"settings": f.Settings, "unknown": f.Unknown, "legacy": f.Legacy} {
		if sub, ok := m[k].(map[string]any); ok {
			for id, v := range sub {
				dst[id] = Norm(v)
			}
		}
	}
	return f
}

func TestMigrateVectors(t *testing.T) {
	dir := vectorsDir(t)
	var doc struct {
		Cases []struct {
			Name        string         `json:"name"`
			Store       string         `json:"store"`
			Legacy      map[string]any `json:"legacy"`
			Existing    map[string]any `json:"existing"`
			LegacyNewer bool           `json:"legacy_newer"`
			Expect      struct {
				Settings    map[string]any `json:"settings"`
				Unknown     map[string]any `json:"unknown"`
				Legacy      map[string]any `json:"legacy"`
				Diagnostics []Diag         `json:"diagnostics"`
			} `json:"expect"`
		} `json:"cases"`
	}
	readJSON(t, filepath.Join(dir, "migrate.cases.json"), &doc)
	reg := Default()
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			var ex *File
			if c.Existing != nil {
				f := fileFrom(c.Existing)
				ex = &f
			}
			legacy := map[string]any{}
			for k, v := range c.Legacy {
				legacy[k] = Norm(v)
			}
			got, diags := Migrate(reg, c.Store, legacy, ex, c.LegacyNewer)
			if !reflect.DeepEqual(got.Settings, Norm(c.Expect.Settings)) {
				t.Errorf("settings: got %v want %v", got.Settings, c.Expect.Settings)
			}
			if !reflect.DeepEqual(got.Unknown, Norm(c.Expect.Unknown)) {
				t.Errorf("unknown: got %v want %v", got.Unknown, c.Expect.Unknown)
			}
			if !reflect.DeepEqual(got.Legacy, Norm(c.Expect.Legacy)) {
				t.Errorf("legacy: got %v want %v", got.Legacy, c.Expect.Legacy)
			}
			if len(diags) != len(c.Expect.Diagnostics) || (len(diags) > 0 && !reflect.DeepEqual(diags, c.Expect.Diagnostics)) {
				t.Errorf("diagnostics: got %v want %v", diags, c.Expect.Diagnostics)
			}
		})
	}
}

func TestSettingsFileVectors(t *testing.T) {
	dir := vectorsDir(t)
	var doc struct {
		Cases []struct {
			Name       string         `json:"name"`
			Kind       string         `json:"kind"`
			Input      map[string]any `json:"input"`
			InputFile  string         `json:"input_file"`
			ExpectFile string         `json:"expect_file"`
		} `json:"cases"`
	}
	readJSON(t, filepath.Join(dir, "settingsfile.cases.json"), &doc)
	reg := Default()
	read := func(t *testing.T, rel string) string {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			switch c.Kind {
			case "serialize":
				out, err := Serialize(reg, fileFrom(c.Input))
				if err != nil {
					t.Fatal(err)
				}
				if want := read(t, c.ExpectFile); out != want {
					t.Errorf("bytes differ\n--- got\n%s--- want\n%s", out, want)
				}
			case "normalize":
				f, err := Parse(reg, read(t, c.InputFile))
				if err != nil {
					t.Fatal(err)
				}
				out, err := Serialize(reg, f)
				if err != nil {
					t.Fatal(err)
				}
				if want := read(t, c.ExpectFile); out != want {
					t.Errorf("bytes differ\n--- got\n%s--- want\n%s", out, want)
				}
			case "parse-error":
				if _, err := Parse(reg, read(t, c.InputFile)); err == nil {
					t.Error("want a parse error")
				}
			}
		})
	}
}

func TestPrecedenceVectors(t *testing.T) {
	dir := vectorsDir(t)
	var doc struct {
		Cases []map[string]any `json:"cases"`
	}
	readJSON(t, filepath.Join(dir, "precedence.cases.json"), &doc)
	reg := Default()
	for _, c := range doc.Cases {
		t.Run(c["name"].(string), func(t *testing.T) {
			id := c["id"].(string)
			row := reg.ByID[id]
			if row == nil {
				t.Fatalf("unknown id %s", id)
			}
			layer := func(k string) map[string]any {
				if v, ok := c[k]; ok {
					return map[string]any{id: v}
				}
				return nil
			}
			got := Resolve(row, layer("device"), layer("account"), layer("book"))
			exp := c["expect"].(map[string]any)
			if !Equal(got.Value, Norm(exp["value"])) || got.Source != exp["source"] {
				t.Errorf("got %+v want %v", got, exp)
			}
			if o, _ := exp["overridden"].(map[string]any); o == nil {
				if got.Overridden != nil {
					t.Errorf("overridden: got %+v want nil", got.Overridden)
				}
			} else if got.Overridden == nil || got.Overridden.Source != o["source"] || !Equal(got.Overridden.Value, Norm(o["value"])) {
				t.Errorf("overridden: got %+v want %v", got.Overridden, o)
			}
		})
	}
}

func TestSearchVectors(t *testing.T) {
	dir := vectorsDir(t)
	var f struct {
		Cases []struct {
			Name, Query, Lang, Platform string
			Expect                      []string
		}
	}
	readJSON(t, filepath.Join(dir, "search.cases.json"), &f)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got := Search(Default(), c.Query, c.Lang, c.Platform)
			if !reflect.DeepEqual(got, c.Expect) {
				t.Fatalf("Search(%q,%s,%s) = %v, want %v", c.Query, c.Lang, c.Platform, got, c.Expect)
			}
		})
	}
}

func TestDeepLinkVectors(t *testing.T) {
	dir := vectorsDir(t)
	var f struct {
		Cases []struct {
			Name, Input, Platform string
			Expect                Link
		}
	}
	readJSON(t, filepath.Join(dir, "deeplink.cases.json"), &f)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := ResolveLink(Default(), c.Input, c.Platform); got != c.Expect {
				t.Fatalf("ResolveLink(%q,%s) = %+v, want %+v", c.Input, c.Platform, got, c.Expect)
			}
		})
	}
}

func TestSectionLabelsCoverRegistry(t *testing.T) {
	for _, s := range Default().Sections {
		if SectionLabels[s]["pt-BR"] == "" || SectionLabels[s]["en"] == "" {
			t.Errorf("section %s lacks a label", s)
		}
	}
}
