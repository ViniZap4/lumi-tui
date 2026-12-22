package account

import (
	"context"
	"errors"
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
