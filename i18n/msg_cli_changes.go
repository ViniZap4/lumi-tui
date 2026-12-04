package i18n

// lumi undo, lumi changes and the remote executor's errors.

const (
	CliUndoLocalNotFound       Key = "cli.undo.local_not_found"
	CliUndoNoteGone            Key = "cli.undo.note_gone"
	CliUndoNoteChangedNothing  Key = "cli.undo.note_changed_nothing"
	CliUndoNoteChanged         Key = "cli.undo.note_changed"
	CliUndoNoteAt              Key = "cli.undo.note_at"
	CliBadResponse             Key = "cli.bad_response"
	CliChangesMore             Key = "cli.changes.more"
	CliRemoteNoAgentToken      Key = "cli.remote.no_agent_token"
	CliAccountsYamlErr         Key = "cli.accounts_yaml_err"
	CliRemoteNoAccount         Key = "cli.remote.no_account"
	CliRemoteNoSession         Key = "cli.remote.no_session"
	CliRemoteUnreachable       Key = "cli.remote.unreachable"
	CliRemoteAgentTokenUnknown Key = "cli.remote.agent_token_unknown"
	CliBadServerResponse       Key = "cli.bad_server_response"
)

func init() {
	def(map[Key][2]string{
		CliUndoLocalNotFound:       {"changeset local %s não encontrado (expira em 30 dias)", "local changeset %s not found (it expires after 30 days)"},
		CliUndoNoteGone:            {"a nota %s não existe mais", "the note %s no longer exists"},
		CliUndoNoteChangedNothing:  {"a nota %s mudou depois da operação; nada foi desfeito", "the note %s changed after the operation; nothing was undone"},
		CliUndoNoteChanged:         {"a nota %s mudou depois da operação", "the note %s changed after the operation"},
		CliUndoNoteAt:              {"já existe uma nota em %s; nada foi desfeito", "a note already exists at %s; nothing was undone"},
		CliBadResponse:             {"resposta ilegível: %s", "unreadable response: %s"},
		CliChangesMore:             {" · há mais: lumi changes %s --after %d", " · more: lumi changes %s --after %d"},
		CliRemoteNoAgentToken:      {"sem token de agente (lpk_) para %s: crie um com lumi ai token create --server %s (lumi mcp age só com tokens de agente, nunca com a sua sessão)", "no agent token (lpk_) for %s: create one with lumi ai token create --server %s (lumi mcp acts only with agent tokens, never with your session)"},
		CliAccountsYamlErr:         {"accounts.yaml: %s", "accounts.yaml: %s"},
		CliRemoteNoAccount:         {"nenhuma conta conectada em %s: rode lumi login %s", "no signed-in account on %s: run lumi login %s"},
		CliRemoteNoSession:         {"este terminal não tem sessão como %s em %s: rode lumi login %s (ou lumi accounts link)", "this terminal has no session as %s on %s: run lumi login %s (or lumi accounts link)"},
		CliRemoteUnreachable:       {"servidor %s inacessível: %s", "server %s unreachable: %s"},
		CliRemoteAgentTokenUnknown: {"token de agente (lpk_) desconhecido ou revogado: crie outro com lumi ai token create", "unknown or revoked agent token (lpk_): create another with lumi ai token create"},
		CliBadServerResponse:       {"resposta do servidor ilegível: %s", "unreadable server response: %s"},
	})
}

const (
	CliErrLeftoverArgQ      Key = "cli.err_leftover_arg_q"
	CliUndoNeedsID          Key = "cli.undo.needs_id"
	CliUndoDone             Key = "cli.undo.done"
	CliUndoRedo             Key = "cli.undo.redo"
	CliChangesNotServerBook Key = "cli.changes.not_server_book"
	CliUndoNoFolder         Key = "cli.undo.no_folder"
	CliLocalLockedPlain     Key = "cli.local.locked_plain"
	CliUndoBadPath          Key = "cli.undo.bad_path"
	CliUndoCorrupt          Key = "cli.undo.corrupt"
	CliErrFlagNeedsNumber   Key = "cli.err_flag_needs_number"
	CliErrUnexpectedArgQ    Key = "cli.err_unexpected_arg_q"
	CliChangesNoLocal       Key = "cli.changes.no_local"
	CliChangesDeleted       Key = "cli.changes.deleted"
	CliRemoteManyAccounts   Key = "cli.remote.many_accounts"
	CliRemoteBadURL         Key = "cli.remote.bad_url"
	CliRemoteSessionExpired Key = "cli.remote.session_expired"
	CliRemoteConfirmStale   Key = "cli.remote.confirm_stale"
)

func init() {
	def(map[Key][2]string{
		CliErrLeftoverArgQ: {"argumento sobrando %q", "leftover argument %q"},
		CliUndoNeedsID:     {"diga o id do changeset (lumi undo <id>)", "say the changeset id (lumi undo <id>)"},
		CliUndoDone: {`desfeito: %s
`, `undone: %s
`},
		CliUndoRedo: {`refazer: lumi undo %s
`, `redo: lumi undo %s
`},
		CliChangesNotServerBook: {"%s não é um livro de servidor; diga --book", "%s is not a server book; say --book"},
		CliUndoNoFolder:         {"changeset sem pasta", "changeset without a folder"},
		CliLocalLockedPlain:     {"outro processo do lumi está escrevendo neste livro", "another lumi process is writing to this book"},
		CliUndoBadPath:          {"caminho inválido no changeset", "invalid path in the changeset"},
		CliUndoCorrupt:          {"changeset corrompido", "corrupted changeset"},
		CliErrFlagNeedsNumber:   {"%s precisa de um número", "%s requires a number"},
		CliErrUnexpectedArgQ:    {"argumento inesperado %q", "unexpected argument %q"},
		CliChangesNoLocal:       {"nenhum changeset local", "no local changeset"},
		CliChangesDeleted: {`%6d  (apagada) %s
`, `%6d  (deleted) %s
`},
		CliRemoteManyAccounts:   {"%s tem mais de uma conta; passe --account <usuário>", "%s has more than one account; pass --account <username>"},
		CliRemoteBadURL:         {"URL do servidor inválida: %v", "invalid server URL: %v"},
		CliRemoteSessionExpired: {"sessão expirada ou revogada: rode lumi login", "session expired or revoked: run lumi login"},
		CliRemoteConfirmStale:   {"a confirmação aprovada não valeu mais no reenvio (venceu ou já foi usada); nada foi aplicado", "the approved confirmation was no longer valid on resend (it expired or was already used); nothing was applied"},
	})
}
