package feed

import (
	"context"
	"testing"
)

// cuts are files whose first lines some programs read as a header and the server
// reads as text: it wants `---` alone, in the first byte (SPEC.md NF2, NF3).
var cuts = map[string]string{
	"BOM and a header":    "\ufeff---\ntags: [x]\ndue: 2026-01-02\n---\n\num\n",
	"BOM":                 "\ufeffum\ndois\n",
	"blanks and a header": "--- \ntags: [x]\n---\n\num\n",
	"a rule at the top":   "--- \num texto\n\n---\n\ndois\n",
}

// synced is e with file at a.md, a note whose text the server and this device
// have as the server cuts it: the whole file.
func (e *pushEnv) synced(file string) {
	e.t.Helper()
	e.srv.AddNote("a", "a.md", file)
	e.put("a.md", file)
	snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "a")
	if err != nil || snap.Text != file {
		e.t.Fatalf("setup: %+v, %v", snap, err)
	}
	c := e.s.Cache
	c.Notes["a"] = NoteEntry{Path: "a.md", Hash: BodyHash(file), Plain: true}
	c.Cursor, c.MirrorFormat = e.srv.Head(), MirrorFormat
	if err := e.s.Bases.Save(Base{NoteID: "a", CRDTEpoch: snap.CRDTEpoch, Text: file, VectorClock: snap.VectorClock, State: snap.State}); err != nil {
		e.t.Fatal(err)
	}
}

// How a file is cut is not an edit: a note synced before is sent only when
// somebody writes in it, and then with everything the server has.
func TestTheCutOfAFileIsNotAnEdit(t *testing.T) {
	for name, file := range cuts {
		t.Run(name, func(t *testing.T) {
			e := newPushEnv(t)
			e.synced(file)
			if p := e.s.Pending(); len(p) != 0 {
				t.Fatalf("pending %v", p)
			}
			res, err := e.s.SyncNote(context.Background(), e.path("a.md"))
			if err != nil || res.Outcome != PushNoop {
				t.Fatalf("%+v, %v", res, err)
			}
			e.catchUp()
			if got := e.file("a.md"); got != file || len(e.srv.Diffs()) != 0 || e.files() != "a.md" {
				t.Fatalf("%s, sent %+v\n%q", e.files(), e.srv.Diffs(), got)
			}
			e.put("a.md", file+"meu\n")
			if p := e.s.Pending(); len(p) != 1 {
				t.Fatalf("pending %v", p)
			}
			if e.push("a.md"); e.srv.Text("a") != file+"meu\n" || e.file("a.md") != file+"meu\n" {
				t.Fatalf("server %q\nfile %q", e.srv.Text("a"), e.file("a.md"))
			}
		})
	}
}
