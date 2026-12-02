package main

// `lumi mcp` (WP 3.2): an MCP server over stdio so Claude Code (or any MCP
// host) drives lumi — `claude mcp add lumi -- lumi mcp`. Tools, prompts and
// resources are generated from the embedded lumi-ops/1 registry and run
// through the CLI's own execution path (executeInvocation): local books
// plan in-process with go/ops and write atomically, bound books go to
// POST /api/vaults/:vault/ops with a fresh ULID idempotency key per call.
//
// Credentials for bound books (docs/SPEC-AI.md): an lpk_ agent token per
// server (origin ai:mcp, decided by the server) from --token-env or the
// 0600 file ~/.config/lumi/agent-tokens.yaml (written by `lumi ai token
// create`), sent as Authorization: Bearer with one Lumi-Agent-Run ULID per
// process. With any lpk_ token configured the process never opens
// tokens.yaml (SPEC-AI §6.4: lumi mcp holds only the lpk_). Without one,
// bound books are refused unless --session opts into the user's TUI
// session (origin op:tui, no human confirmation: not an agent). Tokens
// never come from argv.
//
// Destructive or tainted writes answer 409 needs_confirmation: lumi mcp
// tells the user (MCP progress + log notification, stderr), polls the
// confirmation at most once a second until a person approves or denies it
// in the lumi app or with `lumi ai approve <id>` on a real terminal, and
// re-sends the same request with the confirm token. The model never sees
// the confirm token and no tool takes one.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
)

const mcpUsage = `lumi mcp — MCP server over stdio for Claude Code and other agents

Usage:
  claude mcp add lumi -- lumi mcp [flags]

Flags:
  --read-only          expose only the read tools (no writes, no undo)
  --book B             restrict every tool to book B (repeatable); with one
                       book it is also the default
  --token-env NAME     read an lpk_ agent token from the environment variable
                       NAME (bound books then act as ai:mcp, not op:tui)
  --token-server URL   the server that token belongs to (default: the only
                       server among the bound books in scope)
  --session            no agent token: use your terminal session (lumi login)
                       for bound books. Writes are op:tui, never ask for a
                       person's confirmation and are not AI-attributed; not
                       recommended. Refused when any lpk_ token is set.
  --account U          account for bound books with --session

Agent tokens (lpk_) are made with ` + "`lumi ai token create`" + `, which offers to save
them in ~/.config/lumi/agent-tokens.yaml (mode 0600):
  tokens:
    - server: https://lumi-api.example
      token: lpk_…
With a token, lumi mcp never reads your session (tokens.yaml). Destructive
or tainted writes wait for a person to approve them in the lumi app or with
` + "`lumi ai approve <id>`" + ` in a terminal. Tokens are never read from argv.
`

// mcpConfig is the parsed `lumi mcp` command line.
type mcpConfig struct {
	readOnly    bool
	books       []string
	tokenEnv    string
	tokenServer string
	account     string
	session     bool
}

func parseMCPFlags(args []string) (*mcpConfig, error) {
	cfg := &mcpConfig{}
	for i := 0; i < len(args); i++ {
		name, val, hasVal := strings.Cut(args[i], "=")
		next := func() (string, error) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s precisa de um valor", name)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "--read-only":
			cfg.readOnly = true
		case "--session":
			cfg.session = true
		case "--book", "--token-env", "--token-server", "--account":
			v, err := next()
			if err != nil {
				return nil, err
			}
			switch name {
			case "--book":
				cfg.books = append(cfg.books, v)
			case "--token-env":
				cfg.tokenEnv = v
			case "--token-server":
				cfg.tokenServer = v
			case "--account":
				cfg.account = v
			}
		case "--token":
			return nil, errors.New("--token não existe: tokens nunca vêm da linha de comando (use --token-env NAME ou agent-tokens.yaml)")
		default:
			return nil, fmt.Errorf("opção desconhecida %q (lumi mcp --help)", args[i])
		}
	}
	return cfg, nil
}

// runMcpCmd is `lumi mcp`: it serves MCP on stdin/stdout until the host
// closes the pipe. Diagnostics go to stderr only.
func runMcpCmd(args []string, stdin io.ReadCloser, stdout io.WriteCloser, stderr io.Writer) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Fprint(stderr, mcpUsage)
			return 0
		}
	}
	cfg, err := parseMCPFlags(args)
	if err != nil {
		fmt.Fprintln(stderr, "lumi mcp: "+err.Error())
		return 2
	}
	srv, err := newLumiMCP(cfg, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "lumi mcp: "+err.Error())
		return 2
	}
	t := &mcp.IOTransport{Reader: stdin, Writer: stdout}
	if err := srv.server.Run(context.Background(), t); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
		if !strings.Contains(err.Error(), "EOF") && !strings.Contains(err.Error(), "closed") {
			fmt.Fprintln(stderr, "lumi mcp: "+err.Error())
			return 1
		}
	}
	return 0
}

// ---- scope ----------------------------------------------------------------

// resolveScope turns --book refs into book ids. Every ref must name a
// registered book: loose folders are never in an agent's scope.
func resolveScope(refs []string) (map[string]bool, []books.Book, error) {
	st, err := books.Open()
	if err != nil {
		return nil, nil, fmt.Errorf("books.yaml: %w", err)
	}
	if len(refs) == 0 {
		return nil, st.Registry.Books, nil
	}
	ids := map[string]bool{}
	var in []books.Book
	for _, r := range refs {
		b := st.Registry.Find(r)
		if b == nil {
			return nil, nil, fmt.Errorf("--book %q: nenhum livro com esse nome ou id (lumi books list)", r)
		}
		if !ids[b.ID] {
			ids[b.ID] = true
			in = append(in, *b)
		}
	}
	return ids, in, nil
}

// ---- agent tokens -----------------------------------------------------------

// agentTokensFile is ~/.config/lumi/agent-tokens.yaml.
func agentTokensFile() (string, error) {
	dir, err := account.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agent-tokens.yaml"), nil
}

type agentTokensDoc struct {
	Tokens []struct {
		Server string `yaml:"server"`
		Token  string `yaml:"token"`
	} `yaml:"tokens"`
}

// loadAgentAuth builds the bound-book credentials: lpk_ tokens from the
// 0600 file, then --token-env (which wins for its server). bound is the
// set of bound books in scope (to pick the token's server by default).
// Any token makes the process agent-only; none needs --session.
func loadAgentAuth(cfg *mcpConfig, bound []books.Book) (*remoteAuth, error) {
	auth := &remoteAuth{run: newULID(), tokens: map[string]string{}}
	defer func() { auth.agentOnly = len(auth.tokens) > 0 || !cfg.session }()
	if p, err := agentTokensFile(); err == nil {
		if st, err := os.Stat(p); err == nil {
			if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
				return nil, fmt.Errorf("%s pode ser lido por outros usuários (%v): rode chmod 600 %s", p, st.Mode().Perm(), p)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			var doc agentTokensDoc
			if err := yaml.Unmarshal(data, &doc); err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			for i, t := range doc.Tokens {
				if t.Server == "" || !strings.HasPrefix(t.Token, "lpk_") {
					return nil, fmt.Errorf("%s: tokens[%d] precisa de server e de um token lpk_", p, i)
				}
				auth.tokens[serverKey(t.Server)] = t.Token
			}
		}
	}
	if cfg.tokenEnv != "" {
		tok := strings.TrimSpace(os.Getenv(cfg.tokenEnv))
		if tok == "" {
			return nil, fmt.Errorf("--token-env %s: a variável está vazia", cfg.tokenEnv)
		}
		if !strings.HasPrefix(tok, "lpk_") {
			return nil, fmt.Errorf("--token-env %s: não é um token de agente lpk_ (sessões de usuário não valem aqui)", cfg.tokenEnv)
		}
		server := cfg.tokenServer
		if server == "" {
			servers := map[string]bool{}
			for _, b := range bound {
				servers[serverKey(b.ServerURL)] = true
			}
			if len(servers) != 1 {
				return nil, fmt.Errorf("--token-env: diga de qual servidor é o token com --token-server URL (%d servidores no escopo)", len(servers))
			}
			for s := range servers {
				server = s
			}
		}
		auth.tokens[serverKey(server)] = tok
	} else if cfg.tokenServer != "" {
		return nil, errors.New("--token-server só vale com --token-env")
	}
	if cfg.session && len(auth.tokens) > 0 {
		return nil, errors.New("--session não vale com tokens de agente configurados: com um lpk_, lumi mcp nunca usa a sua sessão")
	}
	if cfg.account != "" && !cfg.session {
		return nil, errors.New("--account só vale com --session (um token de agente já diz a conta)")
	}
	return auth, nil
}

// announceAuth tells the user, on stderr, which credential each bound
// book's server uses. Nothing secret is printed.
func announceAuth(w io.Writer, auth *remoteAuth, bound []books.Book) {
	var session, agent []string
	seen := map[string]bool{}
	for _, b := range bound {
		k := serverKey(b.ServerURL)
		if seen[k] {
			continue
		}
		seen[k] = true
		if auth.agentToken(b.ServerURL) != "" {
			agent = append(agent, b.ServerURL)
		} else {
			session = append(session, b.ServerURL)
		}
	}
	sort.Strings(session)
	sort.Strings(agent)
	if len(agent) > 0 {
		fmt.Fprintf(w, "lumi mcp: token de agente (lpk_) para %s: as escritas ficam como ai:mcp; apagar pede a aprovação de uma pessoa\n", strings.Join(agent, ", "))
	}
	if len(session) == 0 {
		return
	}
	if auth.agentOnly {
		fmt.Fprintf(w, "lumi mcp: sem token de agente para %s: esses livros ficam de fora (crie um com lumi ai token create)\n", strings.Join(session, ", "))
		return
	}
	fmt.Fprintf(w, "lumi mcp: --session: usando a sua sessão do terminal para %s: as escritas ficam como op:tui, não ai:mcp, e nada pede confirmação. Prefira um token: lumi ai token create.\n", strings.Join(session, ", "))
}
