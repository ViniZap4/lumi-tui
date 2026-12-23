package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A registry or a tokens file that is gone, or has nothing in it, is not a
// sign-out: no token is dropped, none is handed over to be revoked, and the
// files stay as they are.
func TestLoadKeepsSessionsWhenAFileIsLost(t *testing.T) {
	const gone = "\x00"
	const other = "version: 2\naccounts:\n  - server: https://b.example\n    username: bob\n"
	for name, c := range map[string]struct {
		registry, tokens string // "=" keeps the file
		want             error
	}{
		"both there":                {"=", "=", nil},
		"registry at 0 bytes":       {"", "=", ErrRegistryLost},
		"registry missing":          {gone, "=", ErrRegistryLost},
		"registry with only a note": {"# lumi\n", "=", ErrRegistryLost},
		"registry cut short":        {"accounts:\n", "=", ErrRegistryLost},
		"registry without its list": {"version: 3\n", "=", ErrRegistryLost},
		"registry cut after server": {"version: 3\naccounts:\n  - server: \"https://b.example\"\n    username: \"bob\"\n  - server:", "=", ErrRegistryLost},
		"registry cut in a row":     {"version: 3\naccounts:\n  - server: \"https://a.example\"\n", "=", ErrRegistryLost},
		"registry with a null list": {"version: 3\naccounts:\n", "=", ErrRegistryLost},
		"an old registry put back":  {other, "=", ErrRegistryLost},
		"tokens at 0 bytes":         {"=", "", ErrTokensBlank},
		"tokens missing":            {"=", gone, nil},
		"both at 0 bytes":           {"", "", ErrTokensBlank},
		"both missing":              {gone, gone, nil},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			reg, tok := filepath.Join(dir, "accounts.yaml"), filepath.Join(dir, "tokens.yaml")
			f := &File{}
			f.Upsert(Account{Server: "https://a.example", Username: "alice", Token: "tok-a"})
			if err := f.SaveTo(reg); err != nil {
				t.Fatal(err)
			}
			for path, text := range map[string]string{reg: c.registry, tok: c.tokens} {
				var err error
				switch text {
				case "=":
				case gone:
					err = os.Remove(path)
				default:
					err = os.WriteFile(path, []byte(text), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			before := [2]string{readOr(reg, gone), readOr(tok, gone)}

			got, err := LoadFrom(reg)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if got != nil && len(got.Dropped) != 0 {
				t.Errorf("dropped %+v", got.Dropped)
			}
			if c.want == nil && (got.Version == 0) != (c.registry == gone) {
				t.Errorf("version %d", got.Version)
			}
			if c.want != nil {
				// A copy read before the file was lost does not write either: a
				// registry without alice would end her session at the next load.
				f.Upsert(Account{Server: "https://b.example", Username: "bob", Token: "tok-b"})
				if err := f.Save(); !errors.Is(err, c.want) {
					t.Errorf("save: %v, want %v", err, c.want)
				}
			}
			if after := [2]string{readOr(reg, gone), readOr(tok, gone)}; after != before {
				t.Errorf("files changed:\n%q\n%q", before, after)
			}
		})
	}
}

func readOr(path, none string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return none
	}
	return string(data)
}

// The registry moved aside by Lumi.app comes back without ending the sessions
// it does not list.
func TestAMovedRegistryDoesNotEndOtherSessions(t *testing.T) {
	dir := t.TempDir()
	reg := filepath.Join(dir, "accounts.yaml")
	f := &File{}
	f.Upsert(Account{Server: "https://a.example", Username: "alice", Token: "tok-a"})
	if err := f.SaveTo(reg); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(reg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "accounts.v2.yaml"), fixture(t, "accounts.v2.yaml"), 0600); err != nil {
		t.Fatal(err)
	}
	before := readOr(filepath.Join(dir, "tokens.yaml"), "")
	if _, err := LoadFrom(reg); !errors.Is(err, ErrRegistryLost) {
		t.Fatalf("err = %v", err)
	}
	if got := readOr(filepath.Join(dir, "tokens.yaml"), ""); got != before {
		t.Fatalf("tokens.yaml changed:\n%s", got)
	}
}

// With the registry lost, Lumi.app is not asked for a session either.
func TestALostRegistryAsksForNoLink(t *testing.T) {
	_, ts := newFakeLinkServer()
	defer ts.Close()
	tui, app, dir := testChannels(t)
	reg := filepath.Join(dir, "accounts.yaml")
	f := &File{}
	f.Upsert(Account{Server: "https://a.example", Username: "alice", Token: "tok-a"})
	if err := f.SaveTo(reg); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Remove(reg), app.WritePresence()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	asked := make(chan bool)
	go func() {
		n := 0
		for ; ctx.Err() == nil; time.Sleep(5 * time.Millisecond) {
			n += len(app.Pending())
		}
		asked <- n > 0
	}()
	if _, err := LinkAndSave(ctx, tui, ts.URL, "alice", 10*time.Millisecond, nil); !errors.Is(err, ErrRegistryLost) {
		t.Fatalf("err = %v", err)
	}
	cancel()
	if <-asked {
		t.Fatal("Lumi.app was asked")
	}
}

// A session that cannot be saved is ended: here the registry goes while
// Lumi.app answers.
func TestALinkThatCannotBeSavedIsEnded(t *testing.T) {
	srv, ts := newFakeLinkServer()
	defer ts.Close()
	srv.tokens["app-token"] = "alice"
	tui, app, dir := testChannels(t)
	reg := filepath.Join(dir, "accounts.yaml")
	f := &File{}
	f.Upsert(Account{Server: ts.URL, Username: "alice"})
	f.Upsert(Account{Server: "https://a.example", Username: "bob", Token: "tok-b"})
	if err := errors.Join(f.SaveTo(reg), app.WritePresence()); err != nil {
		t.Fatal(err)
	}
	go func() {
		c, _ := NewClient(ts.URL)
		c.SetToken("app-token")
		for range 200 {
			for _, r := range app.Pending() {
				link, err := c.IssueDeviceLink(context.Background(), r.Challenge, "Lumi.app")
				if err != nil {
					return
				}
				_ = os.Remove(reg)
				_ = app.Respond(LinkResponse{ID: r.ID, Code: link.Code})
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := LinkAndSave(ctx, tui, ts.URL, "alice", 10*time.Millisecond, nil); !errors.Is(err, ErrRegistryLost) {
		t.Fatalf("err = %v", err)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.revoked) != 1 || srv.revoked[0] == "app-token" {
		t.Fatalf("ended: %q", srv.revoked)
	}
}

// A Save that fails after tokens.yaml was written leaves a session that is in
// use: only one whose token is nowhere is ended.
func TestOnlyASessionThatIsNotSavedIsEnded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	srv, ts := newFakeLinkServer()
	defer ts.Close()
	srv.tokens["tok-saved"], srv.tokens["tok-lost"] = "alice", "alice"
	saved := Account{Server: ts.URL, Username: "alice", Token: "tok-saved"}
	f := &File{}
	f.Upsert(saved)
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	EndUnsaved(saved)
	lost := saved
	lost.Token = "tok-lost"
	EndUnsaved(lost)
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.revoked) != 1 || srv.revoked[0] != "tok-lost" {
		t.Fatalf("ended %q", srv.revoked)
	}
}

// The check before a sign-in drops sessions Lumi.app ended, as any Load does,
// and ends them on the server too.
func TestCanSaveEndsTheSessionsItDrops(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	srv, ts := newFakeLinkServer()
	defer ts.Close()
	srv.tokens["tok-old"] = "alice"
	f := &File{}
	f.Upsert(Account{Server: ts.URL, Username: "alice", Token: "tok-old"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	reg, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, EncodeRegistry(nil), 0o600); err != nil { // removed there
		t.Fatal(err)
	}
	if err := CanSave(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		srv.mu.Lock()
		n := len(srv.revoked)
		srv.mu.Unlock()
		if n == 1 {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the dropped session was not ended")
		}
	}
}

// signed_out_at came from a clock an hour ahead. The person signs in again: the
// new session stays, at this Load and at the next.
func TestASignInAfterASignOutInTheFuture(t *testing.T) {
	for name, signIn := range map[string]func(f *File){
		"upsert": func(f *File) {
			f.Upsert(Account{Server: "https://a.example", Username: "alice", Token: "tok-new"})
		},
		"token on the row": func(f *File) { f.Find("https://a.example", "alice").Token = "tok-new" },
	} {
		t.Run(name, func(t *testing.T) {
			reg := filepath.Join(t.TempDir(), "accounts.yaml")
			out := time.Now().Add(time.Hour)
			row := Account{Server: "https://a.example", Username: "alice", SignedOutAt: out}
			if err := os.WriteFile(reg, EncodeRegistry([]Account{row}), 0o600); err != nil {
				t.Fatal(err)
			}
			f, err := LoadFrom(reg)
			if err != nil {
				t.Fatal(err)
			}
			signIn(f)
			if err := f.Save(); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				got, err := LoadFrom(reg)
				if err != nil {
					t.Fatal(err)
				}
				a := got.Find("https://a.example", "alice")
				if a == nil || a.Token != "tok-new" || len(got.Dropped) != 0 {
					t.Fatalf("%+v, dropped %+v", a, got.Dropped)
				}
				if !a.SignedOutAt.Equal(utcSeconds(out)) {
					t.Fatalf("signed out at %v", a.SignedOutAt)
				}
			}
		})
	}
}

// A server that does not answer does not keep the sessions of another from
// being ended, and whoever waits goes on after the limit.
func TestEachServerHasItsOwnTimeToEndSessions(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	srv, ts := newFakeLinkServer()
	t.Cleanup(func() {
		close(release)
		WaitEnded(5 * time.Second)
		slow.Close()
		ts.Close()
	})
	srv.tokens["tok-b"] = "bob"
	reg := filepath.Join(t.TempDir(), "accounts.yaml")
	f := &File{}
	f.Upsert(Account{Server: slow.URL, Username: "alice", Token: "tok-a"})
	f.Upsert(Account{Server: ts.URL, Username: "bob", Token: "tok-b"})
	if err := f.SaveTo(reg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, EncodeRegistry(nil), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(reg); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		srv.mu.Lock()
		n := len(srv.revoked)
		srv.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the other server was not asked")
		}
	}
	start := time.Now()
	WaitEnded(20 * time.Millisecond)
	if d := time.Since(start); d < 20*time.Millisecond || d > 3*time.Second {
		t.Fatalf("waited %v", d)
	}
}

// The clock that noted the last sign-out was an hour ahead: a sign-out from the
// new session still ends it for every program that has it.
func TestASignOutAfterAStampInTheFuture(t *testing.T) {
	const server = "https://a.example"
	reg := filepath.Join(t.TempDir(), "accounts.yaml")
	ahead := time.Now().Add(time.Hour)
	if err := os.WriteFile(reg, EncodeRegistry([]Account{{Server: server, Username: "alice", SignedOutAt: ahead}}), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := LoadFrom(reg)
	if err != nil {
		t.Fatal(err)
	}
	f.Upsert(Account{Server: server, Username: "alice", Token: "tok-new"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(tokensPathFor(reg)) // what another program still has
	if err != nil {
		t.Fatal(err)
	}
	if f, err = LoadFrom(reg); err != nil || f.Find(server, "alice").Token != "tok-new" {
		t.Fatalf("not signed in: %v", err)
	}
	f.SignOutMac(server, "alice", time.Now())
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokensPathFor(reg), kept, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(reg)
	if err != nil {
		t.Fatal(err)
	}
	a := got.Find(server, "alice")
	if a == nil || a.Token != "" || len(got.Dropped) != 1 || got.Dropped[0].Token != "tok-new" || !a.SignedOutAt.After(utcSeconds(ahead)) {
		t.Fatalf("%+v, dropped %+v", a, got.Dropped)
	}
}

// The clock was ahead at the sign-in and is right now: the sign-out counts all
// the same.
func TestASignOutAfterASignInInTheFuture(t *testing.T) {
	const server = "https://a.example"
	in := time.Now().Add(time.Hour)
	f := &File{Accounts: []Account{{Server: server, Username: "alice", Token: "tok", SignedInAt: in}}}
	f.SignOutMac(server, "alice", time.Now())
	if a := f.Find(server, "alice"); a == nil || a.SignedOutAt.Before(utcSeconds(in)) {
		t.Fatalf("%+v", a)
	}
}
