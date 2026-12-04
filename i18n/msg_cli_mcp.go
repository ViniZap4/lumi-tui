package i18n

// lumi mcp: help and startup messages for the person setting it up
// (the MCP tools' own output is for agents and stays as it is).

const CliUsageMcp Key = "cli.usage.mcpUsage"

func init() {
	def(map[Key][2]string{
		CliUsageMcp: {"lumi mcp — servidor MCP no stdio para o Claude Code e outros agentes\n\nUso:\n  claude mcp add lumi -- lumi mcp [opções]\n\nOpções:\n  --read-only          expõe só as ferramentas de leitura (sem escrita, sem desfazer)\n  --book B             restringe todas as ferramentas ao livro B (repetível); com um\n                       livro só, ele também é o padrão\n  --token-env NOME     lê um token de agente lpk_ da variável de ambiente\n                       NOME (livros ligados agem como ai:mcp, não op:tui)\n  --token-server URL   o servidor do token (padrão: o único\n                       servidor entre os livros ligados no escopo)\n  --session            sem token de agente: usa a sua sessão do terminal (lumi login)\n                       nos livros ligados. As escritas ficam como op:tui, nunca pedem\n                       a confirmação de uma pessoa e não são atribuídas à IA; não\n                       recomendado. Recusado quando há algum token lpk_.\n  --account U          a conta dos livros ligados com --session\n\nTokens de agente (lpk_) são criados com `lumi ai token create`, que oferece gravá-los\nem ~/.config/lumi/agent-tokens.yaml (modo 0600):\n  tokens:\n    - server: https://lumi-api.example\n      token: lpk_…\nCom um token, o lumi mcp nunca lê a sua sessão (tokens.yaml). Escritas destrutivas\nou contaminadas esperam a aprovação de uma pessoa no app lumi ou com\n`lumi ai approve <id>` num terminal. Tokens nunca vêm do argv.\n", "lumi mcp — MCP server over stdio for Claude Code and other agents\n\nUsage:\n  claude mcp add lumi -- lumi mcp [flags]\n\nFlags:\n  --read-only          expose only the read tools (no writes, no undo)\n  --book B             restrict every tool to book B (repeatable); with one\n                       book it is also the default\n  --token-env NAME     read an lpk_ agent token from the environment variable\n                       NAME (bound books then act as ai:mcp, not op:tui)\n  --token-server URL   the server that token belongs to (default: the only\n                       server among the bound books in scope)\n  --session            no agent token: use your terminal session (lumi login)\n                       for bound books. Writes are op:tui, never ask for a\n                       person's confirmation and are not AI-attributed; not\n                       recommended. Refused when any lpk_ token is set.\n  --account U          account for bound books with --session\n\nAgent tokens (lpk_) are made with `lumi ai token create`, which offers to save\nthem in ~/.config/lumi/agent-tokens.yaml (mode 0600):\n  tokens:\n    - server: https://lumi-api.example\n      token: lpk_…\nWith a token, lumi mcp never reads your session (tokens.yaml). Destructive\nor tainted writes wait for a person to approve them in the lumi app or with\n`lumi ai approve <id>` in a terminal. Tokens are never read from argv.\n"},
	})
}

const (
	CliMcpNoTokenFlag         Key = "cli.mcp.no_token_flag"
	CliMcpUnknownOpt          Key = "cli.mcp.unknown_opt"
	CliMcpNoBook              Key = "cli.mcp.no_book"
	CliMcpTokensPerms         Key = "cli.mcp.tokens_perms"
	CliMcpTokensEntry         Key = "cli.mcp.tokens_entry"
	CliMcpEnvEmpty            Key = "cli.mcp.env_empty"
	CliMcpEnvNotAgent         Key = "cli.mcp.env_not_agent"
	CliMcpEnvWhichServer      Key = "cli.mcp.env_which_server"
	CliMcpTokenServerNeedsEnv Key = "cli.mcp.token_server_needs_env"
	CliMcpSessionWithTokens   Key = "cli.mcp.session_with_tokens"
	CliMcpAccountNeedsSession Key = "cli.mcp.account_needs_session"
	CliMcpUsingToken          Key = "cli.mcp.using_token"
	CliMcpNoTokenFor          Key = "cli.mcp.no_token_for"
	CliMcpUsingSession        Key = "cli.mcp.using_session"
)

func init() {
	def(map[Key][2]string{
		CliMcpNoTokenFlag:         {"--token não existe: tokens nunca vêm da linha de comando (use --token-env NAME ou agent-tokens.yaml)", "--token does not exist: tokens never come from the command line (use --token-env NAME or agent-tokens.yaml)"},
		CliMcpUnknownOpt:          {"opção desconhecida %q (lumi mcp --help)", "unknown option %q (lumi mcp --help)"},
		CliMcpNoBook:              {"--book %q: nenhum livro com esse nome ou id (lumi books list)", "--book %q: no book with that name or id (lumi books list)"},
		CliMcpTokensPerms:         {"%s pode ser lido por outros usuários (%v): rode chmod 600 %s", "%s is readable by other users (%v): run chmod 600 %s"},
		CliMcpTokensEntry:         {"%s: tokens[%d] precisa de server e de um token lpk_", "%s: tokens[%d] needs a server and an lpk_ token"},
		CliMcpEnvEmpty:            {"--token-env %s: a variável está vazia", "--token-env %s: the variable is empty"},
		CliMcpEnvNotAgent:         {"--token-env %s: não é um token de agente lpk_ (sessões de usuário não valem aqui)", "--token-env %s: not an lpk_ agent token (user sessions do not work here)"},
		CliMcpEnvWhichServer:      {"--token-env: diga de qual servidor é o token com --token-server URL (%d servidores no escopo)", "--token-env: say which server the token is for with --token-server URL (%d servers in scope)"},
		CliMcpTokenServerNeedsEnv: {"--token-server só vale com --token-env", "--token-server only works with --token-env"},
		CliMcpSessionWithTokens:   {"--session não vale com tokens de agente configurados: com um lpk_, lumi mcp nunca usa a sua sessão", "--session does not work with agent tokens configured: with an lpk_, lumi mcp never uses your session"},
		CliMcpAccountNeedsSession: {"--account só vale com --session (um token de agente já diz a conta)", "--account only works with --session (an agent token already names the account)"},
		CliMcpUsingToken: {`lumi mcp: token de agente (lpk_) para %s: as escritas ficam como ai:mcp; apagar pede a aprovação de uma pessoa
`, `lumi mcp: agent token (lpk_) for %s: writes are ai:mcp; deleting asks a person to approve
`},
		CliMcpNoTokenFor: {`lumi mcp: sem token de agente para %s: esses livros ficam de fora (crie um com lumi ai token create)
`, `lumi mcp: no agent token for %s: those books are left out (create one with lumi ai token create)
`},
		CliMcpUsingSession: {`lumi mcp: --session: usando a sua sessão do terminal para %s: as escritas ficam como op:tui, não ai:mcp, e nada pede confirmação. Prefira um token: lumi ai token create.
`, `lumi mcp: --session: using your terminal session for %s: writes are op:tui, not ai:mcp, and nothing asks for confirmation. Prefer a token: lumi ai token create.
`},
	})
}
