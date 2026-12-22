package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

// lateAPI runs a hook once, after the server answered and before the caller
// sees it: what a person does in the file during a request.
type lateAPI struct {
	*account.Client
	onSnapshot, onContent func()
}

func once(f *func()) {
	if g := *f; g != nil {
		*f = nil
		g()
	}
}

func (a *lateAPI) GetNoteSnapshot(ctx context.Context, v, n string) (*account.NoteSnapshot, error) {
	s, err := a.Client.GetNoteSnapshot(ctx, v, n)
	once(&a.onSnapshot)
	return s, err
}

func (a *lateAPI) GetNoteContent(ctx context.Context, v, n string) (*account.NoteContent, error) {
	c, err := a.Client.GetNoteContent(ctx, v, n)
	once(&a.onContent)
	return c, err
}

// lateEnv is one synced note, a.md, and the hooks.
func lateEnv(t *testing.T) (*pushEnv, *lateAPI) {
	t.Helper()
	e := newPushEnv(t)
	api := &lateAPI{Client: e.cl}
	e.s.API = api
	e.srv.AddNote("a", "a.md", "hello world")
	e.pull("a", "a.md")
	e.s.Cache.Cursor, e.s.Cache.MirrorFormat = e.srv.Head(), MirrorFormat
	return e, api
}

func (e *pushEnv) files() string {
	e.t.Helper()
	m, err := filepath.Glob(filepath.Join(e.root, "*"))
	if err != nil {
		e.t.Fatal(err)
	}
	for i := range m {
		m[i] = filepath.Base(m[i])
	}
	return strings.Join(m, " ")
}

func (e *pushEnv) move(from, to string) {
	e.t.Helper()
	if err := os.Rename(e.path(from), e.path(to)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *pushEnv) remove(rel string) {
	e.t.Helper()
	if err := os.Remove(e.path(rel)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *pushEnv) want(rel, text string) {
	e.t.Helper()
	if n := e.read(rel); n.Content != text {
		e.t.Fatalf("%s = %q, want %q", rel, n.Content, text)
	}
}

func (e *pushEnv) catchUp() CatchUpResult {
	e.t.Helper()
	res, err := e.s.CatchUp(context.Background(), e.cl)
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func TestMirrorKeepsASaveMadeDuringTheRequests(t *testing.T) {
	for _, when := range []string{"snapshot", "content"} {
		for _, noPush := range []bool{false, true} {
			t.Run(when, func(t *testing.T) {
				e, api := lateEnv(t)
				e.s.NoPush = noPush
				save := func() { e.editLocal("a.md", "hello world, saved") }
				if when == "snapshot" {
					api.onSnapshot = save
				} else {
					api.onContent = save
				}
				e.srv.RemoteEdit("a", "# hello world")
				res := e.catchUp()
				e.want("a.md", "hello world, saved")
				if (len(res.Stats.Dirty) == 1) != noPush || e.files() != "a.md" {
					t.Fatalf("dirty %v, files %s", res.Stats.Dirty, e.files())
				}
				if p := e.s.Pending(); len(p) != 1 {
					t.Fatalf("pending = %v", p)
				}
				// the normal push then merges both sides
				if r := e.push("a.md"); r.Outcome != PushMerged {
					t.Fatalf("outcome %v", r.Outcome)
				}
				e.want("a.md", "# hello world, saved")
				if got := e.srv.Text("a"); got != "# hello world, saved" {
					t.Fatalf("server %q", got)
				}
			})
		}
	}
}

func TestMirrorFollowsARenameMadeDuringTheRequests(t *testing.T) {
	e, api := lateEnv(t)
	api.onContent = func() { e.move("a.md", "b.md") }
	e.srv.RemoteEdit("a", "# hello world")
	e.catchUp()
	if e.files() != "a.md" { // the one file, at the server's path as always
		t.Fatalf("files %s", e.files())
	}
	e.want("a.md", "# hello world")

	// renamed and saved: the edit wins, where it is
	api.onContent = func() { e.move("a.md", "b.md"); e.editLocal("b.md", "# hello world, saved") }
	e.srv.RemoteEdit("a", "## hello world")
	e.catchUp()
	if e.files() != "b.md" {
		t.Fatalf("files %s", e.files())
	}
	e.want("b.md", "# hello world, saved")
	if r := e.push("b.md"); r.Outcome != PushMerged {
		t.Fatalf("outcome %v", r.Outcome)
	}
	e.want("b.md", "## hello world, saved")
}

func TestMirrorFindsAFileRenamedSinceItsIndex(t *testing.T) {
	e, _ := lateEnv(t)
	m := &Mirror{Syncer: e.s}
	m.buildIndex()
	e.move("a.md", "b.md")
	e.srv.RemoteEdit("a", "# hello world")
	if err := m.ApplyNote(context.Background(), account.RemoteNote{ID: "a", Path: "a.md", Title: "A"}, &MirrorStats{}); err != nil {
		t.Fatal(err)
	}
	if e.files() != "a.md" {
		t.Fatalf("files %s", e.files())
	}
}

func TestSyncNoteKeepsASaveMadeDuringTheRequest(t *testing.T) {
	e, api := lateEnv(t)
	api.onSnapshot = func() { e.editLocal("a.md", "hello world, saved") }
	e.srv.RemoteEdit("a", "# hello world")
	res, err := e.s.SyncNote(context.Background(), e.path("a.md"))
	if err != nil || res.Outcome != PushNoop {
		t.Fatalf("%+v, %v", res, err)
	}
	e.want("a.md", "hello world, saved")
	if r := e.push("a.md"); r.Outcome != PushMerged {
		t.Fatalf("outcome %v", r.Outcome)
	}
	e.want("a.md", "# hello world, saved")

	// removed or renamed meanwhile: the old path does not come back
	api.onSnapshot = func() { e.move("a.md", "b.md") }
	e.srv.RemoteEdit("a", "## hello world, saved")
	if res, err = e.s.SyncNote(context.Background(), e.path("a.md")); err != nil || res.Path != "b.md" || e.files() != "b.md" {
		t.Fatalf("%+v, %v, files %s", res, err, e.files())
	}
	e.want("b.md", "## hello world, saved")
	api.onSnapshot = func() { e.remove("b.md") }
	e.srv.RemoteEdit("a", "x")
	if res, err = e.s.SyncNote(context.Background(), e.path("b.md")); err != nil || e.files() != "" {
		t.Fatalf("%+v, %v, files %s", res, err, e.files())
	}
}

func TestConflictKeepsASaveMadeDuringTheRequest(t *testing.T) {
	conflict := func(t *testing.T, during func(e *pushEnv)) (*pushEnv, PushResult) {
		t.Helper()
		e, api := lateEnv(t)
		e.editLocal("a.md", "hello brave world")
		e.srv.RemoteEdit("a", "# hello world")
		e.srv.Fail409 = []string{"base_too_old"}
		api.onSnapshot = func() { during(e) }
		return e, e.push("a.md")
	}
	t.Run("saved", func(t *testing.T) {
		e, res := conflict(t, func(e *pushEnv) { e.editLocal("a.md", "hello brave new world") })
		if res.Outcome != PushConflict {
			t.Fatalf("outcome %v", res.Outcome)
		}
		e.want(res.ConflictPath, "hello brave new world")
		e.want("a.md", "# hello world")
	})
	t.Run("renamed", func(t *testing.T) {
		e, res := conflict(t, func(e *pushEnv) { e.move("a.md", "b.md") })
		if res.Path != "b.md" || !strings.HasPrefix(res.ConflictPath, "b.conflict-") {
			t.Fatalf("%+v", res)
		}
		e.want("b.md", "# hello world")
		e.want(res.ConflictPath, "hello brave world")
		if _, err := os.Stat(e.path("a.md")); err == nil {
			t.Fatal("the old path came back")
		}
	})
	t.Run("removed", func(t *testing.T) { // the unsent text exists only here
		e, res := conflict(t, func(e *pushEnv) { e.remove("a.md") })
		e.want(res.ConflictPath, "hello brave world")
		if e.files() != res.ConflictPath {
			t.Fatalf("files %s", e.files())
		}
	})
	t.Run("same as the server", func(t *testing.T) {
		e, res := conflict(t, func(e *pushEnv) { e.editLocal("a.md", "# hello world") })
		if res.Outcome != PushNoop || e.files() != "a.md" || len(e.s.Pending()) != 0 {
			t.Fatalf("%+v, files %s", res, e.files())
		}
	})
}

func TestMergedPushFollowsARenameMadeDuringIt(t *testing.T) {
	for name, during := range map[string]func(e *pushEnv){
		"b.md": func(e *pushEnv) { e.move("a.md", "b.md") },
		"":     func(e *pushEnv) { e.remove("a.md") },
	} {
		e, _ := lateEnv(t)
		e.editLocal("a.md", "hello brave world")
		e.srv.RemoteEdit("a", "# hello world")
		e.srv.OnDiff = func(fakeserver.DiffRequest) { during(e) }
		if res := e.push("a.md"); res.Outcome != PushMerged || e.files() != name {
			t.Fatalf("%q: %+v, files %s", name, res, e.files())
		}
		if name != "" {
			e.want(name, "# hello brave world")
		}
		if p := e.s.Pending(); len(p) != 0 {
			t.Fatalf("pending %v", p)
		}
	}
}

// lateChanges is lateAPI with a hook after /changes (the tombstones).
type lateChanges struct {
	*lateAPI
	onChanges func()
}

func (a *lateChanges) Changes(ctx context.Context, v string, after int64, limit int) (*account.ChangesPage, error) {
	p, err := a.Client.Changes(ctx, v, after, limit)
	once(&a.onChanges)
	return p, err
}

func TestDeletedNoteKeepsASaveMadeDuringTheRequest(t *testing.T) {
	e, api := lateEnv(t)
	e.s.API = &lateChanges{lateAPI: api, onChanges: func() { e.editLocal("a.md", "hello brave new world") }}
	e.editLocal("a.md", "hello brave world")
	e.srv.RemoveNote("a", "deleted", "")
	res := e.push("a.md")
	if res.Outcome != PushConflict || e.files() != res.ConflictPath {
		t.Fatalf("%+v, files %s", res, e.files())
	}
	e.want(res.ConflictPath, "hello brave new world")
}
