package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/notestate"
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

// accounts.yaml or tokens.yaml gone, or with nothing in it, is not a sign-out,
// not even for an account that signed out once and came back.
func TestALostAccountsFileWipesNothing(t *testing.T) {
	for _, name := range []string{"accounts.yaml", "tokens.yaml", "both"} {
		for _, empty := range []bool{true, false} {
			dir, unsent := signedInHome(t)
			f, _ := account.Load()
			f.SignOutMac("https://s.example", "ana", time.Now().Add(-time.Hour))
			f.Find("https://s.example", "ana").Token = "t"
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
