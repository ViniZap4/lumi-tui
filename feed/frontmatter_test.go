package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/kanban"
)

const boardBody = "## Mercado\n\n- [ ] Café\n\n## Feira\n\n- [x] Arroz\n\n%% kanban:settings\n```\n{\"kanban-plugin\":\"board\",\"show-checkboxes\":true}\n```\n%%"

var boardFront = map[string]any{
	"id": "lista-de-compras", "title": "Lista de compras", "kanban-plugin": "board",
	"created_at": "2026-12-02T21:09:40-03:00", "tags": []any{"casa"},
}

// The bug: a server book's board opened as prose because the mirror
// wrote the CRDT body without the server's frontmatter.
func TestMirrorWritesServerFrontmatter(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("lista-de-compras", "Quadros/Lista de compras.md", boardBody)
	e.srv.SetFrontmatter("lista-de-compras", boardFront)
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	rel := "Quadros/Lista de compras.md"
	data, err := os.ReadFile(e.path(rel))
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nid: lista-de-compras\ntitle: Lista de compras\ncreated_at: 2026-12-02T21:09:40-03:00\ntags:\n  - casa\nkanban-plugin: board\n---\n\n" + boardBody + "\n"
	if string(data) != want {
		t.Fatalf("file:\n%s\nwant:\n%s", data, want)
	}
	if !kanban.IsBoard(string(data)) {
		t.Fatal("mirrored board is not detected as a board")
	}
	n := e.read(rel)
	if n.ID != "lista-de-compras" || !e.s.IsClean("lista-de-compras", n) {
		t.Fatalf("note %+v not clean after the mirror", n)
	}
	if e.s.Cache.MirrorFormat != MirrorFormat {
		t.Fatalf("fresh mirror format %d", e.s.Cache.MirrorFormat)
	}

	// A local edit still pushes the body only (3-way /diff) and the
	// frontmatter stays on disk.
	e.editBody(rel, strings.Replace(boardBody, "Café", "Café torrado", 1))
	if res := e.push(rel); res.Outcome != PushMerged {
		t.Fatalf("push outcome %v", res.Outcome)
	}
	if got := e.srv.Text("lista-de-compras"); strings.Contains(got, "kanban-plugin: board") || !strings.Contains(got, "Café torrado") {
		t.Fatalf("server text %q", got)
	}
	after, _ := os.ReadFile(e.path(rel))
	if !strings.HasPrefix(string(after), "---\nid: lista-de-compras\n") || !kanban.IsBoard(string(after)) {
		t.Fatalf("push lost the frontmatter:\n%s", after)
	}

	// A remote frontmatter change reaches the clean file.
	e.srv.SetFrontmatter("lista-de-compras", map[string]any{"id": "lista-de-compras", "title": "Lista de compras", "kanban-plugin": "basic"})
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	after, _ = os.ReadFile(e.path(rel))
	if !strings.Contains(string(after), "kanban-plugin: basic") || !strings.Contains(string(after), "Café torrado") {
		t.Fatalf("remote frontmatter change not mirrored:\n%s", after)
	}
}

// Mirrors written before this fix (clone: the bare body) heal on the next
// catch-up: clean notes get the server frontmatter, dirty ones are left
// alone, and the heal runs once.
func TestMirrorHealsOldMirrorOnce(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("lista", "Quadros/Lista.md", boardBody)
	e.srv.SetFrontmatter("lista", map[string]any{"id": "lista", "title": "Lista", "kanban-plugin": "board"})
	e.srv.AddNote("rascunho", "Rascunho.md", "# Rascunho\n\nservidor")
	e.srv.SetFrontmatter("rascunho", map[string]any{"id": "rascunho", "title": "Rascunho", "publish": true})
	// What an old `lumi vault clone` left: bodies only, bases recorded.
	for _, n := range []struct{ id, rel string }{{"lista", "Quadros/Lista.md"}, {"rascunho", "Rascunho.md"}} {
		snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", n.id)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(filepath.Dir(e.path(n.rel)), 0o755)
		if err := os.WriteFile(e.path(n.rel), []byte(snap.Text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := e.s.Record(n.id, e.path(n.rel), snap); err != nil {
			t.Fatal(err)
		}
	}
	e.s.Cache.Cursor = e.srv.Head()
	dirty := "# Rascunho\n\nservidor\n\nedição local não enviada\n"
	if err := os.WriteFile(e.path("Rascunho.md"), []byte(dirty), 0o644); err != nil {
		t.Fatal(err)
	}
	if kindBefore, _ := os.ReadFile(e.path("Quadros/Lista.md")); strings.HasPrefix(string(kindBefore), "---") {
		t.Fatal("setup: the old mirror must have no frontmatter")
	}

	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	healed, _ := os.ReadFile(e.path("Quadros/Lista.md"))
	if !strings.HasPrefix(string(healed), "---\nid: lista\ntitle: Lista\nkanban-plugin: board\n---\n\n## Mercado") {
		t.Fatalf("clean note not healed:\n%s", healed)
	}
	if got, _ := os.ReadFile(e.path("Rascunho.md")); string(got) != dirty {
		t.Fatalf("dirty note clobbered:\n%s", got)
	}
	if e.s.Cache.MirrorFormat != MirrorFormat {
		t.Fatalf("format %d after heal", e.s.Cache.MirrorFormat)
	}
	if !e.s.IsClean("lista", e.read("Quadros/Lista.md")) {
		t.Fatal("healed note must stay clean (body hash unchanged)")
	}

	// Next catch-up: no second heal (no /content calls), no rewrite.
	info, _ := os.Stat(e.path("Quadros/Lista.md"))
	calls := e.srv.Contents()
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	if e.srv.Contents() != calls {
		t.Fatalf("heal ran again: %d → %d content calls", calls, e.srv.Contents())
	}
	if info2, _ := os.Stat(e.path("Quadros/Lista.md")); !info2.ModTime().Equal(info.ModTime()) {
		t.Fatal("unchanged note rewritten")
	}
}

// When the server's frontmatter is unknown (older server), a clean pull
// keeps the local head byte for byte instead of re-marshalling it from
// the few fields lumi models (which dropped `kanban-plugin`).
func TestMirrorWithoutServerFrontmatterKeepsLocalHead(t *testing.T) {
	e := newPushEnv(t)
	e.srv.NoContentFrontmatter = true
	e.srv.AddNote("q", "q.md", "## A\n\n- [ ] um")
	head := "---\nid: q\ntitle: Q\nkanban-plugin: board\nlumi-wip:\n  A: 2\n---\n\n"
	if err := os.WriteFile(e.path("q.md"), []byte(head+"## A\n\n- [ ] um\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, _ := e.cl.GetNoteSnapshot(context.Background(), "v1", "q")
	if err := e.s.Record("q", e.path("q.md"), snap); err != nil {
		t.Fatal(err)
	}
	e.s.Cache.Cursor = e.srv.Head()
	e.srv.RemoteEdit("q", "## A\n\n- [ ] um\n- [ ] dois")
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(e.path("q.md"))
	if string(got) != head+"## A\n\n- [ ] um\n- [ ] dois\n" {
		t.Fatalf("file:\n%s", got)
	}
}

func (e *pushEnv) editBody(rel, body string) {
	e.t.Helper()
	if err := filesystem.WriteBody(e.path(rel), body, false, e.s.now()); err != nil {
		e.t.Fatal(err)
	}
}
