package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

// mcpSession connects an in-process MCP client to a lumi MCP server over
// in-memory pipes. stderr holds the server's startup notes.
func mcpSession(t *testing.T, cfg *mcpConfig) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()
	var stderr bytes.Buffer
	m, err := newLumiMCP(cfg, &stderr)
	if err != nil {
		t.Fatalf("newLumiMCP: %v", err)
	}
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := m.server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Wait() })
	return cs, &stderr
}

// callTool calls a tool and decodes the §13.2 envelope from the
// structured content.
func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, envelope) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("%s: structured content %s: %v", name, b, err)
	}
	if res.IsError != !env.OK {
		t.Fatalf("%s: isError %v but ok %v", name, res.IsError, env.OK)
	}
	return res, env
}

func resultText(r *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range r.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func listTools(t *testing.T, cs *mcp.ClientSession) []*mcp.Tool {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res.Tools
}

func toolByName(tools []*mcp.Tool, name string) *mcp.Tool {
	for _, x := range tools {
		if x.Name == name {
			return x
		}
	}
	return nil
}

func TestMCPListToolsFromRegistry(t *testing.T) {
	seedOpEnv(t, "")
	cs, _ := mcpSession(t, &mcpConfig{})
	tools := listTools(t, cs)
	reg := opsreg.Load()
	if want := len(reg.Ops) + 3; len(tools) != want {
		t.Fatalf("%d tools, want %d (registry ops + lumi_books, lumi_changes, lumi_undo)", len(tools), want)
	}
	names := make([]string, len(tools))
	for i, x := range tools {
		names[i] = x.Name
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("tool list not sorted: %v", names)
	}
	for _, o := range reg.Ops {
		x := toolByName(tools, mcpToolName(&o))
		if x == nil {
			t.Fatalf("no tool for %s (%s)", o.Name, mcpToolName(&o))
		}
		a := x.Annotations
		if a == nil || a.ReadOnlyHint != o.Read {
			t.Fatalf("%s: readOnlyHint %+v", o.Name, a)
		}
		if !o.Read {
			if a.DestructiveHint == nil || *a.DestructiveHint != o.Destructive || a.IdempotentHint != o.Idempotent {
				t.Fatalf("%s: annotations %+v, registry destructive=%v idempotent=%v", o.Name, a, o.Destructive, o.Idempotent)
			}
		}
		if !strings.HasPrefix(x.Description, o.Summary) {
			t.Fatalf("%s: description %q", o.Name, x.Description)
		}
		schema, _ := json.Marshal(x.InputSchema)
		if bytes.Contains(schema, []byte(`"$ref"`)) {
			t.Fatalf("%s: $ref left in input schema: %s", o.Name, schema)
		}
		if bytes.Contains(schema, []byte("confirm")) {
			t.Fatalf("%s: an agent must not be able to send a confirm token: %s", o.Name, schema)
		}
		var s struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		json.Unmarshal(schema, &s)
		if _, ok := s.Properties["book"]; !ok {
			t.Fatalf("%s: no book selector", o.Name)
		}
		if o.Scope == "note" && (len(s.Required) == 0 || s.Required[0] != "note") {
			t.Fatalf("%s: note not required: %s", o.Name, schema)
		}
		for _, p := range reg.Properties(&o) {
			if _, ok := s.Properties[p.Name]; !ok {
				t.Fatalf("%s: arg %s missing from the input schema", o.Name, p.Name)
			}
		}
	}
	// spot checks: the alias names and the hints Claude Code's prompt uses
	if x := toolByName(tools, "lumi_board_move_card"); x == nil || *x.Annotations.DestructiveHint || !x.Annotations.IdempotentHint {
		t.Fatalf("card.move tool %+v", x)
	}
	if x := toolByName(tools, "lumi_board_delete_card"); x == nil || !*x.Annotations.DestructiveHint {
		t.Fatalf("card.delete tool %+v", x)
	}
	if x := toolByName(tools, "lumi_undo"); x == nil || !*x.Annotations.DestructiveHint {
		t.Fatalf("lumi_undo %+v", x)
	}
	for _, n := range []string{"lumi_books", "lumi_changes", "lumi_read_note", "lumi_search"} {
		if x := toolByName(tools, n); x == nil || !x.Annotations.ReadOnlyHint {
			t.Fatalf("%s not read-only: %+v", n, x)
		}
	}
	// the tool list is byte-stable (prompt caching)
	b1, _ := json.Marshal(tools)
	b2, _ := json.Marshal(listTools(t, cs))
	if !bytes.Equal(b1, b2) {
		t.Fatal("tool list not byte-stable")
	}
}

func TestMCPReadOnlyHidesWrites(t *testing.T) {
	local := seedOpEnv(t, "")
	cs, _ := mcpSession(t, &mcpConfig{readOnly: true})
	tools := listTools(t, cs)
	reads := 0
	for _, o := range opsreg.Load().Ops {
		if o.Read {
			reads++
		}
	}
	if len(tools) != reads+2 {
		t.Fatalf("%d tools in read-only mode, want %d", len(tools), reads+2)
	}
	for _, x := range tools {
		if !x.Annotations.ReadOnlyHint {
			t.Fatalf("write tool %s exposed in read-only mode", x.Name)
		}
	}
	before, _ := os.ReadFile(filepath.Join(local, "inbox.md"))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "lumi_insert", Arguments: map[string]any{"book": "Notas", "note": "inbox", "text": "x"}})
	if err == nil && !res.IsError {
		t.Fatal("a write tool ran in read-only mode")
	}
	if after, _ := os.ReadFile(filepath.Join(local, "inbox.md")); !bytes.Equal(before, after) {
		t.Fatal("note changed in read-only mode")
	}
	pr, err := cs.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pr.Prompts {
		if p.Name != "summarize" && p.Name != "ask" {
			t.Fatalf("writing prompt %s exposed in read-only mode", p.Name)
		}
	}
}

func TestMCPLocalReadWriteUndo(t *testing.T) {
	local := seedOpEnv(t, "")
	cs, _ := mcpSession(t, &mcpConfig{})

	// read: numbered text + the envelope as structured content
	res, env := callTool(t, cs, "lumi_read_note", map[string]any{"book": "Notas", "note": "inbox"})
	if !env.OK || !strings.Contains(resultText(res), "    4│# Inbox") {
		t.Fatalf("read: %s", resultText(res))
	}
	var data opResponse
	json.Unmarshal(env.Data, &data)
	if r, _ := data.Results[0].Result.(map[string]any); r["text"] != "---\nid: inbox\n---\n# Inbox\n\n- [ ] pão\n" {
		t.Fatalf("structured read %s", env.Data)
	}

	// board read gives the address, card move uses it
	_, env = callTool(t, cs, "lumi_read_board", map[string]any{"book": "Notas", "note": "quadro"})
	var board struct {
		Results []struct {
			Result struct {
				Lanes []struct {
					Cards []struct {
						Addr map[string]any `json:"addr"`
					} `json:"cards"`
				} `json:"lanes"`
			} `json:"result"`
		} `json:"results"`
	}
	json.Unmarshal(env.Data, &board)
	addr := board.Results[0].Result.Lanes[0].Cards[0].Addr
	before, _ := os.ReadFile(filepath.Join(local, "quadro.md"))

	// dry run changes nothing
	_, env = callTool(t, cs, "lumi_board_move_card", map[string]any{"book": "Notas", "note": "quadro", "card": addr, "to_lane": "Feito", "dry_run": true})
	if after, _ := os.ReadFile(filepath.Join(local, "quadro.md")); !env.OK || !bytes.Equal(before, after) {
		t.Fatalf("dry run: %v %s", env.OK, after)
	}

	res, env = callTool(t, cs, "lumi_board_move_card", map[string]any{"book": "Notas", "note": "quadro", "card": addr, "to_lane": "Feito"})
	json.Unmarshal(env.Data, &data)
	if !env.OK || !strings.HasPrefix(data.ChangesetID, "lcs_") || !strings.Contains(resultText(res), "lumi_undo") {
		t.Fatalf("move: %s", resultText(res))
	}
	after, _ := os.ReadFile(filepath.Join(local, "quadro.md"))
	if !strings.HasSuffix(string(after), "**Complete**\n- [x] escrever\n") {
		t.Fatalf("board after move:\n%s", after)
	}

	// the same (now stale) address: stale_address with a fresh read
	res, env = callTool(t, cs, "lumi_board_move_card", map[string]any{"book": "Notas", "note": "quadro", "card": addr, "to_lane": "A fazer"})
	if env.OK || env.Error.Code != "stale_address" || env.Error.Details["fresh"] == nil || !res.IsError {
		t.Fatalf("stale move: %s", resultText(res))
	}

	// invalid args never reach the planner
	_, env = callTool(t, cs, "lumi_board_move_card", map[string]any{"book": "Notas", "note": "quadro", "card": "nope"})
	if env.OK || env.Error.Code != "invalid_args" {
		t.Fatalf("invalid args: %+v", env.Error)
	}

	// changes lists it, undo restores the file
	_, env = callTool(t, cs, "lumi_changes", map[string]any{"book": "Notas"})
	if !env.OK || !strings.Contains(string(env.Data), data.ChangesetID) {
		t.Fatalf("changes: %s", env.Data)
	}
	_, env = callTool(t, cs, "lumi_undo", map[string]any{"changeset_id": data.ChangesetID})
	if after, _ := os.ReadFile(filepath.Join(local, "quadro.md")); !env.OK || !bytes.Equal(before, after) {
		t.Fatalf("undo: %+v\n%s", env.Error, after)
	}

	// a multi-note create
	_, env = callTool(t, cs, "lumi_create_note", map[string]any{"book": "Notas", "path": "ideias/nova", "text": "# Nova\n"})
	if b, err := os.ReadFile(filepath.Join(local, "ideias", "nova.md")); !env.OK || err != nil || !strings.Contains(string(b), "# Nova") {
		t.Fatalf("create: %+v %v", env.Error, err)
	}
}

// recordingExec wraps the §10 emulator, recording headers and accepting
// an lpk_ bearer token as the session "tok".
type recordingExec struct {
	fx      *fakeExec
	mu      sync.Mutex
	headers []http.Header
	lpk     string
}

func (r *recordingExec) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	r.headers = append(r.headers, req.Header.Clone())
	r.mu.Unlock()
	if r.lpk != "" && req.Header.Get("Authorization") == "Bearer "+r.lpk {
		req.Header.Set("X-Lumi-Token", "tok")
	}
	r.fx.ServeHTTP(w, req)
}

func TestMCPRemoteUsesExecutor(t *testing.T) {
	rec := &recordingExec{fx: newFakeExec()}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	cs, stderr := mcpSession(t, &mcpConfig{})
	if !strings.Contains(stderr.String(), "op:tui") || !strings.Contains(stderr.String(), srv.URL) {
		t.Fatalf("no session fallback note on stderr: %q", stderr.String())
	}
	res, env := callTool(t, cs, "lumi_insert", map[string]any{"book": "Work", "note": "inbox", "text": "comprar leite"})
	if !env.OK {
		t.Fatalf("append: %s", resultText(res))
	}
	if !strings.Contains(rec.fx.notes["inbox.md"], "comprar leite") {
		t.Fatalf("server note %q", rec.fx.notes["inbox.md"])
	}
	callTool(t, cs, "lumi_read_board", map[string]any{"book": "Work", "note": "quadro"})
	if len(rec.fx.requests) != 2 {
		t.Fatalf("%d executor requests", len(rec.fx.requests))
	}
	k1, _ := rec.fx.requests[0]["idempotency_key"].(string)
	k2, _ := rec.fx.requests[1]["idempotency_key"].(string)
	if len(k1) != 26 || k1 == k2 {
		t.Fatalf("idempotency keys %q %q", k1, k2)
	}
	run := rec.headers[0].Get("Lumi-Agent-Run")
	if len(run) != 26 || rec.headers[1].Get("Lumi-Agent-Run") != run {
		t.Fatalf("Lumi-Agent-Run %q / %q", run, rec.headers[1].Get("Lumi-Agent-Run"))
	}
	if rec.headers[0].Get("X-Lumi-Token") != "tok" || rec.headers[0].Get("Authorization") != "" {
		t.Fatalf("session fallback headers %v", rec.headers[0])
	}
	var data opResponse
	json.Unmarshal(env.Data, &data)
	_, env = callTool(t, cs, "lumi_undo", map[string]any{"changeset_id": data.ChangesetID})
	if !env.OK || len(rec.fx.reverted) != 1 {
		t.Fatalf("remote undo %+v %v", env.Error, rec.fx.reverted)
	}
	_, env = callTool(t, cs, "lumi_changes", map[string]any{"book": "Work"})
	if !env.OK || !strings.Contains(string(env.Data), `"head":7`) {
		t.Fatalf("changes %s", env.Data)
	}
	_, env = callTool(t, cs, "lumi_changes", map[string]any{"book": "Work", "after": 1})
	if env.OK || env.Error.Code != "resync_required" {
		t.Fatalf("410 → %+v", env.Error)
	}
}

func TestMCPAgentToken(t *testing.T) {
	rec := &recordingExec{fx: newFakeExec(), lpk: "lpk_test_secret"}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	t.Setenv("LUMI_TEST_AGENT", "lpk_test_secret")
	cs, stderr := mcpSession(t, &mcpConfig{tokenEnv: "LUMI_TEST_AGENT"})
	if strings.Contains(stderr.String(), "lpk_test_secret") || !strings.Contains(stderr.String(), "ai:mcp") {
		t.Fatalf("stderr %q", stderr.String())
	}
	_, env := callTool(t, cs, "lumi_read_board", map[string]any{"book": "Work", "note": "quadro"})
	if !env.OK {
		t.Fatalf("read with agent token: %+v", env.Error)
	}
	h := rec.headers[0]
	if h.Get("Authorization") != "Bearer lpk_test_secret" || h.Get("X-Lumi-Token") != "" || h.Get("Lumi-Agent-Run") == "" {
		t.Fatalf("agent headers %v", h)
	}

	// a session token in the variable is refused; so is a token file
	// other users can read
	t.Setenv("LUMI_TEST_AGENT", "tok")
	if _, err := newLumiMCP(&mcpConfig{tokenEnv: "LUMI_TEST_AGENT"}, io.Discard); err == nil {
		t.Fatal("non-lpk token accepted")
	}
	if _, err := parseMCPFlags([]string{"--token", "lpk_x"}); err == nil {
		t.Fatal("--token on argv accepted")
	}
	p, _ := agentTokensFile()
	os.WriteFile(p, []byte("tokens:\n  - server: "+srv.URL+"/\n    token: lpk_from_file\n"), 0o644)
	os.Chmod(p, 0o644)
	if _, err := newLumiMCP(&mcpConfig{}, io.Discard); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("world-readable token file: %v", err)
	}
	os.Chmod(p, 0o600)
	m, err := newLumiMCP(&mcpConfig{}, io.Discard)
	if err != nil || m.auth.agentToken(srv.URL) != "lpk_from_file" {
		t.Fatalf("token file: %v", err)
	}
}

func TestMCPNeedsConfirmation(t *testing.T) {
	rec := &recordingExec{fx: newFakeExec()}
	rec.fx.override = func(req map[string]any) (int, http.Header, any) {
		return 409, nil, map[string]any{"error": "needs_confirmation", "message_pt": "Confirme.", "details": map[string]any{"confirm_token": "ct_01ABC"}, "results": []any{}}
	}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	cs, _ := mcpSession(t, &mcpConfig{})
	res, env := callTool(t, cs, "lumi_board_delete_card", map[string]any{"book": "Work", "note": "quadro", "card": map[string]any{"lane": "A fazer", "h": "0123abcd", "i": 0}})
	if !res.IsError || env.Error == nil || env.Error.Code != "needs_confirmation" {
		t.Fatalf("result %s", resultText(res))
	}
	d := env.Error.Details
	if d["confirm_token_id"] != "ct_01ABC" || d["confirm_token"] != nil || d["human_confirmation_required"] != true {
		t.Fatalf("details %v", d)
	}
	if !strings.Contains(env.Error.MessagePT, "pessoa") || !strings.Contains(resultText(res), "ct_01ABC") {
		t.Fatalf("message %q", env.Error.MessagePT)
	}
}

func TestMCPBookScope(t *testing.T) {
	rec := &recordingExec{fx: newFakeExec()}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	local := seedOpEnv(t, srv.URL)
	cs, stderr := mcpSession(t, &mcpConfig{books: []string{"Notas"}})
	if stderr.Len() != 0 {
		t.Fatalf("no bound book in scope, yet stderr %q", stderr.String())
	}
	// the only book in scope is the default
	_, env := callTool(t, cs, "lumi_read_note", map[string]any{"note": "inbox"})
	if !env.OK {
		t.Fatalf("default book: %+v", env.Error)
	}
	_, env = callTool(t, cs, "lumi_read_note", map[string]any{"book": "Work", "note": "inbox"})
	if env.OK || env.Error.Code != "forbidden" || len(rec.fx.requests) != 0 {
		t.Fatalf("out of scope: %+v", env.Error)
	}
	_, env = callTool(t, cs, "lumi_books", nil)
	if !env.OK || strings.Contains(string(env.Data), "Work") || !strings.Contains(string(env.Data), `"default":true`) {
		t.Fatalf("books %s", env.Data)
	}
	// loose folders and files outside every book are never targets
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "segredo.md"), []byte("x"), 0o600)
	_, env = callTool(t, cs, "lumi_read_note", map[string]any{"book": outside, "note": "segredo"})
	if env.OK || env.Error.Code != "forbidden" {
		t.Fatalf("loose folder: %+v", env.Error)
	}
	_, env = callTool(t, cs, "lumi_read_note", map[string]any{"book": "Notas", "note": "../" + filepath.Base(local)})
	if env.OK {
		t.Fatal("path escaped the book")
	}
	if _, err := newLumiMCP(&mcpConfig{books: []string{"Nenhum"}}, io.Discard); err == nil {
		t.Fatal("unknown --book accepted")
	}
	// unscoped: an absolute file outside the books is refused too
	cs2, _ := mcpSession(t, &mcpConfig{})
	_, env = callTool(t, cs2, "lumi_read_note", map[string]any{"note": filepath.Join(outside, "segredo.md")})
	if env.OK || env.Error.Code != "forbidden" {
		t.Fatalf("file outside the books: %+v", env.Error)
	}
}

func TestMCPResourcesAndPrompts(t *testing.T) {
	seedOpEnv(t, "")
	cs, _ := mcpSession(t, &mcpConfig{})
	ctx := context.Background()
	rr, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "lumi://book/Notas/note/inbox"})
	if err != nil || len(rr.Contents) != 1 || !strings.Contains(rr.Contents[0].Text, "# Inbox") {
		t.Fatalf("note resource: %v %+v", err, rr)
	}
	if _, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "lumi://book/Notas/note/nao-existe"}); err == nil {
		t.Fatal("missing note resource read")
	}
	rr, err = cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "lumi://books"})
	if err != nil || !strings.Contains(rr.Contents[0].Text, `"name":"Notas"`) {
		t.Fatalf("books resource: %v %+v", err, rr)
	}
	tr, err := cs.ListResourceTemplates(ctx, nil)
	if err != nil || len(tr.ResourceTemplates) != 1 || tr.ResourceTemplates[0].URITemplate != noteTemplate {
		t.Fatalf("templates %v %+v", err, tr)
	}

	pr, err := cs.ListPrompts(ctx, nil)
	if err != nil || len(pr.Prompts) != len(mcpPrompts) {
		t.Fatalf("prompts %v %d", err, len(pr.Prompts))
	}
	gp, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "ask", Arguments: map[string]string{"question": "quando é a reunião?", "book": "Notas"}})
	if err != nil {
		t.Fatal(err)
	}
	txt := gp.Messages[0].Content.(*mcp.TextContent).Text
	if !strings.Contains(txt, "[[book/note#Lx-Ly]]") || !strings.Contains(txt, "quando é a reunião?") {
		t.Fatalf("ask prompt %q", txt)
	}
	if _, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "summarize", Arguments: map[string]string{}}); err == nil {
		t.Fatal("prompt without its required argument")
	}
	// every tool a prompt or the instructions name exists
	tools := listTools(t, cs)
	reTool := regexp.MustCompile(`\blumi_[a-z][a-z_]*`)
	skill, err := os.ReadFile(filepath.Join("docs", "claude-code", "skills", "lumi", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	all := mcpInstructions + string(skill)
	for _, p := range mcpPrompts {
		all += p.text(map[string]string{"note": "n", "book": "b", "question": "q", "topic": "t", "project": "p", "instructions": "i"})
	}
	for _, n := range reTool.FindAllString(all, -1) {
		if toolByName(tools, n) == nil {
			t.Fatalf("prompt names a tool that does not exist: %s", n)
		}
	}
}

// TestMCPStdioStartupAndReadBudget runs runMcpCmd over pipes, the way
// Claude Code starts it, and checks the PERF budgets of WP 3.2 (start
// ≤ 50 ms to the initialize answer, local read ≤ 80 ms). The asserted
// limits carry headroom for loaded CI machines; the log has the numbers.
func TestMCPStdioStartupAndReadBudget(t *testing.T) {
	seedOpEnv(t, "")
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr bytes.Buffer
	done := make(chan int, 1)
	start := time.Now()
	go func() { done <- runMcpCmd(nil, inR, outW, &stderr) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(),
		&mcp.IOTransport{Reader: outR, Writer: inW}, nil)
	if err != nil {
		t.Fatal(err)
	}
	startup := time.Since(start)
	if _, err := cs.ListTools(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	var read time.Duration
	for i := 0; i < 5; i++ {
		t0 := time.Now()
		res, env := callTool(t, cs, "lumi_read_note", map[string]any{"book": "Notas", "note": "inbox"})
		if d := time.Since(t0); i == 0 || d < read {
			read = d
		}
		if !env.OK {
			t.Fatalf("read: %s", resultText(res))
		}
	}
	t.Logf("startup (initialize) %v · local read %v", startup, read)
	if startup > 250*time.Millisecond || read > 400*time.Millisecond {
		t.Fatalf("over budget: startup %v (≤ 50 ms), read %v (≤ 80 ms)", startup, read)
	}
	cs.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop when the client closed")
	}
}
