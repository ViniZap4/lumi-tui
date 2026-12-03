package booktpl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

func isolate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}

func TestLocal(t *testing.T) {
	root := t.TempDir()
	if s, err := Local(root); err != nil || s.Folder != "" || s.Rules != nil {
		t.Fatalf("missing file: %+v %v", s, err)
	}
	os.MkdirAll(filepath.Join(root, ".lumi"), 0o755)
	os.WriteFile(filepath.Join(root, ".lumi", "book.yaml"), []byte("timezone: UTC\ntemplates:\n  folder: /_tpl/\nrules:\n  - folder: /Projetos/\n    template: Modelos/P\n    promote_target: true\n"), 0o644)
	s, err := Local(root)
	if err != nil || s.Folder != "_tpl" || len(s.Rules) != 1 || s.Rules[0].Folder != "Projetos" || s.Rules[0].Template != "Modelos/P.md" || !s.Rules[0].PromoteTarget {
		t.Fatalf("parsed: %+v %v", s, err)
	}
	var c ops.Ctx
	s.Ctx(&c)
	if c.Templates.Folder != "_tpl" || len(c.Rules) != 1 {
		t.Fatalf("ctx %+v", c)
	}
	os.WriteFile(filepath.Join(root, ".lumi", "book.yaml"), []byte("rules:\n  - folder: a\n  - folder: a/\n"), 0o644)
	if _, err := Local(root); err == nil {
		t.Fatal("duplicate folders accepted")
	}
}

type getter struct {
	folder string
	rules  []ops.FolderRule
	err    error
}

func (g getter) GetBookSettings(context.Context, string) (string, []ops.FolderRule, error) {
	return g.folder, g.rules, g.err
}

func TestRefreshAndCache(t *testing.T) {
	isolate(t)
	if _, ok := Cached("b1"); ok {
		t.Fatal("cache before refresh")
	}
	s, err := Refresh(context.Background(), getter{folder: "Modelos", rules: []ops.FolderRule{{Folder: "Atas/", Name: "{{title}}"}}}, "b1", "v1")
	if err != nil || len(s.Rules) != 1 || s.Rules[0].Folder != "Atas" {
		t.Fatalf("refresh %+v %v", s, err)
	}
	c, ok := Cached("b1")
	if !ok || len(c.Rules) != 1 || c.Folder != "Modelos" {
		t.Fatalf("cached %+v %v", c, ok)
	}
	// A failed refresh keeps the cache.
	if _, err := Refresh(context.Background(), getter{err: errors.New("offline")}, "b1", "v1"); err == nil {
		t.Fatal("error swallowed")
	}
	if c, ok = Cached("b1"); !ok || len(c.Rules) != 1 {
		t.Fatal("cache lost")
	}
}
