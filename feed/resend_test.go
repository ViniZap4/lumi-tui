package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
)

// The answer to a push is lost, and the server has the edit or not. The next push,
// of a new process, never puts it there twice and loses nothing.
func TestAPushWithoutAnAnswerIsNotSentTwice(t *testing.T) {
	const was, mine = "um\n\ndois\n\ntres\n\nquatro", "um\n\ndois meu\n\ntres\n\nquatro"
	for name, c := range map[string]struct {
		landed  bool
		foreign [2]string // somebody else's edit, old and new
		typed   string    // the file at the next push
		want    string    // the server then; "" for a conflict copy
	}{
		"it has it":                              {landed: true, typed: mine, want: mine},
		"it has it, more typed":                  {landed: true, typed: mine + " mais", want: mine + " mais"},
		"it has it, and another edit":            {landed: true, foreign: [2]string{"quatro", "quatro deles"}, typed: mine, want: mine + " deles"},
		"it has it, another edit, more typed":    {landed: true, foreign: [2]string{"quatro", "quatro deles"}, typed: "ola " + mine, want: "ola " + mine + " deles"},
		"it has it, and it was taken back":       {landed: true, typed: was, want: was},
		"it has not":                             {typed: mine, want: mine},
		"it has not, more typed":                 {typed: mine + " mais", want: mine + " mais"},
		"it has not, but another edit":           {foreign: [2]string{"quatro", "quatro deles"}, typed: mine, want: mine + " deles"},
		"it has it, edited by another":           {landed: true, foreign: [2]string{"meu", "meu e deles"}, typed: mine},
		"it has it, and another took it back":    {landed: true, foreign: [2]string{" meu", ""}, typed: mine},
		"it has not, and another wrote there":    {foreign: [2]string{"dois", "dois deles"}, typed: mine},
		"it has not, and another wrote the same": {foreign: [2]string{"dois", "dois meu"}, typed: mine, want: mine},
	} {
		t.Run(name, func(t *testing.T) {
			e := newPushEnv(t)
			e.srv.AddNote("a", "a.md", was)
			e.catchUp()
			e.editBody("a.md", mine)
			e.srv.LoseDiff = []bool{c.landed}
			if _, err := e.s.Push(context.Background(), e.path("a.md")); err == nil {
				t.Fatal("setup: the answer came")
			}
			if c.foreign[0] != "" {
				e.srv.RemoteEdit("a", strings.Replace(e.srv.Text("a"), c.foreign[0], c.foreign[1], 1))
			}
			theirs := e.srv.Text("a")
			if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
				t.Fatal(err)
			}
			e.s = e.syncer()
			e.editBody("a.md", c.typed)
			res := e.push("a.md")
			got := strings.TrimSpace(e.srv.Text("a"))
			if c.want == "" {
				if res.Outcome != PushConflict || got != strings.TrimSpace(theirs) || e.read("a.md").Content != got || e.read(res.ConflictPath).Content != c.typed {
					t.Fatalf("%+v, server %q, file %q", res, got, e.read("a.md").Content)
				}
			} else if got != c.want || e.read("a.md").Content != c.want || len(e.conflictCopies()) != 0 {
				t.Fatalf("%+v, server %q, file %q, copies %v", res, got, e.read("a.md").Content, e.conflictCopies())
			}
			if _, ok := e.s.Bases.LoadSent("a"); ok || len(e.s.Pending()) != 0 {
				t.Fatalf("the mark stays: %v, pending %v", ok, e.s.Pending())
			}
			n := len(e.srv.Diffs())
			if e.push("a.md"); len(e.srv.Diffs()) != n {
				t.Fatal("sent once more")
			}
		})
	}
}

// The answers of several pushes are lost, with somebody else writing between them:
// what they wrote is never sent back as a deletion.
func TestSeveralPushesWithoutAnAnswer(t *testing.T) {
	for _, landed := range [][]bool{{true, true}, {true, false}, {false, true}, {false, false}, {true, false, true}} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um\n\ndois\n\ntres\n\nquatro")
		e.catchUp()
		e.editBody("a.md", "um meu\n\ndois\n\ntres\n\nquatro")
		e.srv.LoseDiff = append([]bool(nil), landed...)
		for i := range landed {
			if _, err := e.s.Push(context.Background(), e.path("a.md")); err == nil {
				t.Fatal("setup: the answer came")
			}
			if i == 0 {
				e.srv.RemoteEdit("a", strings.Replace(e.srv.Text("a"), "quatro", "quatro deles", 1))
				e.editBody("a.md", "um meu\n\ndois tambem\n\ntres\n\nquatro")
			}
		}
		res := e.push("a.md")
		const want = "um meu\n\ndois tambem\n\ntres\n\nquatro deles"
		if got := strings.TrimSpace(e.srv.Text("a")); got != want || e.read("a.md").Content != want || res.Outcome != PushMerged {
			t.Errorf("%v: %+v, server %q, file %q", landed, res, got, e.read("a.md").Content)
		}
	}
}

// The mark is as private as the base, moves with the note to its new id and goes
// with it. A refusal says that the edit is not there: no mark is left.
func TestTheMarkOfAPush(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.catchUp()
	e.editBody("a.md", "um meu")
	e.srv.LoseDiff = []bool{true}
	_, _ = e.s.Push(context.Background(), e.path("a.md"))
	info, err := os.Stat(e.s.Bases.sentFile("a"))
	if err != nil || info.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Fatalf("%v, %v", info, err)
	}
	e.srv.RekeyNote("a", "b", "")
	if res := e.push("a.md"); e.srv.Text("b") != "um meu" || res.ConflictPath != "" {
		t.Fatalf("%+v, server %q", res, e.srv.Text("b"))
	}
	e.editBody("a.md", "um meu mais")
	e.srv.LoseDiff = []bool{false}
	_, _ = e.s.Push(context.Background(), e.path("a.md"))
	if err := e.s.Forget("b"); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(e.s.Bases.Dir, "*")); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
	for err, want := range map[error]bool{nil: false, context.DeadlineExceeded: false, account.ErrNoAnswer: false, account.ErrBaseTooOld: true,
		&account.APIError{Status: 403}: true, &account.APIError{Status: 408}: false, &account.APIError{Status: 502}: false} {
		if refused(err) != want {
			t.Errorf("%v: %v", err, !want)
		}
	}
}

// Another lumi, one that knows no marks, records an answer: the mark of the push
// before it is over, and what it sent is not brought back.
func TestAMarkIsOverWithANewerBase(t *testing.T) {
	const was = "l1\nl2\nend"
	for _, crash := range []bool{false, true} { // between the new base and taking the mark away
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", was)
		e.catchUp()
		e.editBody("a.md", "l1 foo\nl2\nend")
		e.srv.LoseDiff = []bool{false}
		_, _ = e.s.Push(context.Background(), e.path("a.md"))
		file := e.s.Bases.sentFile("a")
		mark, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !crash {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
		}
		e.editBody("a.md", "l1\nl2\nend bar")
		e.push("a.md")
		if err := os.WriteFile(file, mark, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
			t.Fatal(err)
		}
		e.s = e.syncer()
		const want = "l1\nl2\nend bar baz"
		e.editBody("a.md", want)
		res := e.push("a.md")
		if got := strings.TrimSpace(e.srv.Text("a")); got != want || e.read("a.md").Content != want || len(e.conflictCopies()) != 0 {
			t.Fatalf("crash %v: %+v, server %q", crash, res, got)
		}
		if _, err := os.Stat(file); err == nil {
			t.Fatal("the mark is still there")
		}
	}
}

// A mark that cannot be read still says that something was sent: the server's text
// is looked at first, and both texts stay when that does not tell.
func TestAMarkThatCannotBeRead(t *testing.T) {
	const was, mine = "um\n\ndois", "um meu\n\ndois"
	for name, c := range map[string]struct {
		landed   bool
		back     bool // another took it back there
		typed    string
		conflict bool
	}{
		"nothing got there":                   {typed: mine},
		"it has it":                           {landed: true, typed: mine},
		"it has it, more typed":               {landed: true, typed: mine + " mais", conflict: true},
		"it has it, and it was undone":        {landed: true, typed: was, conflict: true},
		"it has it, and another took it back": {landed: true, back: true, typed: mine, conflict: true},
	} {
		t.Run(name, func(t *testing.T) {
			e := newPushEnv(t)
			e.srv.AddNote("a", "a.md", was)
			e.catchUp()
			e.editBody("a.md", mine)
			e.srv.LoseDiff = []bool{c.landed}
			_, _ = e.s.Push(context.Background(), e.path("a.md"))
			if err := os.Truncate(e.s.Bases.sentFile("a"), 0); err != nil {
				t.Fatal(err)
			}
			theirs := mine
			if c.back {
				theirs = was
				e.srv.RemoteEdit("a", was)
			}
			e.editBody("a.md", c.typed)
			res := e.push("a.md")
			if got := strings.TrimSpace(e.srv.Text("a")); got != theirs || e.read("a.md").Content != theirs || (res.Outcome == PushConflict) != c.conflict {
				t.Fatalf("%+v, server %q, file %q", res, got, e.read("a.md").Content)
			}
			if c.conflict && e.read(res.ConflictPath).Content != c.typed {
				t.Fatal("the copy has not what was typed")
			}
			if _, ok := e.s.Bases.LoadSent("a"); ok {
				t.Fatal("the mark stays")
			}
		})
	}
}

// refusing is an API whose server refuses every edit.
type refusing struct{ NoteAPI }

func (refusing) PushEdit(context.Context, string, string, account.EditBase, string) (*account.NoteSnapshot, error) {
	return nil, &account.APIError{Status: 403}
}

// It goes with the note to its new id, and leaves nothing behind.
func TestAMarkThatCannotBeReadIsNoOtherNotes(t *testing.T) {
	for _, rekey := range []bool{true, false} {
		e := newPushEnv(t)
		e.srv.AddNote("a", "a.md", "um\n\ndois")
		e.catchUp()
		e.editBody("a.md", "um meu\n\ndois")
		e.srv.LoseDiff = []bool{rekey}
		_, _ = e.s.Push(context.Background(), e.path("a.md"))
		if err := os.Truncate(e.s.Bases.sentFile("a"), 0); err != nil {
			t.Fatal(err)
		}
		if rekey {
			if _, err := e.s.Rekey("a", "b", e.path("a.md")); err != nil {
				t.Fatal(err)
			}
			_, a := e.s.Bases.LoadSent("a")
			if _, b := e.s.Bases.LoadSent("b"); a || !b {
				t.Fatalf("the mark is at a %v, at b %v", a, b)
			}
			continue
		}
		api := e.s.API
		e.s.API = refusing{api}
		if _, err := e.s.Push(context.Background(), e.path("a.md")); err == nil {
			t.Fatal("not refused")
		}
		if left, _ := filepath.Glob(filepath.Join(e.s.Bases.Dir, "*")); len(left) != 1 {
			t.Fatalf("left %v", left)
		}
	}
}

// The base takes an epoch only when nothing waits for an answer: the mark is for the
// base file as it was.
func TestAMarkOutlivesALineageThatIsAdopted(t *testing.T) {
	e := newPushEnv(t)
	e.srv.NoEpochs = true
	e.srv.AddNote("a", "a.md", "l1\nl2\nend")
	e.catchUp()
	e.editBody("a.md", "l1 foo\nl2\nend")
	e.srv.LoseDiff = []bool{true}
	_, _ = e.s.Push(context.Background(), e.path("a.md"))
	e.srv.NoEpochs, e.srv.FailSnapshots = false, true
	if _, err := e.s.Push(context.Background(), e.path("a.md")); err == nil {
		t.Fatal("setup: it got the text")
	}
	e.srv.FailSnapshots = false
	if _, ok := e.s.Bases.LoadSent("a"); !ok {
		t.Fatal("the mark is gone")
	}
	e.editBody("a.md", "l1 foo\nl2\nend baz")
	e.push("a.md")
	if got := strings.TrimSpace(e.srv.Text("a")); got != "l1 foo\nl2\nend baz" {
		t.Fatalf("server %q", got)
	}
}

// Nothing is sent from a book that became read-only: a file that was not changed, or
// was changed back, takes the server's text.
func TestAMarkInAReadOnlyBook(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um\n\ndois")
	e.catchUp()
	e.editBody("a.md", "um meu\n\ndois")
	e.srv.LoseDiff = []bool{true}
	_, _ = e.s.Push(context.Background(), e.path("a.md"))
	e.editBody("a.md", "um\n\ndois")
	e.s.NoPush = true
	res := e.catchUp()
	if got := e.read("a.md").Content; got != "um meu\n\ndois" || len(res.Stats.Dirty) != 0 || len(e.s.Pending()) != 0 {
		t.Fatalf("file %q, %+v, pending %v", got, res.Stats, e.s.Pending())
	}
}

// In a book that became read-only a note without edits is not pending, and it takes
// the server's text; one with an edit is, and stays as it is.
func TestSyncNoteInABookThatBecameReadOnly(t *testing.T) {
	e := newPushEnv(t)
	for _, id := range []string{"a", "b"} {
		e.srv.AddNote(id, id+".md", "um\n\ndois")
	}
	e.catchUp()
	e.srv.LoseDiff = []bool{true, true}
	for _, id := range []string{"a", "b"} {
		e.editBody(id+".md", "um meu\n\ndois")
		_, _ = e.s.Push(context.Background(), e.path(id+".md"))
	}
	e.editBody("a.md", "um\n\ndois")
	e.editBody("b.md", "um meu\n\ndois e mais")
	if p := e.s.Pending(); len(p) != 2 {
		t.Fatal(p)
	}
	e.s.NoPush = true
	if p := e.s.Pending(); len(p) != 1 || p[0] != "b.md" {
		t.Fatal(p)
	}
	e.s.NoPush = false // vault sync does not know the role
	e.srv.BecomeReadOnly()
	if res, err := e.s.SyncNote(context.Background(), e.path("a.md")); err != nil || res.Outcome != PushPulled || e.read("a.md").Content != "um meu\n\ndois" {
		t.Fatalf("%+v, %v, file %q", res, err, e.read("a.md").Content)
	}
	if _, ok := e.s.Bases.LoadSent("a"); ok || !e.s.IsClean("a", e.read("a.md")) {
		t.Fatal("not recorded")
	}
	if _, err := e.s.SyncNote(context.Background(), e.path("b.md")); err == nil || e.read("b.md").Content != "um meu\n\ndois e mais" {
		t.Fatalf("%v, file %q", err, e.read("b.md").Content)
	}
}

// A push without an answer keeps its note pending, also when the size and time of
// the file say that nothing changed.
func TestPendingWithAMarkLooksAtNoTime(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "um")
	e.srv.AddNote("b", "b.md", "um")
	e.catchUp()
	hour := time.Now().Add(-time.Hour)
	for _, f := range []string{"a.md", "b.md"} {
		if err := os.Chtimes(e.path(f), hour, hour); err != nil {
			t.Fatal(err)
		}
	}
	if p := e.s.Pending(); len(p) != 0 {
		t.Fatal(p)
	}
	b, _ := e.s.Bases.Load("a")
	if err := e.s.Bases.SaveSent(Sent{Base: *b, Text: "um meu", Body: "um meu"}); err != nil {
		t.Fatal(err)
	}
	if p := e.s.Pending(); len(p) != 1 || p[0] != "a.md" {
		t.Fatal(p)
	}
}

// Texts with the same line more than once: no answer is better than a wrong one.
func TestLanded(t *testing.T) {
	sv := func(n byte) string { return string([]string{"AQEB", "AQEC"}[n]) } // client 1, clock 1 or 2
	for _, c := range []struct {
		base, sent, now string
		clock           byte
		want            landing
	}{
		{"a\nb\n", "a\nb\nc\n", "a\nb\nc\n", 1, landedYes},
		{"a\nb\n", "a\nb\nc\n", "a\nb\n", 0, landedNo},
		{"a\nb\n", "a\nb\nc\n", "a\nb\n", 1, landedUnknown},
		{"a\nb\n", "a\nb\nc\n", "x\na\nb\nc\n", 1, landedYes},
		{"a\nb\n", "a\nb\nc\n", "x\na\nb\n", 1, landedNo},
		{"a\na\n", "a\na\na\n", "x\na\na\na\n", 1, landedYes},
		{"a\na\n", "a\na\na\n", "x\na\na\n", 1, landedUnknown},
		{"a\nb\n", "a\nb\nc\n", "x\na\nb\nc\ny\n", 1, landedUnknown},
		{"a\nb\nc\n", "a\nc\n", "a\nc\nx\n", 1, landedYes},
		{"a\nb\nc\n", "a\nc\n", "a\nb\nc\nx\n", 1, landedNo},
	} {
		m := &Sent{Base: Base{Text: c.base, VectorClock: sv(0)}, Text: c.sent}
		if got := m.landed(&account.NoteSnapshot{Text: c.now, VectorClock: sv(c.clock)}); got != c.want {
			t.Errorf("%q, sent %q, now %q: %v, want %v", c.base, c.sent, c.now, got, c.want)
		}
	}
}
