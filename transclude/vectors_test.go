package transclude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

// VectorsDir is spec/vectors/transclusion: $LUMI_SPEC/vectors/… when
// set, else this repo's spec/ submodule, else the umbrella's spec/
// (this repo checked out inside it). "" when absent.
func VectorsDir() string {
	cands := []string{"../spec/vectors/transclusion", "../../spec/vectors/transclusion"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{filepath.Join(s, "vectors", "transclusion")}, cands...)
	}
	for _, c := range cands {
		if fi, err := os.Stat(filepath.Join(c, "fragment.cases.json")); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

func loadVector(t *testing.T, name string, v any) string {
	t.Helper()
	dir := VectorsDir()
	if dir == "" {
		t.Skip("spec/vectors/transclusion not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return dir
}

// spec/vectors/transclusion/fragment.cases.json: fragment(body, subpath).
func TestFragmentVectors(t *testing.T) {
	var v struct {
		Cases []struct {
			ID, Fixture string
			MD          *string
			Subpath     string
			Expect      *string
		}
	}
	dir := loadVector(t, "fragment.cases.json", &v)
	for _, c := range v.Cases {
		body := ""
		switch {
		case c.MD != nil:
			body = *c.MD
		default:
			_, b, err := filesystem.ReadRaw(filepath.Join(dir, filepath.FromSlash(c.Fixture)))
			if err != nil {
				t.Fatalf("%s: %v", c.ID, err)
			}
			body = b
		}
		got, ok := Fragment(body, c.Subpath)
		switch {
		case c.Expect == nil && ok:
			t.Errorf("%s: want not found, got %q", c.ID, got)
		case c.Expect != nil && !ok:
			t.Errorf("%s: not found, want %q", c.ID, *c.Expect)
		case c.Expect != nil && got != *c.Expect:
			t.Errorf("%s:\n got %q\nwant %q", c.ID, got, *c.Expect)
		}
	}
}

// spec/vectors/transclusion/slug.cases.json: the heading slug.
func TestSlugVectors(t *testing.T) {
	var v struct {
		Cases []struct{ Text, Slug string }
	}
	loadVector(t, "slug.cases.json", &v)
	for _, c := range v.Cases {
		if got := Slug(c.Text); got != c.Slug {
			t.Errorf("Slug(%q) = %q, want %q", c.Text, got, c.Slug)
		}
	}
}
