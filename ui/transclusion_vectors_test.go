package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// transclusionVectors is spec/vectors/transclusion ($LUMI_SPEC/vectors/…
// when set, else the spec/ submodule or the umbrella's spec/).
func transclusionVectors(t *testing.T) string {
	t.Helper()
	cands := []string{"../spec/vectors/transclusion", "../../spec/vectors/transclusion"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{filepath.Join(s, "vectors", "transclusion")}, cands...)
	}
	for _, c := range cands {
		if _, err := os.Stat(filepath.Join(c, "expand.cases.json")); err == nil {
			return c
		}
	}
	t.Skip("spec/vectors/transclusion not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
	return ""
}

// spec/vectors/transclusion/expand.cases.json: the depth / cycle /
// limit walk of the TUI's transcluder over the fixture book, resolved
// by the TUI's wikilink router.
func TestTransclusionExpandVectors(t *testing.T) {
	vdir := transclusionVectors(t)
	data, err := os.ReadFile(filepath.Join(vdir, "expand.cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cases []struct {
			ID, Host string
			Expect   []struct {
				Depth               int
				Embed, Status, Note string
			}
		}
	}
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	book := t.TempDir()
	src := filepath.Join(vdir, "fixtures", "book")
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(book, rel)), 0o755); err != nil {
			return err
		}
		mustWrite(t, filepath.Join(book, rel), string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := newTreeModel(t, book)
	for _, c := range v.Cases {
		host := filepath.Join(book, filepath.FromSlash(c.Host))
		body, err := readBody(host)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		var got []string
		tr := m.newTranscluder(host, body, false)
		tr.trace = func(depth int, embed, status, path string) {
			note := ""
			if path != "" {
				rel, _ := filepath.Rel(book, path)
				note = filepath.ToSlash(rel)
			}
			got = append(got, fmt.Sprintf("%d %s %s %s", depth, embed, status, note))
		}
		renderBodyT(m.prose, body, host, 80, false, tr)
		var want []string
		for _, e := range c.Expect {
			want = append(want, fmt.Sprintf("%d %s %s %s", e.Depth, e.Embed, e.Status, e.Note))
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got\n  %s\nwant\n  %s", c.ID, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}
}
