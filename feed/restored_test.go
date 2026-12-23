package feed

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

// Deleted and made again before this client looked: both are on one page, and the
// note is there.
func TestANoteDeletedAndMadeAgainOnOnePageStays(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	e.srv.RemoveNote("a", "deleted", "")
	e.srv.AddNote("a", "a.md", "dois")
	for range 2 {
		e.catchUp()
		if e.files() != "a.md" || e.read("a.md").Content != "dois" || !e.s.Known("a") {
			t.Fatalf("%q, %+v", e.files(), e.s.Cache)
		}
	}
}

// Hidden and shown again before this client looked: what was not sent stays, and
// the note syncs.
func TestANoteHiddenAndShownOnOnePageKeepsTheUnsentText(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	e.editLocal("a.md", "um, meu")
	e.srv.RemoveNote("a", "hidden", "")
	e.srv.AddNote("a", "a.md", "dois")
	res := e.catchUp()
	if e.s.IsUnsynced("a") || !e.s.Known("a") || len(res.Stats.Unsynced) != 0 || len(res.Stats.Conflicts) != 1 {
		t.Fatalf("%+v\n%+v", res.Stats, e.s.Cache)
	}
	if got := e.file(res.Stats.Conflicts[0].Copy); !strings.Contains(got, "um, meu") {
		t.Fatalf("the unsent text is gone:\n%s", got)
	}
}

// A tombstone older than what this client saw of the note says nothing about it,
// wherever the cursor is.
func TestAnOlderTombstoneIsOver(t *testing.T) {
	for _, reason := range []string{"deleted", "hidden", ""} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um")
		e.srv.RemoveNote("a", reason, "")
		e.srv.AddNote("a", "a.md", "um")
		e.pull("a", "a.md")
		e.s.saw("a", e.srv.Head())
		e.pull("a", "a.md") // another record of it
		e.srv.Hide("a")     // else the page says so itself
		if _, hit, err := e.s.tombstoneFor(context.Background(), "a"); hit || err != nil {
			t.Fatalf("%q counts, %v", reason, err)
		}
		e.srv.RemoveNote("a", reason, "")
		if d, hit, _ := e.s.tombstoneFor(context.Background(), "a"); !hit || d.Seq != e.srv.Head() {
			t.Fatalf("%q: the new one does not count: %+v", reason, d)
		}
	}
}

// restoredEnv is a book of three notes whose server went back to when it had only
// a, with an older text. What was in c here was never sent.
func restoredEnv(t *testing.T) *pushEnv {
	t.Helper()
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	restore := e.srv.Backup()
	e.srv.RemoteEdit("a", "um, novo")
	e.srv.AddNote("b", "b.md", "dois")
	e.srv.AddNote("c", "c.md", "tres")
	e.catchUp()
	e.editLocal("c.md", "tres, meu")
	restore()
	return e
}

func TestCatchUpWithARestoredServer(t *testing.T) {
	e := restoredEnv(t)
	b, c := e.file("b.md"), e.file("c.md")
	e.srv.AddNote("d", "d.md", "quatro") // the head is still lower than it was
	res := e.catchUp()
	if !res.Restored || res.Resync || e.s.Cache.Cursor != e.srv.Head() || e.s.Cache.Head != e.srv.Head() {
		t.Fatalf("%+v, cursor %d, head %d", res, e.s.Cache.Cursor, e.srv.Head())
	}
	if e.file("b.md") != b || e.file("c.md") != c || e.read("d.md").Content != "quatro" || res.Stats.Deleted != 0 {
		t.Fatalf("%s, %+v", e.files(), res.Stats)
	}
	if got := slices.Sorted(slices.Values(res.Stats.Restored)); !slices.Equal(got, []string{"b.md", "c.md"}) || len(res.Stats.Unsynced) != 0 {
		t.Fatalf("%+v", res.Stats)
	}
	// a: the server's text, and what it lost in a copy
	if len(res.Stats.Conflicts) != 1 || e.read("a.md").Content != "um" || !strings.Contains(e.file(res.Stats.Conflicts[0].Copy), "um, novo") {
		t.Fatalf("%q, %+v", e.read("a.md").Content, res.Stats.Conflicts)
	}
	if p := e.s.Pending(); len(p) != 0 || len(e.srv.Diffs()) != 0 || len(e.srv.ImportedPaths()) != 0 {
		t.Fatalf("pending %v, sent %+v", p, e.srv.Diffs())
	}
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	e.s = e.syncer() // another start
	e.srv.RemoteEdit("d", "cinco")
	if res = e.catchUp(); res.Restored || e.read("d.md").Content != "cinco" || e.file("b.md") != b || e.file("c.md") != c {
		t.Fatalf("%+v, %s", res, e.files())
	}
	for _, rel := range []string{"b.md", "c.md"} {
		if id := e.s.LeftBehind(e.path(rel), e.read(rel)); id != rel[:1] {
			t.Fatalf("%s is %q", rel, id)
		}
	}
}

// An edit made on a text that the restored server no longer has is not merged into
// the older one: both stay.
func TestAnEditOnATextTheServerLost(t *testing.T) {
	for _, sync := range []bool{false, true} {
		e := restoredEnv(t)
		e.editLocal("a.md", "um, novo, meu")
		res, err := e.s.Push(context.Background(), e.path("a.md"))
		if sync {
			e = restoredEnv(t)
			res, err = e.s.SyncNote(context.Background(), e.path("a.md"))
		}
		if err != nil || res.Outcome != PushConflict || len(e.srv.Diffs()) != 0 || e.srv.Text("a") != "um" || e.read("a.md").Content != "um" {
			t.Fatalf("%+v, %v, sent %+v", res, err, e.srv.Diffs())
		}
		if got := e.file(res.ConflictPath); !strings.Contains(got, "um, novo") || !sync && !strings.Contains(got, "meu") {
			t.Fatalf("copy:\n%s", got)
		}
	}
}

// Another device sent its copy: the note is back, with what is here.
func TestANoteTheRestoredServerGetsBack(t *testing.T) {
	e := restoredEnv(t)
	e.catchUp()
	e.srv.AddNote("b", "b.md", "dois")
	e.srv.AddNote("c", "c.md", "tres")
	res := e.catchUp()
	if len(e.s.Cache.Restored) != 0 || !e.s.Known("b") || !e.s.Known("c") || e.read("b.md").Content != "dois" {
		t.Fatalf("%+v", e.s.Cache)
	}
	if len(res.Stats.Conflicts) != 1 || !strings.Contains(e.file(res.Stats.Conflicts[0].Copy), "tres, meu") {
		t.Fatalf("%+v", res.Stats)
	}
}

// The list can miss a live note: it is asked about, and goes on.
func TestARestoredServersListThatMissesANote(t *testing.T) {
	e := restoredEnv(t)
	e.srv.AddNote("b", "b.md", "dois")
	e.srv.Unlisted = map[string]bool{"b": true}
	if e.catchUp(); !e.s.Known("b") || len(e.s.Cache.Restored) != 1 {
		t.Fatalf("%+v", e.s.Cache)
	}
}

// unproven are the bases that prove nothing about a text a restored server gave.
var unproven = map[string]func(e *pushEnv, b Base) error{
	"no base":            func(e *pushEnv, b Base) error { return e.s.Bases.Delete(b.NoteID) },
	"base without epoch": func(e *pushEnv, b Base) error { b.CRDTEpoch = ""; return e.s.Bases.Save(b) },
	"another epoch":      func(e *pushEnv, b Base) error { b.CRDTEpoch = "older"; return e.s.Bases.Save(b) },
	// (a clock says nothing across histories)
	"base without epoch, covered": func(e *pushEnv, b Base) error { b.CRDTEpoch, b.VectorClock = "", ""; return e.s.Bases.Save(b) },
	"another epoch, covered":      func(e *pushEnv, b Base) error { b.CRDTEpoch, b.VectorClock = "older", ""; return e.s.Bases.Save(b) },
	// (one history that lost its end, as before)
	"base not covered": func(*pushEnv, Base) error { return nil },
}

func (e *pushEnv) spoil(id string, how func(*pushEnv, Base) error) {
	e.t.Helper()
	b, ok := e.s.Bases.Load(id)
	if !ok {
		e.t.Fatal("no base")
	}
	if err := how(e, *b); err != nil {
		e.t.Fatal(err)
	}
}

func (e *pushEnv) oneCopy(text string) {
	e.t.Helper()
	c := e.conflictCopies()
	if len(c) != 1 {
		e.t.Fatalf("copies %v of %s", c, e.files())
	}
	if n, err := filesystem.ReadNote(c[0]); err != nil || n.Content != text {
		e.t.Fatalf("copy %+v, %v", n, err)
	}
}

// ApplyNote: the older text of a restored server never takes the place of a clean
// newer one without a copy.
func TestApplyNoteAfterARestoreCopiesWhatIsNotProven(t *testing.T) {
	for name, how := range unproven {
		t.Run(name, func(t *testing.T) {
			e := restoredEnv(t)
			e.spoil("a", how)
			res := e.catchUp()
			e.want("a.md", "um")
			e.oneCopy("um, novo")
			if len(res.Stats.Conflicts) != 1 || len(e.srv.Diffs()) != 0 || e.s.Cache.Unproven["a"] {
				t.Fatalf("%+v, %v", res.Stats, e.s.Cache.Unproven)
			}
			// applied: from now on its text follows the server's as any other
			e.srv.RemoteEdit("a", "um, depois")
			e.catchUp()
			e.want("a.md", "um, depois")
			e.oneCopy("um, novo")
		})
	}
}

// SyncNote, the same for `lumi vault sync`; also for a file with an edit.
func TestSyncNoteAfterARestoreCopiesWhatIsNotProven(t *testing.T) {
	for name, how := range unproven {
		for _, edit := range []string{"", " e meu"} {
			t.Run(name+edit, func(t *testing.T) {
				e := restoredEnv(t)
				e.spoil("a", how)
				if edit != "" {
					e.editBody("a.md", "um, novo"+edit)
				}
				notes, err := e.cl.ListAllNotes(context.Background(), "v1")
				if err != nil {
					t.Fatal(err)
				}
				if err := e.s.MarkRestored(notes); err != nil {
					t.Fatal(err)
				}
				res, err := e.s.SyncNote(context.Background(), e.path("a.md"))
				if err != nil || res.Outcome != PushConflict || len(e.srv.Diffs()) != 0 || e.s.Cache.Unproven["a"] {
					t.Fatalf("%+v, %v, sent %+v", res, err, e.srv.Diffs())
				}
				e.want("a.md", "um")
				e.oneCopy("um, novo" + edit)
			})
		}
	}
}

// A base the server still has all of proves that its text is the newer one, and an
// edit on the very text of the server is merged: no copies of what is not lost.
func TestAfterARestoreNoCopyOfWhatTheServerHas(t *testing.T) {
	e := newPushEnv(t)
	for _, id := range []string{"a", "b", "c"} {
		e.srv.AddNote(id, id+".md", "um")
	}
	e.catchUp()
	e.srv.RemoteEdit("a", "um, novo") // not here yet
	restore := e.srv.Backup()
	e.srv.AddNote("z", "z.md", "x")
	e.srv.AddNote("y", "y.md", "x")
	e.s.Cache.Head = e.srv.Head()
	restore()
	e.spoil("b", unproven["base without epoch"])
	e.editBody("b.md", "um e meu")
	res := e.catchUp()
	if !res.Restored || len(res.Stats.Conflicts) != 0 || len(e.conflictCopies()) != 0 {
		t.Fatalf("%+v, %s", res, e.files())
	}
	e.want("a.md", "um, novo")
	e.push("b.md")
	if got := e.srv.Text("b"); got != "um e meu" || len(e.conflictCopies()) != 0 {
		t.Fatalf("%q, %s", got, e.files())
	}
}

// A pass that stops half way, and a program that ends there: the next one knows
// which texts are not proven, also when the head is past the old one by then.
func TestARestoreOutlivesAnInterruptedPass(t *testing.T) {
	for _, ahead := range []bool{false, true} {
		e := restoredEnv(t)
		e.spoil("a", unproven["no base"])
		saved := 0
		e.s.SaveCache = func() error { saved++; return e.s.Cache.Save(e.cache, "book1") }
		e.srv.FailSnapshots = true
		if _, err := e.s.CatchUp(context.Background(), e.cl); err == nil || saved != 1 {
			t.Fatalf("%v, saved %d", err, saved)
		}
		e.srv.FailSnapshots = false
		e.want("a.md", "um, novo")
		e.s = e.syncer() // another start; nothing but SaveCache wrote the cache
		if ahead {
			for i := range 9 {
				e.srv.AddNote(string(rune('k'+i)), string(rune('k'+i))+".md", "x")
			}
		}
		e.catchUp()
		e.want("a.md", "um")
		e.oneCopy("um, novo")
		if len(e.s.Cache.Unproven) != 0 || e.s.Cache.Cursor != e.srv.Head() || len(e.s.Cache.Restored) != 2 {
			t.Fatalf("ahead %v: %+v", ahead, e.s.Cache)
		}
	}
	// and nothing is touched when that cannot be written down
	e := restoredEnv(t)
	e.s.SaveCache = func() error { return os.ErrPermission }
	if _, err := e.s.CatchUp(context.Background(), e.cl); err == nil || e.read("a.md").Content != "um, novo" {
		t.Fatal(err)
	}
}

// A write that fails after the copy was made does not add a copy at every try, and
// another text gets its own.
func TestAFailingWriteAddsNoCopies(t *testing.T) {
	e := restoredEnv(t)
	n := e.read("a.md")
	var first string
	for i := range 3 {
		e.s.Now = func() time.Time { return time.Date(2026, 11, 22, 15, i, 0, 0, time.UTC) }
		cp, err := e.s.writeConflictCopyAs(n, []string{"", " (conflito offline)", ""}[i])
		if err != nil || first != "" && cp != first {
			t.Fatalf("%q after %q, %v", cp, first, err)
		}
		first = cp
	}
	e.oneCopy("um, novo")
	other := *n
	other.Content = "outro"
	if cp, err := e.s.writeConflictCopy(&other); err != nil || cp == first || len(e.conflictCopies()) != 2 {
		t.Fatalf("%q, %v, %s", cp, err, e.files())
	}
	// other properties are another copy
	e.put("b.md", strings.Replace(e.file("a.md"), "---\n", "---\nstatus: x\n", 1))
	c := e.read("b.md")
	c.Path = n.Path
	if cp, err := e.s.writeConflictCopy(c); err != nil || cp == first || len(e.conflictCopies()) != 3 {
		t.Fatalf("%q, %v, %s", cp, err, e.files())
	}
	// a whole pass, tried again
	e = restoredEnv(t)
	for range 2 {
		e.s.Cache.unproven("a")
		if err := e.s.Bases.Delete("a"); err != nil {
			t.Fatal(err)
		}
		e.s.Cache.Notes["a"] = NoteEntry{Path: "a.md", Hash: BodyHash("um, novo")}
		e.editBody("a.md", "um, novo")
		if _, err := e.s.SyncNote(context.Background(), e.path("a.md")); err != nil {
			t.Fatal(err)
		}
	}
	e.oneCopy("um, novo")
}

// interrupted is a restored server whose first pass stopped half way: the next one
// reads the changes from the start, with tombstones from before the backup.
func interrupted(t *testing.T, before, after func(e *pushEnv)) *pushEnv {
	t.Helper()
	e := newPushEnv(t)
	e.srv.AddNote("z", "z.md", "z")
	e.srv.AddNote("a", "a.md", "primeiro")
	e.catchUp()
	e.srv.RemoveNote("a", "deleted", "")
	e.catchUp()
	if _, err := os.Stat(e.path("a.md")); err == nil {
		t.Fatal("setup: a real tombstone takes the file away")
	}
	if before != nil {
		before(e)
	}
	restore := e.srv.Backup()
	after(e)
	e.catchUp()
	restore()
	e.s.SaveCache = func() error { return e.s.Cache.Save(e.cache, "book1") }
	e.srv.FailSnapshots = true
	if _, err := e.s.CatchUp(context.Background(), e.cl); err == nil {
		t.Fatal("setup: the pass did not stop")
	}
	e.srv.FailSnapshots = false
	e.s = e.syncer()
	return e
}

// Deleted, then the backup, then made again with the same id and synced here: the
// tombstone is about the first one, and the file may be the only copy.
func TestATombstoneFromBeforeTheBackupDeletesNothing(t *testing.T) {
	e := interrupted(t, nil, func(e *pushEnv) { e.srv.AddNote("a", "a.md", "segundo") })
	res := e.catchUp()
	e.want("a.md", "segundo")
	if res.Stats.Deleted != 0 || e.s.Cache.Restored["a"].Path != "a.md" || len(e.s.Cache.Missing) != 0 {
		t.Fatalf("%+v, %+v", res.Stats, e.s.Cache)
	}
	e.catchUp()
	e.want("a.md", "segundo")

	// with the changes gone (410), and with a list that has it no more
	e = interrupted(t, func(e *pushEnv) { e.srv.AddNote("a", "a.md", "segundo") }, func(e *pushEnv) { e.srv.RemoteEdit("a", "segundo, novo") })
	e.srv.RemoveNote("a", "", "")
	e.srv.FailChanges = 410
	if res = e.catchUp(); res.Stats.Deleted != 0 || len(e.s.Cache.Restored) != 1 {
		t.Fatalf("%+v, %+v", res.Stats, e.s.Cache)
	}
	e.want("a.md", "segundo, novo")

	// `lumi vault sync` asks about one note
	e = interrupted(t, nil, func(e *pushEnv) { e.srv.AddNote("a", "a.md", "segundo") })
	delete(e.s.Cache.Missing, "a")
	if _, how, _ := e.s.SettleMissing(context.Background(), "a", e.path("a.md")); how != SettledRestored {
		t.Fatalf("settled as %v", how)
	}
}

// The tombstone on one page and the live note on the next: the older text takes
// the place of the newer one only with a copy.
func TestATombstoneAndTheLiveNoteOnTwoPages(t *testing.T) {
	for _, pageSize := range []int{0, 1} {
		e := interrupted(t, func(e *pushEnv) { e.srv.AddNote("a", "a.md", "segundo") },
			func(e *pushEnv) { e.srv.RemoteEdit("a", "segundo, novo") })
		e.srv.PageSize = pageSize
		res := e.catchUp()
		e.want("a.md", "segundo")
		e.oneCopy("segundo, novo")
		if res.Stats.Deleted != 0 || len(res.Stats.Conflicts) != 1 || len(e.s.Cache.Unproven)+len(e.s.Cache.Missing)+len(e.s.Cache.Restored) != 0 {
			t.Fatalf("%+v, %+v", res.Stats, e.s.Cache)
		}
		// from now on a tombstone is one
		e.srv.PageSize = 0
		e.srv.RemoveNote("a", "deleted", "")
		if res = e.catchUp(); res.Stats.Deleted != 1 {
			t.Fatalf("%+v", res.Stats)
		}
	}
}

// A note that this account may no longer see is never offered as a new one, whatever
// the restore says of the rest: a mark that says so stays, and so does a tombstone.
func TestARestoreOffersNoHiddenNote(t *testing.T) {
	again := func(e *pushEnv) { e.srv.AddNote("a", "a.md", "segundo") }
	check := func(how string, e *pushEnv) {
		t.Helper()
		e.want("a.md", "segundo")
		if !e.s.IsUnsynced("a") || len(e.s.Cache.Restored) != 0 || e.s.LeftBehind(e.path("a.md"), e.read("a.md")) != "" {
			t.Fatalf("%s: %+v", how, e.s.Cache)
		}
	}
	// marked hidden, and an old tombstone that says deleted
	e := interrupted(t, nil, again)
	e.s.Cache.Missing["a"] = missingHidden
	e.catchUp()
	check("mark, pass", e)
	e = interrupted(t, nil, again)
	e.s.Cache.Missing["a"] = missingHidden
	if _, how, _ := e.s.SettleMissing(context.Background(), "a", e.path("a.md")); how != SettledUnsynced {
		t.Fatalf("settled as %v", how)
	}
	check("mark, vault sync", e)

	// marked as missing on the restored server, and a tombstone that says hidden
	hide := func(e *pushEnv) *pushEnv {
		again(e)
		e.srv.RemoveNote("a", "hidden", "")
		if e.s.Cache.Missing["a"] != missingRestored {
			t.Fatalf("setup: %+v", e.s.Cache.Missing)
		}
		return e
	}
	e = hide(interrupted(t, nil, again))
	if _, how, _ := e.s.SettleMissing(context.Background(), "a", e.path("a.md")); how != SettledUnsynced {
		t.Fatalf("settled as %v", how)
	}
	check("tombstone, vault sync", e)
	e = hide(interrupted(t, nil, again))
	e.s.Cache.Cursor = e.srv.Head() // its page was read before
	e.catchUp()
	check("tombstone, pass", e)
}
