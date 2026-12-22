package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if p := e.s.Pending(); len(p) != 1 || p[0] != "b.md" {
		t.Fatalf("pending = %v", p)
	}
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

// slipEnv is a synced note whose file name does not say its id, both sides
// edited, and a push that ends in writeBack or in conflictAs. during runs
// while the server works on it.
func slipEnv(t *testing.T, fail []string, during func(e *pushEnv)) *pushEnv {
	t.Helper()
	e := newPushEnv(t)
	e.srv.AddNote("a", "nota.md", "um\n\ndois\n\ntres")
	e.pull("a", "nota.md")
	e.editLocal("nota.md", "um\n\ndois\n\ntres, meu")
	e.srv.RemoteEdit("a", "um, da Ana\n\ndois\n\ntres")
	e.srv.Fail409 = fail
	e.srv.OnDiff = func(fakeserver.DiffRequest) {
		e.srv.OnDiff = nil
		during(e)
	}
	e.push("nota.md")
	return e
}

// While the server answers, the file is unreadable as the note for a moment.
// The server's text reaches no file, so it must not become the base: the
// next push would send its absence as a deletion of the other person's work.
func TestNoBaseForATextNoFileReceived(t *testing.T) {
	for path, fail := range map[string][]string{"writeBack": nil, "conflictAs": {"base_too_old"}} {
		var before string
		for name, c := range map[string]struct{ during, restore func(e *pushEnv) }{
			"header slip": {
				func(e *pushEnv) {
					before = e.file("nota.md")
					e.put("nota.md", strings.Replace(before, "tags:\n  - x\n", "tags: x\n", 1))
				},
				func(e *pushEnv) { e.put("nota.md", before) },
			},
			"half written": {
				func(e *pushEnv) { before = e.file("nota.md"); e.put("nota.md", "") },
				func(e *pushEnv) { e.put("nota.md", before) },
			},
			"removed and put back": {
				func(e *pushEnv) { before = e.file("nota.md"); e.remove("nota.md") },
				func(e *pushEnv) { e.put("nota.md", before) },
			},
		} {
			t.Run(path+"/"+name, func(t *testing.T) {
				e := slipEnv(t, fail, c.during)
				if _, ok := e.s.Bases.Load("a"); ok {
					t.Error("a base no file received")
				}
				c.restore(e)
				e.push("nota.md")
				if got := e.srv.Text("a"); !strings.Contains(got, "um, da Ana") {
					t.Errorf("the other person's change is gone: %q", got)
				}
				mine := false // here, or in a copy
				m, _ := filepath.Glob(e.path("*.md"))
				for _, p := range m {
					b, _ := os.ReadFile(p)
					mine = mine || strings.Contains(string(b), "tres, meu")
				}
				if !mine {
					t.Error("the local change is gone")
				}
			})
		}
	}
}

// A program that saves by removing the file first is waited for.
func TestRereadWaitsForASaveInProgress(t *testing.T) {
	old := rereadWait
	rereadWait = 800 * time.Millisecond
	defer func() { rereadWait = old }()
	done := make(chan struct{})
	e := slipEnv(t, nil, func(e *pushEnv) {
		text := e.file("nota.md")
		e.remove("nota.md")
		go func() {
			defer close(done)
			time.Sleep(50 * time.Millisecond)
			_ = os.WriteFile(e.path("nota.md"), []byte(text), 0o644)
		}()
	})
	<-done
	e.want("nota.md", "um, da Ana\n\ndois\n\ntres, meu")
	if _, ok := e.s.Bases.Load("a"); !ok {
		t.Fatal("no base")
	}
}

// An id made from a file name is no proof: a plain a.md somewhere else is
// not the note a.
func TestLocateIgnoresIDsMadeFromFileNames(t *testing.T) {
	e, _ := lateEnv(t)
	e.editLocal("a.md", "hello brave world")
	e.srv.OnDiff = func(fakeserver.DiffRequest) {
		e.remove("a.md")
		_ = os.Mkdir(e.path("outra"), 0o755)
		e.put("outra/a.md", "outro texto\n")
	}
	e.push("a.md")
	if got := e.file("outra/a.md"); got != "outro texto\n" {
		t.Fatalf("another file was written: %q", got)
	}
}

// The file found by its id holds another text: the unsent one is kept too.
func TestConflictKeepsBothTextsWhenAnotherFileIsFound(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		e, api := lateEnv(t)
		e.editLocal("a.md", "hello brave world")
		swap := func() {
			e.move("a.md", "b.md")
			e.editLocal("b.md", "outro texto")
		}
		if deleted {
			e.s.API = &lateChanges{lateAPI: api, onChanges: swap}
			e.srv.RemoveNote("a", "deleted", "")
		} else {
			e.srv.RemoteEdit("a", "# hello world")
			e.srv.Fail409 = []string{"base_too_old"}
			api.onSnapshot = swap
		}
		if res := e.push("a.md"); res.Outcome != PushConflict {
			t.Fatalf("outcome %v", res.Outcome)
		}
		var texts []string
		m, _ := filepath.Glob(e.path("*.conflict-*.md"))
		for _, p := range m {
			texts = append(texts, e.read(filepath.Base(p)).Content)
		}
		if got := strings.Join(texts, "|"); got != "outro texto|hello brave world" && got != "hello brave world|outro texto" {
			t.Errorf("deleted %v: copies %q", deleted, got)
		}
	}
}

// onGone removes only a file it read again.
func TestDeletedNoteLeavesAFileItCannotRead(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "nota.md", "um")
	e.pull("a", "nota.md")
	e.editLocal("nota.md", "um, meu")
	slip := strings.Replace(strings.Replace(e.file("nota.md"), "tags:\n  - x\n", "tags: x\n", 1), "meu", "meu e mais", 1)
	e.s.API = &lateChanges{lateAPI: &lateAPI{Client: e.cl}, onChanges: func() { e.put("nota.md", slip) }}
	e.srv.RemoveNote("a", "deleted", "")
	res := e.push("nota.md")
	if res.Outcome != PushConflict || e.file("nota.md") != slip {
		t.Fatalf("%+v, files %s", res, e.files())
	}
	e.want(res.ConflictPath, "um, meu")
}

func TestMirrorLeavesAFileItCannotRead(t *testing.T) {
	e := newPushEnv(t)
	api := &lateAPI{Client: e.cl}
	e.s.API = api
	e.srv.AddNote("a", "nota.md", "um")
	e.pull("a", "nota.md")
	slip := strings.Replace(e.file("nota.md"), "tags:\n  - x\n", "tags: x\n", 1)
	api.onSnapshot = func() { e.put("nota.md", slip) }
	e.srv.RemoteEdit("a", "um, da Ana")
	m := &Mirror{Syncer: e.s}
	if err := m.ApplyNote(context.Background(), account.RemoteNote{ID: "a", Path: "pasta/nota.md"}, &MirrorStats{}); err != nil {
		t.Fatal(err)
	}
	if e.files() != "nota.md" || e.file("nota.md") != slip {
		t.Fatalf("files %s\n%s", e.files(), e.file("nota.md"))
	}
	if b, _ := e.s.Bases.Load("a"); b == nil || b.Text != "um" {
		t.Fatalf("base %+v", b)
	}
}

// SyncNote knows a note by the same id as Push.
func TestSyncNoteFindsACanvasInASubfolder(t *testing.T) {
	syncNoteBy(t, "sub/mapa.canvas", "sub/mapa.canvas", `{"nodes":[]}`, `{"nodes":[],"edges":[]}`, "")
}

func TestSyncNoteFindsARekeyedNoteByItsAlias(t *testing.T) {
	syncNoteBy(t, "plain", "plain.md", "corpo", "corpo novo", "n0al")
}

func syncNoteBy(t *testing.T, id, rel, text, next, newID string) {
	t.Helper()
	ctx := context.Background()
	e := newPushEnv(t)
	if err := os.MkdirAll(filepath.Dir(e.path(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	e.srv.AddNote(id, rel, text)
	e.put(rel, text+"\n")
	snap, err := e.cl.GetNoteSnapshot(ctx, "v1", id)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Record(id, e.path(rel), snap); err != nil {
		t.Fatal(err)
	}
	if newID != "" {
		e.srv.RekeyNote(id, newID, rel)
		if _, err := e.s.Rekey(id, newID, e.path(rel)); err != nil {
			t.Fatal(err)
		}
		id = newID
	}
	e.srv.RemoteEdit(id, next)
	res, err := e.s.SyncNote(ctx, e.path(rel))
	if err != nil || res.Outcome != PushPulled || e.file(rel) != next+"\n" {
		t.Fatalf("%+v, %v, file %q", res, err, e.file(rel))
	}
	if e.s.Cache.Notes[id].Hash != BodyHash(next) {
		t.Fatal("not recorded")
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
