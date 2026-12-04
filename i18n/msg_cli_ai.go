package i18n

// lumi ai: tokens, approvals, policy and consent (SPEC-AI).

const (
	CliAINoBookNamed         Key = "cli.ai.no_book_named"
	CliAIAllBooks            Key = "cli.ai.all_books"
	CliAISavePrompt          Key = "cli.ai.save_prompt"
	CliAISaveFailed          Key = "cli.ai.save_failed"
	CliAIConsentAlways       Key = "cli.ai.consent_always"
	CliAIConsentOnce         Key = "cli.ai.consent_once"
	CliAIConsentNever        Key = "cli.ai.consent_never"
	CliAIConsentAsk          Key = "cli.ai.consent_ask"
	CliAIConsentChoices      Key = "cli.ai.consent_choices"
	CliAIExpired             Key = "cli.ai.expired"
	CliAINeverUsed           Key = "cli.ai.never_used"
	CliAIUsedAt              Key = "cli.ai.used_at"
	CliAINoToken             Key = "cli.ai.no_token"
	CliAIAmbiguousToken      Key = "cli.ai.ambiguous_token"
	CliAITokenRevoked        Key = "cli.ai.token_revoked"
	CliAITokenRevokedRemoved Key = "cli.ai.token_revoked_removed"
	CliAIReasonsLine         Key = "cli.ai.reasons_line"
	CliAINotPending          Key = "cli.ai.not_pending"
	CliAIApprove             Key = "cli.ai.approve"
	CliAIDeny                Key = "cli.ai.deny"
	CliAITypeYes             Key = "cli.ai.type_yes"
	CliAIYesWord             Key = "cli.ai.yes_word"
	CliAINothingDecidedErr   Key = "cli.ai.nothing_decided_err"
	CliAIPersonal            Key = "cli.ai.personal"
	CliAIShared              Key = "cli.ai.shared"
	CliAIPolicyOff           Key = "cli.ai.policy_off"
	CliAIPolicyRead          Key = "cli.ai.policy_read"
	CliAIPolicyAllowed       Key = "cli.ai.policy_allowed"
	CliAIAllMyBooks          Key = "cli.ai.all_my_books"
	CliAIUntil               Key = "cli.ai.until"
	CliAIEraseAllPrompt      Key = "cli.ai.erase_all_prompt"
	CliAINothingErased       Key = "cli.ai.nothing_erased"
	CliAIReasonDestructive   Key = "cli.ai.reason_destructive"
	CliAIReasonTainted       Key = "cli.ai.reason_tainted"

	CliAIConsentsErased Key = "cli.ai.consents_erased"
)

func init() {
	def(map[Key][2]string{
		CliAINoBookNamed:         {"nenhum livro chamado %s (lumi books list)", "no book named %s (lumi books list)"},
		CliAIAllBooks:            {"todos os livros", "every book"},
		CliAISavePrompt:          {"Gravar em ~/.config/lumi/agent-tokens.yaml para o lumi mcp usar? [S/n] ", "Save to ~/.config/lumi/agent-tokens.yaml for lumi mcp to use? [Y/n] "},
		CliAISaveFailed:          {"não consegui gravar o token: %s", "could not save the token: %s"},
		CliAIConsentAlways:       {"sempre", "always"},
		CliAIConsentOnce:         {"só desta vez (1 hora)", "just this once (1 hour)"},
		CliAIConsentNever:        {"não", "no"},
		CliAIConsentAsk:          {"Usar IA neste livro?\nO conteúdo das notas que a IA ler vai para %s. Você pode mudar isso a qualquer momento (lumi ai consent).", "Use AI in this book?\nThe content of the notes the AI reads goes to %s. You can change this at any time (lumi ai consent)."},
		CliAIConsentChoices:      {"[s] Sempre neste livro  [u] Só desta vez  [n] Não  [Enter] decidir depois: ", "[a] Always in this book  [o] Just this once  [n] No  [Enter] decide later: "},
		CliAIExpired:             {"vencido", "expired"},
		CliAINeverUsed:           {"nunca usado", "never used"},
		CliAIUsedAt:              {"usado %s", "used %s"},
		CliAINoToken:             {"nenhum token %s (lumi ai token list)", "no token %s (lumi ai token list)"},
		CliAIAmbiguousToken:      {"%s corresponde a mais de um token: use o id completo", "%s matches more than one token: use the full id"},
		CliAITokenRevoked:        {"token %q (%s…) revogado", "token %q (%s…) revoked"},
		CliAITokenRevokedRemoved: {"token %q (%s…) revogado e tirado de agent-tokens.yaml", "token %q (%s…) revoked and removed from agent-tokens.yaml"},
		CliAIReasonsLine:         {"  motivos:  %s\n", "  reasons:  %s\n"},
		CliAINotPending:          {"a confirmação %s não está mais pendente (%s)", "the confirmation %s is no longer pending (%s)"},
		CliAIApprove:             {"aprovar", "approve"},
		CliAIDeny:                {"recusar", "decline"},
		CliAITypeYes:             {"Digite sim para %s: ", "Type yes to %s: "},
		CliAIYesWord:             {"sim", "yes"},
		CliAINothingDecidedErr:   {"nada decidido (era preciso digitar sim)", "nothing decided (you had to type yes)"},
		CliAIPersonal:            {"pessoal", "personal"},
		CliAIShared:              {"compartilhado", "shared"},
		CliAIPolicyOff:           {"desligada", "off"},
		CliAIPolicyRead:          {"leitura", "read"},
		CliAIPolicyAllowed:       {"leitura e escrita", "read and write"},
		CliAIAllMyBooks:          {"todos os meus livros", "all my books"},
		CliAIUntil:               {" até %s", " until %s"},
		CliAIEraseAllPrompt:      {"Apagar todos os seus consentimentos de IA neste servidor? [s/N] ", "Erase all your AI consents on this server? [y/N] "},
		CliAINothingErased:       {"nada apagado", "nothing erased"},
		CliAIReasonDestructive:   {"apaga conteúdo", "deletes content"},
		CliAIReasonTainted:       {"a IA leu um livro compartilhado ou conteúdo externo", "the AI read a shared book or external content"},
	})
	defN(map[Key][2][2]string{
		CliAIConsentsErased: {{"%d consentimento apagado", "%d consentimentos apagados"}, {"%d consent erased", "%d consents erased"}},
	})
}

const (
	CliAINotTerminalConin Key = "cli.ai.not_terminal_conin"
	CliAINotTerminalTTY   Key = "cli.ai.not_terminal_tty"
	CliAISessionOnly      Key = "cli.ai.session_only"
	CliAIUnknownOpt       Key = "cli.ai.unknown_opt"
	CliAISaveBoth         Key = "cli.ai.save_both"
	CliAIBookBoth         Key = "cli.ai.book_both"
	CliAIUnknownVerb      Key = "cli.ai.unknown_verb"
	CliAILocalBook        Key = "cli.ai.local_book"
	CliAIDifferentServers Key = "cli.ai.different_servers"
	CliAINoSession        Key = "cli.ai.no_session"
	CliAIManyServers      Key = "cli.ai.many_servers"
	CliAIBadTTL           Key = "cli.ai.bad_ttl"
	CliAINeedsName        Key = "cli.ai.needs_name"
	CliAINeedsBooks       Key = "cli.ai.needs_books"
	CliAIBadScope         Key = "cli.ai.bad_scope"
	CliAIBadConsentFlag   Key = "cli.ai.bad_consent_flag"
	CliAINoTokenReturned  Key = "cli.ai.no_token_returned"
	CliAISavedAt          Key = "cli.ai.saved_at"
	CliAINotSaved         Key = "cli.ai.not_saved"
	CliAIConsentFor       Key = "cli.ai.consent_for"
	CliAINoTokens         Key = "cli.ai.no_tokens"
	CliAITokenRow         Key = "cli.ai.token_row"
	CliAIRevokeUsage      Key = "cli.ai.revoke_usage"
	CliAINothingPending   Key = "cli.ai.nothing_pending"
	CliAIPendingRow       Key = "cli.ai.pending_row"
	CliAIDecideWith       Key = "cli.ai.decide_with"
	CliAIIDUsage          Key = "cli.ai.id_usage"
	CliAIWantsChange      Key = "cli.ai.wants_change"
	CliAIRowToken         Key = "cli.ai.row_token"
	CliAIRowBook          Key = "cli.ai.row_book"
	CliAIRowOps           Key = "cli.ai.row_ops"
	CliAIRowNotes         Key = "cli.ai.row_notes"
	CliAIExternalLink     Key = "cli.ai.external_link"
	CliAIExpiresIn        Key = "cli.ai.expires_in"
	CliAINothingDecided   Key = "cli.ai.nothing_decided"
	CliAIApproved         Key = "cli.ai.approved"
	CliAIDeclined         Key = "cli.ai.declined"
	CliAIPolicyUsage      Key = "cli.ai.policy_usage"
	CliAIBadPolicy        Key = "cli.ai.bad_policy"
	CliAIPolicyLine       Key = "cli.ai.policy_line"
	CliAIPolicyBy         Key = "cli.ai.policy_by"
	CliAIMembersSee       Key = "cli.ai.members_see"
	CliAINoConsents       Key = "cli.ai.no_consents"
	CliAIConsentSetUsage  Key = "cli.ai.consent_set_usage"
	CliAIBadConsent       Key = "cli.ai.bad_consent"
	CliAINeedsBookOrAll   Key = "cli.ai.needs_book_or_all"
	CliAIConsentForRows   Key = "cli.ai.consent_for_rows"
	CliAIEraseUsage       Key = "cli.ai.erase_usage"
	CliAIConsentErased    Key = "cli.ai.consent_erased"
	CliAIEraseAllNeedsYes Key = "cli.ai.erase_all_needs_yes"
	CliAIExportedTo       Key = "cli.ai.exported_to"
	CliAITokenCreated     Key = "cli.ai.token_created"
)

func init() {
	def(map[Key][2]string{
		CliAINotTerminalConin: {"CONIN$ não é um terminal", "CONIN$ is not a terminal"},
		CliAINotTerminalTTY:   {"/dev/tty não é um terminal", "/dev/tty is not a terminal"},
		CliAISessionOnly:      {"lumi ai usa a sua sessão; tokens nunca vêm da linha de comando", "lumi ai uses your session; tokens never come from the command line"},
		CliAIUnknownOpt:       {"opção desconhecida %q (lumi ai --help)", "unknown option %q (lumi ai --help)"},
		CliAISaveBoth:         {"--save e --no-save juntos", "--save and --no-save together"},
		CliAIBookBoth:         {"--book e --all-books juntos", "--book and --all-books together"},
		CliAIUnknownVerb:      {"verbo desconhecido %q (lumi ai --help)", "unknown verb %q (lumi ai --help)"},
		CliAILocalBook:        {"o livro %s é local: a IA de livros locais roda só neste aparelho, sem token", "the book %s is local: AI on local books runs only on this device, without a token"},
		CliAIDifferentServers: {"os livros são de servidores diferentes (%s, %s): um token vale para um servidor", "the books are on different servers (%s, %s): a token works for one server"},
		CliAINoSession:        {"nenhuma sessão neste terminal: rode lumi login <servidor>", "no session on this terminal: run lumi login <server>"},
		CliAIManyServers:      {"há sessões em vários servidores (%s): diga --server URL", "there are sessions on several servers (%s): say --server URL"},
		CliAIBadTTL:           {"--ttl %q: use dias, de 1d a 365d (ex.: 90d)", "--ttl %q: use days, from 1d to 365d (e.g. 90d)"},
		CliAINeedsName:        {"diga --name (ex.: --name \"Claude Code no Mac\")", "say --name (e.g. --name \"Claude Code on the Mac\")"},
		CliAINeedsBooks:       {"diga quais livros o token alcança: --book B (repetível) ou --all-books", "say which books the token reaches: --book B (repeatable) or --all-books"},
		CliAIBadScope:         {"--scope %q: use read, write ou destructive", "--scope %q: use read, write or destructive"},
		CliAIBadConsentFlag:   {"--consent: always, once, never ou skip", "--consent: always, once, never or skip"},
		CliAINoTokenReturned:  {"o servidor não devolveu um token lpk_", "the server did not return an lpk_ token"},
		CliAISavedAt: {`gravado em %s (0600). Agora: claude mcp add lumi -- lumi mcp
`, `saved to %s (0600). Now: claude mcp add lumi -- lumi mcp
`},
		CliAINotSaved: {"não gravado: guarde o token acima (ou rode de novo com --save).", "not saved: keep the token above (or run again with --save)."},
		CliAIConsentFor: {`consentimento para %s: %s
`, `consent for %s: %s
`},
		CliAINoTokens: {"nenhum token de IA (lumi ai token create)", "no AI tokens (lumi ai token create)"},
		CliAITokenRow: {`%s  %s…  %-20s %s  %s  %s  vence %s  %s  %s
`, `%s  %s…  %-20s %s  %s  %s  expires %s  %s  %s
`},
		CliAIRevokeUsage:    {"uso: lumi ai token revoke <id | prefixo>", "usage: lumi ai token revoke <id | prefix>"},
		CliAINothingPending: {"nada esperando aprovação", "nothing waiting for approval"},
		CliAIPendingRow: {`%s  %s  %s  notas: %s  (%s; vence em %ds)
`, `%s  %s  %s  notes: %s  (%s; expires in %ds)
`},
		CliAIDecideWith: {"decida com: lumi ai approve <id> | lumi ai deny <id> (ou no app lumi)", "decide with: lumi ai approve <id> | lumi ai deny <id> (or in the lumi app)"},
		CliAIIDUsage:    {"uso: lumi ai %s <id>", "usage: lumi ai %s <id>"},
		CliAIWantsChange: {`
A IA quer aplicar uma alteração que precisa da sua decisão.
`, `
The AI wants to apply a change that needs your decision.
`},
		CliAIRowToken: {`  token:    %s
`, `  token:    %s
`},
		CliAIRowBook: {`  livro:    %s
`, `  book:     %s
`},
		CliAIRowOps: {`  operações: %s
`, `  operations: %s
`},
		CliAIRowNotes: {`  notas:    %s
`, `  notes:    %s
`},
		CliAIExternalLink: {`  ATENÇÃO:  a alteração adiciona um link externo (possível vazamento de conteúdo)
`, `  WARNING:  the change adds an external link (possible content leak)
`},
		CliAIExpiresIn: {`  vence em: %ds
`, `  expires in: %ds
`},
		CliAINothingDecided: {"nada decidido.", "nothing decided."},
		CliAIApproved: {`aprovado: %s (a IA reenvia o pedido agora)
`, `approved: %s (the AI resends the request now)
`},
		CliAIDeclined: {`recusado: %s
`, `declined: %s
`},
		CliAIPolicyUsage: {"uso: lumi ai policy <livro> [off|read|on|default]", "usage: lumi ai policy <book> [off|read|on|default]"},
		CliAIBadPolicy:   {"política %q: use off, read, on ou default", "policy %q: use off, read, on or default"},
		CliAIPolicyLine:  {"IA em %s (%s): %s (gravada: %s", "AI in %s (%s): %s (stored: %s"},
		CliAIPolicyBy:    {", por %s", ", by %s"},
		CliAIMembersSee: {`Os membros veem: "A IA está ativada neste livro por %s (%s)."
`, `Members see: "AI is on in this book, by %s (%s)."
`},
		CliAINoConsents:      {"nenhum consentimento (a IA pede antes do primeiro uso)", "no consents (the AI asks before the first use)"},
		CliAIConsentSetUsage: {"uso: lumi ai consent set [--book B | --all-books] [--provider P] always|once|never", "usage: lumi ai consent set [--book B | --all-books] [--provider P] always|once|never"},
		CliAIBadConsent:      {"consentimento %q: always, once ou never", "consent %q: always, once or never"},
		CliAINeedsBookOrAll:  {"diga --book B (repetível) ou --all-books", "say --book B (repeatable) or --all-books"},
		CliAIConsentForRows: {`consentimento para %s: %s (%d linha(s))
`, `consent for %s: %s (%d row(s))
`},
		CliAIEraseUsage:       {"uso: lumi ai consent erase <id> | --all [--yes]", "usage: lumi ai consent erase <id> | --all [--yes]"},
		CliAIConsentErased:    {"consentimento apagado", "consent erased"},
		CliAIEraseAllNeedsYes: {"apagar todos os consentimentos: confirme com --yes", "erase every consent: confirm with --yes"},
		CliAIExportedTo: {`exportado para %s
`, `exported to %s
`},
		CliAITokenCreated: {`token %q criado (%s…, %s, escopo %s, %s, vence em %s). Ele aparece só agora.
`, `token %q created (%s…, %s, scope %s, %s, expires %s). It is shown only now.
`},
	})
}
