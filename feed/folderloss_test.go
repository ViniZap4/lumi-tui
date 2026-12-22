package feed

import (
	"context"

	"errors"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// T24 (SPEC-ENTERPRISE §1.4, §8.8): a note moved into a restricted
// folder arrives as a tombstone with reason "hidden". The base under
// <cache>/<book>.bases/ is dropped, the local file is kept (it is the
// user's) but never synced again, and no conflict copy is made.
func TestBases_DroppedOnHidden(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "secret plan")
	e.srv.AddNote("b", "b.md", "public")
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	e.assertBase("a", "secret plan")
	baseFile := e.s.Bases.file("a")
	if _, err := os.Stat(baseFile); err != nil {
		t.Fatalf("base file missing before: %v", err)
	}

	// Unsent local edit, then the note is hidden from this account.
	e.editLocal("a.md", "secret plan, my edit")
	e.srv.RemoveNote("a", "hidden", "")
	res, err := e.s.CatchUp(context.Background(), e.cl)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.s.Bases.Load("a"); ok {
		t.Fatal("base of a hidden note kept")
	}
	if _, err := os.Stat(baseFile); !os.IsNotExist(err) {
		t.Fatalf("base file still on disk: %v", err)
	}
	if _, ok := e.s.Cache.Notes["a"]; ok {
		t.Fatal("cache entry of a hidden note kept")
	}
	if !e.s.IsUnsynced("a") || len(res.Stats.Unsynced) != 1 || res.Stats.Unsynced[0] != "a.md" {
		t.Fatalf("not reported as unsynced: %+v", res.Stats)
	}
	if e.read("a.md").Content != "secret plan, my edit" {
		t.Fatal("the local file must be left alone")
	}
	if len(res.Stats.Conflicts) != 0 || res.Stats.Deleted != 0 || conflictCopies(t, e.root) != 0 {
		t.Fatalf("hidden must not delete nor copy: %+v", res.Stats)
	}
	for _, p := range e.s.Pending() {
		if p == "a.md" {
			t.Fatal("a hidden note is still pending")
		}
	}
	// A push (flush, vault sync) refuses it for good, without asking the
	// server.
	diffs := len(e.srv.Diffs())
	if _, err := e.s.Push(context.Background(), e.path("a.md")); !errors.Is(err, ErrNoteUnsynced) {
		t.Fatalf("push of a hidden note: %v", err)
	}
	if len(e.srv.Diffs()) != diffs {
		t.Fatal("hidden note reached /diff")
	}
	// The state survives a restart.
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	if s2 := e.syncer(); !s2.IsUnsynced("a") {
		t.Fatal("unsynced mark lost on reload")
	}
	// The other note keeps syncing.
	e.assertBase("b", "public")
}

// A real delete (reason "deleted", or none from an older server) keeps
// today's behaviour: a clean file goes, its base too.
func TestBases_DeletedStillDeletes(t *testing.T) {
	for _, reason := range []string{"", "deleted"} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "x")
		if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
			t.Fatal(err)
		}
		e.srv.RemoveNote("a", reason, "")
		res, err := e.s.CatchUp(context.Background(), e.cl)
		if err != nil {
			t.Fatal(err)
		}
		if res.Stats.Deleted != 1 || e.s.IsUnsynced("a") {
			t.Fatalf("reason %q: %+v", reason, res.Stats)
		}
		if _, err := os.Stat(e.path("a.md")); !os.IsNotExist(err) {
			t.Fatalf("reason %q: clean deleted note kept", reason)
		}
		if _, ok := e.s.Bases.Load("a"); ok {
			t.Fatalf("reason %q: base kept", reason)
		}
	}
}

// A push that meets a 404 reads /changes first: only "deleted" yields a
// "(conflito offline)" copy; "hidden" stops syncing without one
// ("rekeyed" follows the new id: TestRekey_PushFollowsNewID).
func TestPush404ConflictCopyOnlyForDeleted(t *testing.T) {
	cases := []struct {
		reason   string
		wantCopy bool
	}{{"deleted", true}, {"", true}, {"hidden", false}}
	for _, c := range cases {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "hello")
		e.pull("a", "a.md")
		e.editLocal("a.md", "hello, offline edit")
		// The note goes away before the catch-up runs (the cursor has not
		// seen the tombstone yet).
		e.srv.RemoveNote("a", c.reason, "a2")
		res, err := e.s.Push(context.Background(), e.path("a.md"))
		if c.wantCopy {
			if err != nil || res.Outcome != PushConflict || res.ConflictPath == "" {
				t.Fatalf("%q: res %+v err %v", c.reason, res, err)
			}
			cp := e.read(res.ConflictPath)
			if cp.ID != "" || !strings.HasSuffix(cp.Title, "(conflito offline)") || cp.Content != "hello, offline edit" {
				t.Fatalf("%q: copy %+v", c.reason, cp)
			}
			if _, err := os.Stat(e.path("a.md")); !os.IsNotExist(err) {
				t.Fatalf("%q: the deleted note's file should give way to the copy", c.reason)
			}
		} else {
			if !errors.Is(err, ErrNoteUnsynced) || conflictCopies(t, e.root) != 0 {
				t.Fatalf("%q: res %+v err %v", c.reason, res, err)
			}
			if e.read("a.md").Content != "hello, offline edit" || !e.s.IsUnsynced("a") {
				t.Fatalf("%q: file or mark wrong", c.reason)
			}
		}
		if _, ok := e.s.Bases.Load("a"); ok {
			t.Fatalf("%q: base kept", c.reason)
		}
	}
}

// A re-keyed note whose file is clean follows its new id; the old base
// is dropped.
func TestBases_RekeyedCleanFollowsNewID(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "body")
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	e.srv.RemoveNote("a", "rekeyed", "Zq3")
	e.srv.AddNote("Zq3", "a.md", "body")
	res, err := e.s.CatchUp(context.Background(), e.cl)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.s.Bases.Load("a"); ok {
		t.Fatal("old base kept")
	}
	if e.s.IsUnsynced("a") || len(res.Stats.Dirty) != 0 {
		t.Fatalf("clean re-key should follow: %+v", res.Stats)
	}
	if n := e.read("a.md"); n.ID != "Zq3" {
		t.Fatalf("file id = %q", n.ID)
	}
	e.assertBase("Zq3", "body")
}

// A folder-rule change (vault.updated folders) relists the book; notes
// absent from the list stop syncing and keep their files.
func TestResyncFoldersStopsMissingNotes(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "x")
	e.srv.AddNote("b", "b.md", "y")
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	// The server hides "a" without a tombstone this client can read.
	e.srv.RemoveNote("a", "hidden", "")
	e.s.Cache.Cursor = e.srv.Head() // tombstone already behind the cursor
	e.s.FolderResync = true
	res, err := e.s.CatchUp(context.Background(), e.cl)
	if err != nil {
		t.Fatal(err)
	}
	if !e.s.IsUnsynced("a") || e.s.IsUnsynced("b") || len(res.Stats.Unsynced) != 1 {
		t.Fatalf("stats %+v", res.Stats)
	}
	if _, ok := e.s.Bases.Load("a"); ok {
		t.Fatal("base kept")
	}
	if _, err := os.Stat(e.path("a.md")); err != nil {
		t.Fatal("file deleted")
	}
	if e.s.FolderResync {
		t.Fatal("flag not cleared")
	}
}

func conflictCopies(t *testing.T, root string) int {
	t.Helper()
	n := 0
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.Contains(d.Name(), ConflictSuffix) {
			n++
		}
		return nil
	})
	return n
}

// A folder-rule resync must not swallow a real delete still waiting in
// /changes: the pending pages apply first, so the clean file goes.
func TestResyncFoldersKeepsPendingRealDelete(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "x")
	e.srv.AddNote("b", "b.md", "y")
	if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
		t.Fatal(err)
	}
	e.srv.RemoveNote("a", "deleted", "") // tombstone after the cursor
	e.s.FolderResync = true
	res, err := e.s.CatchUp(context.Background(), e.cl)
	if err != nil {
		t.Fatal(err)
	}
	if e.s.IsUnsynced("a") || res.Stats.Deleted != 1 || len(res.Stats.Unsynced) != 0 {
		t.Fatalf("real delete taken for hidden: %+v", res.Stats)
	}
	if _, err := os.Stat(e.path("a.md")); !os.IsNotExist(err) {
		t.Fatal("clean deleted note kept")
	}
}

// §8.7: a re-key keeps the history, so unsent edits follow the note to
// its new id: cache entry, base and the frontmatter `id:` line move (only
// that line changes), then the edit is merged under the new id.
func TestRekey_DirtyFileFollowsNewID(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "hello world")
	e.pull("a", "a.md")
	e.editLocal("a.md", "hello brave world")
	before, _ := os.ReadFile(e.path("a.md"))
	e.srv.RekeyNote("a", "n01jf8x3", "")
	res, err := e.s.CatchUp(context.Background(), e.cl)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stats.Unsynced) != 0 || len(res.Stats.Conflicts) != 0 || e.s.IsUnsynced("a") {
		t.Fatalf("stats %+v", res.Stats)
	}
	after, _ := os.ReadFile(e.path("a.md"))
	if want := strings.Replace(string(before), "id: a\n", "id: n01jf8x3\n", 1); string(after) != want {
		t.Fatalf("more than the id line changed:\n%s\n---\n%s", before, after)
	}
	if e.s.ServerID("a") != "n01jf8x3" {
		t.Fatal("an old copy of the file would be a new note")
	}
	if _, ok := e.s.Bases.Load("a"); ok {
		t.Fatal("old base kept")
	}
	if b, ok := e.s.Bases.Load("n01jf8x3"); !ok || b.Text != "hello world" {
		t.Fatalf("base not moved: %+v", b)
	}
	if p := e.s.Pending(); len(p) != 1 || p[0] != "a.md" {
		t.Fatalf("pending %v", p)
	}
	r := e.push("a.md")
	if r.Outcome != PushMerged || e.srv.Text("n01jf8x3") != "hello brave world" {
		t.Fatalf("push %+v server %q", r, e.srv.Text("n01jf8x3"))
	}
}

// A push that meets the 404 before the catch-up saw the tombstone moves
// the note and pushes under the new id.
func TestRekey_PushFollowsNewID(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "hello world")
	e.pull("a", "a.md")
	e.editLocal("a.md", "hello brave world")
	e.srv.RekeyNote("a", "n0zz", "")
	r := e.push("a.md")
	if r.Outcome != PushMerged || e.srv.Text("n0zz") != "hello brave world" || e.read("a.md").ID != "n0zz" {
		t.Fatalf("push %+v server %q", r, e.srv.Text("n0zz"))
	}
	if conflictCopies(t, e.root) != 0 {
		t.Fatal("a re-key is not a conflict")
	}
}

// A file without frontmatter cannot carry the new id: an alias does.
func TestRekey_NoFrontmatterIsKnownByItsPath(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("plain", "plain.md", "body")
	snap, _ := e.cl.GetNoteSnapshot(context.Background(), "v1", "plain")
	if err := os.WriteFile(e.path("plain.md"), []byte("body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, _ := filesystemRead(e.path("plain.md"))
	if err := e.s.Record(n.ID, e.path("plain.md"), snap); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Rekey(n.ID, "n0al", e.path("plain.md")); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(e.path("plain.md")); string(raw) != "body\n" {
		t.Fatalf("file changed: %q", raw)
	}
	if id := e.s.idOf(e.path("plain.md"), n); id != "n0al" {
		t.Fatalf("id %q", id)
	}
	if e.s.ServerID(n.ID) != n.ID { // another folder may have a plain.md too
		t.Fatal("an alias of the file name")
	}
}

// When another local file already holds the new id, both are kept and
// the result says so.
func TestRekey_TargetExistsKeepsBoth(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "one")
	e.srv.AddNote("b", "b.md", "two")
	e.pull("a", "a.md")
	e.pull("b", "b.md")
	c, err := e.s.Rekey("a", "b", "")
	if err != nil || c == nil || c.Path != "b.md" || c.Copy == "" {
		t.Fatalf("conflict %+v err %v", c, err)
	}
	if e.read("b.md").Content != "two" || e.read(c.Copy).Content != "one" {
		t.Fatal("both versions must be kept")
	}
}

func filesystemRead(p string) (*domain.Note, error) { return filesystem.ReadNote(p) }
