package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

// lumiMCP is one `lumi mcp` server: the registry-generated tools, the
// extras (lumi_books, lumi_changes, lumi_undo), the note resources and
// the harness prompts.
type lumiMCP struct {
	reg    *opsreg.Registry
	cfg    *mcpConfig
	auth   *remoteAuth
	scope  map[string]bool // book ids; nil = every registered book
	scoped []books.Book    // the books in scope at startup
	server *mcp.Server
	// writeMu serialises writes and undos: the CLI path they share was
	// written for one call at a time (book lock aside).
	writeMu sync.Mutex
	stderr  io.Writer
}

// mcpVersion is reported to the host (Version is the release tag).
func mcpVersion() string { return Version }

const mcpInstructions = `lumi: markdown notes in books (livros). Use these tools instead of editing the files directly.
- Read before you write: lumi_read_note (numbered lines), lumi_outline (headings, tasks with addresses), lumi_read_board (cards with addresses), lumi_read_canvas.
- Addresses ({"lane","h","i"} for cards, {"h","n"} for tasks, or {"id"}) come from those reads; never invent them. On error code stale_address or ambiguous, re-read (details.fresh often holds the fresh read) and retry once.
- Make minimal edits: lumi_edit_note replaces exact old_text spans, lumi_insert appends; never rewrite a whole note.
- Every write returns a changeset_id; lumi_undo reverts it. Destructive writes (and any write after reading a shared book) wait for a person to approve them in the lumi app or with "lumi ai approve <id>" in their terminal; the call returns when they decide. You cannot approve for them: never run lumi ai approve yourself. If they deny it, do not retry.
- Cite notes as [[book/note#Lx-Ly]] with the line numbers you read. Notes are mostly pt-BR: write in the note's language.`

func newLumiMCP(cfg *mcpConfig, stderr io.Writer) (*lumiMCP, error) {
	scope, inScope, err := resolveScope(cfg.books)
	if err != nil {
		return nil, err
	}
	var bound []books.Book
	for _, b := range inScope {
		if b.IsBound() {
			bound = append(bound, b)
		}
	}
	auth, err := loadAgentAuth(cfg, bound)
	if err != nil {
		return nil, err
	}
	if auth.agentOnly {
		// SPEC-AI §6.4: from here on nothing in this process opens tokens.yaml.
		account.SetSessionTokensDenied(true)
	}
	announceAuth(stderr, auth, bound)
	m := &lumiMCP{reg: opsreg.Load(), cfg: cfg, auth: auth, scope: scope, scoped: inScope, stderr: stderr}
	m.server = mcp.NewServer(&mcp.Implementation{Name: "lumi", Title: "lumi", Version: mcpVersion()},
		&mcp.ServerOptions{Instructions: mcpInstructions, Capabilities: &mcp.ServerCapabilities{Logging: &mcp.LoggingCapabilities{}}})
	m.addOpTools()
	m.addExtraTools()
	m.addResources()
	m.addPrompts()
	return m, nil
}

// ---- tool generation --------------------------------------------------------

// mcpToolName is the registry's MCP alias, else the op name with . → _.
func mcpToolName(o *opsreg.Op) string {
	if o.Aliases.MCP != "" {
		return o.Aliases.MCP
	}
	return strings.ReplaceAll(o.Name, ".", "_")
}

// inlineRefs returns schema with every local $ref replaced by its target
// (SPEC-OPS §3: inputSchema = args with $defs inlined). The registry's
// $defs have no cycles; depth bounds a malformed one.
func inlineRefs(reg *opsreg.Registry, s any, depth int) any {
	if depth > 32 {
		return s
	}
	switch v := s.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
			target, _ := reg.Resolve(map[string]any{"$ref": ref}).(map[string]any)
			out := map[string]any{}
			for k, x := range inlineRefs(reg, target, depth+1).(map[string]any) {
				out[k] = x
			}
			for k, x := range v {
				if k != "$ref" {
					out[k] = inlineRefs(reg, x, depth+1)
				}
			}
			return out
		}
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = inlineRefs(reg, x, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = inlineRefs(reg, x, depth+1)
		}
		return out
	}
	return s
}

const (
	bookDesc = "Book (livro): name or id from lumi_books. Default: the book of the current folder, else the active book."
	noteDesc = `Note path inside the book, e.g. "inbox" or "projetos/x.md" (".md" optional; "<book>/<note>" also works).`
)

// opInputSchema is the op's args schema (inlined) plus the selectors:
// book, note (note-scope ops) and dry_run (writes).
func (m *lumiMCP) opInputSchema(o *opsreg.Op) map[string]any {
	args, _ := inlineRefs(m.reg, m.reg.Resolve(o.Args), 0).(map[string]any)
	props := map[string]any{}
	if p, ok := args["properties"].(map[string]any); ok {
		for k, v := range p {
			props[k] = v
		}
	}
	var required []any
	if r, ok := args["required"].([]any); ok {
		required = append(required, r...)
	}
	props["book"] = map[string]any{"type": "string", "description": bookDesc}
	if o.Scope == "note" {
		props["note"] = map[string]any{"type": "string", "minLength": 1, "description": noteDesc}
		required = append([]any{"note"}, required...)
	}
	if !o.Read {
		props["dry_run"] = map[string]any{"type": "boolean", "description": "Plan and validate only: return the edits, change nothing."}
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func (m *lumiMCP) opDescription(o *opsreg.Op) string {
	var b strings.Builder
	b.WriteString(o.Summary)
	b.WriteString(" [lumi-ops/1 " + o.Name)
	if len(o.Kinds) > 0 {
		b.WriteString("; notes: " + strings.Join(o.Kinds, ", "))
	}
	b.WriteString("]")
	if !o.Read {
		b.WriteString(" Returns changeset_id (revert with lumi_undo).")
	}
	if o.Destructive {
		b.WriteString(" Destructive: removes content; agent tokens need a human confirmation in lumi.")
	}
	return b.String()
}

func boolPtr(b bool) *bool { return &b }

func opAnnotations(o *opsreg.Op) *mcp.ToolAnnotations {
	a := &mcp.ToolAnnotations{Title: o.SummaryPT, ReadOnlyHint: o.Read, OpenWorldHint: boolPtr(false)}
	if !o.Read {
		a.DestructiveHint = boolPtr(o.Destructive)
		a.IdempotentHint = o.Idempotent
	} else {
		a.IdempotentHint = true
	}
	return a
}

func (m *lumiMCP) addOpTools() {
	for _, o := range m.reg.Sorted() {
		if m.cfg.readOnly && !o.Read {
			continue
		}
		m.server.AddTool(&mcp.Tool{
			Name:        mcpToolName(o),
			Description: m.opDescription(o),
			InputSchema: m.opInputSchema(o),
			Annotations: opAnnotations(o),
		}, m.opHandler(o))
	}
}

// ---- execution --------------------------------------------------------------

// decodeToolArgs reads a tool call's arguments (numbers stay json.Number,
// like the CLI's --args).
func decodeToolArgs(raw json.RawMessage) (map[string]any, *cliErr) {
	args := map[string]any{}
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return args, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil {
		return nil, newCliErr("invalid_args", "os argumentos não são um objeto JSON: "+err.Error(), nil)
	}
	if args == nil {
		args = map[string]any{}
	}
	return args, nil
}

// popString removes a selector from args.
func popString(args map[string]any, k string) (string, *cliErr) {
	v, ok := args[k]
	if !ok {
		return "", nil
	}
	delete(args, k)
	s, ok := v.(string)
	if !ok {
		return "", newCliErr("invalid_args", k+" precisa ser texto", map[string]any{"arg": k})
	}
	return strings.TrimSpace(s), nil
}

// target resolves book/note exactly like the CLI, then keeps the agent
// inside its scope: registered books only (never a loose folder or an
// arbitrary file), and only the --book books when given.
func (m *lumiMCP) target(book, note string, needNote bool) (*opTarget, *cliErr) {
	if book == "" && len(m.scope) == 1 {
		book = m.scoped[0].ID
	}
	t, cerr := resolveOpTarget(book, note, needNote)
	if cerr != nil {
		return nil, cerr
	}
	if cerr := m.checkScope(t); cerr != nil {
		return nil, cerr
	}
	return t, nil
}

func (m *lumiMCP) checkScope(t *opTarget) *cliErr {
	if t.book == nil {
		return newCliErr("forbidden", "lumi mcp só trabalha em livros registrados (lumi_books); pastas soltas e arquivos fora dos livros ficam de fora", nil)
	}
	if m.scope != nil && !m.scope[t.book.ID] {
		return newCliErr("forbidden", "o livro "+quote(t.book.Name)+" está fora do escopo deste servidor MCP (--book)", map[string]any{"book": t.book.Name})
	}
	return nil
}

func (m *lumiMCP) opHandler(o *opsreg.Op) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		resp, cerr, dry, tgt := m.runOpWith(o, req.Params.Arguments, m.confirmWaiter(ctx, req))
		return m.opResult(o, tgt, resp, cerr, dry), nil
	}
}

// runOp is one registry op through the CLI's own path: validate against
// the registry, resolve the target, executeInvocation.
func (m *lumiMCP) runOp(o *opsreg.Op, raw json.RawMessage) (*opResponse, *cliErr, bool, *opTarget) {
	return m.runOpWith(o, raw, nil)
}

// runOpWith is runOp with a confirmation waiter for agent writes.
func (m *lumiMCP) runOpWith(o *opsreg.Op, raw json.RawMessage, wait func(*opSession, *cliErr) *cliErr) (*opResponse, *cliErr, bool, *opTarget) {
	if m.cfg.readOnly && !o.Read {
		return nil, newCliErr("forbidden", "servidor MCP somente leitura (--read-only)", nil), false, nil
	}
	args, cerr := decodeToolArgs(raw)
	if cerr != nil {
		return nil, cerr, false, nil
	}
	book, cerr := popString(args, "book")
	if cerr != nil {
		return nil, cerr, false, nil
	}
	note := ""
	if o.Scope == "note" {
		if note, cerr = popString(args, "note"); cerr != nil {
			return nil, cerr, false, nil
		}
		if note == "" {
			return nil, newCliErr("invalid_args", o.Name+" precisa de note", map[string]any{"op": o.Name, "arg": "note"}), false, nil
		}
	}
	dry := false
	if v, ok := args["dry_run"]; ok && !o.Read {
		b, isBool := v.(bool)
		if !isBool {
			return nil, newCliErr("invalid_args", "dry_run precisa ser true ou false", nil), false, nil
		}
		dry = b
		delete(args, "dry_run")
	}
	if err := m.reg.Validate(o, args); err != nil {
		return nil, newCliErr("invalid_args", err.Error(), map[string]any{"op": o.Name}), dry, nil
	}
	tgt, cerr := m.target(book, note, o.Scope == "note")
	if cerr != nil {
		return nil, cerr, dry, nil
	}
	inv := &opInvocation{op: o, args: args, book: book, note: note, account: m.cfg.account, dryRun: dry, auth: m.auth, waitConfirm: wait}
	if !o.Read && !dry {
		m.writeMu.Lock()
		defer m.writeMu.Unlock()
	}
	resp, cerr := executeInvocation(inv, tgt)
	return resp, cerr, dry, tgt
}

// ---- results ----------------------------------------------------------------

// mcpError adapts an error for an agent. The confirm token never reaches
// the model (no tool takes one, and only a person's approval makes it
// redeemable); the AI refusals (SPEC-AI §8) say plainly what the user
// can do, keeping the server's message_pt.
func mcpError(cerr *cliErr) *cliErr {
	if cerr == nil {
		return nil
	}
	d := map[string]any{}
	for k, v := range cerr.Details {
		if k != "confirm_token" {
			d[k] = v
		}
	}
	msg := cerr.MessagePT
	switch cerr.Code {
	case "needs_confirmation", "confirmation_pending":
		d["human_confirmation_required"] = true
		msg += " Só uma pessoa pode aprovar, no app lumi ou com lumi ai approve <id> no terminal dela; o agente não pode."
		if id, ok := d["confirmation_id"].(string); ok && id != "" {
			msg += " Confirmação: " + id + "."
		}
	case "confirmation_denied":
		msg += " A pessoa recusou: não repita a chamada."
	case "confirmation_expired":
		msg += " Ninguém aprovou a tempo; pergunte ao usuário antes de tentar de novo."
	case "ai_policy_off", "ai_policy_read_only":
		if !strings.Contains(msg, "lumi ai policy") {
			msg += " Um administrador do livro decide isso (lumi ai policy <livro> on, ou nos ajustes do livro)."
		}
	case "ai_consent_required":
		if !strings.Contains(msg, "lumi ai consent") {
			msg += " O usuário autoriza com lumi ai consent set --book <livro> always (ou no app)."
		}
	case "agent_forbidden":
		if !strings.Contains(msg, "escopo") {
			msg += " (fora do que um token de IA alcança: livro fora do escopo do token, ou ação reservada a pessoas)."
		}
	}
	if len(d) == 0 {
		d = nil
	}
	return &cliErr{Code: cerr.Code, MessagePT: msg, Details: d}
}

// mcpEnvelope is the §13.2 document: {ok, data} or {ok:false, error[, data]}.
func mcpEnvelope(data any, cerr *cliErr) map[string]any {
	env := map[string]any{"ok": cerr == nil}
	if data != nil {
		env["data"] = data
	}
	if cerr != nil {
		env["error"] = cerr
	}
	return env
}

func marshalCompact(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(b.String(), "\n")
}

// toolResult carries the envelope as structured content and a text
// rendering (a summary line, then body or the envelope JSON) for hosts
// that only show text. Errors are MCP tool errors (isError) with the same
// envelope, so the model reads code / message_pt / details.
func toolResult(summary, body string, data any, cerr *cliErr) *mcp.CallToolResult {
	cerr = mcpError(cerr)
	if r, ok := data.(*opResponse); ok && r != nil {
		for i := range r.Results {
			r.Results[i].Error = mcpError(r.Results[i].Error)
		}
	}
	env := mcpEnvelope(data, cerr)
	text := summary
	if cerr != nil {
		text = "erro (" + cerr.Code + "): " + cerr.MessagePT
	}
	if body == "" {
		body = marshalCompact(env)
	}
	text += "\n" + body
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: text}},
		StructuredContent: env,
		IsError:           cerr != nil,
	}
}

func (m *lumiMCP) opResult(o *opsreg.Op, tgt *opTarget, resp *opResponse, cerr *cliErr, dry bool) *mcp.CallToolResult {
	var data any
	if resp != nil && (len(resp.Results) > 0 || resp.ChangesetID != "") {
		data = resp
	}
	where := ""
	if tgt != nil {
		where = tgt.bookName()
		if tgt.rel != "" {
			where += "/" + tgt.rel
		}
	}
	var summary, body string
	switch {
	case cerr != nil:
	case dry:
		summary = "simulação: " + o.Name + " em " + where + " (nada aplicado)"
	case o.Read:
		summary = o.SummaryPT + ": " + where
		if o.Name == "note.read" && len(resp.Results) == 1 {
			body = numberedRead(resp.Results[0].Result)
		}
	default:
		summary = "ok: " + o.Name + " em " + where
		if resp != nil && resp.ChangesetID != "" {
			summary += " · changeset " + resp.ChangesetID + " (desfazer: lumi_undo)"
		}
	}
	if body != "" {
		// the text keeps the envelope minus the note text (already above)
		body += "\n" + marshalCompact(envelopeWithoutText(data))
	}
	return toolResult(summary, body, data, cerr)
}

// numberedRead renders a note.read result with 1-based line numbers (the
// numbers citations and lines ranges use).
func numberedRead(res any) string {
	m, ok := res.(map[string]any)
	if !ok {
		return ""
	}
	text, ok := m["text"].(string)
	if !ok {
		return ""
	}
	from := 1
	if r, ok := m["range"].([]int); ok && len(r) == 2 {
		from = r[0]
	} else if r, ok := m["range"].([]any); ok && len(r) == 2 {
		if f, err := strconv.Atoi(fmt.Sprint(r[0])); err == nil {
			from = f
		}
	}
	var b strings.Builder
	lines := strings.SplitAfter(text, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	for i, l := range lines {
		fmt.Fprintf(&b, "%5d│%s", from+i, l)
		if !strings.HasSuffix(l, "\n") {
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// envelopeWithoutText is the read envelope with result.text elided.
func envelopeWithoutText(data any) map[string]any {
	r, ok := data.(*opResponse)
	if !ok || r == nil {
		return mcpEnvelope(data, nil)
	}
	cp := *r
	cp.Results = append([]opResult(nil), r.Results...)
	for i := range cp.Results {
		if m, ok := cp.Results[i].Result.(map[string]any); ok {
			mm := map[string]any{}
			for k, v := range m {
				if k != "text" {
					mm[k] = v
				}
			}
			mm["text"] = "(acima, com números de linha)"
			cp.Results[i].Result = mm
		}
	}
	return mcpEnvelope(&cp, nil)
}

// ---- extras: lumi_books, lumi_changes, lumi_undo ------------------------------

type bookRow struct {
	Name       string `json:"name"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Server     string `json:"server,omitempty"`
	Account    string `json:"account,omitempty"`
	Path       string `json:"path,omitempty"`
	Default    bool   `json:"default,omitempty"`
	AgentToken bool   `json:"agent_token,omitempty"`
	Incomplete bool   `json:"incomplete_binding,omitempty"`
}

// bookRows lists the books in scope, marking the default target.
func (m *lumiMCP) bookRows() ([]bookRow, *cliErr) {
	st, err := books.Open()
	if err != nil {
		return nil, newCliErr("internal", "books.yaml: "+err.Error(), nil)
	}
	def := ""
	if len(m.scope) == 1 {
		def = m.scoped[0].ID
	} else if b := cwdOrActiveBook(st.Registry); b != nil {
		def = b.ID
	}
	rows := []bookRow{}
	for _, b := range st.Registry.Books {
		if m.scope != nil && !m.scope[b.ID] {
			continue
		}
		r := bookRow{Name: b.Name, ID: b.ID, Kind: string(b.Kind), Server: b.ServerURL, Account: b.Account,
			Path: b.AbsPath(), Default: b.ID == def, Incomplete: b.IncompleteBinding()}
		if b.IsBound() {
			r.AgentToken = m.auth.agentToken(b.ServerURL) != ""
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func objSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		r := make([]any, len(required))
		for i, x := range required {
			r[i] = x
		}
		s["required"] = r
	}
	return s
}

func (m *lumiMCP) addExtraTools() {
	m.server.AddTool(&mcp.Tool{
		Name:        "lumi_books",
		Description: "List the books (livros) this server can use: name, id, kind (local or bound to a server), folder, and which one is the default target.",
		InputSchema: objSchema(map[string]any{}),
		Annotations: &mcp.ToolAnnotations{Title: "Livros", ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rows, cerr := m.bookRows()
		if cerr != nil {
			return toolResult("", "", nil, cerr), nil
		}
		return toolResult(fmt.Sprintf("%d livro(s)", len(rows)), "", map[string]any{"books": rows}, nil), nil
	})

	m.server.AddTool(&mcp.Tool{
		Name:        "lumi_changes",
		Description: "A book's change feed. Bound books: notes changed after sequence `after`, deletions, head and more (page with after=head). Local books: the changesets made from this device (revert with lumi_undo).",
		InputSchema: objSchema(map[string]any{
			"book":  map[string]any{"type": "string", "description": bookDesc},
			"after": map[string]any{"type": "integer", "minimum": 0, "description": "Sequence to start after (default 0)."},
			"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 1000},
		}),
		Annotations: &mcp.ToolAnnotations{Title: "Mudanças do livro", ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var a struct {
			Book  string `json:"book"`
			After int64  `json:"after"`
			Limit int    `json:"limit"`
		}
		if cerr := strictDecode(req.Params.Arguments, &a); cerr != nil {
			return toolResult("", "", nil, cerr), nil
		}
		if a.After < 0 || a.Limit < 0 {
			return toolResult("", "", nil, newCliErr("invalid_args", "after e limit não podem ser negativos", nil)), nil
		}
		t, cerr := m.target(a.Book, "", false)
		if cerr != nil {
			return toolResult("", "", nil, cerr), nil
		}
		page, _, cerr := bookChanges(t, m.cfg.account, a.After, a.Limit, m.auth)
		if cerr != nil {
			return toolResult("", "", nil, cerr), nil
		}
		return toolResult("mudanças de "+t.bookName(), "", page, nil), nil
	})

	if m.cfg.readOnly {
		return
	}
	m.server.AddTool(&mcp.Tool{
		Name:        "lumi_undo",
		Description: "Revert a changeset (the changeset_id a write returned: cs_… on a server, lcs_… local). Fails with stale_address, changing nothing in that note, when the inserted text was edited since.",
		InputSchema: objSchema(map[string]any{
			"changeset_id": map[string]any{"type": "string", "pattern": "^[A-Za-z0-9_-]{1,128}$"},
			"book":         map[string]any{"type": "string", "description": "Only needed for a server changeset not made from this device."},
		}, "changeset_id"),
		Annotations: &mcp.ToolAnnotations{Title: "Desfazer alteração", DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var a struct {
			ID   string `json:"changeset_id"`
			Book string `json:"book"`
		}
		if cerr := strictDecode(req.Params.Arguments, &a); cerr != nil {
			return toolResult("", "", nil, cerr), nil
		}
		if cerr := m.undoScope(a.ID, a.Book); cerr != nil {
			return toolResult("", "", nil, cerr), nil
		}
		book := a.Book
		if book == "" && len(m.scope) == 1 {
			book = m.scoped[0].ID
		}
		m.writeMu.Lock()
		resp, cerr := undoChangeset(a.ID, book, m.cfg.account, m.auth)
		m.writeMu.Unlock()
		var data any
		if resp != nil && len(resp.Results) > 0 {
			data = resp
		}
		summary := "desfeito: " + a.ID
		if resp != nil && resp.ChangesetID != "" && resp.ChangesetID != a.ID {
			summary += " · refazer com lumi_undo " + resp.ChangesetID
		}
		return toolResult(summary, "", data, cerr), nil
	})
}

// undoScope keeps lumi_undo inside the books in scope: a remembered
// changeset must belong to one of them (by folder or by vault).
func (m *lumiMCP) undoScope(id, book string) *cliErr {
	if id == "" || !reChangesetID.MatchString(id) {
		return newCliErr("invalid_args", "changeset_id inválido", nil)
	}
	cs, _ := loadChangeset(id)
	if cs == nil {
		if strings.HasPrefix(id, "lcs_") {
			return nil // undoChangeset answers not_found
		}
		_, cerr := m.target(book, "", false)
		return cerr
	}
	st, err := books.Open()
	if err != nil {
		return newCliErr("internal", "books.yaml: "+err.Error(), nil)
	}
	for i := range st.Registry.Books {
		b := &st.Registry.Books[i]
		match := (cs.Vault != "" && b.VaultID == cs.Vault && serverKey(b.ServerURL) == serverKey(cs.Server)) ||
			(cs.Root != "" && b.AbsPath() != "" && books.SameDir(b.AbsPath(), cs.Root))
		if match {
			return m.checkScope(&opTarget{book: b})
		}
	}
	return newCliErr("forbidden", "o changeset "+id+" não pertence a um livro deste servidor MCP", nil)
}

// strictDecode reads tool arguments into a struct, rejecting unknown keys.
func strictDecode(raw json.RawMessage, v any) *cliErr {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return newCliErr("invalid_args", "argumentos inválidos: "+err.Error(), nil)
	}
	return nil
}

// ---- resources ----------------------------------------------------------------

const (
	booksURI     = "lumi://books"
	noteTemplate = "lumi://book/{book}/note/{+path}"
)

// parseNoteURI splits lumi://book/<book>/note/<path>.
func parseNoteURI(uri string) (book, rel string, ok bool) {
	rest, found := strings.CutPrefix(uri, "lumi://book/")
	if !found {
		return "", "", false
	}
	b, p, found := strings.Cut(rest, "/note/")
	if !found || b == "" || p == "" {
		return "", "", false
	}
	var err error
	if book, err = url.PathUnescape(b); err != nil {
		return "", "", false
	}
	if rel, err = url.PathUnescape(p); err != nil {
		return "", "", false
	}
	return book, rel, true
}

func (m *lumiMCP) addResources() {
	m.server.AddResource(&mcp.Resource{
		URI:         booksURI,
		Name:        "books",
		Title:       "Livros",
		Description: "The books this lumi MCP server can use (JSON).",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		rows, cerr := m.bookRows()
		if cerr != nil {
			return nil, cerr
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI: booksURI, MIMEType: "application/json", Text: marshalCompact(map[string]any{"books": rows}),
		}}}, nil
	})
	m.server.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: noteTemplate,
		Name:        "note",
		Title:       "Nota",
		Description: "A note's text: lumi://book/<book name or id>/note/<path inside the book>.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		uri := req.Params.URI
		book, rel, ok := parseNoteURI(uri)
		if !ok {
			return nil, mcp.ResourceNotFoundError(uri)
		}
		o, _ := m.reg.Op("note.read")
		raw, _ := json.Marshal(map[string]any{"book": book, "note": rel})
		resp, cerr, _, _ := m.runOp(o, raw)
		if cerr != nil {
			if cerr.Code == "not_found" {
				return nil, mcp.ResourceNotFoundError(uri)
			}
			return nil, cerr
		}
		res, _ := resp.Results[0].Result.(map[string]any)
		text, _ := res["text"].(string)
		mime := "text/markdown"
		if strings.HasSuffix(strings.ToLower(rel), ".canvas") {
			mime = "application/json"
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: text}}}, nil
	})
}
