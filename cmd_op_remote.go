package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Test hooks.
var (
	opHTTP       = &http.Client{Timeout: 60 * time.Second}
	opRetryDelay = func(attempt int) time.Duration { return time.Duration(attempt*attempt) * 300 * time.Millisecond }
	opAttempts   = 3
)

// ---- ULID -------------------------------------------------------------------

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// newULID is a ULID (48-bit ms time + 80 random bits, Crockford base32):
// the idempotency key the CLI mints per call (SPEC-OPS §10.4).
func newULID() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
	if _, err := rand.Read(b[6:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	// 128 bits → 26 chars, 5 bits each, the first char takes 3 bits
	var out [26]byte
	var acc uint64
	var accBits uint
	pos := 0
	// leading 2 pad bits make 130 = 26*5
	acc, accBits = 0, 2
	for _, x := range b {
		acc = acc<<8 | uint64(x)
		accBits += 8
		for accBits >= 5 {
			accBits -= 5
			out[pos] = crockford[(acc>>accBits)&31]
			pos++
		}
	}
	return string(out[:pos])
}

// ---- session -------------------------------------------------------------------

// opSession is an authenticated client for one bound book's server.
type opSession struct {
	server string
	user   string
	token  string
	// bearer sends the token as Authorization: Bearer (lpk_ agent tokens)
	// instead of X-Lumi-Token (the TUI session).
	bearer bool
	// agentRun is the Lumi-Agent-Run header (one ULID per MCP session).
	agentRun string
}

// remoteAuth is how a long-lived caller (lumi mcp) authenticates on bound
// books: an lpk_ agent token per server (origin ai:<runtime>), plus the
// agent-run id it stamps on every request. agentOnly (any lpk_ token
// configured, SPEC-AI §6.4) means the user's session is never used: a
// server without a token is refused instead of falling back.
type remoteAuth struct {
	run       string
	tokens    map[string]string // serverKey(url) → lpk_ token
	agentOnly bool
}

// serverKey normalises a server URL for token lookup (scheme and host
// case, trailing slash).
func serverKey(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		u.Scheme = strings.ToLower(u.Scheme)
		u.Host = strings.ToLower(u.Host)
		return u.String()
	}
	return raw
}

// agentToken is the lpk_ token for server ("" when none).
func (a *remoteAuth) agentToken(server string) string {
	if a == nil {
		return ""
	}
	return a.tokens[serverKey(server)]
}

// sessionWith is sessionFor, overridden by an agent token for that server.
// With agentOnly it never reads the session store (tokens.yaml).
func sessionWith(server, username string, auth *remoteAuth) (*opSession, *cliErr) {
	if tok := auth.agentToken(server); tok != "" {
		return &opSession{server: server, token: tok, bearer: true, agentRun: auth.run}, nil
	}
	if auth != nil && auth.agentOnly {
		return nil, newCliErrK("auth", i18n.CliRemoteNoAgentToken, map[string]any{"server": server}, server, server)
	}
	s, cerr := sessionFor(server, username)
	if s != nil && auth != nil {
		s.agentRun = auth.run
	}
	return s, cerr
}

func sessionFor(server, username string) (*opSession, *cliErr) {
	f, err := account.Load()
	if err != nil {
		return nil, newCliErrK("internal", i18n.CliAccountsYamlErr, nil, err.Error())
	}
	acc, err := f.Resolve(server, username)
	switch {
	case errors.Is(err, account.ErrAmbiguousAccount):
		return nil, usageErrK(i18n.CliRemoteManyAccounts, server)
	case err != nil:
		return nil, newCliErrK("auth", i18n.CliRemoteNoAccount, map[string]any{"server": server}, server, server)
	}
	if acc.Token == "" {
		return nil, newCliErrK("auth", i18n.CliRemoteNoSession, map[string]any{"server": server}, acc.Username, server, server)
	}
	return &opSession{server: server, user: acc.Username, token: acc.Token}, nil
}

func bookSession(b *books.Book, accountFlag string, auth *remoteAuth) (*opSession, *cliErr) {
	user := b.Account
	if accountFlag != "" {
		user = accountFlag
	}
	return sessionWith(b.ServerURL, user, auth)
}

// do sends one request, retrying transport failures and 502/503/504
// with the same body (the idempotency key makes that safe). It returns
// the status and body; a network failure after the last try is offline.
func (s *opSession) do(method, path string, body any) (int, http.Header, []byte, *cliErr) {
	u, err := url.Parse(s.server)
	if err != nil {
		return 0, nil, nil, usageErrK(i18n.CliRemoteBadURL, err)
	}
	pathPart, query, _ := strings.Cut(path, "?")
	u.Path = strings.TrimRight(u.Path, "/") + pathPart
	u.RawQuery = query
	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return 0, nil, nil, newCliErr("internal", err.Error(), nil)
		}
	}
	var lastErr error
	for attempt := 0; attempt < opAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(opRetryDelay(attempt))
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(context.Background(), method, u.String(), rd)
		if err != nil {
			return 0, nil, nil, newCliErr("internal", err.Error(), nil)
		}
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if s.bearer {
			req.Header.Set("Authorization", "Bearer "+s.token)
		} else {
			req.Header.Set("X-Lumi-Token", s.token)
		}
		if s.agentRun != "" {
			req.Header.Set("Lumi-Agent-Run", s.agentRun)
		}
		resp, err := opHTTP.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		switch resp.StatusCode {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			if attempt < opAttempts-1 {
				continue
			}
		}
		return resp.StatusCode, resp.Header, data, nil
	}
	return 0, nil, nil, newCliErrK("offline", i18n.CliRemoteUnreachable, map[string]any{"server": s.server}, s.server, errString(lastErr))
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// decodeFailure turns a non-2xx response into a cliErr. It accepts the
// §13.2 shape {"error":{code,message_pt,details}}, the server's classic
// {"error":"code","detail":"…"}, and a §10.3 body whose results failed.
func decodeFailure(status int, h http.Header, body []byte) (*cliErr, *opResponse) {
	if status == http.StatusUnauthorized {
		return newCliErrK("auth", i18n.CliRemoteSessionExpired, nil), nil
	}
	var env struct {
		Error     json.RawMessage `json:"error"`
		Detail    string          `json:"detail"`
		Code      string          `json:"code"`
		MessagePT string          `json:"message_pt"`
		Details   map[string]any  `json:"details"`
		Results   []opResult      `json:"results"`
	}
	_ = json.Unmarshal(body, &env)
	var ce *cliErr
	if len(env.Error) > 0 {
		var obj cliErr
		var s string
		switch {
		case json.Unmarshal(env.Error, &obj) == nil && obj.Code != "":
			ce = newCliErr(obj.Code, obj.MessagePT, obj.Details)
		case json.Unmarshal(env.Error, &s) == nil && s != "":
			// The executor's whole-request error (§10.3) and every other
			// route: flat {"error":"<code>","message_pt"|"detail",…}.
			ce = newCliErr(s, firstNonEmpty(env.MessagePT, env.Detail), env.Details)
		}
	}
	if ce == nil && env.Code != "" {
		ce = newCliErr(env.Code, env.MessagePT, env.Details)
	}
	var resp *opResponse
	if len(env.Results) > 0 {
		resp = &opResponse{Results: env.Results}
		if ce == nil {
			ce = resp.firstFailure()
		}
	}
	if ce == nil {
		code := "internal"
		switch status {
		case http.StatusForbidden:
			code = "forbidden"
		case http.StatusNotFound:
			code = "not_found"
		case http.StatusConflict:
			code = "conflict"
		case http.StatusUnprocessableEntity, http.StatusBadRequest:
			code = "invalid_args"
		case http.StatusTooManyRequests:
			code = "rate_limited"
		case http.StatusGone:
			code = "resync_required"
		}
		ce = &cliErr{Code: code, MessagePT: fmt.Sprintf("%s (HTTP %d)", defaultMessagePT[code], status), msgEN: fmt.Sprintf("%s (HTTP %d)", defaultMessageEN[code], status)}
	}
	ce = normalizeCode(ce, status, body)
	if status == http.StatusTooManyRequests || ce.Code == "rate_limited" {
		if ra := h.Get("Retry-After"); ra != "" {
			if ce.Details == nil {
				ce.Details = map[string]any{}
			}
			if n, err := strconv.Atoi(ra); err == nil {
				ce.Details["retry_after"] = n
			} else {
				ce.Details["retry_after"] = ra
			}
		}
	}
	return ce, resp
}

// normalizeCode maps a code outside the §6 / §13.2 vocabulary to one by
// HTTP status, so the exit code follows §13.1. The route guards in front
// of the executor answer with their own codes (`403 capability_missing`
// for a book the caller cannot read, `400 invalid_vault_id`); the
// server's code is kept in details.server_code, and the guard's other
// fields (`capability`) join details.
func normalizeCode(ce *cliErr, status int, body []byte) *cliErr {
	if ce.Code == "folder_declassify" {
		// SPEC-ENTERPRISE §8.8: a move out of a restriction without
		// folder.manage; the server code stays in details
		out := newCliErrK("forbidden", i18n.EntDeclassify, map[string]any{"server_code": ce.Code})
		for k, v := range ce.Details {
			out.Details[k] = v
		}
		return out
	}
	if _, known := defaultMessagePT[ce.Code]; known {
		return ce
	}
	code := ""
	switch status {
	case http.StatusForbidden:
		code = "forbidden"
	case http.StatusNotFound:
		code = "not_found"
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		code = "invalid_args"
	case http.StatusConflict:
		code = "conflict"
	case http.StatusTooManyRequests:
		code = "rate_limited"
	}
	if code == "" {
		return ce
	}
	d := map[string]any{"server_code": ce.Code}
	var top map[string]any
	if json.Unmarshal(body, &top) == nil {
		for k, v := range top {
			switch k {
			case "error", "detail", "message_pt", "details", "results", "code":
			default:
				d[k] = v
			}
		}
	}
	for k, v := range ce.Details {
		d[k] = v
	}
	msg, en := ce.MessagePT, ce.msgEN
	if msg == "" || msg == defaultMessagePT["internal"] {
		msg, en = defaultMessagePT[code], defaultMessageEN[code]
	}
	out := newCliErr(code, msg, d)
	out.msgEN = en
	return out
}

// failure is decodeFailure with the agent token's own wording for a 401
// (an lpk_ is never fixed by lumi login).
func (s *opSession) failure(status int, h http.Header, body []byte) (*cliErr, *opResponse) {
	ce, resp := decodeFailure(status, h, body)
	if status == http.StatusUnauthorized && s.bearer {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		k := i18n.CliRemoteAgentTokenUnknown
		if e.Error == "token_expired" {
			k = i18n.ErrCodeTokenExpired
		}
		ce = newCliErrK("auth", k, map[string]any{"server": s.server, "server_code": e.Error})
	}
	return ce, resp
}

// ---- executor ---------------------------------------------------------------

// execRemote runs an op on a bound book through POST /api/vaults/:vault/ops.
// A note named by an id this device cached that the server no longer
// knows (the note was deleted and recreated, e.g. a rebuilt book, and the
// sync cache still maps its path to the old id) is retried once by its
// book path, which the executor resolves for every kind (.md, .canvas).
func execRemote(inv *opInvocation, t *opTarget) (*opResponse, *cliErr) {
	resp, cerr := execRemoteOnce(inv, t)
	if cerr != nil && cerr.Code == "not_found" && inv.op.Scope == "note" && t.noteID != "" && t.rel != "" {
		byPath := *t
		byPath.noteID = ""
		return execRemoteOnce(inv, &byPath)
	}
	return resp, cerr
}

func execRemoteOnce(inv *opInvocation, t *opTarget) (*opResponse, *cliErr) {
	s, cerr := bookSession(t.book, inv.account, inv.auth)
	if cerr != nil {
		return nil, cerr
	}
	op := map[string]any{"op": inv.op.Name, "args": inv.args}
	if inv.op.Scope == "note" {
		op["note"] = t.noteRef()
	}
	key := newULID()
	calls := []any{op}
	for _, a := range inv.more {
		calls = append(calls, map[string]any{"op": inv.op.Name, "args": a})
	}
	body := map[string]any{"idempotency_key": key, "dry_run": inv.dryRun, "ops": calls}
	if inv.confirm != "" {
		body["confirm_token"] = inv.confirm
	}
	if inv.includeEdits {
		body["include_edits"] = true
	}
	// The server writes markdown links by default; only a wiki choice is
	// sent, and only for ops that write links (older servers refuse the
	// unknown field).
	if inv.linkStyle == "wiki" && writesLinks[inv.op.Name] {
		body["link_style"] = "wiki"
	}
	var data []byte
	for waited := false; ; {
		status, h, d, cerr := s.do(http.MethodPost, "/api/vaults/"+t.book.VaultID+"/ops", body)
		if cerr != nil {
			return nil, cerr
		}
		if status == http.StatusOK || status == http.StatusMultiStatus {
			data = d
			break
		}
		ce, resp := s.failure(status, h, d)
		// SPEC-AI §6.3: a harness that can wait for a person (lumi mcp)
		// polls the confirmation and re-sends the SAME request (same
		// idempotency key, same body) with the confirm token, once.
		if ce.Code == "needs_confirmation" && inv.waitConfirm != nil && s.bearer {
			if waited {
				return resp, newCliErrK("confirmation_expired", i18n.CliRemoteConfirmStale, nil)
			}
			tok, _ := ce.Details["confirm_token"].(string)
			if tok == "" {
				return resp, ce
			}
			if werr := inv.waitConfirm(s, ce); werr != nil {
				return resp, werr
			}
			body["confirm_token"] = tok
			waited = true
			continue
		}
		return resp, ce
	}
	var resp opResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, newCliErrK("internal", i18n.CliBadServerResponse, nil, err.Error())
	}
	resp.DryRun = resp.DryRun || inv.dryRun
	for i := range resp.Results {
		resp.Results[i].Op = inv.op.Name
		if resp.Results[i].Note == "" && inv.op.Scope == "note" {
			resp.Results[i].Note = t.rel
		}
	}
	if resp.ChangesetID != "" && !inv.dryRun {
		_ = saveChangeset(&localChangeset{ID: resp.ChangesetID, CreatedAt: time.Now().UTC(),
			Server: s.server, Account: s.user, Vault: t.book.VaultID, Book: t.book.ID, Ops: []string{inv.op.Name}})
	}
	return &resp, nil
}

// revertRemote is POST /api/changesets/:id/revert (SPEC-OPS §12).
func revertRemote(s *opSession, id string) (*opResponse, *cliErr) {
	status, h, data, cerr := s.do(http.MethodPost, "/api/changesets/"+id+"/revert", map[string]any{})
	if cerr != nil {
		return nil, cerr
	}
	if status != http.StatusOK && status != http.StatusMultiStatus {
		ce, resp := s.failure(status, h, data)
		return resp, ce
	}
	var resp opResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, newCliErrK("internal", i18n.CliBadServerResponse, nil, err.Error())
	}
	return &resp, nil
}

// writesLinks are the ops whose planners write links (ctx.link_style).
var writesLinks = map[string]bool{"card.promote": true}
