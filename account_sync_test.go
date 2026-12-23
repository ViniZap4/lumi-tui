package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/notestate"
	"github.com/vinizap/lumi/tui-client/ui"
)

// signedInHome is a temporary home where ana is signed in and has an unsent
// comment; unsent counts what is left of it.
func signedInHome(t *testing.T) (dir string, unsent func() int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "cache"))
	f := &account.File{}
	f.Upsert(account.Account{Server: "https://s.example", Username: "ana", Token: "t"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	k := notestate.Key{Server: "https://s.example", Account: "ana", Book: "b", Note: "n.md"}
	if err := notestate.SaveDraft(k, notestate.Draft{Body: "x"}); err != nil {
		t.Fatal(err)
	}
	dir, err := account.Dir()
	if err != nil {
		t.Fatal(err)
	}
	return dir, func() int { n, _ := notestate.Unsent(k.Server, k.Account, k.Book); return n }
}

func syncOf(t *testing.T) *accountSync {
	t.Helper()
	f, err := account.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := &accountSync{known: map[string]account.Account{}, asked: map[string]bool{}}
	for _, a := range f.Accounts {
		s.known[syncKey(a)] = a
	}
	return s
}

// Another program signed the account out: what this one kept for it goes, on
// what the registry says and nothing else.
func TestASignOutByAnotherProgramWipes(t *testing.T) {
	for name, c := range map[string]struct {
		do    func(f *account.File)
		wiped bool
	}{
		"signed out of this computer": {func(f *account.File) { f.SignOutMac("https://s.example", "ana", time.Now()) }, true},
		"removed":                     {func(f *account.File) { f.Remove("https://s.example", "ana") }, true},
		"signed out here":             {func(f *account.File) { f.Find("https://s.example", "ana").Token = "" }, false}, // that program wipes
		"signed in again":             {func(f *account.File) { f.Find("https://s.example", "ana").Token = "t2" }, false},
		"another account": {func(f *account.File) {
			f.Upsert(account.Account{Server: "https://s.example", Username: "leo", Token: "l"})
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			_, unsent := signedInHome(t)
			s := syncOf(t)
			f, _ := account.Load()
			c.do(f)
			if err := f.Save(); err != nil {
				t.Fatal(err)
			}
			now, err := account.Load()
			if err != nil {
				t.Fatal(err)
			}
			s.reconcile(now)
			if got := unsent() == 0; got != c.wiped {
				t.Errorf("wiped %v", got)
			}
		})
	}
}

// And the texts kept for the merges of its books go, but the unsent ones: also
// with the command.
func TestASignOutForgetsTheBases(t *testing.T) {
	for _, how := range []string{"another program", "removed by another program", "command"} {
		t.Run(how, func(t *testing.T) {
			signedInHome(t)
			cacheDir, err := feed.CacheDir()
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			st, err := openBooks()
			if err != nil {
				t.Fatal(err)
			}
			b := books.Book{ID: "b1", Name: "B", Kind: books.KindBound, ServerURL: "https://s.example", Account: "ana", VaultID: "v1", Path: root}
			st.Registry.Add(b)
			if err := st.Save(); err != nil {
				t.Fatal(err)
			}
			bases, cache := feed.BasesFor(cacheDir, "b1"), feed.LoadCache(cacheDir, "b1", "v1", b.ServerURL)
			for _, id := range []string{"clean", "edited"} {
				writeFile(t, root, id+".md", "---\nid: "+id+"\n---\n\n"+id)
				cache.Notes[id] = feed.NoteEntry{Path: id + ".md", Hash: feed.BodyHash("clean")}
				if err := bases.Save(feed.Base{NoteID: id, Text: "clean", State: "s"}); err != nil {
					t.Fatal(err)
				}
			}
			if err := cache.Save(cacheDir, "b1"); err != nil {
				t.Fatal(err)
			}
			if how == "command" {
				var out, errb bytes.Buffer
				f, _ := account.Load()
				f.Find("https://s.example", "ana").Token = "" // no server here
				if err := f.Save(); err != nil {
					t.Fatal(err)
				}
				if c := runAccountsCmd([]string{"signout", "https://s.example"}, &out, &errb); c != 0 || !strings.Contains(out.String(), "1 nota tem texto") {
					t.Fatalf("%d %s%s", c, out.String(), errb.String())
				}
			} else {
				s := syncOf(t)
				s.mgr = feed.NewManager(st, nil)
				s.mgr.SetCacheDir(cacheDir)
				f, _ := account.Load()
				if f.SignOutMac("https://s.example", "ana", time.Now()); how != "another program" {
					f.Remove("https://s.example", "ana")
				}
				if err := f.Save(); err != nil {
					t.Fatal(err)
				}
				now, err := account.Load()
				if err != nil {
					t.Fatal(err)
				}
				s.reconcile(now)
			}
			_, clean := bases.Load("clean")
			if _, edited := bases.Load("edited"); clean || !edited {
				t.Fatalf("clean there %v, edited there %v", clean, edited)
			}
		})
	}
}

// accounts.yaml or tokens.yaml gone, or with nothing in it, is not a sign-out,
// not even for an account that signed out once and came back.
func TestALostAccountsFileWipesNothing(t *testing.T) {
	for _, name := range []string{"accounts.yaml", "tokens.yaml", "both"} {
		for _, empty := range []bool{true, false} {
			dir, unsent := signedInHome(t)
			f, _ := account.Load()
			f.SignOutMac("https://s.example", "ana", time.Now().Add(-time.Hour))
			f.Find("https://s.example", "ana").Token = "t2"
			if err := f.Save(); err != nil {
				t.Fatal(err)
			}
			s := syncOf(t)
			for _, file := range []string{"accounts.yaml", "tokens.yaml"} {
				if name != file && name != "both" {
					continue
				}
				var err error
				if p := filepath.Join(dir, file); empty {
					err = os.WriteFile(p, nil, 0o600)
				} else {
					err = os.Remove(p)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			now, err := account.Load()
			if err == nil { // a tick stops at the error
				if len(now.Dropped) != 0 {
					t.Errorf("%s, empty %v: dropped %d", name, empty, len(now.Dropped))
				}
				s.reconcile(now)
			}
			if unsent() != 1 {
				t.Errorf("%s, empty %v: wiped", name, empty)
			}
		}
	}
}

// The same with the last sign-out noted by a clock that was ahead: another open
// lumi sees the new one.
func TestASignOutAfterAStampInTheFutureWipes(t *testing.T) {
	_, unsent := signedInHome(t)
	save := func(do func(a *account.File)) {
		t.Helper()
		f, err := account.Load()
		if err == nil {
			do(f)
			err = f.Save()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	save(func(f *account.File) {
		a := f.Find("https://s.example", "ana")
		a.SignedOutAt, a.Token = time.Now().UTC().Add(time.Hour), "t2"
	})
	s := syncOf(t)
	if unsent() != 1 || s.known[syncKey(account.Account{Server: "https://s.example", Username: "ana"})].Token != "t2" {
		t.Fatal("setup")
	}
	save(func(f *account.File) { f.SignOutMac("https://s.example", "ana", time.Now()) })
	now, err := account.Load()
	if err != nil {
		t.Fatal(err)
	}
	s.reconcile(now)
	if unsent() != 0 {
		t.Fatal("not wiped")
	}
}

// The loop asks about one request of lumi desktop at a time, once in each
// program, and says when the question is over.
func TestTheLoopAsksAboutADesktopRequest(t *testing.T) {
	dir, _ := signedInHome(t)
	s := syncOf(t)
	alive := func(int) bool { return true }
	s.ch = &account.LinkChannel{Dir: filepath.Join(dir, "link"), Self: account.LinkClientTUI, PID: 1, PIDAlive: alive}
	desktop := &account.LinkChannel{Dir: s.ch.Dir, Self: account.LinkClientDesktop, PID: 2, PIDAlive: alive}
	request := func(user string) account.LinkRequest {
		t.Helper()
		r, _, err := desktop.WriteRequest(account.LinkClientTUI, "https://s.example", user, "lumi desktop")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	var got []ui.LinkAskMsg
	listen := func() {
		s.setSend(func(m tea.Msg) {
			if a, ok := m.(ui.LinkAskMsg); ok {
				got = append(got, a)
			}
		})
	}
	tick := func() []ui.LinkAskMsg {
		got = nil
		s.tick(t.Context())
		return got
	}

	first := request("ana")
	if tick(); len(got) != 0 {
		t.Fatal("asked with no screen to ask on")
	}
	if r, _ := desktop.ReadResponse(first.ID); r != nil {
		t.Fatalf("answered alone: %+v", r)
	}
	listen()
	if a := tick(); len(a) != 1 || a[0].ID != first.ID || a[0].User != "ana" || a[0].Host != "s.example" || a[0].Answer == nil {
		t.Fatalf("asked %+v", a)
	}
	question := got[0]
	second := request("ana")
	if a := tick(); len(a) != 0 {
		t.Fatalf("asked again: %+v", a)
	}
	listen() // another book, another screen
	if a := tick(); len(a) != 1 || a[0].Answer == nil {
		t.Fatalf("the new screen was not asked: %+v", a)
	}
	s.asking = first.ID
	if err := question.Answer(false); err != nil {
		t.Fatal(err)
	}
	if r, _ := desktop.ReadResponse(first.ID); r == nil || r.Error != "denied" {
		t.Fatalf("answer %+v", r)
	}
	if a := tick(); len(a) != 2 || a[0].ID != first.ID || a[0].Answer != nil || a[1].ID != second.ID {
		t.Fatalf("then %+v", a)
	}
	desktop.Finish(second.ID) // withdrawn
	if a := tick(); len(a) != 1 || a[0].ID != second.ID || a[0].Answer != nil {
		t.Fatalf("withdrawn %+v", a)
	}

	// nothing to give: no question
	none := request("bob")
	if a := tick(); len(a) != 0 {
		t.Fatalf("asked %+v", a)
	}
	if r, _ := desktop.ReadResponse(none.ID); r == nil || r.Error != "no_session" {
		t.Fatalf("answer %+v", r)
	}
}
