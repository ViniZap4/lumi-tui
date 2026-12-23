package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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

// Whatever command reads the accounts first drops a session that Lumi.app
// ended, and ends it on the server: no later one knows of it.
func TestAnyCommandEndsADroppedSession(t *testing.T) {
	wait := linkWaitAfterLogin
	linkWaitAfterLogin = 0
	t.Cleanup(func() { linkWaitAfterLogin = wait })
	for name, run := range map[string]func(url string) int{
		"accounts": func(string) int {
			var out, errb bytes.Buffer
			return runAccountsCmd(nil, &out, &errb)
		},
		"login": func(url string) int {
			var out, errb bytes.Buffer
			return runLoginCmd([]string{url}, strings.NewReader("ana\npw\n"), &out, &errb)
		},
	} {
		t.Run(name, func(t *testing.T) {
			reg := lostHome(t)
			var mu sync.Mutex
			var ended []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/auth/login":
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
			f := &account.File{}
			f.Upsert(account.Account{Server: srv.URL, Username: "leo", Token: "tok-old"})
			if err := f.Save(); err != nil {
				t.Fatal(err)
			}
			rows := account.EncodeRegistry([]account.Account{{Server: "https://a.example", Username: "ana"}})
			if err := os.WriteFile(reg, rows, 0o600); err != nil { // Lumi.app removed leo
				t.Fatal(err)
			}
			if code := run(srv.URL); code != 0 {
				t.Fatalf("exit %d", code)
			}
			account.WaitEnded(5 * time.Second)
			mu.Lock()
			defer mu.Unlock()
			if len(ended) != 1 || ended[0] != "tok-old" {
				t.Fatalf("ended %q", ended)
			}
		})
	}
}

// exit gives the sessions a command dropped their moment: nobody ends them after
// it. It runs in a process of its own, which exit ends: only in the temporary
// home the variable names, never in somebody's own.
func TestExitWaitsForTheSessions(t *testing.T) {
	if home := os.Getenv("LUMI_TEST_EXIT_HOME"); home != "" && home == os.Getenv("HOME") {
		if _, err := account.Load(); err != nil {
			t.Fatal(err)
		}
		exit(7)
	}
	reg := lostHome(t)
	ended := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		ended <- r.Header.Get("X-Lumi-Token")
		w.WriteHeader(204)
	}))
	defer srv.Close()
	f := &account.File{}
	f.Upsert(account.Account{Server: srv.URL, Username: "leo", Token: "tok-old"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	rows := account.EncodeRegistry([]account.Account{{Server: "https://a.example", Username: "ana"}})
	if err := os.WriteFile(reg, rows, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestExitWaitsForTheSessions$")
	cmd.Env = append(os.Environ(), "LUMI_TEST_EXIT_HOME="+os.Getenv("HOME"))
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 || len(ended) != 1 || <-ended != "tok-old" {
		t.Fatalf("exit %d, %d ended\n%s", code, len(ended), out)
	}
}
