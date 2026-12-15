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

	"github.com/vinizap/lumi/tui-client/account"
)

// fakeMFAServer is the slice of lumi-server's §13 routes the CLI uses.
type fakeMFAServer struct {
	mu         sync.Mutex
	restricted bool
	noMFA      bool
	stepUpOK   time.Time
	calls      []string
	factors    []map[string]any
	removed    string
}

const (
	mfaGoodCode = "123456"
	mfaToken    = "lmf_challenge"
)

func (f *fakeMFAServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		reply := func(status int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if v != nil {
				_ = json.NewEncoder(w).Encode(v)
			}
		}
		session := map[string]any{"token": "sess-1", "expires_at": "2027-01-01T00:00:00Z",
			"user": map[string]string{"id": "u1", "username": "ana", "display_name": "Ana"}}
		authed := r.Header.Get("X-Lumi-Token") == "sess-1"
		fresh := time.Now().Before(f.stepUpOK)
		if strings.HasPrefix(r.URL.Path, "/api/auth/mfa") && r.URL.Path != "/api/auth/mfa/verify" && f.noMFA {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/info":
			reply(200, map[string]string{"password_login": "enabled"})
		case "POST /api/auth/login":
			if body["password"] != "pw" {
				reply(401, map[string]string{"error": "invalid_credentials"})
				return
			}
			if f.restricted {
				session["restricted"] = "mfa_enrolment"
				reply(200, session)
				return
			}
			reply(401, map[string]any{"error": "mfa_required", "mfa_token": mfaToken, "methods": []string{"totp", "recovery"}, "expires_at": "2027-01-01T00:00:00Z"})
		case "POST /api/auth/mfa/verify":
			if body["mfa_token"] != mfaToken || body["method"] != "totp" {
				reply(401, map[string]string{"error": "invalid_mfa_token"})
				return
			}
			if body["code"] != mfaGoodCode {
				reply(401, map[string]string{"error": "invalid_code"})
				return
			}
			reply(200, session)
		case "GET /api/auth/mfa":
			if !authed {
				reply(401, map[string]string{"error": "unauthorized"})
				return
			}
			reply(200, map[string]any{"factors": f.factors, "recovery_remaining": 9, "required": true, "policy": "required", "enrolment_available": true})
		case "POST /api/auth/mfa/totp":
			reply(201, map[string]string{"id": "f1", "secret": "JBSWY3DPEHPK3PXPJBSW", "otpauth_uri": "otpauth://totp/lumi:ana?secret=JBSWY3DPEHPK3PXPJBSW"})
		case "POST /api/auth/mfa/totp/f1/confirm":
			if body["code"] != mfaGoodCode {
				reply(401, map[string]string{"error": "invalid_code"})
				return
			}
			reply(200, map[string]any{"id": "f1", "recovery_codes": []string{"abcde-12345", "fghij-67890"}})
		case "POST /api/auth/step-up":
			if body["password"] != "pw" {
				reply(401, map[string]string{"error": "invalid_credentials"})
				return
			}
			if body["code"] == "" {
				reply(401, map[string]any{"error": "mfa_required", "methods": []string{"totp", "recovery"}})
				return
			}
			if body["code"] != mfaGoodCode || body["method"] != "totp" {
				reply(401, map[string]string{"error": "invalid_code"})
				return
			}
			f.stepUpOK = time.Now().Add(5 * time.Minute)
			reply(200, map[string]string{"expires_at": "2027-01-01T00:00:00Z"})
		case "DELETE /api/auth/mfa/factors/f1":
			if !fresh {
				reply(428, map[string]string{"error": "step_up_required"})
				return
			}
			f.removed = "f1"
			w.WriteHeader(204)
		case "POST /api/auth/mfa/recovery-codes":
			if !fresh {
				reply(428, map[string]string{"error": "step_up_required"})
				return
			}
			reply(200, map[string]any{"recovery_codes": []string{"zzzzz-00000"}})
		default:
			t.Logf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}
}

func setupMFA(t *testing.T, f *fakeMFAServer, signedIn bool) *httptest.Server {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	old := linkWaitAfterLogin
	linkWaitAfterLogin = 0
	t.Cleanup(func() { linkWaitAfterLogin = old })
	if signedIn {
		file, err := account.Load()
		if err != nil {
			t.Fatal(err)
		}
		file.Upsert(account.Account{Server: srv.URL, Username: "ana", UserID: "u1", Token: "sess-1", AddedAt: time.Now()})
		if err := file.Save(); err != nil {
			t.Fatal(err)
		}
	}
	return srv
}

func withMFAInput(t *testing.T, s string) {
	old := mfaInput
	mfaInput = strings.NewReader(s)
	t.Cleanup(func() { mfaInput = old })
}

// A password login on an account with a factor asks for the code, retries
// a wrong one and stores the session; the code is never echoed back.
func TestLoginMFAChallenge(t *testing.T) {
	f := &fakeMFAServer{}
	srv := setupMFA(t, f, false)
	var out, errb bytes.Buffer
	code := runLoginCmd([]string{srv.URL}, strings.NewReader("ana\npw\n000000\n123456\n"), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "Código inválido") {
		t.Fatalf("no retry line: %q", errb.String())
	}
	if strings.Contains(out.String()+errb.String(), mfaGoodCode) || strings.Contains(out.String()+errb.String(), mfaToken) {
		t.Fatal("code or challenge token printed")
	}
	file, _ := account.Load()
	acc, err := file.Resolve(srv.URL, "ana")
	if err != nil || acc.Token != "sess-1" {
		t.Fatalf("session not stored: %v %+v", err, acc)
	}
}

func TestLoginMFAWrongPasswordStaysInvalid(t *testing.T) {
	f := &fakeMFAServer{}
	srv := setupMFA(t, f, false)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{srv.URL}, strings.NewReader("ana\nnope\n"), &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "/mfa/verify") {
			t.Fatal("verify called after a wrong password")
		}
	}
}

func TestLoginMFAThreeWrongCodesFail(t *testing.T) {
	f := &fakeMFAServer{}
	srv := setupMFA(t, f, false)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{srv.URL}, strings.NewReader("ana\npw\n1\n2\n3\n"), &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	file, _ := account.Load()
	if _, err := file.Resolve(srv.URL, "ana"); err == nil {
		t.Fatal("account stored after failed codes")
	}
}

func TestLoginRestrictedSessionPointsToEnable(t *testing.T) {
	f := &fakeMFAServer{restricted: true}
	srv := setupMFA(t, f, false)
	var out, errb bytes.Buffer
	if code := runLoginCmd([]string{srv.URL}, strings.NewReader("ana\npw\n"), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "lumi mfa enable") {
		t.Fatalf("stdout %q", out.String())
	}
}

func TestMFAStatusTextAndJSON(t *testing.T) {
	f := &fakeMFAServer{factors: []map[string]any{{"id": "f1", "kind": "totp", "name": "phone", "created_at": "2026-12-01T10:00:00Z", "last_used_at": nil}}}
	setupMFA(t, f, true)
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"status"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"totp", "phone", "required", "9"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %q", want, out.String())
		}
	}
	out.Reset()
	if code := runMFACmd([]string{"status", "--json"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("json: %v %q", err, out.String())
	}
	if got["policy"] != "required" || got["required"] != true || len(got["factors"].([]any)) != 1 {
		t.Fatalf("json %v", got)
	}
}

func TestMFAUnsupportedServer(t *testing.T) {
	f := &fakeMFAServer{noMFA: true}
	setupMFA(t, f, true)
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"status"}, &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "este servidor não tem segundo fator") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestMFAEnablePrintsSecretAndRecoveryOnce(t *testing.T) {
	f := &fakeMFAServer{}
	setupMFA(t, f, true)
	withMFAInput(t, "111111\n123 456\n")
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"enable", "--show-secrets"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	s := out.String()
	for _, want := range []string{"JBSW Y3DP EHPK 3PXP JBSW", "otpauth://totp/", "abcde-12345", "fghij-67890"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in %q", want, s)
		}
	}
	if strings.Count(s, "abcde-12345") != 1 {
		t.Fatal("recovery codes printed more than once")
	}
}

// disable needs a fresh step-up: the password, then (mfa_required) the
// code, then the DELETE is retried once.
func TestMFADisableStepUpWithCode(t *testing.T) {
	f := &fakeMFAServer{factors: []map[string]any{{"id": "f1", "kind": "totp", "name": "phone", "created_at": "2026-12-01T10:00:00Z"}}}
	setupMFA(t, f, true)
	account.SetStepUpPrompter(func(context.Context) (string, error) { return "pw", nil })
	account.SetStepUpCodePrompter(func(_ context.Context, methods []string) (string, error) {
		if len(methods) == 0 {
			t.Error("methods not passed to the code prompt")
		}
		return mfaGoodCode, nil
	})
	t.Cleanup(func() { account.SetStepUpPrompter(nil); account.SetStepUpCodePrompter(nil) })
	withMFAInput(t, "sim\n")
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"disable"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if f.removed != "f1" {
		t.Fatalf("not removed; calls %v", f.calls)
	}
}

func TestMFADisableDeclined(t *testing.T) {
	f := &fakeMFAServer{factors: []map[string]any{{"id": "f1", "kind": "totp", "name": "phone", "created_at": "2026-12-01T10:00:00Z"}}}
	setupMFA(t, f, true)
	withMFAInput(t, "n\n")
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"disable"}, &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if f.removed != "" {
		t.Fatal("removed without confirmation")
	}
}

func TestMFARecoveryCodesWrongStepUpCode(t *testing.T) {
	f := &fakeMFAServer{}
	setupMFA(t, f, true)
	account.SetStepUpPrompter(func(context.Context) (string, error) { return "pw", nil })
	account.SetStepUpCodePrompter(func(context.Context, []string) (string, error) { return "999999", nil })
	t.Cleanup(func() { account.SetStepUpPrompter(nil); account.SetStepUpCodePrompter(nil) })
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"recovery-codes", "--show-secrets"}, &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "código inválido") || strings.Contains(out.String(), "zzzzz") {
		t.Fatalf("stderr %q out %q", errb.String(), out.String())
	}
	account.SetStepUpCodePrompter(func(context.Context, []string) (string, error) { return mfaGoodCode, nil })
	out.Reset()
	errb.Reset()
	if code := runMFACmd([]string{"recovery-codes", "--show-secrets"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "zzzzz-00000") {
		t.Fatalf("out %q", out.String())
	}
}

// Secrets are never written to a pipe without --show-secrets, and no
// server call is made.
func TestMFASecretsRefusedOffTTY(t *testing.T) {
	f := &fakeMFAServer{}
	setupMFA(t, f, true)
	for _, verb := range []string{"enable", "recovery-codes"} {
		var out, errb bytes.Buffer
		if code := runMFACmd([]string{verb}, &out, &errb); code != 1 {
			t.Fatalf("%s: exit %d", verb, code)
		}
		if !strings.Contains(errb.String(), "--show-secrets") || out.Len() != 0 {
			t.Fatalf("%s: out %q err %q", verb, out.String(), errb.String())
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("server called: %v", f.calls)
	}
}

// Server strings never carry escape sequences or bidi overrides to the
// terminal (status lines and the disable confirmation).
func TestMFAServerStringsCleaned(t *testing.T) {
	evil := "pho\x1b[31mne\u202Eevil\x9b\x07"
	f := &fakeMFAServer{factors: []map[string]any{{"id": "f1", "kind": "totp\x1b]0;x\x07", "name": evil, "created_at": "2026-12-01T10:00:00Z"}}}
	setupMFA(t, f, true)
	var out, errb bytes.Buffer
	if code := runMFACmd([]string{"status"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	withMFAInput(t, "n\n")
	_ = runMFACmd([]string{"disable"}, &out, &errb)
	all := out.String() + errb.String()
	for _, bad := range []string{"\x1b", "\u202E", "\x9b", "\x07"} {
		if strings.Contains(all, bad) {
			t.Fatalf("control %q reached the terminal: %q", bad, all)
		}
	}
	if !strings.Contains(all, "pho[31mneevil") {
		t.Fatalf("label lost: %q", all)
	}
	if got := termSafe("a\x1bb\u202Ec\u200Fd\x7fe\u0085f"); got != "abcdef" {
		t.Fatalf("termSafe %q", got)
	}
}
