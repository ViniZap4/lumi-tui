package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
)

// ---- lumi mcp: confirmations (SPEC-AI §6.3) ------------------------------------

// confirmServer is the §10 emulator plus GET /api/ai/confirmations/:id:
// the executor asks for a confirmation until the request carries the
// approved confirm token; the status endpoint answers statuses in order.
type confirmServer struct {
	rec      *recordingExec
	mu       sync.Mutex
	statuses []string
	gets     []time.Time
	getAuth  []string
	expires  time.Time
}

const testLPK = "lpk_test_secret"

func (c *confirmServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/ai/confirmations/") {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.gets = append(c.gets, time.Now())
		c.getAuth = append(c.getAuth, r.Header.Get("Authorization"))
		st := c.statuses[0]
		if len(c.statuses) > 1 {
			c.statuses = c.statuses[1:]
		}
		writeJSON(w, 200, nil, map[string]any{"id": strings.TrimPrefix(r.URL.Path, "/api/ai/confirmations/"), "status": st})
		return
	}
	c.rec.ServeHTTP(w, r)
}

func newConfirmServer(t *testing.T, statuses ...string) (*confirmServer, *httptest.Server) {
	t.Helper()
	cs := &confirmServer{rec: &recordingExec{fx: newFakeExec(), lpk: testLPK}, statuses: statuses, expires: time.Now().Add(120 * time.Second)}
	cs.rec.fx.override = func(req map[string]any) (int, http.Header, any) {
		if req["confirm_token"] == "lct_secret" {
			return 0, nil, nil // approved: plan it
		}
		return 409, nil, map[string]any{"error": "needs_confirmation", "message_pt": "A IA quer escrever depois de ler um livro compartilhado. Aprove no app lumi.",
			"details": map[string]any{"confirmation_id": "lcf_01TEST", "confirm_token": "lct_secret", "expires_at": cs.expires.UTC().Format(time.RFC3339Nano),
				"reasons": []any{"tainted"}, "adds_remote_urls": false, "approve": "session"}, "results": []any{}}
	}
	srv := httptest.NewServer(cs)
	t.Cleanup(srv.Close)
	return cs, srv
}

// agentMCP connects an MCP client (with log and progress handlers) to a
// lumi mcp holding the test lpk_ token.
func agentMCP(t *testing.T, logs *[]string, progress *[]string) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()
	t.Setenv("LUMI_TEST_AGENT", testLPK)
	var stderr bytes.Buffer
	m, err := newLumiMCP(&mcpConfig{tokenEnv: "LUMI_TEST_AGENT"}, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := m.server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	opts := &mcp.ClientOptions{
		LoggingMessageHandler: func(_ context.Context, r *mcp.LoggingMessageRequest) {
			mu.Lock()
			defer mu.Unlock()
			*logs = append(*logs, fmt.Sprint(r.Params.Data))
		},
		ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
			mu.Lock()
			defer mu.Unlock()
			*progress = append(*progress, r.Params.Message)
		},
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, opts).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.SetLoggingLevel(ctx, &mcp.SetLoggingLevelParams{Level: "info"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Wait() })
	return cs, &stderr
}

func fastConfirmPoll(t *testing.T, poll, grace time.Duration) {
	old1, old2 := confirmPoll, confirmGrace
	confirmPoll, confirmGrace = poll, grace
	t.Cleanup(func() { confirmPoll, confirmGrace = old1, old2 })
}

func callWithProgress(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, envelope) {
	t.Helper()
	p := &mcp.CallToolParams{Name: name, Arguments: args}
	p.Meta = mcp.Meta{"progressToken": "p1"} // SetProgressToken drops it on a nil Meta (go-sdk v1.4.1)
	res, err := cs.CallTool(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	return res, env
}

func TestMCPConfirmationApprovedResendsSameRequest(t *testing.T) {
	fastConfirmPoll(t, 20*time.Millisecond, 0)
	csrv, srv := newConfirmServer(t, "pending", "pending", "approved")
	seedOpEnv(t, srv.URL)
	var logs, progress []string
	cs, stderr := agentMCP(t, &logs, &progress)
	res, env := callWithProgress(t, cs, "lumi_insert", map[string]any{"book": "Work", "note": "inbox", "text": "da IA"})
	if !env.OK {
		t.Fatalf("approved write failed: %s", resultText(res))
	}
	fx := csrv.rec.fx
	if !strings.Contains(fx.notes["inbox.md"], "da IA") || fx.applied != 1 {
		t.Fatalf("not applied once: %q applied=%d", fx.notes["inbox.md"], fx.applied)
	}
	if len(fx.requests) != 2 {
		t.Fatalf("%d executor requests, want 2", len(fx.requests))
	}
	first, second := fx.requests[0], fx.requests[1]
	if first["confirm_token"] != nil || second["confirm_token"] != "lct_secret" {
		t.Fatalf("confirm tokens %v / %v", first["confirm_token"], second["confirm_token"])
	}
	delete(second, "confirm_token")
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("re-sent request differs:\n%v\n%v", first, second)
	}
	// polled at most once per interval, with the lpk_ and never a session
	if len(csrv.gets) != 3 {
		t.Fatalf("%d status polls", len(csrv.gets))
	}
	for i := 1; i < len(csrv.gets); i++ {
		if d := csrv.gets[i].Sub(csrv.gets[i-1]); d < 15*time.Millisecond {
			t.Fatalf("polled too fast: %v", d)
		}
	}
	for _, a := range csrv.getAuth {
		if a != "Bearer "+testLPK {
			t.Fatalf("poll auth %q", a)
		}
	}
	for _, h := range csrv.rec.headers {
		if h.Get("X-Lumi-Token") != "" || h.Get("Lumi-Agent-Run") == "" || h.Get("Lumi-Agent-Taint") != "" {
			t.Fatalf("agent headers %v", h)
		}
	}
	// the person was told how to decide; the model never saw the secret
	if !strings.Contains(stderr.String(), "lumi ai approve lcf_01TEST") {
		t.Fatalf("stderr %q", stderr.String())
	}
	time.Sleep(20 * time.Millisecond) // notifications are async
	if len(logs) == 0 || !strings.Contains(logs[0], "lumi ai approve lcf_01TEST") {
		t.Fatalf("log notifications %v", logs)
	}
	if len(progress) == 0 || !strings.Contains(progress[0], "app lumi") {
		t.Fatalf("progress notifications %v", progress)
	}
	b, _ := json.Marshal(res)
	if bytes.Contains(b, []byte("lct_secret")) {
		t.Fatal("confirm token reached the model")
	}
}

func TestMCPConfirmationDenied(t *testing.T) {
	fastConfirmPoll(t, 10*time.Millisecond, 0)
	csrv, srv := newConfirmServer(t, "pending", "denied")
	seedOpEnv(t, srv.URL)
	var logs, progress []string
	cs, _ := agentMCP(t, &logs, &progress)
	res, env := callWithProgress(t, cs, "lumi_insert", map[string]any{"book": "Work", "note": "inbox", "text": "x"})
	if env.OK || !res.IsError || env.Error.Code != "confirmation_denied" || !strings.Contains(env.Error.MessagePT, "não repita") {
		t.Fatalf("denied → %s", resultText(res))
	}
	if len(csrv.rec.fx.requests) != 1 || csrv.rec.fx.applied != 0 {
		t.Fatalf("a denied request was re-sent or applied: %d", len(csrv.rec.fx.requests))
	}
	if bytes.Contains([]byte(resultText(res)), []byte("lct_secret")) {
		t.Fatal("confirm token in the tool error")
	}
}

func TestMCPConfirmationExpires(t *testing.T) {
	fastConfirmPoll(t, 10*time.Millisecond, 0)
	csrv, srv := newConfirmServer(t, "pending")
	csrv.expires = time.Now().Add(60 * time.Millisecond)
	seedOpEnv(t, srv.URL)
	var logs, progress []string
	cs, _ := agentMCP(t, &logs, &progress)
	t0 := time.Now()
	res, env := callWithProgress(t, cs, "lumi_insert", map[string]any{"book": "Work", "note": "inbox", "text": "x"})
	if env.OK || env.Error.Code != "confirmation_expired" {
		t.Fatalf("expired → %s", resultText(res))
	}
	if d := time.Since(t0); d > 2*time.Second {
		t.Fatalf("waited %v past expires_at", d)
	}
	// a server-side expiry is reported the same way
	csrv.statuses = []string{"expired"}
	csrv.expires = time.Now().Add(time.Minute)
	_, env = callWithProgress(t, cs, "lumi_insert", map[string]any{"book": "Work", "note": "inbox", "text": "x"})
	if env.OK || env.Error.Code != "confirmation_expired" || csrv.rec.fx.applied != 0 {
		t.Fatalf("server expired → %+v", env.Error)
	}
}

// SPEC-AI §6.4: with an lpk_ configured, lumi mcp never reads tokens.yaml —
// a book on a server without a token is refused, never served with the
// user's session.
func TestMCPAgentTokenNeverReadsSessions(t *testing.T) {
	recA := &recordingExec{fx: newFakeExec(), lpk: testLPK}
	srvA := httptest.NewServer(recA)
	defer srvA.Close()
	var hitsB int
	var muB sync.Mutex
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		muB.Lock()
		hitsB++
		muB.Unlock()
		w.WriteHeader(500)
	}))
	defer srvB.Close()
	seedOpEnv(t, srvA.URL)
	st, _ := books.Open()
	st.Registry.Add(books.Book{ID: "33333333-3333-4333-8333-333333333333", Name: "Outro", Kind: books.KindBound,
		ServerURL: srvB.URL, Account: "ana", VaultID: "44444444-4444-4444-8444-444444444444"})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	f, _ := account.Load()
	f.Upsert(account.Account{Server: srvB.URL, Username: "ana", Token: "tok-b", AddedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := saveAgentToken(srvA.URL, testLPK); err != nil {
		t.Fatal(err)
	}
	cs, stderr := mcpSession(t, &mcpConfig{})
	if !strings.Contains(stderr.String(), "ficam de fora") {
		t.Fatalf("stderr %q", stderr.String())
	}
	_, env := callTool(t, cs, "lumi_read_note", map[string]any{"book": "Outro", "note": "inbox"})
	if env.OK || env.Error.Code != "auth" || !strings.Contains(env.Error.MessagePT, "lumi ai token create") {
		t.Fatalf("book without a token: %+v", env.Error)
	}
	_, env = callTool(t, cs, "lumi_changes", map[string]any{"book": "Outro"})
	if env.OK {
		t.Fatal("changes on a server without a token")
	}
	if hitsB != 0 {
		t.Fatalf("server B got %d requests (session fallback)", hitsB)
	}
	// nothing in this process can open tokens.yaml any more
	if _, err := account.Load(); !errors.Is(err, account.ErrSessionTokensDenied) {
		t.Fatalf("account.Load after lumi mcp started: %v", err)
	}
	// the server with a token still works, as the agent
	_, env = callTool(t, cs, "lumi_read_note", map[string]any{"book": "Work", "note": "inbox"})
	if !env.OK || recA.headers[0].Get("Authorization") != "Bearer "+testLPK || recA.headers[0].Get("X-Lumi-Token") != "" {
		t.Fatalf("agent read: %+v %v", env.Error, recA.headers)
	}
	// --session is refused next to a token
	account.SetSessionTokensDenied(false)
	if _, err := newLumiMCP(&mcpConfig{session: true}, io.Discard); err == nil || !strings.Contains(err.Error(), "--session") {
		t.Fatalf("--session with a token: %v", err)
	}
}

func TestMCPNoTokenNoSessionRefusesBoundBooks(t *testing.T) {
	rec := &recordingExec{fx: newFakeExec()}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	cs, _ := mcpSession(t, &mcpConfig{})
	_, env := callTool(t, cs, "lumi_read_note", map[string]any{"book": "Work", "note": "inbox"})
	if env.OK || env.Error.Code != "auth" || len(rec.headers) != 0 {
		t.Fatalf("bound book without a token: %+v (%d requests)", env.Error, len(rec.headers))
	}
	// local books still work in-process
	if _, env = callTool(t, cs, "lumi_read_note", map[string]any{"book": "Notas", "note": "inbox"}); !env.OK {
		t.Fatalf("local read: %+v", env.Error)
	}
	if _, err := parseMCPFlags([]string{"--account", "ana"}); err != nil {
		t.Fatal(err)
	}
	account.SetSessionTokensDenied(false)
	if _, err := newLumiMCP(&mcpConfig{account: "ana"}, io.Discard); err == nil {
		t.Fatal("--account without --session accepted")
	}
}

func TestMCPAIErrorsAreClearToolErrors(t *testing.T) {
	cases := []struct {
		status int
		body   map[string]any
		code   string
		want   []string
	}{
		{403, map[string]any{"error": "ai_policy_read_only", "message_pt": "Neste livro a IA só pode ler.", "results": []any{}}, "ai_policy_read_only", []string{"Neste livro a IA só pode ler.", "administrador"}},
		{403, map[string]any{"error": "ai_policy_off", "message_pt": "A IA está desativada neste livro.", "results": []any{}}, "ai_policy_off", []string{"desativada", "lumi ai policy"}},
		{403, map[string]any{"error": "ai_consent_required", "message_pt": "Autorize o uso de IA neste livro no app lumi.", "details": map[string]any{"provider": "anthropic"}, "results": []any{}}, "ai_consent_required", []string{"Autorize", "lumi ai consent set"}},
		{403, map[string]any{"error": "agent_forbidden", "details": map[string]any{"reason": "book_out_of_scope"}}, "agent_forbidden", []string{"Tokens de IA não podem"}},
		{403, map[string]any{"error": "ai_consent_denied", "message_pt": "Você recusou o uso de IA neste livro.", "results": []any{}}, "ai_consent_denied", []string{"recusou"}},
	}
	for _, c := range cases {
		rec := &recordingExec{fx: newFakeExec(), lpk: testLPK}
		body := c.body
		rec.fx.override = func(map[string]any) (int, http.Header, any) { return c.status, nil, body }
		srv := httptest.NewServer(rec)
		seedOpEnv(t, srv.URL)
		var logs, progress []string
		cs, _ := agentMCP(t, &logs, &progress)
		res, env := callTool(t, cs, "lumi_insert", map[string]any{"book": "Work", "note": "inbox", "text": "x"})
		if env.OK || !res.IsError || env.Error.Code != c.code {
			t.Fatalf("%s → %s", c.code, resultText(res))
		}
		for _, w := range c.want {
			if !strings.Contains(env.Error.MessagePT, w) {
				t.Fatalf("%s: message %q lacks %q", c.code, env.Error.MessagePT, w)
			}
		}
		if exitFor(env.Error.Code) != 8 {
			t.Fatalf("%s exits %d", c.code, exitFor(env.Error.Code))
		}
		srv.Close()
	}
	for code, want := range map[string]int{"needs_confirmation": 9, "confirmation_pending": 9, "confirmation_expired": 9,
		"confirmation_denied": 8, "confirmation_needs_app": 8, "agent_forbidden": 8, "rate_limited": 10} {
		if got := exitFor(code); got != want {
			t.Fatalf("exitFor(%s) = %d, want %d", code, got, want)
		}
	}
	// a 409 confirmation_pending from the server keeps its code (exit 9)
	ce, _ := decodeFailure(409, nil, []byte(`{"error":"confirmation_pending","message_pt":"Aguardando aprovação no app lumi.","results":[]}`))
	if ce.Code != "confirmation_pending" || exitFor(ce.Code) != 9 {
		t.Fatalf("pending → %+v", ce)
	}
	// an unknown/revoked lpk_ says how to get a new one
	s := &opSession{server: "http://x", token: testLPK, bearer: true}
	ce, _ = s.failure(401, nil, []byte(`{"error":"token_expired"}`))
	if ce.Code != "auth" || !strings.Contains(ce.MessagePT, "lumi ai token create") {
		t.Fatalf("401 → %+v", ce)
	}
}

// ---- lumi ai (session side) ------------------------------------------------------------

// fakeAI serves the session routes of the AI layer for X-Lumi-Token "tok".
type fakeAI struct {
	mu       sync.Mutex
	reqs     []string // "METHOD path body"
	bodies   []map[string]any
	tokens   []map[string]any
	status   string
	policy   any
	consents []map[string]any
}

func (f *fakeAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
	f.bodies = append(f.bodies, body)
	if r.Header.Get("X-Lumi-Token") != "tok" || r.Header.Get("Authorization") != "" {
		writeJSON(w, 401, nil, map[string]any{"error": "unauthorized"})
		return
	}
	p := r.URL.Path
	switch {
	case r.Method == "POST" && p == "/api/agent-tokens":
		v := map[string]any{"id": "7f1c2d3e-0000-4000-8000-000000000001", "prefix": "lpk_AbCdEfGh", "name": body["name"], "runtime": body["runtime"],
			"provider": "anthropic", "books": body["books"], "scope": body["scope"], "origin": "ai:" + body["runtime"].(string),
			"created_at": time.Now(), "expires_at": time.Now().Add(90 * 24 * time.Hour), "active": true}
		f.tokens = append(f.tokens, v)
		writeJSON(w, 201, nil, map[string]any{"token": "lpk_AbCdEfGhsecretsecretsecretsecretsecret123", "agent_token": v})
	case r.Method == "GET" && p == "/api/agent-tokens":
		writeJSON(w, 200, nil, map[string]any{"agent_tokens": f.tokens})
	case r.Method == "DELETE" && strings.HasPrefix(p, "/api/agent-tokens/"):
		w.WriteHeader(204)
	case r.Method == "GET" && p == "/api/ai/confirmations":
		writeJSON(w, 200, nil, map[string]any{"confirmations": []any{map[string]any{"id": "lcf_01X", "vault_id": opVault, "status": "pending",
			"reasons": []any{"destructive"}, "summary": map[string]any{"ops": []any{"task.delete"}, "notes": []any{"inbox.md"}}, "expires_at": time.Now().Add(time.Minute)}}})
	case r.Method == "GET" && p == "/api/ai/confirmations/lcf_01X":
		writeJSON(w, 200, nil, map[string]any{"id": "lcf_01X", "vault_id": opVault, "token_id": "7f1c2d3e-0000-4000-8000-000000000001", "status": f.status,
			"reasons": []any{"destructive"}, "summary": map[string]any{"ops": []any{"task.delete"}, "notes": []any{"inbox.md"}, "adds_remote_urls": true}, "expires_at": time.Now().Add(time.Minute)})
	case r.Method == "POST" && (p == "/api/ai/confirmations/lcf_01X/approve" || p == "/api/ai/confirmations/lcf_01X/deny"):
		f.status = "approved"
		if strings.HasSuffix(p, "/deny") {
			f.status = "denied"
		}
		writeJSON(w, 200, nil, map[string]any{"id": "lcf_01X", "status": f.status})
	case p == "/api/vaults/"+opVault+"/ai-policy":
		if r.Method == "PUT" {
			f.policy = body["policy"]
		}
		writeJSON(w, 200, nil, map[string]any{"policy": f.policy, "effective": "allowed", "shared": true, "set_by_username": "ana"})
	case r.Method == "PUT" && p == "/api/ai/consents":
		row := map[string]any{"id": "c0000000-0000-4000-8000-000000000001", "provider": body["provider"], "vault_id": body["vault_id"], "scope": body["scope"]}
		f.consents = append(f.consents, row)
		writeJSON(w, 200, nil, row)
	case r.Method == "GET" && p == "/api/ai/consents":
		writeJSON(w, 200, nil, map[string]any{"ai_consents": f.consents})
	case r.Method == "GET" && p == "/api/ai/consents/export":
		writeJSON(w, 200, nil, map[string]any{"ai_consents": f.consents, "agent_tokens": f.tokens})
	case r.Method == "DELETE" && p == "/api/ai/consents":
		n := len(f.consents)
		f.consents = nil
		writeJSON(w, 200, nil, map[string]any{"erased": n})
	case r.Method == "DELETE" && strings.HasPrefix(p, "/api/ai/consents/"):
		w.WriteHeader(204)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeAI) last(prefix string) (string, map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.reqs) - 1; i >= 0; i-- {
		if strings.HasPrefix(f.reqs[i], prefix) {
			return f.reqs[i], f.bodies[i]
		}
	}
	return "", nil
}

func (f *fakeAI) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.reqs {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func runAI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runAICmd(args, &out, &errb)
	return code, out.String(), errb.String()
}

// noTTY makes the process look non-interactive (go test's default, but
// explicit); withTTY fakes a controlling terminal that types answer.
func noTTY(t *testing.T) {
	o1, o2, o3 := aiStdinIsTTY, aiOpenTTY, aiInteractiveIn
	aiStdinIsTTY = func() bool { return false }
	aiInteractiveIn = func() bool { return false }
	aiOpenTTY = func() (*ttyHandle, error) { return nil, errors.New("no tty") }
	t.Cleanup(func() { aiStdinIsTTY, aiOpenTTY, aiInteractiveIn = o1, o2, o3 })
}

func withTTY(t *testing.T, answer string) *bytes.Buffer {
	var screen bytes.Buffer
	aiStdinIsTTY = func() bool { return true }
	aiOpenTTY = func() (*ttyHandle, error) {
		return &ttyHandle{in: strings.NewReader(answer), out: &screen, closer: func() {}}, nil
	}
	return &screen
}

func TestAITokenCreateSaveConsentAndMCPUsesIt(t *testing.T) {
	f := &fakeAI{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	noTTY(t)
	code, out, errOut := runAI("token", "create", "--name", "Claude Code", "--book", "Work", "--scope", "destructive", "--ttl", "30d", "--save", "--consent", "always")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.TrimSpace(out) != "lpk_AbCdEfGhsecretsecretsecretsecretsecret123" {
		t.Fatalf("stdout must be the token alone: %q", out)
	}
	if strings.Contains(errOut, "secretsecret") {
		t.Fatalf("token on stderr: %q", errOut)
	}
	_, body := f.last("POST /api/agent-tokens")
	want := map[string]any{"name": "Claude Code", "runtime": "mcp", "books": []any{opVault}, "scope": []any{"destructive"}, "expires_in_days": float64(30)}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("mint body %v", body)
	}
	_, cb := f.last("PUT /api/ai/consents")
	if cb["provider"] != "anthropic" || cb["vault_id"] != opVault || cb["scope"] != "always" {
		t.Fatalf("consent body %v", cb)
	}
	p, _ := agentTokensFile()
	st, err := os.Stat(p)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("agent-tokens.yaml %v %v", err, st)
	}
	m, err := newLumiMCP(&mcpConfig{}, io.Discard)
	if err != nil || m.auth.agentToken(srv.URL) != "lpk_AbCdEfGhsecretsecretsecretsecretsecret123" {
		t.Fatalf("lumi mcp did not pick the saved token: %v", err)
	}
	account.SetSessionTokensDenied(false)

	// --json: one envelope with the token; non-interactive without --save
	// does not write the file
	code, out, _ = runAI("token", "create", "--name", "x", "--all-books", "--no-save", "--json", "--consent", "skip")
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &env) != nil || !env.OK || !strings.HasPrefix(env.Data.Token, "lpk_") {
		t.Fatalf("json mint %d %q", code, out)
	}
	if _, b := f.last("POST /api/agent-tokens"); b["books"] != "*" || !reflect.DeepEqual(b["scope"], []any{"write"}) {
		t.Fatalf("all-books default scope body %v", b)
	}

	// usage errors before the network
	n := f.count("POST")
	for _, args := range [][]string{
		{"token", "create", "--book", "Work"},
		{"token", "create", "--name", "x"},
		{"token", "create", "--name", "x", "--book", "Work", "--scope", "admin"},
		{"token", "create", "--name", "x", "--book", "Work", "--ttl", "400d"},
		{"token", "create", "--name", "x", "--book", "Notas"},
		{"token", "create", "--name", "x", "--book", "Work", "--token", "lpk_x"},
	} {
		if code, _, _ := runAI(args...); code != 2 {
			t.Fatalf("%v exit %d", args, code)
		}
	}
	if f.count("POST") != n {
		t.Fatal("a usage error reached the server")
	}

	// list and revoke (by display prefix) forget the saved token
	code, out, _ = runAI("token", "list")
	if code != 0 || !strings.Contains(out, "lpk_AbCdEfGh") || !strings.Contains(out, "ai:mcp") {
		t.Fatalf("list %d %q", code, out)
	}
	f.tokens = f.tokens[:1]
	code, out, errOut = runAI("token", "revoke", "lpk_AbCdEfGh")
	if code != 0 || !strings.Contains(out, "agent-tokens.yaml") {
		t.Fatalf("revoke %d %q %q", code, out, errOut)
	}
	if r, _ := f.last("DELETE /api/agent-tokens/"); r != "DELETE /api/agent-tokens/7f1c2d3e-0000-4000-8000-000000000001" {
		t.Fatalf("revoke request %q", r)
	}
	if data, _ := os.ReadFile(p); strings.Contains(string(data), "secretsecret") {
		t.Fatalf("revoked token still saved: %s", data)
	}
}

func TestAIApproveNeedsARealTerminal(t *testing.T) {
	f := &fakeAI{status: "pending"}
	srv := httptest.NewServer(f)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	noTTY(t)
	// no terminal: refused before any request
	code, _, errOut := runAI("approve", "lcf_01X")
	if code != 8 || !strings.Contains(errOut, "terminal") || len(f.reqs) != 0 {
		t.Fatalf("approve without a tty: %d %q (%d requests)", code, errOut, len(f.reqs))
	}
	// stdin is a terminal but /dev/tty cannot be opened: refused too
	aiStdinIsTTY = func() bool { return true }
	if code, _, _ := runAI("deny", "lcf_01X"); code != 8 || len(f.reqs) != 0 {
		t.Fatalf("deny without /dev/tty: %d", code)
	}
	// a terminal, but the person does not type sim: nothing decided
	screen := withTTY(t, "s\n")
	if code, _, _ := runAI("approve", "lcf_01X"); code == 0 || f.count("POST") != 0 {
		t.Fatalf("approve without sim: %d", code)
	}
	for _, w := range []string{"task.delete", "inbox.md", "apaga conteúdo", "link externo", "Digite sim para aprovar"} {
		if !strings.Contains(screen.String(), w) {
			t.Fatalf("summary lacks %q:\n%s", w, screen.String())
		}
	}
	// sim approves, with the TUI session
	withTTY(t, "sim\n")
	code, out, errOut := runAI("approve", "lcf_01X")
	if code != 0 || !strings.Contains(out, "aprovado") {
		t.Fatalf("approve %d %q %q", code, out, errOut)
	}
	if r, _ := f.last("POST"); r != "POST /api/ai/confirmations/lcf_01X/approve" {
		t.Fatalf("approve request %q", r)
	}
	// no longer pending
	withTTY(t, "sim\n")
	if code, _, _ := runAI("deny", "lcf_01X"); code == 0 {
		t.Fatal("deny of a decided confirmation succeeded")
	}
	f.status = "pending"
	withTTY(t, "SIM\n")
	if code, out, _ := runAI("deny", "lcf_01X"); code != 0 || !strings.Contains(out, "recusado") {
		t.Fatalf("deny %d %q", code, out)
	}
	// pending lists it
	code, out, _ = runAI("pending")
	if code != 0 || !strings.Contains(out, "lcf_01X") || !strings.Contains(out, "Work") || !strings.Contains(out, "lumi ai approve") {
		t.Fatalf("pending %d %q", code, out)
	}
}

func TestAIPolicyAndConsent(t *testing.T) {
	f := &fakeAI{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	noTTY(t)
	code, out, _ := runAI("policy", "Work", "on")
	if _, b := f.last("PUT /api/vaults/"); code != 0 || b["policy"] != "allowed" {
		t.Fatalf("policy on %d %v", code, b)
	}
	if !strings.Contains(out, "A IA está ativada neste livro por ana") {
		t.Fatalf("banner %q", out)
	}
	code, _, _ = runAI("policy", "Work", "default")
	if _, b := f.last("PUT /api/vaults/"); code != 0 || b["policy"] != nil {
		t.Fatalf("policy default %d %v", code, b)
	}
	if v, ok := f.bodies[len(f.bodies)-1]["policy"]; !ok || v != nil {
		t.Fatal("default must send policy: null")
	}
	if code, _, _ := runAI("policy", "Work", "talvez"); code != 2 {
		t.Fatal("bad policy accepted")
	}
	if code, _, _ := runAI("policy", "Notas"); code != 2 {
		t.Fatal("policy of a local book")
	}
	if code, _, _ := runAI("consent", "set", "--all-books", "once"); code != 0 {
		t.Fatal("consent set")
	}
	if _, b := f.last("PUT /api/ai/consents"); b["vault_id"] != nil || b["scope"] != "once" || b["provider"] != "anthropic" {
		t.Fatalf("consent body %v", b)
	}
	code, out, _ = runAI("consent", "list")
	if code != 0 || !strings.Contains(out, "todos os meus livros") {
		t.Fatalf("consent list %q", out)
	}
	dir := t.TempDir()
	if code, _, _ := runAI("consent", "export", "--out", dir+"/ai.json"); code != 0 {
		t.Fatal("export")
	}
	if data, err := os.ReadFile(dir + "/ai.json"); err != nil || !strings.Contains(string(data), "ai_consents") {
		t.Fatalf("export file %v %s", err, data)
	}
	if code, _, _ := runAI("consent", "erase", "--all"); code != 2 {
		t.Fatal("erase --all without --yes off a terminal")
	}
	if code, out, _ := runAI("consent", "erase", "--all", "--yes"); code != 0 || !strings.Contains(out, "1 consentimento") {
		t.Fatalf("erase %q", out)
	}
	if code, _, _ := runAI("consent", "erase", "c0000000-0000-4000-8000-000000000001"); code != 0 {
		t.Fatal("erase one")
	}
}
