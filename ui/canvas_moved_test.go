package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

// A canvas open with edits, moved by the sync: they go to its file at the new
// path, and no second canvas is made. When nobody knows where it went, they are
// kept in a copy that is never sent.
func TestAMovedCanvasIsFollowed(t *testing.T) {
	const text = "{\n  \"nodes\": [\n    {\"id\": \"a\", \"type\": \"text\", \"x\": 0, \"y\": 0, \"width\": 10, \"height\": 10, \"text\": \"um\"},\n    {\"id\": \"b\", \"type\": \"text\", \"x\": 0, \"y\": 50, \"width\": 10, \"height\": 10, \"text\": \"dois\"}\n  ],\n  \"edges\": []\n}"
	for name, c := range map[string]struct {
		rekey, twice, lost, crashed bool
	}{
		"moved": {}, "moved twice": {twice: true}, "with another id": {rekey: true}, "nobody knows where": {lost: true}, "after a panic": {crashed: true},
	} {
		t.Run(name, func(t *testing.T) {
			srv := fakeserver.New("v", "livro")
			t.Cleanup(srv.Close)
			cl, err := account.NewClient(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			cl.SetToken("tok")
			dir, cache := t.TempDir(), t.TempDir()
			reg := &books.Registry{}
			reg.Add(books.Book{ID: "b", Name: "Livro", Kind: books.KindBound, ServerURL: srv.URL, Account: "ana", VaultID: "v", Path: dir})
			mgr := feed.NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
			mgr.SetCacheDir(cache)
			syncer := func() *feed.Syncer {
				return &feed.Syncer{API: cl, VaultID: "v", Root: dir, Cache: feed.LoadCache(cache, "b", "v", srv.URL), Bases: feed.BasesFor(cache, "b")}
			}
			pass := func() {
				t.Helper()
				s := syncer()
				if _, err := s.CatchUp(context.Background(), cl); err != nil {
					t.Fatal(err)
				}
				if err := s.Cache.Save(cache, "b"); err != nil {
					t.Fatal(err)
				}
			}
			file := func(p string) string { return strings.TrimSpace(readFile(t, p)) }
			id, now := "c0", filepath.Join(dir, "sub", "mapa.canvas")
			old := filepath.Join(dir, "mapa.canvas")
			srv.AddNote(id, "mapa.canvas", text)
			pass()
			n, err := filesystem.ReadNote(old)
			if err != nil {
				t.Fatal(err)
			}
			m := newTreeModel(t, dir)
			m.openNoteIn(n, "replace")
			m.bookMgr, m.activeBookID = mgr, "b"
			m.edits.follow(&m)
			b := m.ws.focus.buf
			mine := strings.Replace(text, "dois", "dois meu", 1)
			b.eng.SetText(mine)
			switch {
			case c.lost:
				if err := os.Remove(old); err != nil {
					t.Fatal(err)
				}
			case c.rekey:
				srv.RekeyNote(id, "c1", "sub/mapa.canvas")
				id = "c1"
				pass()
			default:
				if c.twice {
					srv.MoveNote(id, "outra/mapa.canvas")
					pass()
				}
				srv.MoveNote(id, "sub/mapa.canvas")
				pass()
			}
			theirs := text
			if !c.lost {
				theirs = strings.Replace(text, "um", "um deles", 1)
				srv.RemoteEdit(id, theirs)
				pass()
				if file(now) != theirs {
					t.Fatalf("setup: %q", readFile(t, now))
				}
			}
			if c.crashed {
				m.edits.Flush(&strings.Builder{}, true)
			} else {
				m = autosaved(m)
			}
			if _, err := os.Stat(old); err == nil {
				t.Fatal("a second canvas at the old path")
			}
			if c.lost || c.crashed {
				copies := conflictCopies(t, dir)
				if len(copies) != 1 || file(copies[0]) != mine || b.dirty() || b.path != copies[0] || m.ws.bufs[b.path] != b {
					t.Fatalf("copies %v, buffer at %s", copies, b.path)
				}
				if c.lost && m.toastMsg != i18n.T(i18n.CoreCanvasGone, "mapa.canvas", filepath.Base(copies[0])) {
					t.Fatalf("toast %q", m.toastMsg)
				}
				b.eng.SetText(strings.Replace(mine, "meu", "meu mais", 1))
				if m = autosaved(m); len(conflictCopies(t, dir)) != 1 || file(copies[0]) != b.eng.Text() {
					t.Fatal("what is typed next is not in the copy")
				}
				return
			}
			both := strings.Replace(theirs, "dois", "dois meu", 1)
			if file(now) != both || b.path != now || b.dirty() || len(conflictCopies(t, dir))+len(conflictCopies(t, filepath.Dir(now))) != 0 {
				t.Fatalf("%q, buffer at %s", readFile(t, now), b.path)
			}
			if _, err := syncer().Push(context.Background(), now); err != nil || strings.TrimSpace(srv.Text(id)) != both || len(srv.ImportedPaths()) != 0 {
				t.Fatalf("%v, server %q, imported %v", err, srv.Text(id), srv.ImportedPaths())
			}
		})
	}
}
