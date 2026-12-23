package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

const vid = "8c5a1d9f-2b3c-4d5e-8f60-718293a4b5c6"

// fakeServer is an httptest stand-in for the wave-2 endpoints.
func fakeServer(t *testing.T, head *int64) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fmt.Fprintf(w, "event: hello\ndata: {\"protocol\":1,\"vaults\":[{\"vault_id\":%q,\"seq\":%d,\"role\":\"Editor\",\"can_edit\":true}]}\n\n", vid, atomic.LoadInt64(head))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/api/vaults/"+vid+"/changes", func(w http.ResponseWriter, r *http.Request) {
		after := r.URL.Query().Get("after")
		h := atomic.LoadInt64(head)
		page := account.ChangesPage{Head: h}
		if after == "0" {
			page.Notes = []account.ChangedNote{{RemoteNote: account.RemoteNote{ID: "n1", Path: "inbox/n1.md", Title: "N1"}, ChangeSeq: h}}
		}
		json.NewEncoder(w).Encode(page)
	})
	mux.HandleFunc("/api/vaults/"+vid+"/notes", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"notes": []account.RemoteNote{{ID: "n1", Path: "inbox/n1.md", Title: "N1"}}})
	})
	mux.HandleFunc("/api/vaults/"+vid+"/notes/n1/snapshot", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(account.NoteSnapshot{ID: "n1", Text: "hello from web", VectorClock: "AA=="})
	})
	return httptest.NewServer(mux)
}

func waitFor(t *testing.T, m *Manager, cond func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !cond() {
		select {
		case <-m.Notify():
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatal("condition not reached")
		}
	}
}

// The mark in the folder says that another program mirrors it, and the row does
// not (an older program dropped its `keeper`): nothing is written there.
func TestManagerLeavesTheFolderOfAnotherKeeper(t *testing.T) {
	var head int64 = 2
	srv := fakeServer(t, &head)
	defer srv.Close()
	root, dir := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".lumi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".lumi", "mirror.json"), []byte(`{"v":1,"keeper":"desktop"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: vid, Path: root})
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, []account.Account{{Server: srv.URL, Username: "alice", Token: "tok"}})
	m.SetCacheDir(dir)
	m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	waitFor(t, m, func() bool {
		v, ok := m.View("b1")
		return ok && len(v.Errors) > 0 && strings.Contains(v.Errors[0], "lumi desktop")
	})
	if files, _ := os.ReadDir(root); len(files) != 1 || LoadCache(dir, "b1", vid, srv.URL).Cursor != 0 {
		t.Fatalf("%v", files)
	}
}

// A server restored from a backup: the book is up to date again at the lower
// head, also when nothing changes on the server after it.
func TestManagerFollowsARestoredServer(t *testing.T) {
	var head int64 = 2
	srv := fakeServer(t, &head)
	defer srv.Close()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: vid, Path: t.TempDir()})
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, []account.Account{{Server: srv.URL, Username: "alice", Token: "tok"}})
	dir := t.TempDir()
	c := LoadCache(dir, "b1", vid, srv.URL)
	c.Cursor, c.Head = 9, 9
	if err := c.Save(dir, "b1"); err != nil {
		t.Fatal(err)
	}
	m.SetCacheDir(dir)
	m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	waitFor(t, m, func() bool {
		v, ok := m.View("b1")
		return ok && v.Cursor == 2 && v.Head == 2 && v.Status.State == books.StateUpToDate
	})
}

func TestManagerHelloCatchUpMirrorsAndBecomesUpToDate(t *testing.T) {
	var head int64 = 2
	srv := fakeServer(t, &head)
	defer srv.Close()
	root := t.TempDir()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: vid, Path: root})
	reg.Add(books.Book{ID: "b2", Name: "Local", Kind: books.KindLocal, Path: t.TempDir()})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	m := NewManager(st, []account.Account{{Server: srv.URL, Username: "alice", Token: "tok"}})
	m.SetCacheDir(t.TempDir())
	m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)

	waitFor(t, m, func() bool {
		v, _ := m.View("b1")
		return v.Status.State == books.StateUpToDate
	})
	v, _ := m.View("b1")
	if v.Cursor != 2 || v.Head != 2 || v.MirrorGen == 0 || v.LastSynced.IsZero() {
		t.Fatalf("view %+v", v)
	}
	n, err := filesystem.ReadNote(filepath.Join(root, "inbox", "n1.md"))
	if err != nil || n.Content != "hello from web" {
		t.Fatalf("mirror: %+v %v", n, err)
	}
	if lv, _ := m.View("b2"); lv.Status.State != books.StateLocal {
		t.Errorf("local book state %v", lv.Status.State)
	}
	// Cache persisted outside the notes folder.
	if _, err := os.Stat(filepath.Join(root, ".lumi")); err == nil {
		t.Error("sync cache must not be written into the notes folder")
	}
}

func TestManagerRevokedWhenAbsentFromHelloAndSignInOn401(t *testing.T) {
	var head int64 = 1
	srv := fakeServer(t, &head)
	defer srv.Close()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "gone", Name: "Gone", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: "other-vault"})
	reg.Add(books.Book{ID: "bob", Name: "Bob's", Kind: books.KindBound, ServerURL: srv.URL, Account: "bob", VaultID: "x"})
	reg.Add(books.Book{ID: "noacct", Name: "No account", Kind: books.KindBound, ServerURL: "https://elsewhere", Account: "z", VaultID: "y"})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	m := NewManager(st, []account.Account{
		{Server: srv.URL, Username: "alice", Token: "tok"},
		{Server: srv.URL, Username: "bob", Token: "bad"},
	})
	m.SetCacheDir(t.TempDir())
	m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	waitFor(t, m, func() bool {
		g, _ := m.View("gone")
		b, _ := m.View("bob")
		return g.Status.State == books.StateError && b.Status.State == books.StateSignIn
	})
	g, _ := m.View("gone")
	if !strings.Contains(g.Status.Reason, "removed") {
		t.Errorf("reason %q", g.Status.Reason)
	}
	if v, _ := m.View("noacct"); v.Status.State != books.StateSignIn {
		t.Errorf("book without account: %v", v.Status.State)
	}
}

func TestManagerIgnoresEventsFromAlternateAccount(t *testing.T) {
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "B", Kind: books.KindBound, ServerURL: "https://home", Account: "u", VaultID: vid})
	m := NewManager(&books.Store{Registry: reg}, nil)
	m.feeds[acctKey("https://follower", "u")] = &feedInfo{}
	m.feeds[acctKey("https://home", "u")] = &feedInfo{}
	m.handle(account.Account{Server: "https://follower", Username: "u"}, Update{State: books.FeedOpen, Payload: &VaultRevoked{VaultID: vid, Reason: "removed"}})
	if m.bstate["b"] != nil && m.bstate["b"].revoked {
		t.Fatal("an alternate's event must not affect the bound book")
	}
}

// A vault.updated naming `settings` bumps the book's SettingsGen (views
// that cache book settings, such as the property schema, reload); other
// fields do not.
func TestManagerSettingsGenBumpsOnSettingsUpdate(t *testing.T) {
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "B", Kind: books.KindBound, ServerURL: "https://home", Account: "u", VaultID: vid})
	m := NewManager(&books.Store{Registry: reg}, nil)
	m.API = func(account.Account) (ChangesAPI, VaultAPI, error) { return nil, nil, fmt.Errorf("offline") }
	a := account.Account{Server: "https://home", Username: "u"}
	m.feeds[acctKey(a.Server, a.Username)] = &feedInfo{}
	m.handle(a, Update{State: books.FeedOpen, Payload: &VaultUpdated{VaultID: vid, Fields: []string{"name"}}})
	if v, _ := m.View("b"); v.SettingsGen != 0 {
		t.Fatalf("a rename bumped SettingsGen: %d", v.SettingsGen)
	}
	m.handle(a, Update{State: books.FeedOpen, Payload: &VaultUpdated{VaultID: vid, Fields: []string{"settings"}}})
	if v, _ := m.View("b"); v.SettingsGen != 1 {
		t.Fatalf("SettingsGen %d, want 1", v.SettingsGen)
	}
}

// The feed-driven safe push: a local edit is merged 3-way with a
// concurrent remote edit, the pending set drains, and offline the pending
// count is shown instead of anything being queued.
// A push without an answer in a book that is read-only by now: nothing is pending.
func TestManagerPendingInAReadOnlyBook(t *testing.T) {
	root, cacheDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "n.md"), []byte("---\nid: n\n---\n\num"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := LoadCache(cacheDir, "b1", vid, "https://a.example")
	c.Notes["n"] = NoteEntry{Path: "n.md", Hash: BodyHash("um")}
	if err := c.Save(cacheDir, "b1"); err != nil {
		t.Fatal(err)
	}
	b := Base{NoteID: "n", Text: "um", State: "s"}
	bases := BasesFor(cacheDir, "b1")
	if err := bases.Save(b); err != nil {
		t.Fatal(err)
	}
	if err := bases.SaveSent(Sent{Base: b, Text: "um meu", Body: "um meu"}); err != nil {
		t.Fatal(err)
	}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: "https://a.example", Account: "alice", VaultID: vid, Path: root})
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	m.SetCacheDir(cacheDir)
	if v, _ := m.View("b1"); len(v.Pending) != 1 {
		t.Fatalf("pending %v", v.Pending)
	}
	no := false
	m.NoteAccess([]books.Listing{{ServerURL: "https://a.example", Account: "alice", Vaults: []books.RemoteVault{{VaultID: vid, CanEdit: &no}}}})
	if v, _ := m.View("b1"); len(v.Pending) != 0 {
		t.Fatalf("read-only: pending %v", v.Pending)
	}
	m.LocalEdit("b1")
	if v, _ := m.View("b1"); len(v.Pending) != 0 {
		t.Fatalf("after an edit elsewhere: pending %v", v.Pending)
	}
}

// The terminal says which canvas waits: once, and in the book's view for as long
// as it does.
func TestManagerSaysWhichCanvasWaits(t *testing.T) {
	srv := fakeserver.New(vid, "work")
	defer srv.Close()
	srv.AddNote("z", "z.md", "z")
	root, cacheDir := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "sub", "mapa.canvas")
	if err := os.WriteFile(file, []byte(`{"nodes":[],"edges":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := account.Account{Server: srv.URL, Username: "alice", Token: "tok"}
	b := books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: vid, Path: root}
	reg := &books.Registry{}
	reg.Add(b)
	open := func() *Manager {
		m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, []account.Account{a})
		m.SetCacheDir(cacheDir)
		m.ctx = context.Background()
		return m
	}
	m := open()
	m.NoteAccess([]books.Listing{{ServerURL: srv.URL, Account: "alice", Vaults: []books.RemoteVault{{VaultID: vid, Slug: "work"}}}})
	srv.FailChanges = 410
	m.runCatchUp(a, b)
	srv.FailChanges = 0
	v, _ := m.View("b1")
	if len(v.Waiting) != 1 || v.Waiting[0] != "sub/mapa.canvas" || v.Slug != "work" {
		t.Fatalf("waiting %v, slug %q, errors %v", v.Waiting, v.Slug, v.Errors)
	}
	if n := m.PopNotices(); len(n) != 1 || !strings.Contains(n[0], "sub/mapa.canvas") {
		t.Fatalf("notices %v", n)
	}
	m.runCatchUp(a, b)
	if n := m.PopNotices(); len(n) != 0 {
		t.Fatalf("said again: %v", n)
	}
	if v, _ := open().View("b1"); len(v.Waiting) != 1 {
		t.Fatalf("after a restart: %v", v.Waiting)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	m.runCatchUp(a, b)
	if v, _ := m.View("b1"); len(v.Waiting) != 0 || len(m.PopNotices()) != 0 {
		t.Fatalf("the file is gone: %v", v.Waiting)
	}
}

// The answer to a push is lost and the edit is undone: the note stays pending, and
// the undo gets to the server, also when the changes feed brings the note first.
func TestManagerAnUndoAfterALostAnswer(t *testing.T) {
	for _, feedFirst := range []bool{false, true} {
		srv := fakeserver.New(vid, "work")
		defer srv.Close()
		srv.AddNote("n1", "n1.md", "um\n\ndois")
		root, cacheDir := t.TempDir(), t.TempDir()
		reg := &books.Registry{}
		reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: vid, Path: root})
		st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
		start := func() (*Manager, context.CancelFunc) {
			m := NewManager(st, []account.Account{{Server: srv.URL, Username: "alice", Token: "tok"}})
			m.SetCacheDir(cacheDir)
			m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
			ctx, cancel := context.WithCancel(context.Background())
			m.Start(ctx)
			return m, cancel
		}
		srv.Events = func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: hello\ndata: {\"protocol\":1,\"vaults\":[{\"vault_id\":%q,\"seq\":%d,\"role\":\"Editor\",\"can_edit\":true}]}\n\n", vid, srv.Head())
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}
		m, cancel := start()
		waitFor(t, m, func() bool {
			v, _ := m.View("b1")
			return v.Status.State == books.StateUpToDate && v.Cursor == srv.Head()
		})
		cancel()

		// a push of another process, with no answer
		cache := LoadCache(cacheDir, "b1", vid, srv.URL)
		cl, err := account.NewClient(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		cl.SetToken("tok")
		s := &Syncer{API: cl, VaultID: vid, Root: root, Cache: cache, Bases: BasesFor(cacheDir, "b1")}
		write := func(body string) {
			n, err := filesystem.ReadNote(filepath.Join(root, "n1.md"))
			if err != nil {
				t.Fatal(err)
			}
			n.Content = body
			if err := filesystem.WriteNote(n); err != nil {
				t.Fatal(err)
			}
		}
		write("um meu\n\ndois")
		srv.LoseDiff = []bool{true}
		if _, err := s.Push(context.Background(), filepath.Join(root, "n1.md")); err == nil {
			t.Fatal("setup: the answer came")
		}
		write("um\n\ndois")
		if !feedFirst { // this device has seen the change already
			cache.Cursor = srv.Head()
			if err := cache.Save(cacheDir, "b1"); err != nil {
				t.Fatal(err)
			}
		}
		m2 := NewManager(st, nil)
		m2.SetCacheDir(cacheDir)
		if v, _ := m2.View("b1"); len(v.Pending) != 1 {
			t.Fatalf("pending = %v", v.Pending)
		}
		m, cancel = start()
		m.LocalEdit("b1")
		waitFor(t, m, func() bool {
			v, _ := m.View("b1")
			return strings.TrimSpace(srv.Text("n1")) == "um\n\ndois" && len(v.Pending) == 0 && v.Status.State == books.StateUpToDate
		})
		cancel()
		if n, _ := filesystem.ReadNote(filepath.Join(root, "n1.md")); strings.TrimSpace(n.Content) != "um\n\ndois" {
			t.Fatalf("feed first %v: file %q", feedFirst, n.Content)
		}
	}
}

func TestManagerLocalEditPushesThreeWayAndShowsPendingOffline(t *testing.T) {
	srv := fakeserver.New(vid, "work")
	defer srv.Close()
	srv.Events = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fmt.Fprintf(w, "event: hello\ndata: {\"protocol\":1,\"vaults\":[{\"vault_id\":%q,\"seq\":%d,\"role\":\"Editor\",\"can_edit\":true}]}\n\n", vid, srv.Head())
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	srv.AddNote("n1", "n1.md", "hello world")
	srv.AddNote("n2", "n2.md", "second")
	root := t.TempDir()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: srv.URL, Account: "alice", VaultID: vid, Path: root})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	m := NewManager(st, []account.Account{{Server: srv.URL, Username: "alice", Token: "tok"}})
	cacheDir := t.TempDir()
	m.SetCacheDir(cacheDir)
	m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	waitFor(t, m, func() bool {
		v, _ := m.View("b1")
		return v.Status.State == books.StateUpToDate && v.Cursor == srv.Head()
	})
	if _, ok := BasesFor(cacheDir, "b1").Load("n1"); !ok {
		t.Fatal("mirror did not record a base")
	}

	edit := func(rel, body string) {
		n, err := filesystem.ReadNote(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		n.Content = body
		if err := filesystem.WriteNote(n); err != nil {
			t.Fatal(err)
		}
	}
	srv.RemoteEdit("n1", "# hello world")
	edit("n1.md", "hello brave world")
	m.LocalEdit("b1")
	waitFor(t, m, func() bool {
		v, _ := m.View("b1")
		return srv.Text("n1") == "# hello brave world" && len(v.Pending) == 0 && v.Status.State == books.StateUpToDate
	})
	if n, _ := filesystem.ReadNote(filepath.Join(root, "n1.md")); n.Content != "# hello brave world" {
		t.Fatalf("local n1 = %q", n.Content)
	}

	// Offline: nothing is queued, the pending count shows.
	cancel()
	srv.Close()
	m2 := NewManager(st, []account.Account{{Server: srv.URL, Username: "alice", Token: "tok"}})
	m2.SetCacheDir(cacheDir)
	edit("n2.md", "second, edited offline")
	m2.LocalEdit("b1")
	v, _ := m2.View("b1")
	if len(v.Pending) != 1 || v.Pending[0] != "n2.md" {
		t.Fatalf("pending = %v", v.Pending)
	}
	if v.Status.State != books.StateOffline {
		t.Fatalf("state = %v", v.Status.State)
	}
}

func TestManagerAddRemoveAccountAtRuntime(t *testing.T) {
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "B", Kind: books.KindBound, ServerURL: "https://srv.example", Account: "u", VaultID: vid})
	m := NewManager(&books.Store{Registry: reg}, nil)
	m.SetCacheDir(t.TempDir())
	m.ConnConfig = func(a account.Account) ConnConfig {
		return ConnConfig{ServerURL: "http://127.0.0.1:1", Token: a.Token}
	}
	m.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	if v, _ := m.View("b"); v.Status.State != books.StateSignIn {
		t.Fatalf("no account: %v", v.Status.State)
	}
	m.AddAccount(account.Account{Server: "https://srv.example", Username: "u", Token: "t"})
	if len(m.Accounts()) != 1 {
		t.Fatal("account not added")
	}
	if v, _ := m.View("b"); v.Status.State == books.StateSignIn {
		t.Fatalf("still sign-in after AddAccount")
	}
	m.AddAccount(account.Account{Server: "https://srv.example", Username: "u", Token: "t2"})
	if len(m.Accounts()) != 1 || m.Accounts()[0].Token != "t2" {
		t.Fatal("re-sign-in must replace the account")
	}
	m.RemoveAccount("https://srv.example", "u")
	if v, _ := m.View("b"); v.Status.State != books.StateSignIn || len(m.Accounts()) != 0 {
		t.Fatalf("after remove: %v", v.Status.State)
	}
}

// The first look at a book reads few files, whatever their number: the interface
// waits for it. The rest is read in the background, and finds the edits.
func TestTheStartReadsABookInTheBackground(t *testing.T) {
	const notes = 3 * quickReads
	root, cacheDir := t.TempDir(), t.TempDir()
	c := LoadCache(cacheDir, "b1", vid, "https://a.example")
	old := time.Now().Add(-time.Hour)
	for i := range notes {
		id := fmt.Sprintf("n%03d", i)
		p := filepath.Join(root, id+".md")
		if err := os.WriteFile(p, []byte("---\nid: "+id+"\n---\n\num"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		c.Notes[id] = NoteEntry{Path: id + ".md", Hash: BodyHash("um")}
	}
	s := &Syncer{Root: root, Cache: c, quick: true}
	if p := s.Pending(); len(p) != 0 || s.reads != quickReads || !s.partial {
		t.Fatalf("%v, %d reads", p, s.reads)
	}
	s.quick, s.reads = false, 0
	if p := s.Pending(); len(p) != 0 || s.reads != notes-quickReads {
		t.Fatalf("%v, %d reads", p, s.reads)
	}
	pendingRead.Clear() // the next start
	s = &Syncer{Root: root, Cache: c, quick: true}
	if p := s.Pending(); len(p) != 0 || s.reads != 0 || s.partial {
		t.Fatalf("%v, %d reads of what the stamps say", p, s.reads)
	}
	// an edit that the stamps do not show
	p := filepath.Join(root, "n007.md")
	if err := os.WriteFile(p, []byte("---\nid: n007\n---\n\nEU"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	n := c.Notes["n007"]
	n.SameCTime, n.SameInode = fileStamp(info)
	c.Notes["n007"] = n
	if err := c.Save(cacheDir, "b1"); err != nil {
		t.Fatal(err)
	}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: "https://a.example", Account: "alice", VaultID: vid, Path: root})
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	m.SetCacheDir(cacheDir)
	if v, _ := m.View("b1"); len(v.Pending) != 0 {
		t.Fatalf("read before the start: %v", v.Pending)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	for range 400 {
		if v, _ := m.View("b1"); len(v.Pending) == 1 && v.Pending[0] == "n007.md" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the edit was not found")
}

// manyNotes is a manager with a book of notes without stamps, of which the first
// edits have an edit.
func manyNotes(t *testing.T, notes, edits int) (m *Manager, reads *atomic.Int32) {
	t.Helper()
	root, cacheDir := t.TempDir(), t.TempDir()
	c := LoadCache(cacheDir, "b1", vid, "https://a.example")
	old := time.Now().Add(-time.Hour)
	for i := range notes {
		id := fmt.Sprintf("n%03d", i)
		p, body := filepath.Join(root, id+".md"), "um"
		if i < edits {
			body = "eu"
		}
		if err := os.WriteFile(p, []byte("---\nid: "+id+"\n---\n\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		c.Notes[id] = NoteEntry{Path: id + ".md", Hash: BodyHash("um")}
	}
	if err := c.Save(cacheDir, "b1"); err != nil {
		t.Fatal(err)
	}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: "https://a.example", Account: "alice", VaultID: vid, Path: root})
	m = NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	m.SetCacheDir(cacheDir)
	reads = &atomic.Int32{}
	was := fullRead
	fullRead = func() { reads.Add(1) }
	t.Cleanup(func() { fullRead = was })
	return m, reads
}

// settled looks at the book again and again, as the interface does, until no read
// runs for a while.
func settled(t *testing.T, m *Manager, reads *atomic.Int32) (pending int) {
	t.Helper()
	quiet, last := 0, int32(-1)
	for range 1000 {
		v, _ := m.View("b1")
		m.mu.Lock()
		busy := m.bstate["b1"].reading || m.bstate["b1"].unread
		m.mu.Unlock()
		if n := reads.Load(); busy || n != last {
			quiet, last = 0, n
		} else if quiet++; quiet == 20 {
			return len(v.Pending)
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("still reading after %d reads", reads.Load())
	return 0
}

// A read-only book is read once, whatever its number of notes and of edits, and the
// count is the whole one. A role that changes means one more read.
func TestAReadOnlyBookIsReadOnce(t *testing.T) {
	no := false
	listing := []books.Listing{{ServerURL: "https://a.example", Account: "alice", Vaults: []books.RemoteVault{{VaultID: vid, CanEdit: &no}}}}
	alice := account.Account{Server: "https://a.example", Username: "alice", Token: "tok"}
	for name, c := range map[string]struct{ notes, edits int }{"one edit": {3 * quickReads, 1}, "many edits": {3 * quickReads, quickReads + 20}} {
		for _, when := range []string{"before the read", "after it", "vault.access", "while it reads"} {
			t.Run(name+", "+when, func(t *testing.T) {
				m, reads := manyNotes(t, c.notes, c.edits)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				readOnly := func() {
					if when == "vault.access" {
						m.mu.Lock()
						m.accounts = []account.Account{alice}
						m.feeds[acctKey(alice.Server, alice.Username)] = &feedInfo{}
						m.mu.Unlock()
						m.handle(alice, Update{Payload: &VaultAccess{VaultID: vid, Role: "viewer"}})
						return
					}
					m.NoteAccess(listing)
				}
				switch when {
				case "before the read":
					readOnly()
					m.Start(ctx)
				case "while it reads":
					var once sync.Once
					count := fullRead
					fullRead = func() { count(); once.Do(readOnly) }
					m.Start(ctx)
				default:
					m.Start(ctx)
					if n := settled(t, m, reads); n != c.edits || reads.Load() != 1 {
						t.Fatalf("%d pending after %d reads", n, reads.Load())
					}
					readOnly()
				}
				if n := settled(t, m, reads); n != c.edits || reads.Load() > 2 {
					t.Fatalf("%d pending after %d reads", n, reads.Load())
				}
				was := reads.Load()
				readOnly() // the same role again counts nothing again
				if n := settled(t, m, reads); n != c.edits || reads.Load() != was {
					t.Fatalf("again: %d pending, %d reads", n, reads.Load()-was)
				}
			})
		}
	}
}

// A push without an answer is pending only while the book can be edited: a read that
// started before the role changed does not say what is pending after it.
func TestAReadForAnotherRoleIsNotKept(t *testing.T) {
	m, reads := manyNotes(t, 3, 1)
	b := Base{NoteID: "n002", Text: "um", State: "s"}
	bases := BasesFor(m.cacheDir, "b1")
	if err := bases.Save(b); err != nil {
		t.Fatal(err)
	}
	if err := bases.SaveSent(Sent{Base: b, Text: "um meu", Body: "um meu"}); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	count := fullRead
	fullRead = func() {
		count()
		once.Do(func() {
			m.mu.Lock()
			m.bstate["b1"].canEdit = false
			m.mu.Unlock()
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	if n := settled(t, m, reads); n != 1 || reads.Load() != 2 {
		t.Fatalf("%d pending after %d reads", n, reads.Load())
	}
}

// The folder of the book became another one while the old one was read: what was read
// says nothing about it.
func TestAReadOfAnotherFolderIsDropped(t *testing.T) {
	m, reads := manyNotes(t, 3, 3)
	empty := t.TempDir()
	var once sync.Once
	count := fullRead
	fullRead = func() {
		count()
		once.Do(func() {
			if err := m.UpdateRegistry(func(reg *books.Registry) bool { reg.Books[0].Path = empty; return true }); err != nil {
				t.Error(err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	for i := 0; i < 400 && reads.Load() < 1; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if n := settled(t, m, reads); n != 0 || reads.Load() != 2 {
		t.Fatalf("%d pending of an empty folder, %d reads", n, reads.Load())
	}
}

// What the background read finds is sent, unless a pass or an edit counted while it
// was reading: that is newer.
func TestTheBackgroundReadGivesWayAndSends(t *testing.T) {
	for _, late := range []bool{true, false} {
		root, cacheDir := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "n.md"), []byte("---\nid: n\n---\n\neu"), 0o600); err != nil {
			t.Fatal(err)
		}
		c := LoadCache(cacheDir, "b1", vid, "http://127.0.0.1:1")
		c.Notes["n"] = NoteEntry{Path: "n.md", Hash: BodyHash("um")}
		if err := c.Save(cacheDir, "b1"); err != nil {
			t.Fatal(err)
		}
		reg := &books.Registry{}
		reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: "http://127.0.0.1:1", Account: "alice", VaultID: vid, Path: root})
		a := account.Account{Server: "http://127.0.0.1:1", Username: "alice", Token: "tok"}
		m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, []account.Account{a})
		m.SetCacheDir(cacheDir)
		v, _ := m.View("b1")
		m.mu.Lock()
		m.ctx = context.Background()
		f := &feedInfo{state: books.FeedOpen}
		m.feeds[acctKey(a.Server, a.Username)] = f
		bi := m.infoLocked(v.Book)
		m.mu.Unlock()
		passes := func() int { // each leaves an error: the server is not there
			for i := 0; ; i++ {
				m.mu.Lock()
				busy, n := bi.reading || bi.running, len(bi.errs)
				m.mu.Unlock()
				if !busy || i == 400 {
					return n
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
		passes() // the read that infoLocked started
		m.mu.Lock()
		bi.pending, bi.reading, bi.errs, f.rest = nil, !late, nil, books.RestHealth{}
		m.mu.Unlock()
		m.readPending(v.Book, bi, false)
		m.mu.Lock()
		n := len(bi.pending)
		m.mu.Unlock()
		if sent := passes(); late && n+sent != 0 || !late && (n != 1 || sent != 1) {
			t.Fatalf("late %v: pending %d, passes %d", late, n, sent)
		}
	}
}

// BenchmarkStart10000 is what the interface waits for: Start with one book of 10,000
// notes, in a new run of the program ("stamped"), or the first with this cache.
func BenchmarkStart10000(b *testing.B) {
	for _, stamped := range []bool{true, false} {
		b.Run(fmt.Sprintf("stamped=%v", stamped), func(b *testing.B) {
			root, cacheDir := b.TempDir(), b.TempDir()
			c := LoadCache(cacheDir, "b1", vid, "https://a.example")
			old, body := time.Now().Add(-time.Hour), strings.Repeat("uma linha de texto\n", 100)
			for i := range 10000 {
				id := fmt.Sprintf("n%05d", i)
				p := filepath.Join(root, id+".md")
				if err := os.WriteFile(p, []byte("---\nid: "+id+"\n---\n\n"+body), 0o600); err != nil {
					b.Fatal(err)
				}
				_ = os.Chtimes(p, old, old)
				n, _ := filesystem.ReadNote(p)
				c.Notes[id] = NoteEntry{Path: id + ".md", Hash: BodyHash(n.Content)}
			}
			if stamped {
				(&Syncer{Root: root, Cache: c}).Pending()
			}
			if err := c.Save(cacheDir, "b1"); err != nil {
				b.Fatal(err)
			}
			reg := &books.Registry{}
			reg.Add(books.Book{ID: "b1", Name: "Work", Kind: books.KindBound, ServerURL: "https://a.example", Account: "alice", VaultID: vid, Path: root})
			for b.Loop() {
				b.StopTimer()
				pendingRead.Clear()
				m := NewManager(&books.Store{Path: filepath.Join(b.TempDir(), "books.yaml"), Registry: reg}, nil)
				m.SetCacheDir(cacheDir)
				ctx, cancel := context.WithCancel(context.Background())
				b.StartTimer()
				m.Start(ctx)
				b.StopTimer()
				for range 2000 { // the background one, not to be measured with the next
					if !startReads(m) {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				cancel()
				b.StartTimer()
			}
		})
	}
}

func startReads(m *Manager) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bstate["b1"].reading
}
