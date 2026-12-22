package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/ui"
)

// lostHome is a temporary home with ana signed in; reg is its accounts.yaml.
func lostHome(t *testing.T) (reg string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	f := &account.File{}
	f.Upsert(account.Account{Server: "https://a.example", Username: "ana", Token: "tok-a"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	reg, err := account.Path()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// With the registry lost no password is asked for and no request is sent: the
// session would only be created and lost.
func TestLoginWithALostRegistrySendsNothing(t *testing.T) {
	reg := lostHome(t)
	if err := os.WriteFile(reg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("request to %s", r.URL.Path)
		w.WriteHeader(500)
	}))
	defer srv.Close()
	for _, args := range [][]string{{srv.URL}, {"--sso", srv.URL}} {
		var out, errb bytes.Buffer
		if code := runLoginCmd(args, strings.NewReader("ana\npw\n"), &out, &errb); code != 1 {
			t.Fatalf("%v: exit %d", args, code)
		}
		if out.Len() != 0 || !strings.Contains(errb.String(), "accounts.yaml") {
			t.Fatalf("%v: %q, %q", args, out.String(), errb.String())
		}
	}
}

// A session that cannot be saved is ended: here the registry goes during the
// sign-in.
func TestALoginThatCannotBeSavedIsEnded(t *testing.T) {
	reg := lostHome(t)
	var mu sync.Mutex
	var ended []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			_ = os.Remove(reg)
			_, _ = w.Write([]byte(`{"token":"tok-new","expires_at":"2099-01-01T00:00:00Z","user":{"id":"u1","username":"ana"}}`))
		case "/api/auth/logout":
			mu.Lock()
			ended = append(ended, r.Header.Get("X-Lumi-Token"))
			mu.Unlock()
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{srv.URL}, strings.NewReader("ana\npw\n"), &out, &errb); code != 1 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ended) != 1 || ended[0] != "tok-new" {
		t.Fatalf("ended %q", ended)
	}
}

// The fault is there while the file is, and goes when the same file is put
// back.
func TestTheAccountsFaultLastsAsLongAsTheFault(t *testing.T) {
	reg := lostHome(t)
	t.Cleanup(func() { ui.SetAccountsFault(nil) })
	ch, err := account.NewLinkChannel()
	if err != nil {
		t.Fatal(err)
	}
	s := &accountSync{ch: ch, known: map[string]account.Account{}, asked: map[string]bool{}}
	s.tick(context.Background())
	if err := ui.AccountsFault(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(reg, reg+".away"); err != nil {
		t.Fatal(err)
	}
	s.tick(context.Background())
	if !errors.Is(ui.AccountsFault(), account.ErrRegistryLost) {
		t.Fatal(ui.AccountsFault())
	}
	if err := os.Rename(reg+".away", reg); err != nil {
		t.Fatal(err)
	}
	s.tick(context.Background())
	if err := ui.AccountsFault(); err != nil {
		t.Fatal(err)
	}
}
