package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
)

const (
	opVault = "33333333-3333-4333-8333-333333333333"
	opBoard = "## A fazer\n\n- [ ] escrever\n- [ ] revisar\n\n## Feito\n\n**Complete**\n"
)

// fakeExec emulates the SPEC-OPS §10 executor: token check, idempotency
// (replay on same key + same body, 422 on a different body), planning
// with go/ops in external mode, 200 / 207 / whole-request errors, and the
// changeset revert and change feed endpoints.
type fakeExec struct {
	mu       sync.Mutex
	notes    map[string]string
	idem     map[string]idemEntry
	applied  int
	requests []map[string]any
	// dropFirst closes the connection after applying the first request
	// (a lost response), so the client retries with the same key.
	dropFirst bool
	// fail returns these statuses (with an empty body) before handling.
	fail []int
	// override answers a request instead of planning it.
	override func(req map[string]any) (int, http.Header, any)
	reverted []string
	// settings answers GET /api/vaults/:vault/settings (nil: 404).
	settings any
}

type idemEntry struct {
	sha    string
	status int
	body   []byte
}

func newFakeExec() *fakeExec {
	return &fakeExec{notes: map[string]string{"quadro.md": opBoard, "inbox.md": "# Inbox\n\n- [ ] pão\n"}, idem: map[string]idemEntry{}}
}

func writeJSON(w http.ResponseWriter, status int, h http.Header, v any) []byte {
	b, _ := json.Marshal(v)
	for k, vs := range h {
		for _, x := range vs {
			w.Header().Add(k, x)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
	return b
}

func (f *fakeExec) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Lumi-Token") != "tok" {
		writeJSON(w, 401, nil, map[string]any{"error": "unauthorized"})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.fail) > 0 {
		st := f.fail[0]
		f.fail = f.fail[1:]
		w.WriteHeader(st)
		return
	}
	switch {
	case r.Method == "POST" && r.URL.Path == "/api/vaults/"+opVault+"/ops":
		f.serveOps(w, r)
	case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/changesets/") && strings.HasSuffix(r.URL.Path, "/revert"):
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/changesets/"), "/revert")
		f.reverted = append(f.reverted, id)
		writeJSON(w, 200, nil, map[string]any{"changeset_id": "cs_revert", "results": []any{map[string]any{"ok": true, "note": "quadro.md"}}})
	case r.Method == "GET" && r.URL.Path == "/api/vaults/"+opVault+"/settings" && f.settings != nil:
		writeJSON(w, 200, nil, f.settings)
	case r.Method == "GET" && r.URL.Path == "/api/vaults/"+opVault+"/changes":
		if r.URL.Query().Get("after") == "1" {
			writeJSON(w, 410, nil, map[string]any{"error": "resync_required", "head": 9})
			return
		}
		writeJSON(w, 200, nil, map[string]any{"notes": []any{map[string]any{"id": "n1", "path": "quadro.md", "change_seq": 7}}, "deleted": []any{}, "head": 7, "more": false})
	default:
		http.NotFound(w, r)
	}
}

var opStatus = map[string]int{
	"invalid_args": 422, "immutable_key": 422, "wrong_kind": 422, "unknown_op": 422, "idempotency_mismatch": 422,
	"stale_address": 409, "ambiguous": 409, "conflict": 409, "unparseable": 409, "lineage_changed": 409,
	"sealed_client_only": 409, "needs_confirmation": 409, "not_found": 404, "forbidden": 403,
	"mirror_read_only": 403, "rate_limited": 429,
}

func (f *fakeExec) serveOps(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req map[string]any
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSON(w, 422, nil, map[string]any{"error": "invalid_args", "message_pt": "corpo inválido", "results": []any{}})
		return
	}
	f.requests = append(f.requests, req)
	key, _ := req["idempotency_key"].(string)
	sum := sha256.Sum256(raw)
	sha := hex.EncodeToString(sum[:])
	if e, ok := f.idem[key]; ok {
		if e.sha != sha {
			writeJSON(w, 422, nil, map[string]any{"error": "idempotency_mismatch", "message_pt": "outra requisição", "results": []any{}})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(e.status)
		_, _ = w.Write(e.body)
		return
	}
	if f.override != nil {
		// status 0: plan the request normally
		if st, h, body := f.override(req); st != 0 {
			writeJSON(w, st, h, body)
			return
		}
	}
	dry, _ := req["dry_run"].(bool)
	var results []any
	okN, failN := 0, 0
	status := 200
	for i, x := range req["ops"].([]any) {
		o := x.(map[string]any)
		name, _ := o["op"].(string)
		note, _ := o["note"].(string)
		text, exists := f.notes[note]
		if !exists {
			results = append(results, map[string]any{"ok": false, "note": note, "error": map[string]any{"code": "not_found", "message_pt": "nota não encontrada"}})
			failN++
			status = 404
			continue
		}
		args, _ := json.Marshal(o["args"])
		kind := "markdown"
		if strings.HasPrefix(text, "## ") {
			kind = "board"
		}
		out, oerr := ops.Run(name, text, args, ops.Ctx{Kind: kind, Today: "2026-12-01", Seed: key + "#" + string(rune('0'+i))})
		if oerr != nil {
			results = append(results, map[string]any{"ok": false, "note": note, "error": map[string]any{"code": oerr.Code, "message_pt": "falhou", "details": oerr.Details}})
			failN++
			status = opStatus[oerr.Code]
			continue
		}
		res := map[string]any{"ok": true, "note": note, "result": out.Result, "crdt_epoch": "e1"}
		if dry {
			res["edits"], res["inverse"] = out.Edits, out.Inverse
		} else if len(out.Edits) > 0 {
			next, _ := ops.ApplyWire(text, out.Edits)
			f.notes[note] = next
			f.applied++
		}
		results = append(results, res)
		okN++
	}
	switch {
	case failN == 0:
		status = 200
	case okN > 0:
		status = 207
	}
	body := map[string]any{"results": results}
	if okN > 0 && !dry {
		body["changeset_id"] = "cs_" + key
	}
	b, _ := json.Marshal(body)
	f.idem[key] = idemEntry{sha: sha, status: status, body: b}
	if f.dropFirst {
		f.dropFirst = false
		if hj, ok := w.(http.Hijacker); ok {
			conn, _, err := hj.Hijack()
			if err == nil {
				conn.Close()
				return
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// seedOpEnv makes a temp HOME with a bound book on srv (no local folder)
// and a local book with a board, an inbox and a canvas.
func seedOpEnv(t *testing.T, serverURL string) (local string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	oldDelay, oldToday := opRetryDelay, opToday
	opRetryDelay = func(int) time.Duration { return 0 }
	opToday = func() string { return "2026-12-01" }
	// lumi mcp turns tokens.yaml off for the whole process; each test
	// starts (and ends) with it on.
	account.SetSessionTokensDenied(false)
	t.Cleanup(func() { opRetryDelay, opToday = oldDelay, oldToday; account.SetSessionTokensDenied(false) })

	local = filepath.Join(home, "notas")
	os.MkdirAll(local, 0o755)
	os.WriteFile(filepath.Join(local, "quadro.md"), []byte("---\nkanban-plugin: board\n---\n\n"+opBoard), 0o644)
	os.WriteFile(filepath.Join(local, "inbox.md"), []byte("---\nid: inbox\n---\n# Inbox\n\n- [ ] pão\n"), 0o600)
	st, err := books.Open()
	if err != nil {
		t.Fatal(err)
	}
	st.Registry.Add(books.Book{ID: "11111111-1111-4111-8111-111111111111", Name: "Notas", Kind: books.KindLocal, Path: local})
	if serverURL != "" {
		st.Registry.Add(books.Book{ID: "22222222-2222-4222-8222-222222222222", Name: "Work", Kind: books.KindBound,
			ServerURL: serverURL, Account: "ana", VaultID: opVault})
		file, _ := account.Load()
		if file == nil {
			file = &account.File{}
		}
		file.Upsert(account.Account{Server: serverURL, Username: "ana", Token: "tok", AddedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})
		if err := file.Save(); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	return local
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *cliErr         `json:"error"`
}

// runCLI runs a lumi argv the way main dispatches it.
func runCLI(t *testing.T, argv ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	var code int
	switch argv[0] {
	case "op":
		code = runOpCmd(argv[1:], &out, &errb)
	case "undo":
		code = runUndoCmd(argv[1:], &out, &errb)
	case "changes":
		code = runChangesCmd(argv[1:], &out, &errb)
	default:
		if !isSugarVerb(argv) {
			t.Fatalf("%v is not a verb", argv)
		}
		code = runSugarCmd(argv, &out, &errb)
	}
	return code, out.String(), errb.String()
}

func mustEnvelope(t *testing.T, stdout string) envelope {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stdout))
	var env envelope
	if err := dec.Decode(&env); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("stdout has more than one JSON document:\n%s", stdout)
	}
	return env
}

// ---- remote -----------------------------------------------------------------

func TestOpRemoteCardMove(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	b := ops.ParseKanban(opBoard)
	addr := `{"lane":"A fazer","h":"` + ops.CardHash(b, b.Lanes[0].Cards[0]) + `","i":0}`

	code, out, errOut := runCLI(t, "card", "move", "Work/quadro", "--card", addr, "--to-lane", "Feito", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	env := mustEnvelope(t, out)
	var data opResponse
	json.Unmarshal(env.Data, &data)
	if !env.OK || !strings.HasPrefix(data.ChangesetID, "cs_") || len(data.Results) != 1 || !data.Results[0].OK {
		t.Fatalf("envelope %s", out)
	}
	if want := "## A fazer\n\n- [ ] revisar\n\n## Feito\n\n**Complete**\n- [x] escrever\n"; fx.notes["quadro.md"] != want {
		t.Fatalf("server note %q", fx.notes["quadro.md"])
	}
	req := fx.requests[0]
	key, _ := req["idempotency_key"].(string)
	if len(key) != 26 || req["dry_run"] != false {
		t.Fatalf("request %v", req)
	}
	op := req["ops"].([]any)[0].(map[string]any)
	if op["op"] != "card.move" || op["note"] != "quadro.md" || op["args"].(map[string]any)["to_lane"] != "Feito" {
		t.Fatalf("op %v", op)
	}
	// a second call mints a new key
	runCLI(t, "board", "Work/quadro", "--json")
	if k2 := fx.requests[1]["idempotency_key"]; k2 == key {
		t.Fatal("idempotency key reused across calls")
	}
	// undo needs no --book: the CLI remembers which server made cs_…
	code, out, _ = runCLI(t, "undo", data.ChangesetID, "--json")
	if code != 0 || len(fx.reverted) != 1 || fx.reverted[0] != data.ChangesetID {
		t.Fatalf("undo %d %s %v", code, out, fx.reverted)
	}
}

func TestOpRemoteLostResponseIsReplayed(t *testing.T) {
	fx := newFakeExec()
	fx.dropFirst = true
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, errOut := runCLI(t, "append", "Work/inbox", "comprar", "leite", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s %s", code, out, errOut)
	}
	// two requests with the same key and body: applied once, then replayed
	if fx.applied != 1 || len(fx.requests) != 2 || fx.requests[0]["idempotency_key"] != fx.requests[1]["idempotency_key"] {
		t.Fatalf("applied %d times over %d requests", fx.applied, len(fx.requests))
	}
	if !strings.HasSuffix(fx.notes["inbox.md"], "- [ ] pão\n\ncomprar leite\n") {
		t.Fatalf("%q", fx.notes["inbox.md"])
	}
}

func TestOpRemoteRetriesUnavailable(t *testing.T) {
	fx := newFakeExec()
	fx.fail = []int{503, 502}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	if code, out, e := runCLI(t, "read", "Work/inbox", "--json"); code != 0 {
		t.Fatalf("exit %d %s %s", code, out, e)
	}
	fx.fail = []int{503, 503, 503}
	if code, _, _ := runCLI(t, "read", "Work/inbox", "--json"); code != 1 {
		t.Fatalf("three 503s: exit %d", code)
	}
}

func TestOpRemoteStaleAddress(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, errOut := runCLI(t, "card", "move", "Work/quadro", "--card", `{"lane":"A fazer","h":"00000000","i":0}`, "--to-lane", "Feito", "--json")
	if code != 5 {
		t.Fatalf("exit %d %s", code, out)
	}
	env := mustEnvelope(t, out)
	if env.OK || env.Error == nil || env.Error.Code != "stale_address" || env.Error.Details["fresh"] == nil {
		t.Fatalf("%s", out)
	}
	if !strings.Contains(errOut, "stale_address") {
		t.Fatalf("stderr %q", errOut)
	}
}

// search is a book-wide server op: no note in the request, grep-style
// human output.
func TestOpRemoteSearch(t *testing.T) {
	fx := newFakeExec()
	fx.override = func(req map[string]any) (int, http.Header, any) {
		return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": "search", "result": map[string]any{
			"hits": []any{map[string]any{"note": "n1", "path": "inbox.md", "line": 3, "text": "- [ ] pão"}}, "truncated": true}}}}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, e := runCLI(t, "search", "pão", "--book", "Work")
	if code != 0 || out != "inbox.md:3  - [ ] pão\n… mais resultados (use --limit)\n" {
		t.Fatalf("exit %d %q %s", code, out, e)
	}
	sent := fx.requests[0]["ops"].([]any)[0].(map[string]any)
	if _, has := sent["note"]; has || sent["op"] != "search" || sent["args"].(map[string]any)["query"] != "pão" {
		t.Fatalf("request %v", sent)
	}
}

func TestOpRemotePartialSuccess(t *testing.T) {
	fx := newFakeExec()
	fx.override = func(req map[string]any) (int, http.Header, any) {
		return 207, nil, map[string]any{"changeset_id": "cs_p", "results": []any{
			map[string]any{"ok": true, "note": "a"},
			map[string]any{"ok": false, "note": "b", "error": map[string]any{"code": "lineage_changed", "message_pt": "época"}},
		}}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, _ := runCLI(t, "op", "sprint.plan", "--book", "Work", "--args", `{"sprint":"proj/sprints/s","backlog":"./proj/backlog.md","cards":[{"h":"00000000"}]}`, "--json")
	if code != 6 {
		t.Fatalf("207 exit %d %s", code, out)
	}
	env := mustEnvelope(t, out)
	var data opResponse
	json.Unmarshal(env.Data, &data)
	if env.OK || len(data.Results) != 2 || env.Error.Code != "lineage_changed" || data.ChangesetID != "cs_p" {
		t.Fatalf("%s", out)
	}
	sent := fx.requests[0]["ops"].([]any)[0].(map[string]any)
	if _, has := sent["note"]; has {
		t.Fatal("a multi-note op must not name a note")
	}
	// the executor looks multi-note args up by full book path
	if a := sent["args"].(map[string]any); a["sprint"] != "proj/sprints/s.md" || a["backlog"] != "proj/backlog.md" {
		t.Fatalf("multi-note paths not resolved: %v", a)
	}
	if code, _, _ := runCLI(t, "op", "sprint.plan", "--book", "Work", "--args", `{"sprint":"../fora","cards":[{"h":"00000000"}]}`); code != 2 {
		t.Fatalf("a path outside the book: exit %d", code)
	}
}

func TestOpRemoteErrorExitCodes(t *testing.T) {
	cases := []struct {
		code string
		exit int
	}{
		{"invalid_args", 2}, {"immutable_key", 2}, {"wrong_kind", 2}, {"unknown_op", 2}, {"idempotency_mismatch", 2},
		{"not_found", 4}, {"stale_address", 5}, {"ambiguous", 5}, {"conflict", 5}, {"unparseable", 5},
		{"lineage_changed", 6}, {"forbidden", 8}, {"mirror_read_only", 8}, {"sealed_client_only", 8},
		{"needs_confirmation", 9}, {"rate_limited", 10},
	}
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	for _, c := range cases {
		c := c
		fx.override = func(map[string]any) (int, http.Header, any) {
			h := http.Header{}
			if c.code == "rate_limited" {
				h.Set("Retry-After", "7")
			}
			return opStatus[c.code], h, map[string]any{"error": c.code, "message_pt": "x", "details": map[string]any{"confirm_token": "ct_1"}, "results": []any{}}
		}
		code, out, _ := runCLI(t, "read", "Work/inbox", "--json")
		env := mustEnvelope(t, out)
		if code != c.exit || env.Error == nil || env.Error.Code != c.code {
			t.Errorf("%s: exit %d (want %d) %s", c.code, code, c.exit, out)
		}
		if c.code == "rate_limited" && env.Error.Details["retry_after"] != float64(7) {
			t.Errorf("retry_after %v", env.Error.Details)
		}
		// the flat envelope's message_pt and details survive
		if env.Error.MessagePT != "x" || env.Error.Details["confirm_token"] != "ct_1" {
			t.Errorf("%s: flat envelope lost message/details: %s", c.code, out)
		}
	}
	// the §13.2-shaped nested object is still read
	fx.override = func(map[string]any) (int, http.Header, any) {
		return 409, nil, map[string]any{"error": map[string]any{"code": "stale_address", "message_pt": "mudou"}}
	}
	if code, out, _ := runCLI(t, "read", "Work/inbox", "--json"); code != 5 || mustEnvelope(t, out).Error.MessagePT != "mudou" {
		t.Errorf("nested error: exit %d %s", code, out)
	}
	// the route guard in front of the executor: 403 capability_missing
	// is forbidden (exit 8), its own code kept in details
	fx.override = func(map[string]any) (int, http.Header, any) {
		return 403, nil, map[string]any{"error": "capability_missing", "capability": "note.read"}
	}
	if code, out, _ := runCLI(t, "read", "Work/inbox", "--json"); code != 8 {
		t.Errorf("capability_missing: exit %d %s", code, out)
	} else if e := mustEnvelope(t, out).Error; e.Code != "forbidden" || e.Details["server_code"] != "capability_missing" || e.Details["capability"] != "note.read" {
		t.Errorf("capability_missing: %s", out)
	}
	// classic {"error":"code"} bodies and bare statuses map too
	fx.override = func(map[string]any) (int, http.Header, any) {
		return 403, nil, map[string]any{"error": "forbidden", "detail": "no"}
	}
	if code, _, _ := runCLI(t, "read", "Work/inbox", "--json"); code != 8 {
		t.Errorf("classic forbidden: exit %d", code)
	}
	fx.override = func(map[string]any) (int, http.Header, any) { return 404, nil, nil }
	if code, _, _ := runCLI(t, "read", "Work/inbox"); code != 4 {
		t.Errorf("bare 404: exit %d", code)
	}
	fx.override = func(map[string]any) (int, http.Header, any) { return 401, nil, nil }
	if code, out, _ := runCLI(t, "read", "Work/inbox", "--json"); code != 3 || mustEnvelope(t, out).Error.Code != "auth" {
		t.Errorf("401: exit %d %s", code, out)
	}
}

func TestOpRemoteConfirmToken(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	b := ops.ParseKanban(opBoard)
	addr := `{"h":"` + ops.CardHash(b, b.Lanes[0].Cards[0]) + `"}`
	if code, out, e := runCLI(t, "card", "delete", "Work/quadro", "--card", addr, "--confirm", "ct_9"); code != 0 {
		t.Fatalf("exit %d %s %s", code, out, e)
	}
	if fx.requests[0]["confirm_token"] != "ct_9" {
		t.Fatalf("%v", fx.requests[0])
	}
}

func TestOpRemoteOfflineAndAuth(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	seedOpEnv(t, srv.URL)
	srv.Close()
	code, out, _ := runCLI(t, "read", "Work/inbox", "--json")
	if code != 7 || mustEnvelope(t, out).Error.Code != "offline" {
		t.Fatalf("offline: exit %d %s", code, out)
	}
	// no session for the bound book's server: auth, before any request
	f, _ := account.Load()
	f.Remove(srv.URL, "ana")
	f.Save()
	if code, out, _ := runCLI(t, "read", "Work/inbox", "--json"); code != 3 {
		t.Fatalf("no session: exit %d %s", code, out)
	}
}

func TestOpValidationBeforeNetwork(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	for _, argv := range [][]string{
		{"card", "move", "Work/quadro", "--card", `{"h":"nothex"}`},
		{"card", "move", "Work/quadro"},
		{"card", "move", "Work/quadro", "--card", `{"h":"00000000"}`, "--bogus", "1"},
		{"op", "card.move", "Work/quadro", "--args", "{not json"},
		{"op", "no.such.op", "Work/quadro"},
		{"card", "move", "--card", `{"h":"00000000"}`},
	} {
		code, out, _ := runCLI(t, append(argv, "--json")...)
		if code != 2 {
			t.Errorf("%v: exit %d %s", argv, code, out)
		}
		mustEnvelope(t, out)
	}
	if len(fx.requests) != 0 {
		t.Fatalf("%d requests reached the server", len(fx.requests))
	}
}

func TestOpRemoteChanges(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, _ := runCLI(t, "changes", "Work", "--json")
	env := mustEnvelope(t, out)
	if code != 0 || !strings.Contains(string(env.Data), `"head":7`) {
		t.Fatalf("exit %d %s", code, out)
	}
	code, out, _ = runCLI(t, "changes", "Work", "--after", "1", "--json")
	env = mustEnvelope(t, out)
	if code != 5 || env.Error.Code != "resync_required" || env.Error.Details["head"] != float64(9) {
		t.Fatalf("410: exit %d %s", code, out)
	}
}

// ---- local ------------------------------------------------------------------

func TestOpLocalBoardMoveAndUndo(t *testing.T) {
	local := seedOpEnv(t, "")
	path := filepath.Join(local, "quadro.md")
	before, _ := os.ReadFile(path)

	code, out, errOut := runCLI(t, "board", "Notas/quadro")
	if code != 0 || !strings.Contains(out, "## A fazer (2)") || !strings.Contains(out, `"lane":"A fazer"`) {
		t.Fatalf("board: %d %s %s", code, out, errOut)
	}
	b := ops.ParseKanban(string(before))
	addr := `{"lane":"A fazer","h":"` + ops.CardHash(b, b.Lanes[0].Cards[0]) + `","i":0}`

	// dry run writes nothing and returns the edits
	code, out, _ = runCLI(t, "card", "move", "--book", "Notas", "quadro", "--card", addr, "--to-lane", "Feito", "--dry-run", "--json")
	if after, _ := os.ReadFile(path); code != 0 || !bytes.Equal(after, before) || !strings.Contains(out, `"edits"`) {
		t.Fatalf("dry run: %d %s", code, out)
	}

	code, out, _ = runCLI(t, "card", "move", "--book", "Notas", "quadro", "--card", addr, "--to-lane", "Feito", "--json")
	env := mustEnvelope(t, out)
	var data opResponse
	json.Unmarshal(env.Data, &data)
	after, _ := os.ReadFile(path)
	if code != 0 || !strings.HasPrefix(data.ChangesetID, "lcs_") || !strings.HasSuffix(string(after), "**Complete**\n- [x] escrever\n") {
		t.Fatalf("move: %d %s\n%s", code, out, after)
	}
	// the stale address now fails with a fresh read
	code, out, _ = runCLI(t, "card", "move", "Notas/quadro", "--card", addr, "--to-lane", "Feito", "--json")
	if env := mustEnvelope(t, out); code != 5 || env.Error.Details["fresh"] == nil {
		t.Fatalf("stale: %d %s", code, out)
	}
	// changes lists the local changeset; undo restores the bytes
	if code, out, _ := runCLI(t, "changes", "Notas", "--json"); code != 0 || !strings.Contains(out, data.ChangesetID) {
		t.Fatalf("changes: %d %s", code, out)
	}
	if code, out, e := runCLI(t, "undo", data.ChangesetID); code != 0 {
		t.Fatalf("undo: %d %s %s", code, out, e)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, before) {
		t.Fatalf("undo left %q", got)
	}
	if code, _, _ := runCLI(t, "undo", data.ChangesetID); code != 4 {
		t.Fatalf("second undo: %d", code)
	}
}

func TestOpLocalUndoRefusesDrift(t *testing.T) {
	local := seedOpEnv(t, "")
	path := filepath.Join(local, "inbox.md")
	code, out, _ := runCLI(t, "append", "Notas/inbox", "linha nova", "--json")
	var data opResponse
	json.Unmarshal(mustEnvelope(t, out).Data, &data)
	if code != 0 || data.ChangesetID == "" {
		t.Fatalf("%d %s", code, out)
	}
	cur, _ := os.ReadFile(path)
	os.WriteFile(path, bytes.Replace(cur, []byte("linha nova"), []byte("linha editada"), 1), 0o600)
	if code, out, _ := runCLI(t, "undo", data.ChangesetID, "--json"); code != 5 {
		t.Fatalf("drift: %d %s", code, out)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
}

func TestOpLocalTasksAndMulti(t *testing.T) {
	local := seedOpEnv(t, "")
	code, out, _ := runCLI(t, "outline", "Notas/inbox", "--json")
	var data opResponse
	json.Unmarshal(mustEnvelope(t, out).Data, &data)
	tasks := data.Results[0].Result.(map[string]any)["tasks"].([]any)
	addr, _ := json.Marshal(tasks[0].(map[string]any)["addr"])
	if code, out, e := runCLI(t, "task", "toggle", "Notas/inbox", "--task", string(addr), "--checked"); code != 0 {
		t.Fatalf("toggle %d %s %s", code, out, e)
	}
	if got, _ := os.ReadFile(filepath.Join(local, "inbox.md")); !strings.Contains(string(got), "- [x] pão") {
		t.Fatalf("%s", got)
	}
	// wrong kind: card ops need a board
	if code, _, _ := runCLI(t, "card", "add", "Notas/inbox", "--lane", "A", "x"); code != 2 {
		t.Fatalf("wrong kind: %d", code)
	}
	// a multi-note create, then undo removes the file
	code, out, _ = runCLI(t, "note", "create", "ideias/nova", "--book", "Notas", "--text", "# Nova", "--json")
	json.Unmarshal(mustEnvelope(t, out).Data, &data)
	p := filepath.Join(local, "ideias", "nova.md")
	if got, err := os.ReadFile(p); code != 0 || err != nil || string(got) != "# Nova\n" {
		t.Fatalf("create %d %s %q", code, out, got)
	}
	if code, _, _ := runCLI(t, "note", "create", "ideias/nova", "--book", "Notas", "--json"); code != 5 {
		t.Fatalf("create twice: %d", code)
	}
	if code, _, _ := runCLI(t, "undo", data.ChangesetID); code != 0 {
		t.Fatal("undo create")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("undo kept the created note")
	}
	// missing note
	if code, _, _ := runCLI(t, "read", "Notas/nada", "--json"); code != 4 {
		t.Fatalf("missing: %d", code)
	}
	// local search
	code, out, _ = runCLI(t, "search", "pão", "--book", "Notas", "--json")
	if code != 0 || !strings.Contains(out, `"path":"inbox.md"`) {
		t.Fatalf("search %d %s", code, out)
	}
	// stdin for long text
	opStdin = strings.NewReader("linha 1\nlinha 2\n")
	defer func() { opStdin = os.Stdin }()
	if code, _, e := runCLI(t, "append", "Notas/inbox", "-"); code != 0 {
		t.Fatalf("stdin append %d %s", code, e)
	}
	if got, _ := os.ReadFile(filepath.Join(local, "inbox.md")); !strings.HasSuffix(string(got), "linha 1\nlinha 2\n") {
		t.Fatalf("%q", got)
	}
}

func TestOpListAndHelp(t *testing.T) {
	seedOpEnv(t, "")
	code, out, _ := runCLI(t, "op", "--list", "--json")
	env := mustEnvelope(t, out)
	if code != 0 || !strings.Contains(string(env.Data), `"card.move"`) || !strings.Contains(string(env.Data), `"cardAddr"`) {
		t.Fatalf("list %d", code)
	}
	var b bytes.Buffer
	if runHelpOp([]string{"card", "move"}, &b, &b) != 0 || !strings.Contains(b.String(), "--to-lane") {
		t.Fatalf("help: %s", b.String())
	}
	if isSugarVerb([]string{"open"}) || !isSugarVerb([]string{"card", "move"}) || isSugarVerb(nil) {
		t.Fatal("isSugarVerb")
	}
}

func TestNewULID(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		u := newULID()
		if len(u) != 26 || strings.Trim(u, crockford) != "" || u[0] > '7' || seen[u] {
			t.Fatalf("bad ulid %q", u)
		}
		seen[u] = true
	}
}

// lumi board settings set <book>/<note> show-checkboxes true|false: the
// sugar fills key and value; only the edited key of the settings block
// changes, and turning it off writes false explicitly.
func TestOpLocalBoardSettingsSet(t *testing.T) {
	local := seedOpEnv(t, "")
	path := filepath.Join(local, "quadro.md")
	before, _ := os.ReadFile(path)
	b := ops.ParseKanban(string(before))
	if ops.ShowCheckboxes(b) {
		t.Fatal("seed board already shows checkboxes")
	}
	code, out, errOut := runCLI(t, "board", "settings", "set", "Notas/quadro", "show-checkboxes", "true", "--json")
	after, _ := os.ReadFile(path)
	if code != 0 || !ops.ShowCheckboxes(ops.ParseKanban(string(after))) {
		t.Fatalf("on: %d %s %s\n%s", code, out, errOut, after)
	}
	code, _, errOut = runCLI(t, "board", "settings", "set", "Notas/quadro", "show-checkboxes", "false")
	after, _ = os.ReadFile(path)
	if code != 0 || ops.ShowCheckboxes(ops.ParseKanban(string(after))) || !strings.Contains(string(after), `"show-checkboxes":false`) {
		t.Fatalf("off: %d %s\n%s", code, errOut, after)
	}
	if code, _, _ := runCLI(t, "board", "settings", "set", "Notas/quadro", "lane-width", "300"); code != 2 {
		t.Fatalf("key outside the allow-list: exit %d", code)
	}
}
