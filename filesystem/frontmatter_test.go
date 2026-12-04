package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenderFrontmatterKeepsTypesAndOrder(t *testing.T) {
	fm := map[string]any{
		"zeta": "true", "kanban-plugin": "board", "title": "Lista: compras", "id": "x",
		"due": "2026-12-10T00:00:00Z", "updated_at": "2026-12-02T21:09:40-03:00",
		"est": float64(3), "ratio": 0.5, "publish": true, "tags": []any{"a", "b"},
		"lumi-wip": map[string]any{"A": float64(2)}, "empty": nil,
	}
	got, err := RenderFrontmatter(fm, "ignored")
	if err != nil {
		t.Fatal(err)
	}
	want := "id: x\ntitle: 'Lista: compras'\nupdated_at: 2026-12-02T21:09:40-03:00\ntags:\n  - a\n  - b\ndue: 2026-12-10\nempty: null\nest: 3\nkanban-plugin: board\nlumi-wip:\n  A: 2\npublish: true\nratio: 0.5\nzeta: \"true\""
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	// It parses back as lumi's own fields.
	p := filepath.Join(t.TempDir(), "n.md")
	if err := os.WriteFile(p, MarkdownBytes(got, "body"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := ReadNote(p)
	if err != nil || n.ID != "x" || n.Title != "Lista: compras" || n.Content != "body" || len(n.Tags) != 2 || n.UpdatedAt.IsZero() {
		t.Fatalf("read back %+v %v", n, err)
	}
}

func TestRenderFrontmatterAddsID(t *testing.T) {
	got, _ := RenderFrontmatter(map[string]any{"kanban-plugin": "board"}, "q")
	if string(got) != "id: q\nkanban-plugin: board" {
		t.Fatalf("%q", got)
	}
}

func TestWriteIfChangedSkipsSameBytes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.md")
	if w, err := WriteIfChanged(p, []byte("a\n")); !w || err != nil {
		t.Fatal(w, err)
	}
	if w, err := WriteIfChanged(p, []byte("a\n")); w || err != nil {
		t.Fatal("rewrote identical bytes", err)
	}
}
