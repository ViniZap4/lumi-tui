package feed

import (
	"context"
	"os"
	"testing"
)

var noAnswers = []string{"", "{}", "null", "<html></html>", `{"id":"a","vector_clock":"AA=="}`}

// The server answers 200 without the note, to the push, to the snapshot or to
// both: the file keeps the edit, and the next good sync sends it.
func TestAPushWithoutAnAnswerKeepsTheEdit(t *testing.T) {
	for name, c := range map[string]struct {
		ops           []string
		noBase, older bool
		lands         bool // the push got there: only what came after failed
	}{
		"push":                              {ops: []string{"diff"}},
		"push and snapshot":                 {ops: []string{"diff", "snapshot"}},
		"push and snapshot, without a base": {ops: []string{"diff", "snapshot"}, noBase: true},
		"snapshot, without a base":          {ops: []string{"snapshot"}, noBase: true},
		"snapshot after the push":           {ops: []string{"snapshot"}, older: true, lands: true},
		"state vector":                      {ops: []string{"state-vector"}},
	} {
		for _, body := range noAnswers {
			e := newPushEnv(t)
			e.srv.AddNote("a", "a.md", "hello world")
			e.pull("a", "a.md")
			e.editLocal("a.md", "hello brave world")
			if c.noBase {
				if err := e.s.Bases.Delete("a"); err != nil {
					t.Fatal(err)
				}
			}
			e.srv.DiffOmitState, e.srv.Broken = c.older, map[string]string{}
			for _, op := range c.ops {
				e.srv.Broken[op] = body
			}
			for range 2 {
				res, err := e.s.SyncNote(context.Background(), e.path("a.md"))
				if !c.lands && (err == nil || res.Outcome != PushNoop || len(e.s.Pending()) != 1) {
					t.Fatalf("%s, %q: %v, %v, pending %v", name, body, res, err, e.s.Pending())
				}
				if got := e.read("a.md").Content; got != "hello brave world" || e.files() != "a.md" {
					t.Fatalf("%s, %q: file %q, files %q", name, body, got, e.files())
				}
			}
			e.srv.Broken = nil
			if _, err := e.s.SyncNote(context.Background(), e.path("a.md")); err != nil {
				t.Fatalf("%s, %q: %v", name, body, err)
			}
			if got := e.srv.Text("a"); got != "hello brave world" || e.read("a.md").Content != got || e.files() != "a.md" || len(e.s.Pending()) != 0 {
				t.Fatalf("%s, %q: server %q, file %q, files %q", name, body, got, e.read("a.md").Content, e.files())
			}
		}
	}
}

// Nothing is pending: a snapshot without the note leaves the file as it is, and
// makes no empty file for a note that is new here.
func TestAPullWithoutAnAnswerWritesNothing(t *testing.T) {
	for _, body := range noAnswers {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um")
		e.catchUp()
		e.srv.RemoteEdit("a", "dois")
		e.srv.AddNote("b", "b.md", "novo")
		for _, op := range []string{"snapshot", "content"} {
			e.srv.Broken = map[string]string{op: body}
			if op == "snapshot" {
				if _, err := e.s.SyncNote(context.Background(), e.path("a.md")); err == nil {
					t.Fatalf("%q: no error", body)
				}
			}
			_, _ = e.s.CatchUp(context.Background(), e.cl)
			if got := e.read("a.md").Content; got != "um" && (op == "snapshot" || got != "dois") {
				t.Fatalf("%s %q: %q", op, body, got)
			}
			if data, err := os.ReadFile(e.path("b.md")); err == nil {
				t.Fatalf("%s %q: b.md written: %q", op, body, data)
			}
		}
		e.srv.Broken = nil
		e.catchUp()
		if a, b := e.read("a.md").Content, e.read("b.md").Content; a != "dois" || b != "novo" {
			t.Fatalf("%q: %q, %q", body, a, b)
		}
	}
}
