package main

// `lumi ai` (docs/SPEC-AI.md): the human side of the AI layer, always with
// the user's TUI session (client kind tui), never with an lpk_ token.
//
//	lumi ai token create|list|revoke   agent tokens for lumi mcp (§2)
//	lumi ai pending|approve|deny       human-only confirmations (§6.3, §6.4)
//	lumi ai policy <book> [off|read|on|default]   a book's ai_policy (§4)
//	lumi ai consent list|set|erase|export         the consent ledger (§5)
//
// approve and deny read the decision from the controlling terminal
// (/dev/tty) and refuse when stdin or the terminal is not interactive: an
// agent's shell tool has neither, so a model cannot approve its own
// request even if it can run this binary.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
)

func aiUsage() string { return i18n.T(i18n.CliUsageAi) }

// Test hooks: the controlling terminal and whether stdin is one.
var (
	aiOpenTTY                 = openControllingTTY
	aiStdinIsTTY              = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
	aiStdin         io.Reader = os.Stdin
	aiInteractiveIn           = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) }
)

// ttyHandle is the controlling terminal: prompts go out, the answer comes in.
type ttyHandle struct {
	in     io.Reader
	out    io.Writer
	closer func()
}

// openControllingTTY opens /dev/tty (CONIN$/CONOUT$ on Windows) and
// insists it is a terminal.
func openControllingTTY() (*ttyHandle, error) {
	if runtime.GOOS == "windows" {
		in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
		if err != nil {
			in.Close()
			return nil, err
		}
		if !term.IsTerminal(int(in.Fd())) {
			in.Close()
			out.Close()
			return nil, errors.New(i18n.T(i18n.CliAINotTerminalConin))
		}
		return &ttyHandle{in: in, out: out, closer: func() { in.Close(); out.Close() }}, nil
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	if !term.IsTerminal(int(f.Fd())) {
		f.Close()
		return nil, errors.New(i18n.T(i18n.CliAINotTerminalTTY))
	}
	return &ttyHandle{in: f, out: f, closer: func() { f.Close() }}, nil
}

// aiOpts are the flags every `lumi ai` verb shares.
type aiOpts struct {
	server  string
	account string
	jsonOut bool
	rest    []string
	// verb-specific
	name, runtime, provider, ttl, consent, out string
	books, scopes                              []string
	allBooks, save, noSave, all, yes           bool
}

func parseAIFlags(args []string) (*aiOpts, *cliErr) {
	o := &aiOpts{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") || a == "--" {
			o.rest = append(o.rest, a)
			continue
		}
		name, val, hasVal := strings.Cut(a, "=")
		next := func() (string, *cliErr) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", usageErrK(i18n.CliErrFlagNeedsValuePT, name)
			}
			i++
			return args[i], nil
		}
		var v string
		var cerr *cliErr
		switch name {
		case "--json":
			o.jsonOut = true
			continue
		case "--all-books":
			o.allBooks = true
			continue
		case "--save":
			o.save = true
			continue
		case "--no-save":
			o.noSave = true
			continue
		case "--all":
			o.all = true
			continue
		case "--yes":
			o.yes = true
			continue
		case "--token":
			return nil, usageErrK(i18n.CliAISessionOnly)
		case "--server", "--account", "--name", "--runtime", "--provider", "--ttl", "--consent", "--out", "--book", "--scope":
			if v, cerr = next(); cerr != nil {
				return nil, cerr
			}
		default:
			return nil, usageErrK(i18n.CliAIUnknownOpt, a)
		}
		switch name {
		case "--server":
			o.server = v
		case "--account":
			o.account = v
		case "--name":
			o.name = v
		case "--runtime":
			o.runtime = v
		case "--provider":
			o.provider = v
		case "--ttl":
			o.ttl = v
		case "--consent":
			o.consent = v
		case "--out":
			o.out = v
		case "--book":
			o.books = append(o.books, v)
		case "--scope":
			for _, s := range strings.Split(v, ",") {
				if s = strings.TrimSpace(s); s != "" {
					o.scopes = append(o.scopes, s)
				}
			}
		}
	}
	if o.save && o.noSave {
		return nil, usageErrK(i18n.CliAISaveBoth)
	}
	if o.allBooks && len(o.books) > 0 {
		return nil, usageErrK(i18n.CliAIBookBoth)
	}
	return o, nil
}

// runAICmd dispatches `lumi ai …`.
func runAICmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, aiUsage())
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	verb, rest := args[0], args[1:]
	if verb == "token" || verb == "consent" {
		if len(rest) == 0 {
			fmt.Fprint(stderr, aiUsage())
			return 2
		}
		verb, rest = verb+" "+rest[0], rest[1:]
	}
	o, cerr := parseAIFlags(rest)
	if cerr != nil {
		return emit(stdout, stderr, false, nil, cerr, nil)
	}
	switch verb {
	case "token create":
		return aiTokenCreate(o, stdout, stderr)
	case "token list":
		return aiTokenList(o, stdout, stderr)
	case "token revoke":
		return aiTokenRevoke(o, stdout, stderr)
	case "pending":
		return aiPending(o, stdout, stderr)
	case "approve":
		return aiDecide(o, true, stdout, stderr)
	case "deny":
		return aiDecide(o, false, stdout, stderr)
	case "policy":
		return aiPolicy(o, stdout, stderr)
	case "consent list":
		return aiConsentList(o, stdout, stderr)
	case "consent set":
		return aiConsentSet(o, stdout, stderr)
	case "consent erase":
		return aiConsentErase(o, stdout, stderr)
	case "consent export":
		return aiConsentExport(o, stdout, stderr)
	}
	return emit(stdout, stderr, o.jsonOut, nil, usageErrK(i18n.CliAIUnknownVerb, verb), nil)
}

// ---- session ------------------------------------------------------------------

// aiBook is a registry book bound to a server.
func aiBook(ref string) (*books.Book, *cliErr) {
	st, err := books.Open()
	if err != nil {
		return nil, newCliErrK("internal", i18n.CliBooksYamlErr, nil, err.Error())
	}
	b := st.Registry.Find(ref)
	if b == nil {
		return nil, newCliErrK("not_found", i18n.CliAINoBookNamed, nil, quote(ref))
	}
	if !b.IsBound() || b.VaultID == "" {
		return nil, usageErrK(i18n.CliAILocalBook, quote(b.Name))
	}
	cp := *b
	return &cp, nil
}

// aiSessionFor picks the server (--server, else the books' server, else
// the only signed-in account) and returns the TUI session for it.
func aiSessionFor(o *aiOpts, bs []*books.Book) (*opSession, *cliErr) {
	server, user := o.server, o.account
	for _, b := range bs {
		if server == "" {
			server = b.ServerURL
			if user == "" {
				user = b.Account
			}
		} else if serverKey(server) != serverKey(b.ServerURL) {
			return nil, usageErrK(i18n.CliAIDifferentServers, server, b.ServerURL)
		}
	}
	if server == "" {
		f, err := account.Load()
		if err != nil {
			return nil, newCliErrK("internal", i18n.CliAccountsYamlErr, nil, err.Error())
		}
		seen := map[string]bool{}
		var servers []string
		for _, a := range f.Accounts {
			if a.Token != "" && !seen[serverKey(a.Server)] {
				seen[serverKey(a.Server)] = true
				servers = append(servers, a.Server)
			}
		}
		switch len(servers) {
		case 0:
			return nil, newCliErrK("auth", i18n.CliAINoSession, nil)
		case 1:
			server = servers[0]
		default:
			sort.Strings(servers)
			return nil, usageErrK(i18n.CliAIManyServers, strings.Join(servers, ", "))
		}
	}
	return sessionFor(server, user)
}

// aiCall sends one session request and decodes a 2xx JSON body into out.
func aiCall(s *opSession, method, path string, body, out any) *cliErr {
	status, h, data, cerr := s.do(method, path, body)
	if cerr != nil {
		return cerr
	}
	if status < 200 || status > 299 {
		ce, _ := decodeFailure(status, h, data)
		if ce.MessagePT == "" || strings.HasPrefix(ce.MessagePT, defaultMessagePT[ce.Code]+" (HTTP") {
			var e struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(data, &e) == nil && e.Message != "" {
				ce.MessagePT = e.Message
			}
		}
		return ce
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return newCliErrK("internal", i18n.CliBadResponse, nil, err.Error())
		}
	}
	return nil
}

// bookNames maps vault ids to registry book names (for display).
func bookNames() map[string]string {
	out := map[string]string{}
	if st, err := books.Open(); err == nil {
		for _, b := range st.Registry.Books {
			if b.VaultID != "" {
				out[b.VaultID] = b.Name
			}
		}
	}
	return out
}

func nameOrID(names map[string]string, id string) string {
	if n := names[id]; n != "" {
		return n
	}
	return id
}

// ---- tokens --------------------------------------------------------------------

// agentTokenView is GET /api/agent-tokens's row.
type agentTokenView struct {
	ID         string     `json:"id"`
	Prefix     string     `json:"prefix"`
	Name       string     `json:"name"`
	Runtime    string     `json:"runtime"`
	Provider   string     `json:"provider"`
	Books      any        `json:"books"`
	Scope      []string   `json:"scope"`
	Origin     string     `json:"origin"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Active     bool       `json:"active"`
}

func (v agentTokenView) booksText(names map[string]string) string {
	switch b := v.Books.(type) {
	case string:
		if b == "*" {
			return i18n.T(i18n.CliAIAllBooks)
		}
		return b
	case []any:
		var out []string
		for _, x := range b {
			out = append(out, nameOrID(names, fmt.Sprint(x)))
		}
		return strings.Join(out, ", ")
	}
	return "-"
}

// parseTTL reads "90d" / "90" (days, 1–365).
func parseTTL(s string) (int, *cliErr) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "d"))
	if err != nil || n < 1 || n > 365 {
		return 0, usageErrK(i18n.CliAIBadTTL, s)
	}
	return n, nil
}

var validScopes = map[string]bool{"read": true, "write": true, "destructive": true}

func aiTokenCreate(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if strings.TrimSpace(o.name) == "" {
		return fail(usageErrK(i18n.CliAINeedsName))
	}
	if o.runtime == "" {
		o.runtime = "mcp"
	}
	if len(o.books) == 0 && !o.allBooks {
		return fail(usageErrK(i18n.CliAINeedsBooks))
	}
	if len(o.scopes) == 0 {
		o.scopes = []string{"write"}
	}
	for _, s := range o.scopes {
		if !validScopes[s] {
			return fail(usageErrK(i18n.CliAIBadScope, s))
		}
	}
	days, cerr := parseTTL(o.ttl)
	if cerr != nil {
		return fail(cerr)
	}
	switch o.consent {
	case "", "always", "once", "never", "skip":
	default:
		return fail(usageErrK(i18n.CliAIBadConsentFlag))
	}
	var bs []*books.Book
	var ids []string
	for _, r := range o.books {
		b, cerr := aiBook(r)
		if cerr != nil {
			return fail(cerr)
		}
		bs = append(bs, b)
		ids = append(ids, b.VaultID)
	}
	s, cerr := aiSessionFor(o, bs)
	if cerr != nil {
		return fail(cerr)
	}
	body := map[string]any{"name": o.name, "runtime": o.runtime, "scope": o.scopes}
	if o.allBooks {
		body["books"] = "*"
	} else {
		body["books"] = ids
	}
	if o.provider != "" {
		body["provider"] = o.provider
	}
	if days > 0 {
		body["expires_in_days"] = days
	}
	var res struct {
		Token      string         `json:"token"`
		AgentToken agentTokenView `json:"agent_token"`
	}
	if cerr := aiCall(s, http.MethodPost, "/api/agent-tokens", body, &res); cerr != nil {
		return fail(cerr)
	}
	if !strings.HasPrefix(res.Token, "lpk_") {
		return fail(newCliErrK("internal", i18n.CliAINoTokenReturned, nil))
	}
	// the secret: once, on stdout (JSON mode: inside the envelope)
	info := stderr
	if !o.jsonOut {
		fmt.Fprintln(stdout, res.Token)
	}
	names := bookNames()
	v := res.AgentToken
	fmt.Fprintf(info, i18n.T(i18n.CliAITokenCreated),
		v.Name, v.Prefix, v.Origin, strings.Join(v.Scope, ","), v.booksText(names), v.ExpiresAt.Local().Format("2006-01-02"))

	saved := ""
	if o.runtime == "mcp" {
		save := o.save
		if !save && !o.noSave && aiInteractiveIn() {
			save = askYesNo(info, i18n.T(i18n.CliAISavePrompt), true)
		}
		if save {
			p, err := saveAgentToken(s.server, res.Token)
			if err != nil {
				return fail(newCliErrK("internal", i18n.CliAISaveFailed, nil, err.Error()))
			}
			saved = p
			fmt.Fprintf(info, i18n.T(i18n.CliAISavedAt), p)
		} else if !o.jsonOut {
			fmt.Fprintln(info, i18n.T(i18n.CliAINotSaved))
		}
	}

	// SPEC-AI §4.2/§5: minting is not consent; offer it right away.
	consent := o.consent
	if consent == "" && aiInteractiveIn() {
		consent = askConsent(info, v.Provider)
	}
	var consents []any
	if consent != "" && consent != "skip" {
		targets := []*string{nil}
		if !o.allBooks {
			targets = targets[:0]
			for _, id := range ids {
				id := id
				targets = append(targets, &id)
			}
		}
		for _, vid := range targets {
			var row map[string]any
			req := map[string]any{"provider": v.Provider, "vault_id": vid, "scope": consent}
			if cerr := aiCall(s, http.MethodPut, "/api/ai/consents", req, &row); cerr != nil {
				return fail(cerr)
			}
			consents = append(consents, row)
		}
		fmt.Fprintf(info, i18n.T(i18n.CliAIConsentFor), v.Provider, consentPT(consent))
	}
	if o.jsonOut {
		data := map[string]any{"token": res.Token, "agent_token": v}
		if saved != "" {
			data["saved_to"] = saved
		}
		if consents != nil {
			data["consents"] = consents
		}
		return emit(stdout, stderr, true, data, nil, nil)
	}
	return 0
}

func consentPT(s string) string {
	switch s {
	case "always":
		return i18n.T(i18n.CliAIConsentAlways)
	case "once":
		return i18n.T(i18n.CliAIConsentOnce)
	case "never":
		return i18n.T(i18n.CliAIConsentNever)
	}
	return s
}

// reasonsText renders the confirmation reasons in the interface language.
func reasonsText(rs []string) string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		switch r {
		case "destructive":
			out = append(out, i18n.T(i18n.CliAIReasonDestructive))
		case "tainted":
			out = append(out, i18n.T(i18n.CliAIReasonTainted))
		default:
			out = append(out, r)
		}
	}
	return strings.Join(out, "; ")
}

// askYesNo asks on out and reads one line from aiStdin.
func askYesNo(out io.Writer, prompt string, def bool) bool {
	fmt.Fprint(out, prompt)
	line, _ := bufio.NewReader(aiStdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "":
		return def
	case "s", "sim", "y", "yes":
		return true
	}
	return false
}

// askConsent is the §5 prompt.
func askConsent(out io.Writer, provider string) string {
	fmt.Fprintln(out, i18n.T(i18n.CliAIConsentAsk, provider))
	fmt.Fprint(out, i18n.T(i18n.CliAIConsentChoices))
	line, _ := bufio.NewReader(aiStdin).ReadString('\n')
	switch a := strings.ToLower(strings.TrimSpace(line)); {
	case a == "sempre", a == "always", a == "s" && i18n.IsPT(), a == "a" && !i18n.IsPT():
		return "always"
	case a == "u", a == "uma", a == "once", a == "o" && !i18n.IsPT():
		return "once"
	case a == "n", a == "não", a == "nao", a == "no", a == "never":
		return "never"
	}
	return "skip"
}

// agentTokenEntry is one row of agent-tokens.yaml (see agentTokensDoc).
type agentTokenEntry struct {
	Server string `yaml:"server"`
	Token  string `yaml:"token"`
}

// saveAgentToken writes (or replaces) the server's token in
// agent-tokens.yaml, 0600, atomically. lumi mcp uses one token per server.
func saveAgentToken(server, token string) (string, error) {
	return editAgentTokens(func(es []agentTokenEntry) []agentTokenEntry {
		out := es[:0]
		for _, e := range es {
			if serverKey(e.Server) != serverKey(server) {
				out = append(out, e)
			}
		}
		return append(out, agentTokenEntry{Server: serverKey(server), Token: token})
	})
}

// forgetAgentToken removes a saved token by its display prefix (lpk_XXXXXXXX).
func forgetAgentToken(server, prefix string) (bool, error) {
	removed := false
	p, err := agentTokensFile()
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(p); err != nil {
		return false, nil
	}
	_, err = editAgentTokens(func(es []agentTokenEntry) []agentTokenEntry {
		out := es[:0]
		for _, e := range es {
			if prefix != "" && serverKey(e.Server) == serverKey(server) && strings.HasPrefix(e.Token, prefix) {
				removed = true
				continue
			}
			out = append(out, e)
		}
		return out
	})
	return removed, err
}

func editAgentTokens(fn func([]agentTokenEntry) []agentTokenEntry) (string, error) {
	p, err := agentTokensFile()
	if err != nil {
		return "", err
	}
	var doc struct {
		Tokens []agentTokenEntry `yaml:"tokens"`
	}
	if data, err := os.ReadFile(p); err == nil {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return "", fmt.Errorf("%s: %w", p, err)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	doc.Tokens = fn(doc.Tokens)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	out = append([]byte("# lumi agent tokens (lpk_) for lumi mcp. DO NOT share. docs/SPEC-AI.md; lumi ai token create.\n"), out...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".agent-tokens-*.yaml")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return "", err
	}
	return p, nil
}

func listAgentTokens(s *opSession) ([]agentTokenView, *cliErr) {
	var res struct {
		Tokens []agentTokenView `json:"agent_tokens"`
	}
	if cerr := aiCall(s, http.MethodGet, "/api/agent-tokens", nil, &res); cerr != nil {
		return nil, cerr
	}
	return res.Tokens, nil
}

func aiTokenList(o *aiOpts, stdout, stderr io.Writer) int {
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return emit(stdout, stderr, o.jsonOut, nil, cerr, nil)
	}
	ts, cerr := listAgentTokens(s)
	names := bookNames()
	return emit(stdout, stderr, o.jsonOut, map[string]any{"agent_tokens": ts}, cerr, func(w io.Writer) {
		if len(ts) == 0 {
			fmt.Fprintln(w, i18n.T(i18n.CliAINoTokens))
			return
		}
		for _, t := range ts {
			state := i18n.T(i18n.CliCalActive)
			if t.RevokedAt != nil {
				state = i18n.T(i18n.CliCalRevoked)
			} else if !t.Active {
				state = i18n.T(i18n.CliAIExpired)
			}
			used := i18n.T(i18n.CliAINeverUsed)
			if t.LastUsedAt != nil {
				used = i18n.T(i18n.CliAIUsedAt, t.LastUsedAt.Local().Format("2006-01-02 15:04"))
			}
			fmt.Fprintf(w, i18n.T(i18n.CliAITokenRow), t.ID, t.Prefix, t.Name, t.Origin,
				strings.Join(t.Scope, ","), t.booksText(names), t.ExpiresAt.Local().Format("2006-01-02"), used, state)
		}
	})
}

func aiTokenRevoke(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if len(o.rest) != 1 {
		return fail(usageErrK(i18n.CliAIRevokeUsage))
	}
	ref := o.rest[0]
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return fail(cerr)
	}
	ts, cerr := listAgentTokens(s)
	if cerr != nil {
		return fail(cerr)
	}
	var hit []agentTokenView
	for _, t := range ts {
		if t.ID == ref || (len(ref) >= 6 && (strings.HasPrefix(t.ID, ref) || strings.HasPrefix(t.Prefix, ref) || strings.HasPrefix(ref, t.Prefix))) {
			hit = append(hit, t)
		}
	}
	switch len(hit) {
	case 0:
		return fail(newCliErrK("not_found", i18n.CliAINoToken, nil, quote(ref)))
	case 1:
	default:
		return fail(newCliErrK("ambiguous", i18n.CliAIAmbiguousToken, nil, quote(ref)))
	}
	t := hit[0]
	if cerr := aiCall(s, http.MethodDelete, "/api/agent-tokens/"+url.PathEscape(t.ID), nil, nil); cerr != nil {
		return fail(cerr)
	}
	removed, _ := forgetAgentToken(s.server, t.Prefix)
	return emit(stdout, stderr, o.jsonOut, map[string]any{"revoked": t.ID, "removed_from_file": removed}, nil, func(w io.Writer) {
		if removed {
			fmt.Fprintln(w, i18n.T(i18n.CliAITokenRevokedRemoved, t.Name, t.Prefix))
		} else {
			fmt.Fprintln(w, i18n.T(i18n.CliAITokenRevoked, t.Name, t.Prefix))
		}
	})
}

// ---- confirmations ---------------------------------------------------------------

func aiPending(o *aiOpts, stdout, stderr io.Writer) int {
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return emit(stdout, stderr, o.jsonOut, nil, cerr, nil)
	}
	var res struct {
		Confirmations []confirmStatus `json:"confirmations"`
	}
	cerr = aiCall(s, http.MethodGet, "/api/ai/confirmations", nil, &res)
	if res.Confirmations == nil {
		res.Confirmations = []confirmStatus{}
	}
	names := bookNames()
	return emit(stdout, stderr, o.jsonOut, map[string]any{"confirmations": res.Confirmations}, cerr, func(w io.Writer) {
		if len(res.Confirmations) == 0 {
			fmt.Fprintln(w, i18n.T(i18n.CliAINothingPending))
			return
		}
		for _, c := range res.Confirmations {
			fmt.Fprintf(w, i18n.T(i18n.CliAIPendingRow), c.ID, nameOrID(names, c.VaultID),
				strings.Join(c.Summary.Ops, ", "), strings.Join(c.Summary.Notes, ", "), reasonsText(c.Reasons),
				max(0, int(time.Until(c.ExpiresAt).Seconds())))
		}
		fmt.Fprintln(w, i18n.T(i18n.CliAIDecideWith))
	})
}

// aiDecide is approve/deny: a person, at a real terminal, types sim.
func aiDecide(o *aiOpts, approve bool, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	verb := "approve"
	if !approve {
		verb = "deny"
	}
	if len(o.rest) != 1 {
		return fail(usageErrK(i18n.CliAIIDUsage, verb))
	}
	id := o.rest[0]
	// SPEC-AI §6.4: the decision comes from /dev/tty, and only when stdin
	// is a terminal too: an agent's shell tool has neither.
	if !aiStdinIsTTY() {
		return fail(newCliErr("not_a_terminal", "", nil))
	}
	tty, err := aiOpenTTY()
	if err != nil {
		return fail(newCliErr("not_a_terminal", defaultMessagePT["not_a_terminal"]+" ("+err.Error()+")", nil))
	}
	defer tty.closer()
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return fail(cerr)
	}
	c, cerr := getConfirmation(s, id)
	if cerr != nil {
		return fail(cerr)
	}
	if c.Status != "pending" {
		code := "conflict"
		if c.Status == "expired" {
			code = "confirmation_expired"
		}
		return fail(newCliErrK(code, i18n.CliAINotPending, map[string]any{"status": c.Status}, id, c.Status))
	}
	names := bookNames()
	tokenName := c.TokenID
	if ts, cerr := listAgentTokens(s); cerr == nil {
		for _, t := range ts {
			if t.ID == c.TokenID {
				tokenName = fmt.Sprintf("%q (%s)", t.Name, t.Origin)
			}
		}
	}
	w := tty.out
	fmt.Fprint(w, i18n.T(i18n.CliAIWantsChange))
	fmt.Fprintf(w, i18n.T(i18n.CliAIRowToken), tokenName)
	fmt.Fprintf(w, i18n.T(i18n.CliAIRowBook), nameOrID(names, c.VaultID))
	fmt.Fprintf(w, i18n.T(i18n.CliAIRowOps), strings.Join(c.Summary.Ops, ", "))
	fmt.Fprintf(w, i18n.T(i18n.CliAIRowNotes), strings.Join(c.Summary.Notes, ", "))
	fmt.Fprintf(w, i18n.T(i18n.CliAIReasonsLine), reasonsText(c.Reasons))
	if c.Summary.AddsRemoteURLs {
		fmt.Fprint(w, i18n.T(i18n.CliAIExternalLink))
	}
	fmt.Fprintf(w, i18n.T(i18n.CliAIExpiresIn), max(0, int(time.Until(c.ExpiresAt).Seconds())))
	action := i18n.T(i18n.CliAIApprove)
	if !approve {
		action = i18n.T(i18n.CliAIDeny)
	}
	fmt.Fprint(w, i18n.T(i18n.CliAITypeYes, action))
	line, _ := bufio.NewReader(tty.in).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(line)); a != "sim" && a != i18n.T(i18n.CliAIYesWord) {
		fmt.Fprintln(w, i18n.T(i18n.CliAINothingDecided))
		return fail(newCliErrK("usage", i18n.CliAINothingDecidedErr, nil))
	}
	var v confirmStatus
	if cerr := aiCall(s, http.MethodPost, "/api/ai/confirmations/"+url.PathEscape(id)+"/"+verb, map[string]any{}, &v); cerr != nil {
		return fail(cerr)
	}
	return emit(stdout, stderr, o.jsonOut, v, nil, func(w io.Writer) {
		if approve {
			fmt.Fprintf(w, i18n.T(i18n.CliAIApproved), id)
		} else {
			fmt.Fprintf(w, i18n.T(i18n.CliAIDeclined), id)
		}
	})
}

// ---- policy ----------------------------------------------------------------------

func aiPolicy(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if len(o.rest) < 1 || len(o.rest) > 2 {
		return fail(usageErrK(i18n.CliAIPolicyUsage))
	}
	b, cerr := aiBook(o.rest[0])
	if cerr != nil {
		return fail(cerr)
	}
	s, cerr := aiSessionFor(o, []*books.Book{b})
	if cerr != nil {
		return fail(cerr)
	}
	path := "/api/vaults/" + url.PathEscape(b.VaultID) + "/ai-policy"
	var v struct {
		Policy        *string    `json:"policy"`
		Effective     string     `json:"effective"`
		Shared        bool       `json:"shared"`
		SetByUsername string     `json:"set_by_username"`
		SetAt         *time.Time `json:"set_at"`
	}
	if len(o.rest) == 2 {
		var p any
		switch strings.ToLower(o.rest[1]) {
		case "off", "desligada":
			p = "off"
		case "read", "leitura":
			p = "read"
		case "on", "allowed", "ligada":
			p = "allowed"
		case "default", "padrão", "padrao", "null":
			p = nil
		default:
			return fail(usageErrK(i18n.CliAIBadPolicy, o.rest[1]))
		}
		cerr = aiCall(s, http.MethodPut, path, map[string]any{"policy": p}, &v)
	} else {
		cerr = aiCall(s, http.MethodGet, path, nil, &v)
	}
	return emit(stdout, stderr, o.jsonOut, v, cerr, func(w io.Writer) {
		stored := "padrão"
		if v.Policy != nil {
			stored = *v.Policy
		}
		kind := i18n.T(i18n.CliAIPersonal)
		if v.Shared {
			kind = i18n.T(i18n.CliAIShared)
		}
		fmt.Fprintf(w, i18n.T(i18n.CliAIPolicyLine), b.Name, kind, policyPT(v.Effective), stored)
		if v.SetByUsername != "" {
			fmt.Fprintf(w, i18n.T(i18n.CliAIPolicyBy), v.SetByUsername)
		}
		fmt.Fprintln(w, ")")
		if v.Shared && v.Effective != "off" {
			fmt.Fprintf(w, i18n.T(i18n.CliAIMembersSee), v.SetByUsername, policyPT(v.Effective))
		}
	})
}

func policyPT(p string) string {
	switch p {
	case "off":
		return i18n.T(i18n.CliAIPolicyOff)
	case "read":
		return i18n.T(i18n.CliAIPolicyRead)
	case "allowed":
		return i18n.T(i18n.CliAIPolicyAllowed)
	}
	return p
}

// ---- consents ----------------------------------------------------------------------

type consentRow struct {
	ID        string     `json:"id"`
	Provider  string     `json:"provider"`
	VaultID   *string    `json:"vault_id"`
	Scope     string     `json:"scope"`
	UpdatedAt time.Time  `json:"updated_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func aiConsentList(o *aiOpts, stdout, stderr io.Writer) int {
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return emit(stdout, stderr, o.jsonOut, nil, cerr, nil)
	}
	var res struct {
		Rows []consentRow `json:"ai_consents"`
	}
	cerr = aiCall(s, http.MethodGet, "/api/ai/consents", nil, &res)
	if res.Rows == nil {
		res.Rows = []consentRow{}
	}
	names := bookNames()
	return emit(stdout, stderr, o.jsonOut, map[string]any{"ai_consents": res.Rows}, cerr, func(w io.Writer) {
		if len(res.Rows) == 0 {
			fmt.Fprintln(w, i18n.T(i18n.CliAINoConsents))
			return
		}
		for _, r := range res.Rows {
			where := i18n.T(i18n.CliAIAllMyBooks)
			if r.VaultID != nil {
				where = nameOrID(names, *r.VaultID)
			}
			exp := ""
			if r.ExpiresAt != nil {
				exp = i18n.T(i18n.CliAIUntil, r.ExpiresAt.Local().Format("15:04"))
			}
			fmt.Fprintf(w, "%s  %-10s %-24s %s%s\n", r.ID, r.Provider, where, consentPT(r.Scope), exp)
		}
	})
}

func aiConsentSet(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if len(o.rest) != 1 {
		return fail(usageErrK(i18n.CliAIConsentSetUsage))
	}
	scope := o.rest[0]
	if scope != "always" && scope != "once" && scope != "never" {
		return fail(usageErrK(i18n.CliAIBadConsent, scope))
	}
	if len(o.books) == 0 && !o.allBooks {
		return fail(usageErrK(i18n.CliAINeedsBookOrAll))
	}
	provider := o.provider
	if provider == "" {
		provider = "anthropic"
	}
	var bs []*books.Book
	for _, r := range o.books {
		b, cerr := aiBook(r)
		if cerr != nil {
			return fail(cerr)
		}
		bs = append(bs, b)
	}
	s, cerr := aiSessionFor(o, bs)
	if cerr != nil {
		return fail(cerr)
	}
	var rows []consentRow
	targets := []*string{nil}
	if !o.allBooks {
		targets = nil
		for _, b := range bs {
			id := b.VaultID
			targets = append(targets, &id)
		}
	}
	for _, vid := range targets {
		var row consentRow
		if cerr := aiCall(s, http.MethodPut, "/api/ai/consents", map[string]any{"provider": provider, "vault_id": vid, "scope": scope}, &row); cerr != nil {
			return fail(cerr)
		}
		rows = append(rows, row)
	}
	return emit(stdout, stderr, o.jsonOut, map[string]any{"ai_consents": rows}, nil, func(w io.Writer) {
		fmt.Fprintf(w, i18n.T(i18n.CliAIConsentForRows), provider, consentPT(scope), len(rows))
	})
}

func aiConsentErase(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	switch {
	case o.all && len(o.rest) == 0:
	case !o.all && len(o.rest) == 1:
	default:
		return fail(usageErrK(i18n.CliAIEraseUsage))
	}
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return fail(cerr)
	}
	if !o.all {
		if cerr := aiCall(s, http.MethodDelete, "/api/ai/consents/"+url.PathEscape(o.rest[0]), nil, nil); cerr != nil {
			return fail(cerr)
		}
		return emit(stdout, stderr, o.jsonOut, map[string]any{"erased": 1}, nil, func(w io.Writer) { fmt.Fprintln(w, i18n.T(i18n.CliAIConsentErased)) })
	}
	if !o.yes {
		if !aiInteractiveIn() {
			return fail(usageErrK(i18n.CliAIEraseAllNeedsYes))
		}
		if !askYesNo(stderr, i18n.T(i18n.CliAIEraseAllPrompt), false) {
			return fail(newCliErrK("usage", i18n.CliAINothingErased, nil))
		}
	}
	var res struct {
		Erased int `json:"erased"`
	}
	if cerr := aiCall(s, http.MethodDelete, "/api/ai/consents", nil, &res); cerr != nil {
		return fail(cerr)
	}
	return emit(stdout, stderr, o.jsonOut, res, nil, func(w io.Writer) { fmt.Fprintln(w, i18n.N(i18n.CliAIConsentsErased, res.Erased)) })
}

func aiConsentExport(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return fail(cerr)
	}
	var raw json.RawMessage
	if cerr := aiCall(s, http.MethodGet, "/api/ai/consents/export", nil, &raw); cerr != nil {
		return fail(cerr)
	}
	if o.out == "" {
		if o.jsonOut {
			return emit(stdout, stderr, true, raw, nil, nil)
		}
		stdout.Write(raw)
		fmt.Fprintln(stdout)
		return 0
	}
	if err := os.WriteFile(o.out, append(raw, '\n'), 0o600); err != nil {
		return fail(newCliErr("internal", err.Error(), nil))
	}
	return emit(stdout, stderr, o.jsonOut, map[string]any{"written": o.out}, nil, func(w io.Writer) { fmt.Fprintf(w, i18n.T(i18n.CliAIExportedTo), o.out) })
}
