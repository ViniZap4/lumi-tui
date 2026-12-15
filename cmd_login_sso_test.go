package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/deviceflow"

	"github.com/vinizap/lumi/tui-client/account"
)

// fakeDeviceServer serves §11.1's device routes over the reference state
// machine (spec/go/deviceflow), on a fake clock advanced by the client's
// sleeps. approveAt (seconds) approves the code; denyAt denies it.
type fakeDeviceServer struct {
	mu            sync.Mutex
	t             int // fake seconds since the code was created
	code          *deviceflow.Code
	approveAt     int
	denyAt        int
	polls         []string
	passwordLogin string
	bodies        []string
}

const fakeDeviceCode = "dc-SECRET-never-printed"

func (f *fakeDeviceServer) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t += int(d / time.Second)
	if f.code != nil && f.code.State == "pending" {
		if f.approveAt > 0 && f.t >= f.approveAt {
			f.code.Step(deviceflow.Event{T: f.t, Op: "approve", User: "ana"})
		}
		if f.denyAt > 0 && f.t >= f.denyAt {
			f.code.Step(deviceflow.Event{T: f.t, Op: "deny"})
		}
	}
}

func (f *fakeDeviceServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api/info":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "x", "password_login": f.passwordLogin})
		case "/api/auth/device/code":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["client"] != "tui" || body["label"] == "" {
				t.Errorf("device/code body %v", body)
			}
			f.code = deviceflow.New()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code": fakeDeviceCode, "user_code": "BCDFGHJK",
				"verification_uri":          "https://lumi.example/#/dispositivo",
				"verification_uri_complete": "https://lumi.example/#/dispositivo?code=BCDFGHJK",
				"expires_in":                600, "interval": 5,
			})
		case "/api/auth/device/token":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["device_code"] != fakeDeviceCode {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			a := f.code.Step(deviceflow.Event{T: f.t, Op: "poll"})
			f.polls = append(f.polls, a.Result)
			if a.Result == "token" {
				_ = json.NewEncoder(w).Encode(map[string]any{"token": "sess-from-device", "expires_at": "2027-01-14T00:00:00Z",
					"user": map[string]string{"id": "u1", "username": a.User, "display_name": "Ana"}})
				return
			}
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"` + a.Result + `"}`))
		default:
			w.WriteHeader(404)
		}
	}
}

func setupDevice(t *testing.T, f *fakeDeviceServer) *httptest.Server {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	old := account.DeviceSleep
	account.DeviceSleep = func(ctx context.Context, d time.Duration) error { f.advance(d); return ctx.Err() }
	t.Cleanup(func() { account.DeviceSleep = old })
	oldWait := linkWaitAfterLogin
	linkWaitAfterLogin = 0
	t.Cleanup(func() { linkWaitAfterLogin = oldWait })
	return srv
}

// `lumi login --sso` shows the code and the address, never the device
// code, polls at the interval and stores the session like a password
// login (SPEC-ENTERPRISE §11.5).
func TestLoginSSODeviceFlow(t *testing.T) {
	f := &fakeDeviceServer{approveAt: 12}
	srv := setupDevice(t, f)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{"--sso", srv.URL}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	got := out.String()
	for _, want := range []string{"BCDF-GHJK", "https://lumi.example/#/dispositivo", "Conectado em"} {
		if !strings.Contains(got, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got+errb.String(), fakeDeviceCode) {
		t.Fatal("device code printed (T13)")
	}
	if strings.Join(f.polls, ",") != "authorization_pending,authorization_pending,token" {
		t.Fatalf("polls %v (no slow_down expected)", f.polls)
	}
	acc, _ := account.Load()
	if a := acc.Find(srv.URL, "ana"); a == nil || a.Token != "sess-from-device" {
		t.Fatalf("session not stored: %+v", a)
	}
}

// A server whose password login is off sends plain `lumi login` through
// the device flow without asking for a password.
func TestLoginPasswordDisabledUsesDeviceFlow(t *testing.T) {
	f := &fakeDeviceServer{approveAt: 6, passwordLogin: "disabled"}
	srv := setupDevice(t, f)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{srv.URL}, strings.NewReader("ana\npw\n"), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if strings.Contains(out.String(), "Senha") {
		t.Fatalf("asked for a password: %s", out.String())
	}
}

func TestLoginSSODenied(t *testing.T) {
	f := &fakeDeviceServer{denyAt: 7}
	srv := setupDevice(t, f)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{"--sso", srv.URL}, strings.NewReader(""), &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "recusado") {
		t.Fatalf("stderr %q", errb.String())
	}
	acc, _ := account.Load()
	if acc.Find(srv.URL, "ana") != nil {
		t.Fatal("stored a session after a denial")
	}
}

func TestLoginSSOExpired(t *testing.T) {
	f := &fakeDeviceServer{} // nobody approves
	srv := setupDevice(t, f)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{"--sso", srv.URL}, strings.NewReader(""), &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "expirou") {
		t.Fatalf("stderr %q", errb.String())
	}
	if len(f.polls) > 600/5 {
		t.Fatalf("polled %d times in 600 s", len(f.polls))
	}
}
