package i18n

// CLI copy (lumi subcommands' human output and errors).

const (
	CliErrReadAccountsFile    Key = "cli.err_read_accounts_file"
	CliNoAccountsFile         Key = "cli.no_accounts_file"
	CliAcctSignedIn           Key = "cli.acct.signed_in"
	CliAcctNeedsSignIn        Key = "cli.acct.needs_sign_in"
	CliAcctDisplayName        Key = "cli.acct.display_name"
	CliAcctTokenExpires       Key = "cli.acct.token_expires"
	CliAcct401                Key = "cli.acct.401"
	CliErrSeeAccounts         Key = "cli.err_see_accounts"
	CliAcctAlreadySignedIn    Key = "cli.acct.already_signed_in"
	CliAcctAllSignedIn        Key = "cli.acct.all_signed_in"
	CliAcctSignedInViaApp     Key = "cli.acct.signed_in_via_app"
	CliAcctSignoutUnreachable Key = "cli.acct.signout_unreachable"
	CliErrWriteAccountsFile   Key = "cli.err_write_accounts_file"
	CliAcctRemovedMac         Key = "cli.acct.removed_mac"
	CliAcctSignedOutMac       Key = "cli.acct.signed_out_mac"
	CliAcctSignedOutTerminal  Key = "cli.acct.signed_out_terminal"
	CliAcctTailAppStays       Key = "cli.acct.tail_app_stays"
	CliLoginNeedsURL          Key = "cli.login.needs_url"
	CliLoginSignInTo          Key = "cli.login.sign_in_to"
	CliLoginUsername          Key = "cli.login.username"
	CliLoginErrReadUser       Key = "cli.login.err_read_user"
	CliLoginUserRequired      Key = "cli.login.user_required"
	CliLoginErrReadPass       Key = "cli.login.err_read_pass"
	CliLoginPassRequired      Key = "cli.login.pass_required"
	CliLoginFailed            Key = "cli.login.failed"
	CliLoginSignedIn          Key = "cli.login.signed_in"
	CliLoginAppToo            Key = "cli.login.app_too"
	CliLoginPassword          Key = "cli.login.password"
	CliLoginInvalidCreds      Key = "cli.login.invalid_creds"
	CliLoginValidation        Key = "cli.login.validation"
	CliLoginTooMany           Key = "cli.login.too_many"
	CliBooksErrUnknownSub     Key = "cli.books.err_unknown_sub"
	CliErrReadBooksYaml       Key = "cli.err_read_books_yaml"
	CliBooksImported          Key = "cli.books.imported"
	CliBooksWarnReadOnly      Key = "cli.books.warn_read_only"
	CliErrWriteBooksYaml      Key = "cli.err_write_books_yaml"
	CliBooksIncompleteBinding Key = "cli.books.incomplete_binding"
	CliErrUnknownFlagLine     Key = "cli.err_unknown_flag_line"
	CliBooksNone              Key = "cli.books.none"
	CliBooksPath              Key = "cli.books.path"
	CliBooksPathNone          Key = "cli.books.path_none"
	CliErrUnexpectedArg       Key = "cli.err_unexpected_arg"
	CliNoAccounts             Key = "cli.no_accounts"
	CliWarnV                  Key = "cli.warn_v"
	CliBooksAddedFrom         Key = "cli.books.added_from"
	CliBooksNoticeSwitch      Key = "cli.books.notice_switch"
	CliBooksLostAccess        Key = "cli.books.lost_access"
	CliBooksUpToDate          Key = "cli.books.up_to_date"
	CliErrFlagNeedsValue      Key = "cli.err_flag_needs_value"
	CliErrUnknownFlagQ        Key = "cli.err_unknown_flag_q"
	CliBooksLinkOneArg        Key = "cli.books.link_one_arg"
	CliBooksLinkNeedsServer   Key = "cli.books.link_needs_server"
	CliErrorUsage             Key = "cli.error_usage"
	CliBooksNotDirNorBook     Key = "cli.books.not_dir_nor_book"
	CliBooksAlreadyRegistered Key = "cli.books.already_registered"
	CliBooksLinkedLocal       Key = "cli.books.linked_local"
	CliErrPlainHTTP           Key = "cli.err_plain_http"
	CliErrListVaults          Key = "cli.err_list_vaults"
	CliBooksInferVault        Key = "cli.books.infer_vault"
	CliBooksVaultNotFound     Key = "cli.books.vault_not_found"
	CliBooksKept              Key = "cli.books.kept"
	CliBooksKeptSince         Key = "cli.books.kept_since"
	CliBooksKeeperOther       Key = "cli.books.keeper_other"
	CliBooksKeeperTUI         Key = "cli.books.keeper_tui"
	CliBooksVaultAlreadyBound Key = "cli.books.vault_already_bound"
	CliBooksBound             Key = "cli.books.bound"
	CliBooksPushHint          Key = "cli.books.push_hint"
	CliBooksUnlinkOneArg      Key = "cli.books.unlink_one_arg"
	CliBooksNoMatch           Key = "cli.books.no_match"
	CliBooksNowLocal          Key = "cli.books.now_local"
	CliBooksRemoved           Key = "cli.books.removed"
	CliBooksRenameUsage       Key = "cli.books.rename_usage"
	CliBooksNameEmpty         Key = "cli.books.name_empty"
	CliBooksIncompleteRelink  Key = "cli.books.incomplete_relink"
	CliBooksRenameNeedsManage Key = "cli.books.rename_needs_manage"
	CliBooksRenameServerErr   Key = "cli.books.rename_server_err"
	CliBooksRenamed           Key = "cli.books.renamed"
	CliBooksUseUsage          Key = "cli.books.use_usage"
	CliBooksActive            Key = "cli.books.active"
	CliBooksNoFolder          Key = "cli.books.no_folder"
	CliWarnBooksNotUpdated    Key = "cli.warn_books_not_updated"
)

func init() {
	def(map[Key][2]string{
		CliErrReadAccountsFile: {`Erro ao ler o arquivo de contas: %v
`, `Error reading accounts file: %v
`},
		CliNoAccountsFile: {`Nenhuma conta. Entre com: lumi login <url-do-servidor>
(arquivo: %s)
`, `No accounts. Sign in with: lumi login <server-url>
(file: %s)
`},
		CliAcctSignedIn:    {"conectada", "signed in"},
		CliAcctNeedsSignIn: {"precisa entrar (lumi login, ou lumi accounts link com o Lumi.app aberto)", "needs sign-in (lumi login, or lumi accounts link with Lumi.app open)"},
		CliAcctDisplayName: {`  nome: %s
`, `  display name: %s
`},
		CliAcctTokenExpires: {`  token vence: %s
`, `  token expires: %s
`},
		CliAcct401: {"401 (token inválido ou vencido)", "401 (token invalid or expired)"},
		CliErrSeeAccounts: {`Erro: %v (veja 'lumi accounts')
`, `Error: %v (see 'lumi accounts')
`},
		CliAcctAlreadySignedIn: {`Já conectado como %s em %s.
`, `Already signed in as %s on %s.
`},
		CliAcctAllSignedIn: {"Todas as contas estão conectadas neste terminal.", "Every account is signed in on this terminal."},
		CliAcctSignedInViaApp: {`Conectado como %s em %s pelo Lumi.app.
`, `Signed in as %s on %s through Lumi.app.
`},
		CliAcctSignoutUnreachable: {`Aviso: não deu para falar com %s para encerrar a sessão (%v); ela foi removida aqui.
`, `Warning: could not reach %s to end the session (%v); it was removed locally.
`},
		CliErrWriteAccountsFile: {`Erro ao gravar o arquivo de contas: %v
`, `Error writing accounts file: %v
`},
		CliAcctRemovedMac: {`Removeu %s %s%s.
`, `Removed %s %s%s.
`},
		CliAcctSignedOutMac: {`Saiu de %s %s%s.
`, `Signed out of %s %s%s.
`},
		CliAcctSignedOutTerminal: {`Saiu de %s.%s
`, `Signed out of %s.%s
`},
		CliAcctTailAppStays: {" O Lumi.app continua conectado.", " Lumi.app stays signed in."},
		CliLoginNeedsURL: {`Erro: lumi login precisa da URL do servidor.

`, `Error: lumi login requires a server URL.

`},
		CliLoginSignInTo: {`Entrar em %s
`, `Sign in to %s
`},
		CliLoginUsername: {"Usuário: ", "Username: "},
		CliLoginErrReadUser: {`Erro ao ler o usuário: %v
`, `Error reading username: %v
`},
		CliLoginUserRequired: {`Erro: o usuário é obrigatório.
`, `Error: username is required.
`},
		CliLoginErrReadPass: {`Erro ao ler a senha: %v
`, `Error reading password: %v
`},
		CliLoginPassRequired: {`Erro: a senha é obrigatória.
`, `Error: password is required.
`},
		CliLoginFailed: {`Falha ao entrar: %s
`, `Login failed: %s
`},
		CliLoginSignedIn: {`Conectado como %s (%s).
Conta salva em %s (token no tokens.yaml).
`, `Signed in as %s (%s).
Account saved to %s (token in tokens.yaml).
`},
		CliLoginAppToo:       {"O Lumi.app também está conectado.", "Lumi.app is signed in too."},
		CliLoginPassword:     {"Senha: ", "Password: "},
		CliLoginInvalidCreds: {"usuário ou senha inválidos", "invalid username or password"},
		CliLoginValidation:   {"validação falhou", "validation failed"},
		CliLoginTooMany:      {"tentativas demais de entrar — tente de novo mais tarde", "too many sign-in attempts — try again later"},
		CliBooksErrUnknownSub: {`Erro: subcomando de books desconhecido %q

`, `Error: unknown books subcommand %q

`},
		CliErrReadBooksYaml: {`Erro ao ler o books.yaml: %v
`, `Error reading books.yaml: %v
`},
		CliBooksImported: {`%d livro(s) importado(s) do vaults.yaml para %s (o vaults.yaml ficou como estava).
`, `Imported %d book(s) from vaults.yaml into %s (vaults.yaml left as is).
`},
		CliBooksWarnReadOnly: {`Aviso: %s é somente leitura para esta versão do lumi: %s
`, `Warning: %s is read-only for this lumi version: %s
`},
		CliErrWriteBooksYaml: {`Erro ao gravar o books.yaml: %v
`, `Error writing books.yaml: %v
`},
		CliBooksIncompleteBinding: {"  (erro: ligação incompleta — lumi books link --server)", "  (error: incomplete binding — lumi books link --server)"},
		CliErrUnknownFlagLine: {`Erro: opção desconhecida %q
`, `Error: unknown flag %q
`},
		CliBooksNone: {"Nenhum livro ainda. Adicione um com 'lumi books link <pasta>' ou 'lumi login <servidor>' + 'lumi books refresh'.", "No books yet. Add one with 'lumi books link <path>' or 'lumi login <server>' + 'lumi books refresh'."},
		CliBooksPath: {`      pasta: %s
`, `      path: %s
`},
		CliBooksPathNone: {"      pasta: (nenhuma — clone com 'lumi vault clone')", "      path: (none — clone with 'lumi vault clone')"},
		CliErrUnexpectedArg: {`Erro: argumento inesperado %q
`, `Error: unexpected argument %q
`},
		CliNoAccounts: {"Nenhuma conta. Entre com: lumi login <url-do-servidor>", "No accounts. Sign in with: lumi login <server-url>"},
		CliWarnV: {`Aviso: %v
`, `Warning: %v
`},
		CliBooksAddedFrom: {`%d livro(s) adicionado(s) de %s
`, `%d book(s) added from %s
`},
		CliBooksNoticeSwitch: {`%s: %s Use 'lumi books link %q --server <url>' para trocar.
`, `%s: %s Use 'lumi books link %q --server <url>' to switch.
`},
		CliBooksLostAccess: {`Você não tem mais acesso a %q (%s). Tire-o da lista com 'lumi books unlink %s'.
`, `You no longer have access to %q (%s). Remove it with 'lumi books unlink %s'.
`},
		CliBooksUpToDate:        {"Os livros estão em dia com as suas contas.", "Books are up to date with your accounts."},
		CliErrFlagNeedsValue:    {"%s precisa de um valor", "%s requires a value"},
		CliErrUnknownFlagQ:      {"opção desconhecida %q", "unknown flag %q"},
		CliBooksLinkOneArg:      {"link recebe exatamente um <pasta|livro>", "link takes exactly one <path|book>"},
		CliBooksLinkNeedsServer: {"--account/--vault precisam de --server", "--account/--vault need --server"},
		CliErrorUsage: {`Erro: %v

%s`, `Error: %v

%s`},
		CliBooksNotDirNorBook: {`Erro: %q não é uma pasta nem um livro conhecido
`, `Error: %q is neither a directory nor a known book
`},
		CliBooksAlreadyRegistered: {`%q já está registrado como o livro %q.
`, `%q is already registered as book %q.
`},
		CliBooksLinkedLocal: {`Livro local %q ligado em %s
`, `Linked local book %q at %s
`},
		CliErrPlainHTTP: {`Erro: http simples só é permitido para localhost, IPs privados e *.local (%s)
`, `Error: plain http is only allowed for localhost, private IPs and *.local (%s)
`},
		CliErrListVaults: {`Erro: listar livros: %v
`, `Error: list vaults: %v
`},
		CliBooksInferVault: {`Erro: não deu para deduzir o livro; passe --vault <slug|id> (%d livro(s) visível(is) em %s)
`, `Error: could not infer the vault; pass --vault <slug|id> (%d vault(s) visible at %s)
`},
		CliBooksVaultNotFound: {`Erro: livro %q não encontrado em %s
`, `Error: vault %q not found at %s
`},
		CliBooksKept: {"a pasta %s já é espelhada por %s: dois programas na mesma pasta tomariam um as gravações do outro por edições suas. Desfaça o vínculo no outro programa; apague .lumi/mirror.json dessa pasta só se nenhum outro programa a usa",
			"the folder %s is already mirrored by %s: two programs in one folder would each take what the other writes for your edits. Unlink it in the other program; delete .lumi/mirror.json in that folder only if no other program uses it"},
		CliBooksKeptSince: {"a pasta %s já é espelhada por %s desde %s: dois programas na mesma pasta tomariam um as gravações do outro por edições suas. Desfaça o vínculo no outro programa; apague .lumi/mirror.json dessa pasta só se nenhum outro programa a usa",
			"the folder %s has been mirrored by %s since %s: two programs in one folder would each take what the other writes for your edits. Unlink it in the other program; delete .lumi/mirror.json in that folder only if no other program uses it"},
		CliBooksKeeperOther: {"outro programa", "another program"},
		CliBooksKeeperTUI:   {"outro lumi no terminal", "another lumi in the terminal"},
		CliBooksVaultAlreadyBound: {`Erro: o livro do servidor %q já está ligado ao livro %q (um livro por livro do servidor). Desligue-o antes.
`, `Error: vault %q is already bound to book %q (one book per vault). Unlink it first.
`},
		CliBooksBound: {`Livro %q ligado a %s@%s (livro do servidor %s).
`, `Book %q bound to %s@%s (vault %s).
`},
		CliBooksPushHint: {`Envie as notas existentes com: lumi vault sync %s/%s %s --account %s
`, `Push existing notes with: lumi vault sync %s/%s %s --account %s
`},
		CliBooksUnlinkOneArg: {`Erro: unlink recebe exatamente um <livro>
`, `Error: unlink takes exactly one <book>
`},
		CliBooksNoMatch: {`Nenhum livro corresponde a %q.
`, `No book matches %q.
`},
		CliBooksNowLocal: {`O livro %q agora é local; o servidor não mudou.
`, `Book %q is now local; the server vault was not touched.
`},
		CliBooksRemoved: {`%q saiu da lista; nenhum arquivo foi apagado e o servidor não mudou.
`, `Removed %q from the list; no files were deleted and the server was not touched.
`},
		CliBooksRenameUsage: {`Erro: uso: lumi books rename <livro> <nome>
`, `Error: usage: lumi books rename <book> <name>
`},
		CliBooksNameEmpty:         {"Erro: o nome não pode ficar vazio", "Error: name must not be empty"},
		CliBooksIncompleteRelink:  {"Erro: a ligação deste livro está incompleta; religue-o antes (lumi books link <livro> --server <url>)", "Error: this book's binding is incomplete; relink it first (lumi books link <book> --server <url>)"},
		CliBooksRenameNeedsManage: {"Erro: renomear um livro ligado renomeia para todos os membros e exige a capacidade vault.manage.", "Error: renaming a bound book renames it for every member and needs the vault.manage capability."},
		CliBooksRenameServerErr: {`Erro: renomear no servidor: %v
`, `Error: rename on server: %v
`},
		CliBooksRenamed: {`%q renomeado para %q.
`, `Renamed %q -> %q.
`},
		CliBooksUseUsage: {"Erro: uso: lumi books use <livro>", "Error: usage: lumi books use <book>"},
		CliBooksActive: {`Livro ativo: %s
`, `Active book: %s
`},
		CliBooksNoFolder: {"Este livro ainda não tem pasta local; clone com 'lumi vault clone'.", "This book has no local folder yet; clone it with 'lumi vault clone'."},
		CliWarnBooksNotUpdated: {`Aviso: o books.yaml não foi atualizado: %v
`, `Warning: books.yaml not updated: %v
`},
	})
}

const CliAcctDead Key = "cli.acct.dead"

func init() { def(map[Key][2]string{CliAcctDead: {"morta — %s", "dead — %s"}}) }
