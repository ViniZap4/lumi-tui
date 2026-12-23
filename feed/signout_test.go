package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
)

// A sign-out takes the texts that the cache keeps to merge with, but of the notes
// with something that did not get to the server; those are merged after the next
// sign-in as if nothing had been.
func TestASignOutForgetsTheBases(t *testing.T) {
	e := newPushEnv(t)
	for _, id := range []string{"clean", "gone", "edited", "asked", "undone", "half", "torn"} {
		e.srv.AddNote(id, id+".md", "um\n\ndois")
	}
	e.catchUp()
	b := books.Book{ID: "book1", Kind: books.KindBound, ServerURL: e.srv.URL, Account: "alice", VaultID: e.s.VaultID, Path: e.root}
	e.editBody("edited.md", "um meu\n\ndois")
	e.srv.LoseDiff = []bool{true, true, true}
	for _, id := range []string{"asked", "undone", "torn"} {
		e.editBody(id+".md", "um meu\n\ndois")
		if _, err := e.s.Push(context.Background(), e.path(id+".md")); err == nil {
			t.Fatal("setup: the answer came")
		}
	}
	e.editBody("undone.md", "um\n\ndois")
	if err := os.Truncate(e.s.Bases.sentFile("torn"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.path("gone.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(e.path("half.md"), e.path("half2.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.path("half2.md"), []byte("---\nid: half\ntitle: [\n---\num"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}

	away := b
	away.Path = filepath.Join(t.TempDir(), "x") // its disk is not there: nobody can tell
	if n := ForgetBases(e.cache, away); n != (Kept{Unsent: 2, Unknown: 5}) {
		t.Fatalf("without the folder: kept %+v", n)
	}
	for range 2 {
		if n := ForgetBases(e.cache, b); n != (Kept{Unsent: 3, Unknown: 2}) {
			t.Fatalf("kept %+v", n)
		}
	}
	for id, want := range map[string]bool{"clean": false, "gone": false, "edited": true, "asked": true, "undone": true, "half": true, "torn": true} {
		if _, ok := e.s.Bases.Load(id); ok != want {
			t.Errorf("%s: base there %v", id, ok)
		}
	}
	e.s = e.syncer()
	e.srv.RemoteEdit("edited", "um\n\ndois deles")
	e.push("edited.md")
	if got := strings.TrimSpace(e.srv.Text("edited")); got != "um meu\n\ndois deles" {
		t.Errorf("merged %q", got)
	}
	e.editBody("clean.md", "um\n\ndois meu")
	e.push("clean.md")
	if got := strings.TrimSpace(e.srv.Text("clean")); got != "um\n\ndois meu" || len(e.conflictCopies()) != 0 {
		t.Errorf("sent %q", got)
	}
}

// Only the books of the account that signed out, and one that is being synced
// when that ends.
func TestManagerForgetsTheBasesOfAnAccount(t *testing.T) {
	cacheDir := t.TempDir()
	reg := &books.Registry{}
	for _, x := range [][2]string{{"b1", "alice"}, {"b2", "bob"}} {
		reg.Add(books.Book{ID: x[0], Name: x[0], Kind: books.KindBound, ServerURL: "https://a.example", Account: x[1], VaultID: "v" + x[0], Path: t.TempDir()})
		if err := BasesFor(cacheDir, x[0]).Save(Base{NoteID: "n", Text: "x", State: "s"}); err != nil {
			t.Fatal(err)
		}
	}
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, []account.Account{{Server: "https://a.example", Username: "alice"}})
	m.SetCacheDir(cacheDir)
	has := func(id string) bool { _, ok := BasesFor(cacheDir, id).Load("n"); return ok }
	b1, _ := m.View("b1")
	m.mu.Lock()
	m.infoLocked(b1.Book).running = true
	m.mu.Unlock()
	if m.ForgetBases("https://a.example", "Alice"); !has("b1") {
		t.Fatal("taken from a running pass")
	}
	m.ctx = context.Background()
	m.runCatchUp(account.Account{Server: "http://127.0.0.1:1", Username: "alice"}, b1.Book)
	if has("b1") || !has("b2") {
		t.Fatalf("after the pass: b1 %v, b2 %v", has("b1"), has("b2"))
	}
	if m.ForgetBases("https://a.example", "bob"); has("b2") {
		t.Fatal("b2 stays")
	}
}

// An empty folder of a book with notes is where a disk is not mounted, not a book
// whose notes were all deleted.
func TestAnEmptyFolderIsNotChecked(t *testing.T) {
	e := newPushEnv(t)
	for _, id := range []string{"a", "b"} {
		e.srv.AddNote(id, id+".md", "um")
	}
	e.catchUp()
	if err := e.s.Cache.Save(e.cache, "book1"); err != nil {
		t.Fatal(err)
	}
	b := books.Book{ID: "book1", Kind: books.KindBound, ServerURL: e.srv.URL, Account: "alice", VaultID: e.s.VaultID, Path: t.TempDir()}
	if n := ForgetBases(e.cache, b); n != (Kept{Unknown: 2}) {
		t.Fatalf("%+v", n)
	}
	b.Path = e.root
	e.remove("b.md") // one of them is there: the other was deleted
	if n := ForgetBases(e.cache, b); n != (Kept{}) {
		t.Fatalf("%+v", n)
	}
}

// signedOutManager has a book of alice, who has a token, one of bob, whose account
// is there without one, and one of carol, who is not there; each with a base of n.
func signedOutManager(t *testing.T) (m *Manager, has func(id string) bool, folder map[string]string) {
	t.Helper()
	cacheDir, away := t.TempDir(), t.TempDir()
	reg := &books.Registry{}
	folder = map[string]string{}
	for _, x := range [][2]string{{"b1", "alice"}, {"b2", "bob"}, {"b3", "carol"}} {
		folder[x[0]] = filepath.Join(away, x[0])
		if err := os.Mkdir(folder[x[0]], 0o700); err != nil {
			t.Fatal(err)
		}
		reg.Add(books.Book{ID: x[0], Name: x[0], Kind: books.KindBound, ServerURL: "https://a.example", Account: x[1], VaultID: "v" + x[0], Path: folder[x[0]]})
		if err := BasesFor(cacheDir, x[0]).Save(Base{NoteID: "n", Text: "x", State: "s"}); err != nil {
			t.Fatal(err)
		}
	}
	m = NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, []account.Account{
		{Server: "https://a.example", Username: "alice", Token: "tok"}, {Server: "https://a.example", Username: "bob"}})
	m.SetCacheDir(cacheDir)
	return m, func(id string) bool { _, ok := BasesFor(cacheDir, id).Load("n"); return ok }, folder
}

// At the start the texts of accounts without a token go, once their folder is
// there again; until then the person reads that nobody could check.
func TestTheStartForgetsTheBasesOfAccountsWithoutAToken(t *testing.T) {
	m, has, folder := signedOutManager(t)
	if err := os.Rename(folder["b3"], folder["b3"]+"-away"); err != nil {
		t.Fatal(err)
	}
	m.ForgetSignedOut()
	if !has("b1") || has("b2") || !has("b3") {
		t.Fatalf("b1 %v, b2 %v, b3 %v", has("b1"), has("b2"), has("b3"))
	}
	if n := m.PopNotices(); len(n) != 1 || !strings.HasPrefix(n[0], "b3: ") || !strings.Contains(n[0], "conferir") {
		t.Fatalf("%q", n)
	}
	for range 2 { // told once for that folder, not at every start
		m.ForgetSignedOut()
		if n := m.PopNotices(); len(n) != 0 || !has("b3") {
			t.Fatalf("told again: %q", n)
		}
	}
	m.ForgetBases("https://a.example", "carol") // but when the person signs out
	if n := m.PopNotices(); len(n) != 1 {
		t.Fatalf("%q", n)
	}
	if err := os.Rename(folder["b3"]+"-away", folder["b3"]); err != nil {
		t.Fatal(err)
	}
	m.ForgetSignedOut()
	if n := m.PopNotices(); len(n) != 0 || !has("b1") || has("b3") {
		t.Fatalf("%q, b1 %v, b3 %v", n, has("b1"), has("b3"))
	}
}

// A book whose access was taken away: its texts go too, also when a pass was
// running, but what was not sent stays.
func TestARevokedBookForgetsItsBases(t *testing.T) {
	alice := account.Account{Server: "https://a.example", Username: "alice", Token: "tok"}
	for _, how := range []string{"idle", "running", "unsent", "away", "shown again"} {
		t.Run(how, func(t *testing.T) {
			m, has, folder := signedOutManager(t)
			m.mu.Lock()
			m.feeds[acctKey(alice.Server, alice.Username)] = &feedInfo{}
			m.mu.Unlock()
			b1, _ := m.View("b1")
			switch how {
			case "running":
				m.mu.Lock()
				m.infoLocked(b1.Book).running = true
				m.mu.Unlock()
			case "unsent":
				if err := os.WriteFile(filepath.Join(folder["b1"], "n.md"), []byte("---\nid: n\n---\n\nx meu"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "away":
				if err := os.Remove(folder["b1"]); err != nil {
					t.Fatal(err)
				}
			case "shown again":
				m.forgetIf(b1.Book, false, func(bi *bookInfo) bool { return bi.revoked })
				if !has("b1") {
					t.Fatal("taken from a book that is not revoked")
				}
				return
			}
			m.handle(alice, Update{State: books.FeedOpen, Payload: &VaultRevoked{VaultID: "vb1", Reason: "removed"}})
			if how == "running" {
				for i := 0; i < 200; i++ {
					m.mu.Lock()
					ok := m.infoLocked(b1.Book).forget
					m.mu.Unlock()
					if ok {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				if !has("b1") {
					t.Fatal("taken from a running pass")
				}
				m.ctx = context.Background()
				m.runCatchUp(account.Account{Server: "http://127.0.0.1:1", Username: "alice"}, b1.Book)
			}
			want := how == "unsent" || how == "away"
			var told []string
			for i := 0; i < 200 && (!want && has("b1") || how == "away" && len(told) < 2); i++ {
				time.Sleep(5 * time.Millisecond)
				told = append(told, m.PopNotices()...)
			}
			if how == "unsent" {
				time.Sleep(50 * time.Millisecond)
			}
			if has("b1") != want || how == "away" && !strings.Contains(strings.Join(told, "|"), "conferir") {
				t.Fatalf("base there %v, told %q", has("b1"), told)
			}
		})
	}
}
