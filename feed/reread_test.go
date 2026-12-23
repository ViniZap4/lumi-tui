package feed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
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
					e.put("nota.md", strings.Replace(before, "tags:\n  - x\n", "tags: [x\n", 1))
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
		res := e.push("a.md")
		if res.Outcome != PushConflict || res.OtherCopy == "" || res.Copies() != res.OtherCopy+", "+res.ConflictPath {
			t.Fatalf("%+v", res)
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
	slip := strings.Replace(strings.Replace(e.file("nota.md"), "tags:\n  - x\n", "tags: [x\n", 1), "meu", "meu e mais", 1)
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
	slip := strings.Replace(e.file("nota.md"), "tags:\n  - x\n", "tags: [x\n", 1)
	api.onSnapshot = func() { e.put("nota.md", slip) }
	e.srv.RemoteEdit("a", "um, da Ana")
	m := &Mirror{Syncer: e.s}
	err := m.ApplyNote(context.Background(), account.RemoteNote{ID: "a", Path: "pasta/nota.md"}, &MirrorStats{})
	if ue := (*UnreadableError)(nil); !errors.As(err, &ue) || ue.Path != "nota.md" {
		t.Fatalf("error %v", err)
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
	syncNoteBy(t, "sub-mapa.canvas", "sub/mapa.canvas", `{"nodes":[]}`, `{"nodes":[],"edges":[]}`, "")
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

// `tags: x` is valid YAML with a wrong type: the note keeps its id, so the
// file receives the merged text, under the header as it is.
func TestPushWritesUnderAHeaderWithAnOddValue(t *testing.T) {
	var slip string
	e := slipEnv(t, nil, func(e *pushEnv) {
		slip = strings.Replace(e.file("nota.md"), "tags:\n  - x\n", "tags: x\n", 1)
		e.put("nota.md", slip)
	})
	if got, want := e.file("nota.md"), strings.Replace(slip, "\num\n", "\num, da Ana\n", 1); got != want {
		t.Fatalf("file:\n%s\nwant:\n%s", got, want)
	}
	if len(e.s.Pending()) != 0 || e.files() != "nota.md" {
		t.Fatalf("pending %v, files %s", e.s.Pending(), e.files())
	}
}

// failing is an API whose /content fails while err is set.
type failing struct {
	*account.Client
	err error
}

func (a *failing) GetNoteContent(ctx context.Context, v, n string) (*account.NoteContent, error) {
	if a.err != nil {
		return nil, a.err
	}
	return a.Client.GetNoteContent(ctx, v, n)
}

// A new note whose header cannot be read is not written with half of it: it
// arrives whole on the next pass.
func TestMirrorWritesNoPartialHeader(t *testing.T) {
	for _, status := range []int{422, 503} {
		e := newPushEnv(t)
		api := &failing{Client: e.cl, err: &account.APIError{Status: status}}
		e.s.API = api
		e.srv.AddNote("a", "a.md", "corpo")
		e.srv.SetFrontmatter("a", map[string]any{"id": "a", "due": "2026-03-01T00:00:00Z"})
		res, err := e.s.CatchUp(context.Background(), e.cl)
		if e.files() != "" {
			t.Fatalf("%d: wrote\n%s", status, e.file("a.md"))
		}
		// the text came, so it is this note only: recorded, the pass goes on
		if err != nil || len(res.Stats.Refused) != 1 {
			t.Fatalf("%d: %v, %+v", status, err, res.Stats)
		}
		api.err = nil
		e.catchUp()
		want := "---\nid: a\ndue: 2026-03-01\ntitle: A\ncreated_at: 2026-11-01T10:00:00Z\nupdated_at: 2026-11-01T10:00:00Z\n---\n\ncorpo\n"
		if got := e.file("a.md"); got != want {
			t.Fatalf("%d: file\n%s", status, got)
		}
	}
}

// The server writes id and updated_at after a body edit: still no title, so
// the note list's is used.
func TestMirrorTakesTheListTitleWheneverThereIsNone(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "corpo")
	e.srv.SetFrontmatter("a", map[string]any{"id": "a", "updated_at": "2026-12-01T10:00:00Z"})
	e.catchUp()
	want := "---\nid: a\nupdated_at: 2026-12-01T10:00:00Z\ntitle: A\ncreated_at: 2026-11-01T10:00:00Z\n---\n\ncorpo\n"
	if got := e.file("a.md"); got != want {
		t.Fatalf("file:\n%s", got)
	}
}

func TestRekeyWritesThroughASymlink(t *testing.T) {
	e, _ := lateEnv(t)
	e.move("a.md", "real.md")
	if err := os.Symlink("real.md", e.path("a.md")); err != nil {
		t.Skip(err)
	}
	if _, err := e.s.Rekey("a", "n0al", e.path("a.md")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(e.path("a.md")); info.Mode()&os.ModeSymlink == 0 || e.read("a.md").ID != "n0al" {
		t.Fatalf("link %v, id %q", info.Mode(), e.read("a.md").ID)
	}
}

// A folder renamed, or removed, after the index was made costs one more read
// of the book, not one for each of its notes.
func TestRenamedFolderCostsOneWalk(t *testing.T) {
	for _, removed := range []bool{false, true} {
		e := newPushEnv(t)
		var rows []account.RemoteNote
		for _, id := range []string{"n1", "n2", "n3", "n4", "n5"} {
			rel := "pasta/nota " + id + ".md"
			e.srv.AddNote(id, rel, "um")
			e.pull(id, rel)
			e.srv.RemoteEdit(id, "dois")
			rows = append(rows, account.RemoteNote{ID: id, Path: rel, Title: id})
		}
		m := &Mirror{Syncer: e.s}
		m.buildIndex()
		if removed {
			if err := os.RemoveAll(e.path("pasta")); err != nil {
				t.Fatal(err)
			}
		} else {
			e.move("pasta", "outra")
		}
		before := e.s.walks
		for _, r := range rows {
			if err := m.ApplyNote(context.Background(), r, &MirrorStats{}); err != nil {
				t.Fatal(err)
			}
			e.want(r.Path, "dois")
		}
		if got := e.s.walks - before; got != 1 {
			t.Errorf("removed %v: %d walks", removed, got)
		}
		if left, _ := filepath.Glob(e.path("outra/*")); len(left) != 0 {
			t.Errorf("duplicates %v", left)
		}
	}
}

// A slip in the header while the server answers: the note stays on the list
// of the ones to try again, shown with its path, until the file can be read,
// and then takes the server's change without a new edit there.
func TestUnreadableNoteIsRetriedUntilItCatchesUp(t *testing.T) {
	setup := func(t *testing.T) (e *pushEnv, api *lateAPI, good, slip string) {
		e = newPushEnv(t)
		api = &lateAPI{Client: e.cl}
		e.s.API = api
		e.srv.AddNote("a", "nota.md", "um\n\ndois\n\ntres")
		e.pull("a", "nota.md")
		e.s.Cache.Cursor, e.s.Cache.MirrorFormat = e.srv.Head(), MirrorFormat
		good = e.file("nota.md")
		return e, api, good, strings.Replace(good, "tags:\n  - x\n", "tags: [x\n", 1)
	}
	stuck := func(t *testing.T, e *pushEnv, res CatchUpResult) {
		t.Helper()
		if len(res.Stats.Refused) != 1 || !strings.HasPrefix(res.Stats.Refused[0], "nota.md: ") || len(e.s.Cache.Stuck) != 1 {
			t.Fatalf("refused %v, stuck %v", res.Stats.Refused, e.s.Cache.Stuck)
		}
	}
	t.Run("mirror", func(t *testing.T) {
		e, api, good, slip := setup(t)
		api.onContent = func() { e.put("nota.md", slip) }
		e.srv.RemoteEdit("a", "um, da Ana\n\ndois\n\ntres")
		stuck(t, e, e.catchUp())
		stuck(t, e, e.catchUp())
		if e.file("nota.md") != slip {
			t.Fatalf("written while unreadable:\n%s", e.file("nota.md"))
		}
		e.put("nota.md", good)
		if res := e.catchUp(); len(res.Stats.Refused) != 0 || len(e.s.Cache.Stuck) != 0 {
			t.Fatalf("refused %v, stuck %v", res.Stats.Refused, e.s.Cache.Stuck)
		}
		e.want("nota.md", "um, da Ana\n\ndois\n\ntres")
	})
	for name, fail := range map[string][]string{"writeBack": nil, "conflictAs": {"base_too_old"}} {
		t.Run(name, func(t *testing.T) {
			e, _, _, _ := setup(t)
			e.editLocal("nota.md", "um\n\ndois\n\ntres, meu")
			good := e.file("nota.md")
			e.srv.RemoteEdit("a", "um, da Ana\n\ndois\n\ntres")
			e.srv.Fail409 = fail
			e.srv.OnDiff = func(fakeserver.DiffRequest) {
				e.srv.OnDiff = nil
				e.put("nota.md", strings.Replace(good, "tags:\n  - x\n", "tags: [x\n", 1))
			}
			e.catchUp() // pushes the edit; the entry it leaves survives this pass
			if len(e.s.Cache.Stuck) != 1 {
				t.Fatalf("stuck %v", e.s.Cache.Stuck)
			}
			stuck(t, e, e.catchUp())
			e.put("nota.md", good)
			e.catchUp()
			if got := e.read("nota.md").Content; !strings.Contains(got, "um, da Ana") || len(e.s.Cache.Stuck) != 0 {
				t.Fatalf("file %q, stuck %v", got, e.s.Cache.Stuck)
			}
			if !strings.Contains(e.srv.Text("a"), "um, da Ana") {
				t.Fatalf("server %q", e.srv.Text("a"))
			}
		})
	}
	t.Run("removed during a push", func(t *testing.T) { // it comes back
		e, _, _, _ := setup(t)
		e.editLocal("nota.md", "um\n\ndois\n\ntres, meu")
		e.srv.OnDiff = func(fakeserver.DiffRequest) { e.remove("nota.md") }
		e.push("nota.md")
		e.catchUp()
		e.want("nota.md", "um\n\ndois\n\ntres, meu")
		if len(e.s.Cache.Stuck) != 0 {
			t.Fatalf("stuck %v", e.s.Cache.Stuck)
		}
	})
	t.Run("an outage keeps the entry", func(t *testing.T) {
		e, _, _, slip := setup(t)
		e.put("nota.md", slip)
		e.srv.RemoteEdit("a", "x")
		stuck(t, e, e.catchUp())
		e.remove("nota.md")
		e.s.API = &failing{Client: e.cl, err: errors.New("network: down")}
		if _, err := e.s.CatchUp(context.Background(), e.cl); err == nil || len(e.s.Cache.Stuck) != 1 {
			t.Fatalf("%v, stuck %v", err, e.s.Cache.Stuck)
		}
	})
}

// A note renamed while its header had a slip: the server's change does not
// bring a second file with the same id. Once the header can be read, the
// renamed file takes the change.
func TestRenamedNoteWithABrokenHeaderIsNotWrittenTwice(t *testing.T) {
	for _, id := range []string{"a", "velho"} { // or by an old id of the note
		t.Run(id, func(t *testing.T) { renamedAndBroken(t, id) })
	}
}

func renamedAndBroken(t *testing.T, id string) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "nota.md", "um\n\ndois")
	e.pull("a", "nota.md")
	e.s.Cache.Cursor, e.s.Cache.MirrorFormat = e.srv.Head(), MirrorFormat
	good := e.file("nota.md")
	slip := strings.Replace(good, "tags:\n  - x\n", "tags: [x\n", 1)
	if slip == good || !strings.Contains(slip, "id: a\n") {
		t.Fatal("no slip")
	}
	slip = strings.Replace(slip, "id: a\n", "id: "+id+"\n", 1)
	if id != "a" {
		e.s.Alias(id, "a")
	}
	e.move("nota.md", "outra.md")
	e.put("outra.md", slip)
	e.srv.RemoteEdit("a", "um, da Ana\n\ndois")
	for range 2 {
		res := e.catchUp()
		if len(res.Stats.Refused) != 1 || !strings.HasPrefix(res.Stats.Refused[0], "outra.md: ") {
			t.Fatalf("refused %v", res.Stats.Refused)
		}
		if _, err := os.Stat(e.path("nota.md")); err == nil || e.file("outra.md") != slip {
			t.Fatal("a second file, or the first was written")
		}
	}
	e.put("outra.md", good)
	e.catchUp()
	if n := len(strings.Fields(e.files())); n != 1 || len(e.s.Cache.Stuck) != 0 {
		t.Fatalf("files %s, stuck %v", e.files(), e.s.Cache.Stuck)
	}
	e.want(e.files(), "um, da Ana\n\ndois")
}

// duringChanges runs do while a pass asks for the changes, which then fail.
type duringChanges struct {
	ChangesAPI
	do func()
}

func (d duringChanges) Changes(context.Context, string, int64, int) (*account.ChangesPage, error) {
	d.do()
	return nil, errors.New("no answer")
}

// duringPass runs do when a pass asks for the text of note id.
type duringPass struct {
	*account.Client
	id string
	do func()
}

func (d duringPass) GetNoteSnapshot(ctx context.Context, v, n string) (*account.NoteSnapshot, error) {
	if n == d.id {
		d.do()
	}
	return d.Client.GetNoteSnapshot(ctx, v, n)
}

// The editor saves while the pass that moved the note still runs: the cache on
// disk does not say where it is yet.
func TestAMoveIsKnownWhileThePassRuns(t *testing.T) {
	e := newPushEnv(t)
	b := books.Book{ID: "book1", Kind: books.KindBound, ServerURL: e.srv.URL, Account: "ana", VaultID: "v1", Path: e.root}
	reg := &books.Registry{}
	reg.Add(b)
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	m.SetCacheDir(e.cache)
	m.ctx = context.Background()
	e.put("a.md", "um\n")
	e.srv.AddNote("a", "a.md", "um")
	e.srv.AddNote("b", "b.md", "dois")
	e.catchUp()
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	open, read := e.read("a.md"), time.Now()
	where := func() string { at, id := m.NotePath("book1", open, "a.md", read); return at + " " + id }
	e.srv.RekeyNote("a", "a2", "sub/a.md")
	e.srv.RemoteEdit("b", "tres")
	during := ""
	m.API = func(account.Account) (ChangesAPI, VaultAPI, error) {
		return duringPass{Client: e.cl, id: "b", do: func() { during = where() }}, nil, nil
	}
	m.mu.Lock()
	m.infoLocked(b).running = true
	m.mu.Unlock()
	m.runCatchUp(account.Account{Server: b.ServerURL, Username: "ana"}, b)
	if after := where(); during != "sub/a.md a2" || after != during {
		t.Fatalf("during %q, after %q", during, after)
	}
	read = time.Now().Add(time.Second) // another file, which came to the free path after the move
	if later := where(); later != " " {
		t.Fatalf("a later file is said to be at %q", later)
	}
	if m.bstate["book1"].moving != nil {
		t.Fatal("a later pass would still say this one's moves")
	}
	// one more new id, and then a note at the old path
	c := LoadCache(e.cache, "book1", "v1", e.srv.URL)
	s := &Syncer{VaultID: "v1", Root: e.root, Cache: c, Bases: BasesFor(e.cache, "book1")}
	if _, err := s.Rekey("a2", "a3", e.path("sub/a.md")); err != nil {
		t.Fatal(err)
	}
	if c.Moved["a.md"].ID != "a3" {
		t.Fatalf("moved %v", c.Moved)
	}
	if s.setNote("n", NoteEntry{Path: "a.md"}); len(c.Moved) != 0 {
		t.Fatalf("moved %v", c.Moved)
	}
}

// The editor writes a hidden note again while a pass runs, which read the marks
// before and saves them after.
func TestWhatTheEditorWroteDuringAPassStaysMarked(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	b := books.Book{ID: "b", Kind: books.KindBound, ServerURL: "https://s.example", Account: "ana", VaultID: "v", Path: root}
	reg := &books.Registry{}
	reg.Add(b)
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	m.SetCacheDir(cache)
	m.ctx = context.Background()
	c := LoadCache(cache, b.ID, b.VaultID, b.ServerURL)
	c.Unsynced = map[string]UnsyncedNote{"a": {Reason: UnsyncedHidden, Hashes: []string{BodyHash("um")}}}
	if err := c.Save(cache, b.ID); err != nil {
		t.Fatal(err)
	}
	wrote := false
	api := duringChanges{do: func() {
		if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("um, meu\n"), 0o644); err != nil {
			t.Error(err)
		}
		wrote = m.Wrote("b", Wrote{Path: "a.md", Was: "um", Now: "um, meu"})
	}}
	m.API = func(account.Account) (ChangesAPI, VaultAPI, error) { return api, nil, nil }
	m.mu.Lock()
	m.infoLocked(b).running = true
	m.mu.Unlock()
	m.runCatchUp(account.Account{Server: b.ServerURL, Username: "ana"}, b)
	u := LoadCache(cache, b.ID, b.VaultID, b.ServerURL).Unsynced["a"]
	if !wrote || u.Path != "a.md" || !slices.Contains(u.Hashes, BodyHash("um, meu")) {
		t.Fatalf("wrote %v, mark %+v", wrote, u)
	}
}

// What a running pass says of its moves: one that failed is not said, a file
// moved twice is where it is now, and a file read after the move is another.
func TestTheMovesOfARunningPass(t *testing.T) {
	e := newPushEnv(t)
	b := books.Book{ID: "book1", Kind: books.KindBound, ServerURL: e.srv.URL, Account: "ana", VaultID: "v1", Path: e.root}
	reg := &books.Registry{}
	reg.Add(b)
	m := NewManager(&books.Store{Registry: reg}, nil)
	m.SetCacheDir(e.cache)
	e.put("nota.md", "um\n")
	n := e.read("nota.md")
	first := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	where := func(rel string, read time.Time) string {
		at, id := m.NotePath("book1", n, rel, read)
		return at + " " + id
	}
	move := m.moving(b)
	step := func(what string, want map[string]string) {
		t.Helper()
		for rel, at := range want {
			if got := where(rel, first); got != at {
				t.Errorf("%s, %s: %q, want %q", what, rel, got, at)
			}
		}
	}
	done := move("a.md", "b.md", "x")
	step("under way", map[string]string{"a.md": "b.md x"})
	done(first.Add(time.Second), nil)
	if got := where("a.md", first.Add(time.Minute)); got != " " {
		t.Errorf("read after the move: %q", got)
	}
	move("b.md", "c.md", "x2")(time.Time{}, errors.New("disk full"))
	step("not moved", map[string]string{"a.md": "b.md x", "b.md": " "})
	move("b.md", "c.md", "x2")(first.Add(2*time.Second), nil)
	step("twice", map[string]string{"a.md": "c.md x2", "b.md": "c.md x2"})
	move("d.md", "b.md", "y")(first.Add(3*time.Second), nil) // the free path is taken
	move("b.md", "e.md", "y")(first.Add(4*time.Second), nil)
	step("another at the same path", map[string]string{"a.md": "c.md x2", "d.md": "e.md y"})
}

// The editor follows a file as soon as the mirror moved it and saves there: the
// server's text is not written over that, and the next push has both.
func TestASaveRightAfterTheMoveIsKept(t *testing.T) {
	for _, noPush := range []bool{false, true} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um\n\ndois\n\ntres")
		e.catchUp()
		e.s.NoPush = noPush
		e.srv.RekeyNote("a", "a2", "sub/a.md")
		e.srv.RemoteEdit("a2", "um deles\n\ndois\n\ntres")
		e.s.Moving = func(from, to, id string) func(time.Time, error) {
			return func(time.Time, error) {
				if from != "a.md" || to != "sub/a.md" || id != "a2" {
					t.Errorf("%s to %s, %s", from, to, id)
				}
				e.editBody(to, "um\n\ndois\n\ntres meu")
			}
		}
		res := e.catchUp()
		e.s.Moving = nil
		if got := e.s.Cache.Notes["a2"].Path; got != "sub/a.md" {
			t.Fatalf("the note is at %q", got)
		}
		if noPush {
			if e.read("sub/a.md").Content != "um\n\ndois\n\ntres meu" || len(res.Stats.Dirty) != 1 {
				t.Fatalf("%q, dirty %v", e.file("sub/a.md"), res.Stats.Dirty)
			}
			continue
		}
		if _, err := e.s.Push(context.Background(), e.path("sub/a.md")); err != nil {
			t.Fatal(err)
		}
		const both = "um deles\n\ndois\n\ntres meu"
		if got := e.read("sub/a.md").Content; got != both || strings.TrimSpace(e.srv.Text("a2")) != both {
			t.Fatalf("here %q, server %q", got, e.srv.Text("a2"))
		}
	}
}
