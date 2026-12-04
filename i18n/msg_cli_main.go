package i18n

// CLI copy (lumi subcommands' human output and errors).

const (
	CliPickerNoVaults       Key = "cli.picker_no_vaults"
	CliPickerTitle          Key = "cli.picker_title"
	CliHomeOnlyTasksCards   Key = "cli.home_only_tasks_cards"
	CliHomeBookNotFound     Key = "cli.home_book_not_found"
	CliHomeDailyUnavailable Key = "cli.home_daily_unavailable"
	CliNoteTokenMove        Key = "cli.note_token_move"
	CliErrLockTimeout       Key = "cli.err_lock_timeout"
	CliWarnBooksYaml        Key = "cli.warn_books_yaml"
	CliWarnBooksYamlUpdate  Key = "cli.warn_books_yaml_update"
	CliErrorV               Key = "cli.error_v"
	CliErrUnknownFlag       Key = "cli.err_unknown_flag"
	CliErrCannotOpen        Key = "cli.err_cannot_open"
	CliErrNotDirOrMd        Key = "cli.err_not_dir_or_md"
	CliErrNotDir            Key = "cli.err_not_dir"
	CliWarnLinkPresence     Key = "cli.warn_link_presence"
	CliToastAppSignedIn     Key = "cli.toast_app_signed_in"
	CliErrAccountNeedsValue Key = "cli.err_account_needs_value"
	CliErrReadAccounts      Key = "cli.err_read_accounts"
	CliErrManyAccounts      Key = "cli.err_many_accounts"
	CliErrNoAccount         Key = "cli.err_no_account"
	CliAskingAppLink        Key = "cli.asking_app_link"
	CliErrAppLinkFailed     Key = "cli.err_app_link_failed"
)

func init() {
	def(map[Key][2]string{
		CliPickerNoVaults: {`Nenhum livro para escolher.
`, `No vaults to pick.
`},
		CliPickerTitle: {`Escolha um livro  (%d disponíveis — j/k move, enter abre, q pula)

`, `Pick a book  (%d available — j/k to move, enter to open, q to skip)

`},
		CliHomeOnlyTasksCards:   {"só tarefas e cartões se marcam", "only tasks and cards can be checked"},
		CliHomeBookNotFound:     {"livro não encontrado", "book not found"},
		CliHomeDailyUnavailable: {"nota do dia indisponível", "daily note unavailable"},
		CliNoteTokenMove: {`Nota: ainda não foi possível tirar o token do servidor de %s/.lumi/config.yaml: %v
`, `Note: could not move the server token out of %s/.lumi/config.yaml yet: %v
`},
		CliErrLockTimeout: {"o tempo de espera pela trava acabou", "timed out waiting for the lock"},
		CliWarnBooksYaml: {`Aviso: books.yaml: %v
`, `Warning: books.yaml: %v
`},
		CliWarnBooksYamlUpdate: {`Aviso: não foi possível atualizar o books.yaml: %v
`, `Warning: could not update books.yaml: %v
`},
		CliErrorV: {`Erro: %v
`, `Error: %v
`},
		CliErrUnknownFlag: {`Erro: opção desconhecida %q

`, `Error: unknown flag %q

`},
		CliErrCannotOpen: {`Erro: não foi possível abrir %q: %v
`, `Error: cannot open %q: %v
`},
		CliErrNotDirOrMd: {`Erro: %q não é uma pasta nem um arquivo .md
`, `Error: %q is not a directory or .md file
`},
		CliErrNotDir: {`Erro: %q não é uma pasta
`, `Error: %q is not a directory
`},
		CliWarnLinkPresence: {`Aviso: presença do link: %v
`, `Warning: link presence: %v
`},
		CliToastAppSignedIn:     {"Lumi.app entrou com a sessão do terminal", "Lumi.app signed in with the terminal's session"},
		CliErrAccountNeedsValue: {"--account precisa de um valor", "--account requires a value"},
		CliErrReadAccounts: {`Erro ao ler o accounts.yaml: %v
`, `Error reading accounts.yaml: %v
`},
		CliErrManyAccounts: {`Erro: %s tem mais de uma conta conectada; passe --account <usuário>.
`, `Error: %s has more than one signed-in account; pass --account <username>.
`},
		CliErrNoAccount: {`Erro: nenhuma conta conectada em %s. Rode 'lumi login %s' antes.
`, `Error: no signed-in account for %s. Run 'lumi login %s' first.
`},
		CliAskingAppLink: {`Pedindo ao Lumi.app para entrar neste terminal como %s em %s — aprove no app (Ctrl-C cancela)…
`, `Asking Lumi.app to sign this terminal in as %s on %s — approve it in the app (Ctrl-C cancels)…
`},
		CliErrAppLinkFailed: {`Erro: o link do Lumi.app falhou: %v
`, `Error: link from Lumi.app failed: %v
`},
	})
}

const (
	CliErrNotSignedIn       Key = "cli.err_not_signed_in"
	CliErrNotSignedInOrLink Key = "cli.err_not_signed_in_or_link"
	CliToastAskingApp       Key = "cli.toast_asking_app"
	CliToastSignedInViaApp  Key = "cli.toast_signed_in_via_app"
)

func init() {
	def(map[Key][2]string{
		CliErrNotSignedIn:       {"Erro: este terminal não está conectado como %s em %s. Rode 'lumi login %s'.", "Error: this terminal is not signed in as %s on %s. Run 'lumi login %s'."},
		CliErrNotSignedInOrLink: {"Erro: este terminal não está conectado como %s em %s. Rode 'lumi login %s', ou abra o Lumi.app e rode 'lumi accounts link'.", "Error: this terminal is not signed in as %s on %s. Run 'lumi login %s', or open Lumi.app and run 'lumi accounts link'."},
		CliToastAskingApp:       {"pedindo ao Lumi.app para entrar como %s em %s — aprove no app", "asking Lumi.app to sign in as %s on %s — approve it in the app"},
		CliToastSignedInViaApp:  {"entrou como %s em %s pelo Lumi.app", "signed in as %s on %s through Lumi.app"},
	})
}
