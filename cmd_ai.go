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
)

const aiUsage = `lumi ai — tokens de IA, aprovações, política do livro e consentimento

Uso:
  lumi ai token create --name N [--runtime mcp] [--provider P]
                       (--book B… | --all-books) [--scope read|write|destructive]
                       [--ttl 90d] [--save | --no-save] [--consent always|once|never|skip]
  lumi ai token list
  lumi ai token revoke <id | prefixo>
  lumi ai pending                       confirmações esperando uma pessoa
  lumi ai approve <id>                  aprova (só num terminal de verdade; digite sim)
  lumi ai deny <id>                     recusa (idem)
  lumi ai policy <livro> [off|read|on|default]   ver ou mudar a política (admin do livro)
  lumi ai consent list
  lumi ai consent set [--book B | --all-books] [--provider P] always|once|never
  lumi ai consent erase <id> | --all [--yes]
  lumi ai consent export [--out arquivo.json]

Opções comuns: --server URL (qual servidor), --account U, --json.
Tudo aqui usa a sua sessão do terminal (lumi login), nunca um token lpk_.

Fluxo com o Claude Code:
  lumi ai token create --name "Claude Code" --book Pessoal --scope write --save
  claude mcp add lumi -- lumi mcp
  # quando a IA quiser apagar algo: aprove no app lumi ou com lumi ai approve <id>
`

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
			return nil, errors.New("CONIN$ não é um terminal")
		}
		return &ttyHandle{in: in, out: out, closer: func() { in.Close(); out.Close() }}, nil
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	if !term.IsTerminal(int(f.Fd())) {
		f.Close()
		return nil, errors.New("/dev/tty não é um terminal")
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
				return "", usageErr("%s precisa de um valor", name)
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
			return nil, usageErr("lumi ai usa a sua sessão; tokens nunca vêm da linha de comando")
		case "--server", "--account", "--name", "--runtime", "--provider", "--ttl", "--consent", "--out", "--book", "--scope":
			if v, cerr = next(); cerr != nil {
				return nil, cerr
			}
		default:
			return nil, usageErr("opção desconhecida %q (lumi ai --help)", a)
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
		return nil, usageErr("--save e --no-save juntos")
	}
	if o.allBooks && len(o.books) > 0 {
		return nil, usageErr("--book e --all-books juntos")
	}
	return o, nil
}

// runAICmd dispatches `lumi ai …`.
func runAICmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, aiUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	verb, rest := args[0], args[1:]
	if verb == "token" || verb == "consent" {
		if len(rest) == 0 {
			fmt.Fprint(stderr, aiUsage)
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
	return emit(stdout, stderr, o.jsonOut, nil, usageErr("verbo desconhecido %q (lumi ai --help)", verb), nil)
}

// ---- session ------------------------------------------------------------------

// aiBook is a registry book bound to a server.
func aiBook(ref string) (*books.Book, *cliErr) {
	st, err := books.Open()
	if err != nil {
		return nil, newCliErr("internal", "books.yaml: "+err.Error(), nil)
	}
	b := st.Registry.Find(ref)
	if b == nil {
		return nil, newCliErr("not_found", "nenhum livro chamado "+quote(ref)+" (lumi books list)", nil)
	}
	if !b.IsBound() || b.VaultID == "" {
		return nil, usageErr("o livro %s é local: a IA de livros locais roda só neste aparelho, sem token", quote(b.Name))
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
			return nil, usageErr("os livros são de servidores diferentes (%s, %s): um token vale para um servidor", server, b.ServerURL)
		}
	}
	if server == "" {
		f, err := account.Load()
		if err != nil {
			return nil, newCliErr("internal", "accounts.yaml: "+err.Error(), nil)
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
			return nil, newCliErr("auth", "nenhuma sessão neste terminal: rode lumi login <servidor>", nil)
		case 1:
			server = servers[0]
		default:
			sort.Strings(servers)
			return nil, usageErr("há sessões em vários servidores (%s): diga --server URL", strings.Join(servers, ", "))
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
			return newCliErr("internal", "resposta ilegível: "+err.Error(), nil)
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
			return "todos os livros"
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
		return 0, usageErr("--ttl %q: use dias, de 1d a 365d (ex.: 90d)", s)
	}
	return n, nil
}

var validScopes = map[string]bool{"read": true, "write": true, "destructive": true}

func aiTokenCreate(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if strings.TrimSpace(o.name) == "" {
		return fail(usageErr("diga --name (ex.: --name \"Claude Code no Mac\")"))
	}
	if o.runtime == "" {
		o.runtime = "mcp"
	}
	if len(o.books) == 0 && !o.allBooks {
		return fail(usageErr("diga quais livros o token alcança: --book B (repetível) ou --all-books"))
	}
	if len(o.scopes) == 0 {
		o.scopes = []string{"write"}
	}
	for _, s := range o.scopes {
		if !validScopes[s] {
			return fail(usageErr("--scope %q: use read, write ou destructive", s))
		}
	}
	days, cerr := parseTTL(o.ttl)
	if cerr != nil {
		return fail(cerr)
	}
	switch o.consent {
	case "", "always", "once", "never", "skip":
	default:
		return fail(usageErr("--consent: always, once, never ou skip"))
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
		return fail(newCliErr("internal", "o servidor não devolveu um token lpk_", nil))
	}
	// the secret: once, on stdout (JSON mode: inside the envelope)
	info := stderr
	if !o.jsonOut {
		fmt.Fprintln(stdout, res.Token)
	}
	names := bookNames()
	v := res.AgentToken
	fmt.Fprintf(info, "token %q criado (%s…, %s, escopo %s, %s, vence em %s). Ele aparece só agora.\n",
		v.Name, v.Prefix, v.Origin, strings.Join(v.Scope, ","), v.booksText(names), v.ExpiresAt.Local().Format("2006-01-02"))

	saved := ""
	if o.runtime == "mcp" {
		save := o.save
		if !save && !o.noSave && aiInteractiveIn() {
			save = askYesNo(info, "Gravar em ~/.config/lumi/agent-tokens.yaml para o lumi mcp usar? [S/n] ", true)
		}
		if save {
			p, err := saveAgentToken(s.server, res.Token)
			if err != nil {
				return fail(newCliErr("internal", "não consegui gravar o token: "+err.Error(), nil))
			}
			saved = p
			fmt.Fprintf(info, "gravado em %s (0600). Agora: claude mcp add lumi -- lumi mcp\n", p)
		} else if !o.jsonOut {
			fmt.Fprintln(info, "não gravado: guarde o token acima (ou rode de novo com --save).")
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
		fmt.Fprintf(info, "consentimento para %s: %s\n", v.Provider, consentPT(consent))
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
		return "sempre"
	case "once":
		return "só desta vez (1 hora)"
	case "never":
		return "não"
	}
	return s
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
	fmt.Fprintf(out, "Usar IA neste livro?\nO conteúdo das notas que a IA ler vai para %s. Você pode mudar isso a qualquer momento (lumi ai consent).\n", provider)
	fmt.Fprint(out, "[s] Sempre neste livro  [u] Só desta vez  [n] Não  [Enter] decidir depois: ")
	line, _ := bufio.NewReader(aiStdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "s", "sempre":
		return "always"
	case "u", "uma", "once":
		return "once"
	case "n", "não", "nao":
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
			fmt.Fprintln(w, "nenhum token de IA (lumi ai token create)")
			return
		}
		for _, t := range ts {
			state := "ativo"
			if t.RevokedAt != nil {
				state = "revogado"
			} else if !t.Active {
				state = "vencido"
			}
			used := "nunca usado"
			if t.LastUsedAt != nil {
				used = "usado " + t.LastUsedAt.Local().Format("2006-01-02 15:04")
			}
			fmt.Fprintf(w, "%s  %s…  %-20s %s  %s  %s  vence %s  %s  %s\n", t.ID, t.Prefix, t.Name, t.Origin,
				strings.Join(t.Scope, ","), t.booksText(names), t.ExpiresAt.Local().Format("2006-01-02"), used, state)
		}
	})
}

func aiTokenRevoke(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if len(o.rest) != 1 {
		return fail(usageErr("uso: lumi ai token revoke <id | prefixo>"))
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
		return fail(newCliErr("not_found", "nenhum token "+quote(ref)+" (lumi ai token list)", nil))
	case 1:
	default:
		return fail(newCliErr("ambiguous", quote(ref)+" corresponde a mais de um token: use o id completo", nil))
	}
	t := hit[0]
	if cerr := aiCall(s, http.MethodDelete, "/api/agent-tokens/"+url.PathEscape(t.ID), nil, nil); cerr != nil {
		return fail(cerr)
	}
	removed, _ := forgetAgentToken(s.server, t.Prefix)
	return emit(stdout, stderr, o.jsonOut, map[string]any{"revoked": t.ID, "removed_from_file": removed}, nil, func(w io.Writer) {
		fmt.Fprintf(w, "token %q (%s…) revogado", t.Name, t.Prefix)
		if removed {
			fmt.Fprint(w, " e tirado de agent-tokens.yaml")
		}
		fmt.Fprintln(w)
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
			fmt.Fprintln(w, "nada esperando aprovação")
			return
		}
		for _, c := range res.Confirmations {
			fmt.Fprintf(w, "%s  %s  %s  notas: %s  (%s; vence em %ds)\n", c.ID, nameOrID(names, c.VaultID),
				strings.Join(c.Summary.Ops, ", "), strings.Join(c.Summary.Notes, ", "), reasonsPT(c.Reasons),
				max(0, int(time.Until(c.ExpiresAt).Seconds())))
		}
		fmt.Fprintln(w, "decida com: lumi ai approve <id> | lumi ai deny <id> (ou no app lumi)")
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
		return fail(usageErr("uso: lumi ai %s <id>", verb))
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
		return fail(newCliErr(code, "a confirmação "+id+" não está mais pendente ("+c.Status+")", map[string]any{"status": c.Status}))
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
	fmt.Fprintf(w, "\nA IA quer aplicar uma alteração que precisa da sua decisão.\n")
	fmt.Fprintf(w, "  token:    %s\n", tokenName)
	fmt.Fprintf(w, "  livro:    %s\n", nameOrID(names, c.VaultID))
	fmt.Fprintf(w, "  operações: %s\n", strings.Join(c.Summary.Ops, ", "))
	fmt.Fprintf(w, "  notas:    %s\n", strings.Join(c.Summary.Notes, ", "))
	fmt.Fprintf(w, "  motivos:  %s\n", reasonsPT(c.Reasons))
	if c.Summary.AddsRemoteURLs {
		fmt.Fprintf(w, "  ATENÇÃO:  a alteração adiciona um link externo (possível vazamento de conteúdo)\n")
	}
	fmt.Fprintf(w, "  vence em: %ds\n", max(0, int(time.Until(c.ExpiresAt).Seconds())))
	action := "aprovar"
	if !approve {
		action = "recusar"
	}
	fmt.Fprintf(w, "Digite sim para %s: ", action)
	line, _ := bufio.NewReader(tty.in).ReadString('\n')
	if strings.ToLower(strings.TrimSpace(line)) != "sim" {
		fmt.Fprintln(w, "nada decidido.")
		return fail(newCliErr("usage", "nada decidido (era preciso digitar sim)", nil))
	}
	var v confirmStatus
	if cerr := aiCall(s, http.MethodPost, "/api/ai/confirmations/"+url.PathEscape(id)+"/"+verb, map[string]any{}, &v); cerr != nil {
		return fail(cerr)
	}
	return emit(stdout, stderr, o.jsonOut, v, nil, func(w io.Writer) {
		if approve {
			fmt.Fprintf(w, "aprovado: %s (a IA reenvia o pedido agora)\n", id)
		} else {
			fmt.Fprintf(w, "recusado: %s\n", id)
		}
	})
}

// ---- policy ----------------------------------------------------------------------

func aiPolicy(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if len(o.rest) < 1 || len(o.rest) > 2 {
		return fail(usageErr("uso: lumi ai policy <livro> [off|read|on|default]"))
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
			return fail(usageErr("política %q: use off, read, on ou default", o.rest[1]))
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
		kind := "pessoal"
		if v.Shared {
			kind = "compartilhado"
		}
		fmt.Fprintf(w, "IA em %s (%s): %s (gravada: %s", b.Name, kind, policyPT(v.Effective), stored)
		if v.SetByUsername != "" {
			fmt.Fprintf(w, ", por %s", v.SetByUsername)
		}
		fmt.Fprintln(w, ")")
		if v.Shared && v.Effective != "off" {
			fmt.Fprintf(w, "Os membros veem: \"A IA está ativada neste livro por %s (%s).\"\n", v.SetByUsername, policyPT(v.Effective))
		}
	})
}

func policyPT(p string) string {
	switch p {
	case "off":
		return "desligada"
	case "read":
		return "leitura"
	case "allowed":
		return "leitura e escrita"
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
			fmt.Fprintln(w, "nenhum consentimento (a IA pede antes do primeiro uso)")
			return
		}
		for _, r := range res.Rows {
			where := "todos os meus livros"
			if r.VaultID != nil {
				where = nameOrID(names, *r.VaultID)
			}
			exp := ""
			if r.ExpiresAt != nil {
				exp = " até " + r.ExpiresAt.Local().Format("15:04")
			}
			fmt.Fprintf(w, "%s  %-10s %-24s %s%s\n", r.ID, r.Provider, where, consentPT(r.Scope), exp)
		}
	})
}

func aiConsentSet(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	if len(o.rest) != 1 {
		return fail(usageErr("uso: lumi ai consent set [--book B | --all-books] [--provider P] always|once|never"))
	}
	scope := o.rest[0]
	if scope != "always" && scope != "once" && scope != "never" {
		return fail(usageErr("consentimento %q: always, once ou never", scope))
	}
	if len(o.books) == 0 && !o.allBooks {
		return fail(usageErr("diga --book B (repetível) ou --all-books"))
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
		fmt.Fprintf(w, "consentimento para %s: %s (%d linha(s))\n", provider, consentPT(scope), len(rows))
	})
}

func aiConsentErase(o *aiOpts, stdout, stderr io.Writer) int {
	fail := func(c *cliErr) int { return emit(stdout, stderr, o.jsonOut, nil, c, nil) }
	switch {
	case o.all && len(o.rest) == 0:
	case !o.all && len(o.rest) == 1:
	default:
		return fail(usageErr("uso: lumi ai consent erase <id> | --all [--yes]"))
	}
	s, cerr := aiSessionFor(o, nil)
	if cerr != nil {
		return fail(cerr)
	}
	if !o.all {
		if cerr := aiCall(s, http.MethodDelete, "/api/ai/consents/"+url.PathEscape(o.rest[0]), nil, nil); cerr != nil {
			return fail(cerr)
		}
		return emit(stdout, stderr, o.jsonOut, map[string]any{"erased": 1}, nil, func(w io.Writer) { fmt.Fprintln(w, "consentimento apagado") })
	}
	if !o.yes {
		if !aiInteractiveIn() {
			return fail(usageErr("apagar todos os consentimentos: confirme com --yes"))
		}
		if !askYesNo(stderr, "Apagar todos os seus consentimentos de IA neste servidor? [s/N] ", false) {
			return fail(newCliErr("usage", "nada apagado", nil))
		}
	}
	var res struct {
		Erased int `json:"erased"`
	}
	if cerr := aiCall(s, http.MethodDelete, "/api/ai/consents", nil, &res); cerr != nil {
		return fail(cerr)
	}
	return emit(stdout, stderr, o.jsonOut, res, nil, func(w io.Writer) { fmt.Fprintf(w, "%d consentimento(s) apagado(s)\n", res.Erased) })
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
	return emit(stdout, stderr, o.jsonOut, map[string]any{"written": o.out}, nil, func(w io.Writer) { fmt.Fprintf(w, "exportado para %s\n", o.out) })
}
