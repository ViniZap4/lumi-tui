package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
)

// Canvases (server contract): id = path = `<slug>.canvas`, raw JSON in
// the file, never frontmatter — on pull, update and push.
func TestCatchUpWritesCanvasAsRawJSON(t *testing.T) {
	root := t.TempDir()
	json1 := `{"nodes":[{"id":"a","type":"text","x":0,"y":0,"width":10,"height":10,"text":"oi"}],"edges":[]}`
	api := &fakeAPI{
		pages: map[int64]*account.ChangesPage{0: {Notes: []account.ChangedNote{
			{RemoteNote: account.RemoteNote{ID: "board.canvas", Path: "board.canvas", Title: "board", Kind: "canvas"}, ChangeSeq: 1}}, Head: 1}},
		texts: map[string]string{"board.canvas": json1},
	}
	c := newCache()
	if _, err := CatchUp(context.Background(), api, "v", root, c); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "board.canvas"))
	if err != nil || strings.Contains(string(data), "---") || strings.TrimSpace(string(data)) != json1 {
		t.Fatalf("canvas file %q %v", data, err)
	}
	if _, ok := c.Notes["board.canvas"]; !ok {
		t.Fatal("canvas not recorded under its path id")
	}
	// a remote update rewrites the JSON in place, still without frontmatter
	json2 := strings.Replace(json1, `"oi"`, `"olá"`, 1)
	api.texts["board.canvas"] = json2
	api.pages[1] = &account.ChangesPage{Notes: []account.ChangedNote{
		{RemoteNote: account.RemoteNote{ID: "board.canvas", Path: "board.canvas", Kind: "canvas"}, ChangeSeq: 2}}, Head: 2}
	if _, err := CatchUp(context.Background(), api, "v", root, c); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(root, "board.canvas"))
	if strings.Contains(string(data), "---") || strings.TrimSpace(string(data)) != json2 {
		t.Fatalf("updated canvas %q", data)
	}
}

func TestPushCanvasUsesPathIDAndNoFrontmatter(t *testing.T) {
	e := newPushEnv(t)
	json1 := `{"nodes":[],"edges":[]}`
	e.srv.AddNote("plan.canvas", "plan.canvas", json1)
	snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "plan.canvas")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(e.path("plan.canvas"), []byte(json1+"\n"), 0o644)
	if err := e.s.Record("plan.canvas", e.path("plan.canvas"), snap); err != nil {
		t.Fatal(err)
	}
	edited := `{"nodes":[{"id":"n","type":"text","x":1,"y":2,"width":3,"height":4,"text":"x"}],"edges":[]}`
	os.WriteFile(e.path("plan.canvas"), []byte(edited+"\n"), 0o644)
	if p := e.s.Pending(); len(p) != 1 || p[0] != "plan.canvas" {
		t.Fatalf("pending %v", p)
	}
	res, err := e.s.Push(context.Background(), e.path("plan.canvas"))
	if err != nil || res.Outcome != PushMerged {
		t.Fatalf("push %+v %v", res, err)
	}
	if got := e.srv.Text("plan.canvas"); strings.TrimSpace(got) != edited {
		t.Fatalf("server text %q", got)
	}
	data, _ := os.ReadFile(e.path("plan.canvas"))
	if strings.Contains(string(data), "---") {
		t.Fatalf("frontmatter written into a canvas: %q", data)
	}
}

// A canvas says no id: the file is known by the path the last sync left it at,
// whatever id the server gave.
func TestCanvasWithAnIDThatIsNotItsPath(t *testing.T) {
	const one, two = `{"nodes":[]}`, `{"nodes":[],"edges":[]}`
	e := newPushEnv(t)
	id := func(rel string) string {
		t.Helper()
		return e.s.idOf(e.path(rel), e.read(rel))
	}
	e.srv.AddNote("c1", "sub/x.canvas", one)
	e.catchUp()
	if got := id("sub/x.canvas"); got != "c1" {
		t.Fatalf("%q", got)
	}
	// an edit goes to it, also from a new process
	e.put("sub/x.canvas", two)
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	e.s = e.syncer()
	if res, err := e.s.Push(context.Background(), e.path("sub/x.canvas")); err != nil || res.Outcome != PushMerged || strings.TrimSpace(e.srv.Text("c1")) != two {
		t.Fatalf("%+v, %v, server %q", res, err, e.srv.Text("c1"))
	}
	// moved on the server: the old path is free for another canvas
	e.srv.RekeyNote("c1", "c2", "y.canvas")
	e.catchUp()
	e.put("sub/x.canvas", one)
	if a, b := id("y.canvas"), id("sub/x.canvas"); a != "c2" || b != "" {
		t.Fatalf("%q and %q", a, b)
	}
	// hidden, its file gone: what an open editor writes there is still it
	if err := e.s.StopSyncing("c2", UnsyncedHidden); err != nil {
		t.Fatal(err)
	}
	if got := id("y.canvas"); got != "c2" {
		t.Fatalf("hidden: %q", got)
	}
	e.remove("y.canvas")
	if err := e.s.stopWithoutFile("c2"); err != nil {
		t.Fatal(err)
	}
	e.put("y.canvas", `{"nodes":[],"meu":1}`)
	if got := id("y.canvas"); got != "c2" {
		t.Fatalf("hidden, written again: %q", got)
	}
}

// Nothing here says which canvas of the server the file is (the cache was lost):
// the one at its path. Another text becomes a copy, and nothing is sent twice.
func TestCanvasOfALostCacheIsAdopted(t *testing.T) {
	const one, two = `{"nodes":[]}`, `{"nodes":[],"edges":[]}`
	for text, copies := range map[string]int{one: 0, two: 1} {
		e := newPushEnv(t)
		e.srv.AddNote("c1", "sub/x.canvas", one)
		if err := os.Mkdir(e.path("sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		e.put("sub/x.canvas", text)
		for range 2 {
			if res := e.catchUp(); len(res.Stats.Refused) != 0 {
				t.Fatalf("refused %v", res.Stats.Refused)
			}
		}
		files, err := os.ReadDir(e.path("sub"))
		if err != nil || len(files) != 1+copies || strings.TrimSpace(e.file("sub/x.canvas")) != one || strings.TrimSpace(e.srv.Text("c1")) != one {
			t.Fatalf("%q: files %v, %v, here %q, server %q", text, files, err, e.file("sub/x.canvas"), e.srv.Text("c1"))
		}
		if got := e.s.idOf(e.path("sub/x.canvas"), e.read("sub/x.canvas")); got != "c1" {
			t.Fatalf("%q", got)
		}
	}
	// the file of a hidden canvas is not the one that took its place
	e := newPushEnv(t)
	e.put("x.canvas", one)
	e.s.Cache.Unsynced = map[string]UnsyncedNote{"h": {Path: "x.canvas", Reason: UnsyncedHidden}}
	if e.s.AdoptCanvas(account.RemoteNote{ID: "c1", Path: "x.canvas"}) || e.s.Known("c1") {
		t.Fatal("adopted")
	}
}

// Canvases that an older server imported into a folder have their path as id and
// cannot be opened. Then the server gives them another: the file here, never
// synced, is that canvas; another text is kept in a copy.
func TestCanvasGetsAnotherIDInPlace(t *testing.T) {
	const one, two = `{"nodes":[]}`, `{"nodes":[],"edges":[]}`
	const file = "sub/x.canvas"
	for text, copies := range map[string]int{one: 0, two: 1} {
		e := newPushEnv(t)
		if err := os.Mkdir(e.path("sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		e.srv.AddNote(file, file, one)
		e.put(file, text)
		for range 2 {
			if e.catchUp(); e.s.Known(file) || strings.TrimSpace(e.file(file)) != text {
				t.Fatalf("before: %+v, file %q", e.s.Cache, e.file(file))
			}
		}
		e.srv.RekeyNote(file, "c1", "")
		for range 2 {
			e.catchUp()
		}
		if n := conflictCopies(t, e.root); n != copies || len(e.s.Cache.Stuck) != 0 || e.s.idOf(e.path(file), e.read(file)) != "c1" || strings.TrimSpace(e.file(file)) != one {
			t.Fatalf("%q: %d copies, stuck %v, file %q", text, n, e.s.Cache.Stuck, e.file(file))
		}
		e.put(file, two)
		if _, err := e.s.Push(context.Background(), e.path(file)); err != nil || strings.TrimSpace(e.srv.Text("c1")) != two {
			t.Fatalf("%v, server %q", err, e.srv.Text("c1"))
		}
		e.srv.RekeyNote("c1", "c2", "y.canvas")
		e.catchUp()
		e.put(file, one)
		if got := e.s.idOf(e.path(file), e.read(file)); got != "" {
			t.Fatalf("a new canvas at the old path is %q", got)
		}
	}
}

// Rekey of a canvas that has a file and was never synced: the file is known by
// its path under the new id.
func TestRekeyOfACanvasNeverSynced(t *testing.T) {
	const file = "x.canvas"
	e := newPushEnv(t)
	e.put(file, `{"nodes":[]}`)
	if _, err := e.s.Rekey(file, "c1", e.path(file)); err != nil {
		t.Fatal(err)
	}
	if got := e.s.Cache.Notes["c1"]; got.Path != file || got.Hash != "" || e.s.idOf(e.path(file), e.read(file)) != "c1" {
		t.Fatalf("%+v", got)
	}
}

// The server has mapa.canvas as the id of a canvas in a folder. A new file with
// that name at the root is another canvas: neither text goes over the other,
// whether this client knows the server's or not.
func TestNewCanvasWithTheNameOfAnID(t *testing.T) {
	const id, in = "mapa.canvas", "sub/mapa.canvas"
	const theirs, mine, later = `{"nodes":[]}`, `{"nodes":[],"meu":1}`, `{"nodes":[],"edges":[]}`
	for _, known := range []bool{true, false} {
		e := newPushEnv(t)
		e.srv.AddNote(id, in, theirs)
		if known {
			e.catchUp()
		}
		e.put(id, mine)
		for range 2 {
			e.catchUp()
		}
		e.srv.RemoteEdit(id, later)
		e.catchUp()
		if got := e.s.idOf(e.path(id), e.read(id)); got != "" {
			t.Fatalf("known %v: the new file is %q", known, got)
		}
		if _, err := e.s.Push(context.Background(), e.path(id)); err == nil {
			t.Fatalf("known %v: sent", known)
		}
		if strings.TrimSpace(e.file(id)) != mine || strings.TrimSpace(e.file(in)) != later || strings.TrimSpace(e.srv.Text(id)) != later || len(e.srv.Diffs()) != 0 || conflictCopies(t, e.root) != 0 {
			t.Fatalf("known %v: root %q, folder %q, server %q", known, e.file(id), e.file(in), e.srv.Text(id))
		}
	}
	// moved there as it was: still that canvas; with another text it is not
	e := newPushEnv(t)
	e.srv.AddNote(id, in, theirs)
	e.catchUp()
	e.move(in, id)
	if got := e.s.idOf(e.path(id), e.read(id)); got != id {
		t.Fatalf("moved: %q", got)
	}
	e.put(id, mine)
	if got := e.s.idOf(e.path(id), e.read(id)); got != "" {
		t.Fatalf("another text: %q", got)
	}
}

// One file is never two canvases: on a disk that ignores case the server's
// Mapa.canvas and mapa.canvas have the same one, as two hard links do.
func TestAdoptCanvasNeverTakesTheFileOfAnother(t *testing.T) {
	const one, two = `{"nodes":[]}`, `{"nodes":[],"edges":[]}`
	for _, hidden := range []bool{false, true} {
		e := newPushEnv(t)
		e.srv.AddNote("c1", "a.canvas", one)
		e.catchUp()
		if err := os.Link(e.path("a.canvas"), e.path("b.canvas")); err != nil {
			t.Skip(err)
		}
		if hidden {
			if err := e.s.StopSyncing("c1", UnsyncedHidden); err != nil {
				t.Fatal(err)
			}
		}
		e.srv.AddNote("c2", "b.canvas", two)
		e.catchUp()
		if e.s.Known("c2") || strings.TrimSpace(e.file("a.canvas")) != one || strings.TrimSpace(e.srv.Text("c1")) != one || strings.TrimSpace(e.srv.Text("c2")) != two {
			t.Fatalf("hidden %v: %+v, file %q", hidden, e.s.Cache.Notes, e.file("a.canvas"))
		}
	}
}

// The disk finds the file by another spelling of its name: the entry has the one
// a walk gives, so the file is still known after the pass.
func TestAdoptCanvasKeepsTheNameOfTheFolder(t *testing.T) {
	const text = `{"nodes":[]}`
	for here, server := range map[string]string{"Mapa.canvas": "mapa.canvas", "a\u0301.canvas": "\u00e1.canvas"} {
		t.Run(server, func(t *testing.T) {
			e := newPushEnv(t)
			e.put(here, text)
			if _, err := os.Stat(e.path(server)); err != nil {
				t.Skip("this disk has them as two names")
			}
			here := e.files() // as the disk wrote it
			e.srv.AddNote("c1", server, text)
			e.catchUp()
			if got := e.s.Cache.Notes["c1"].Path; got != here || e.files() != here || e.s.idOf(e.path(here), e.read(here)) != "c1" {
				t.Fatalf("entry %q, files %q, want %q", got, e.files(), here)
			}
		})
	}
}

// What was kept of the path as an id goes with it, but not what is about a
// canvas that has that id and is at another path.
func TestCanvasAliasDropsWhatWasKeptOfThePath(t *testing.T) {
	const rel = "x.canvas"
	for at, stays := range map[string]bool{rel: false, "sub/x.canvas": true} {
		e := newPushEnv(t)
		e.put(rel, `{"nodes":[]}`)
		e.s.Cache.Stuck = map[string]StuckNote{rel: {Path: at}}
		e.s.Cache.Missing = map[string]string{rel: missingGone}
		if !e.s.AdoptCanvas(account.RemoteNote{ID: "c1", Path: rel}) {
			t.Fatal("not adopted")
		}
		_, stuck := e.s.Cache.Stuck[rel]
		_, missing := e.s.Cache.Missing[rel]
		if stuck != stays || missing != stays {
			t.Fatalf("%s: stuck %v, missing %v", at, stuck, missing)
		}
	}
}

// An older server gave a canvas in a folder its path as id. In one gap it got
// another id and moved: the file it left here is that canvas, and never a new
// one in the open folder it was in.
func TestCanvasRepairedAndMovedInOneGap(t *testing.T) {
	const file, text = "sub/x.canvas", `{"nodes":[{"id":"a","type":"text","text":"x","x":0,"y":0,"width":9,"height":9}],"edges":[]}`
	for name, after := range map[string]func(e *pushEnv){
		"to a folder seen here": func(e *pushEnv) { e.srv.RekeyNote(file, "c1", "novo/x.canvas") },
		"to a hidden one": func(e *pushEnv) {
			e.srv.RekeyNote(file, "c1", "rh/x.canvas")
			e.srv.RemoveNote("c1", "hidden", "")
		},
		"and only that it is hidden is said": func(e *pushEnv) { e.srv.RemoveNote(file, "hidden", "") },
	} {
		for _, seen := range []bool{true, false} { // a pass before the gap, or none
			e := newPushEnv(t)
			if err := os.Mkdir(e.path("sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			e.srv.AddNote(file, file, text)
			e.put(file, text)
			if seen {
				e.catchUp()
			}
			after(e)
			for range 2 {
				e.catchUp()
			}
			if name == "to a folder seen here" {
				p := e.s.Cache.Notes["c1"].Path
				if p == "" || e.s.idOf(e.path(p), e.read(p)) != "c1" || strings.TrimSpace(e.file(p)) != text || e.s.canvasOfPath(file) != "" {
					t.Fatalf("%s, seen %v: %+v", name, seen, e.s.Cache)
				}
				continue
			}
			id := e.s.idOf(e.path(file), e.read(file))
			if !e.s.isHidden(id) || e.s.Cache.Unsynced[id].Path != file || !hiddenText(t, e, file) || len(e.s.Cache.Stuck) != 0 {
				t.Fatalf("%s, seen %v: it is %q, %+v", name, seen, id, e.s.Cache)
			}
		}
	}
	// a root name may be the id of a canvas anywhere, and another note's file is
	// not touched
	e := newPushEnv(t)
	e.put("x.canvas", text)
	if got := e.s.canvasOfPath("x.canvas"); got != "" {
		t.Fatalf("%q", got)
	}
	if err := os.Mkdir(e.path("sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.put(file, text)
	if got := e.s.canvasOfPath(file); got != e.path(file) {
		t.Fatalf("%q", got)
	}
	e.s.setNote("c9", NoteEntry{Path: file})
	if got := e.s.canvasOfPath(file); got != "" {
		t.Fatalf("the file of c9: %q", got)
	}
}

// mapa.canvas is the id of a canvas in a folder, and the root file with that name
// is c7: hidden, with its file gone, it is still c7 when an editor writes it again.
func TestHiddenCanvasWithTheNameOfAnIDWrittenAgain(t *testing.T) {
	const id = "mapa.canvas"
	e := newPushEnv(t)
	e.srv.AddNote(id, "sub/mapa.canvas", `{"nodes":[]}`)
	e.srv.AddNote("c7", id, `{"nodes":[],"meu":1}`)
	e.catchUp()
	e.remove(id)
	if err := e.s.stopWithoutFile("c7"); err != nil {
		t.Fatal(err)
	}
	e.put(id, `{"nodes":[],"meu":2}`)
	if a, b := e.s.idOf(e.path(id), e.read(id)), e.s.ServerID(id); a != "c7" || b != id {
		t.Fatalf("the file is %q, the id is %q", a, b)
	}
}

// A push learns that the canvas has another id, and sends the text there: the one
// that somebody else wrote meanwhile is never lost, with or without a stored base.
// An id is no path, so the old one may be the path of nothing.
func TestAPushThatFollowsACanvasKeepsBothTexts(t *testing.T) {
	const file, was, mine, theirs = "sub/x.canvas", `{"nodes":[],"edges":[]}`, `{"nodes":[],"edges":[],"mine":1}`, `{"nodes":[],"edges":[],"theirs":1}`
	for name, noBase := range map[string]bool{"base": false, "no base": true} {
		t.Run(name, func(t *testing.T) {
			e := newPushEnv(t)
			e.srv.AddNote("c0", file, was)
			e.catchUp()
			if noBase {
				if err := e.s.Bases.Delete("c0"); err != nil {
					t.Fatal(err)
				}
			}
			e.put(file, mine)
			e.srv.RekeyNote("c0", "n1.canvas", "")
			e.srv.RemoteEdit("n1.canvas", theirs)
			res, err := e.s.Push(context.Background(), e.path(file))
			if err != nil || res.Outcome == PushNoop {
				t.Fatalf("%+v, %v", res, err)
			}
			all := e.srv.Text("n1.canvas") + e.file(file)
			if res.ConflictPath != "" {
				all += e.file(res.ConflictPath)
			}
			if !strings.Contains(all, "mine") || !strings.Contains(e.srv.Text("n1.canvas"), "theirs") || e.s.idOf(e.path(file), e.read(file)) != "n1.canvas" {
				t.Fatalf("%+v: server %q, file %q", res, e.srv.Text("n1.canvas"), e.file(file))
			}
		})
	}
}

// The changes are gone (410) but the tombstone of a canvas known by its path is
// back by the time it is asked about: the canvas follows its new id.
func TestAMissingCanvasFollowsItsNewID(t *testing.T) {
	const file, text = "sub/mapa.canvas", `{"nodes":[],"edges":[]}`
	for _, hidden := range []bool{false, true} {
		e := newPushEnv(t)
		e.srv.AddNote(file, file, text)
		if err := os.MkdirAll(filepath.Dir(e.path(file)), 0o755); err != nil {
			t.Fatal(err)
		}
		e.put(file, text)
		e.s.Cache.Notes[file] = NoteEntry{Path: file, Hash: BodyHash(text), Header: true}
		e.s.Cache.Missing = map[string]string{file: missingGone}
		var st MirrorStats
		settle := func() {
			t.Helper()
			if err := e.s.settleMissing(context.Background(), &Mirror{Syncer: e.s}, func(account.RemoteNote) error { return nil }, &st); err != nil {
				t.Fatal(err)
			}
		}
		settle()
		if len(st.Refused) != 1 || !e.s.Known(file) {
			t.Fatalf("no tombstone: %+v", st)
		}
		e.s = e.syncer()
		e.s.Cache.Notes[file] = NoteEntry{Path: file, Hash: BodyHash(text), Header: true}
		e.s.Cache.Missing = map[string]string{file: missingHidden}
		e.srv.RekeyNote(file, "c1", "")
		if hidden {
			e.srv.RemoveNote("c1", "hidden", "")
		}
		settle()
		settle()
		if e.s.Known(file) || e.s.Known("c1") == hidden || e.s.IsUnsynced("c1") != hidden || len(e.s.Cache.Missing) != 0 {
			t.Fatalf("hidden %v: notes %v, unsynced %v, missing %v", hidden, e.s.Cache.Notes, e.s.Cache.Unsynced, e.s.Cache.Missing)
		}
		if got := strings.TrimSpace(e.file(file)); got != text {
			t.Fatalf("the file: %q", got)
		}
	}
}
