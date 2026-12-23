package i18n

// account, bookclone and feed: messages that reach people (sign-in,
// device links, clone destinations, feed notices).

const (
	CliLocked              Key = "cli.locked"
	CliLockedUnderMin      Key = "cli.locked_under_min"
	CliLockedMin           Key = "cli.locked_min"
	CliErrInvalidLink      Key = "cli.err_invalid_link"
	CliErrLinkDenied       Key = "cli.err_link_denied"
	CliErrLinkNoSession    Key = "cli.err_link_no_session"
	CliErrLinkFailed       Key = "cli.err_link_failed"
	CliErrLinkNoPeer       Key = "cli.err_link_no_peer"
	CliDestEmpty           Key = "cli.dest.empty"
	CliDestRelative        Key = "cli.dest.relative"
	CliDestTraversal       Key = "cli.dest.traversal"
	CliDestNotDir          Key = "cli.dest.not_dir"
	CliDestNotEmpty        Key = "cli.dest.not_empty"
	CliDestMissing         Key = "cli.dest.missing"
	CliDestInsideBook      Key = "cli.dest.inside_book"
	CliFeedLostAccess      Key = "cli.feed.lost_access"
	CliFeedLostUnsent      Key = "cli.feed.lost_unsent"
	CliFeedLostExpired     Key = "cli.feed.lost_expired"
	CliFeedRevokedUnsent   Key = "cli.feed.revoked_unsent"
	CliFeedNotChecked      Key = "cli.feed.not_checked"
	CliFeedRestored        Key = "cli.feed.restored"
	CliFeedSevered         Key = "cli.feed.severed"
	CliFeedConflictLineage Key = "cli.feed.conflict_lineage"
	CliFeedConflict        Key = "cli.feed.conflict"
	CliFeedPushErr         Key = "cli.feed.push_err"
	CliFeedCanvasWaits     Key = "cli.feed.canvas_waits"
	CliFeedPullErr         Key = "cli.feed.pull_err"
	CliFeedUnreadable      Key = "cli.feed.unreadable"
	CliFeedPathNoAccess    Key = "cli.feed.path_no_access"
	CliFeedCanvasNotYet    Key = "cli.feed.canvas_not_yet"
	CliFeedHiddenText      Key = "cli.feed.hidden_text"
	CliFeedOutside         Key = "cli.feed.outside"

	CliFeedBooksAdded Key = "cli.feed.books_added"
)

func init() {
	def(map[Key][2]string{
		CliLocked:              {"conta bloqueada", "account locked"},
		CliLockedUnderMin:      {"conta bloqueada — menos de 1 min", "account locked — under 1 min"},
		CliLockedMin:           {"conta bloqueada — %d min", "account locked — %d min"},
		CliErrInvalidLink:      {"o link do aparelho é inválido ou venceu", "device link is invalid or expired"},
		CliErrLinkDenied:       {"o Lumi.app não permitiu a entrada", "Lumi.app did not allow the sign-in"},
		CliErrLinkNoSession:    {"o Lumi.app não tem sessão para esta conta", "Lumi.app has no session for this account"},
		CliErrLinkFailed:       {"o Lumi.app não conseguiu criar um link", "Lumi.app could not create a link"},
		CliErrLinkNoPeer:       {"o Lumi.app não está aberto", "Lumi.app is not running"},
		CliDestEmpty:           {"informe uma pasta", "enter a folder"},
		CliDestRelative:        {"use um caminho absoluto ou começando com ~/", "use an absolute path or one starting with ~/"},
		CliDestTraversal:       {"o caminho não pode conter ..", "the path cannot contain .."},
		CliDestNotDir:          {"já existe um arquivo com esse nome", "a file with that name already exists"},
		CliDestNotEmpty:        {"a pasta já existe e não está vazia", "the folder already exists and is not empty"},
		CliDestMissing:         {"a pasta não existe", "the folder does not exist"},
		CliDestInsideBook:      {"fica dentro do livro %q — escolha outra pasta", "it is inside the book %q — choose another folder"},
		CliFeedLostAccess:      {"Você não tem mais acesso a %q", "You no longer have access to %q"},
		CliFeedSevered:         {"Este livro deixou de sincronizar com %s", "This book stopped syncing with %s"},
		CliFeedConflictLineage: {"%s foi recriada no servidor: sua edição offline foi salva em %s (conflito offline)", "%s was recreated on the server: your offline edit was saved to %s (offline conflict)"},
		CliFeedConflict:        {"Conflito em %s: a versão do servidor ficou na nota; a sua foi salva em %s", "Conflict in %s: the server version stayed in the note; yours was saved to %s"},
		CliFeedPushErr:         {"%s envio %s", "%s push %s"},
		CliFeedPullErr:         {"%s recebimento %s", "%s pull %s"},
		CliFeedOutside:         {"o caminho passa por um link que sai do livro (ou não leva a lugar nenhum); nada foi gravado nem enviado através dele", "the path goes through a link that leaves the book (or leads nowhere); nothing was written or sent through it"},
		CliFeedUnreadable:      {"o arquivo não pôde ser lido como esta nota; confira o cabeçalho", "the file could not be read as this note; check its header"},
		CliFeedPathNoAccess:    {"um arquivo sem acesso ocupa este caminho; mova-o para fora do livro para receber a nota", "a file without access holds this path; move it out of the book to receive the note"},
		CliFeedCanvasNotYet:    {"o servidor ainda não consegue abrir este quadro; o arquivo fica aqui e não foi enviado", "the server cannot open this canvas yet; the file stays here and was not sent"},
		CliFeedHiddenText:      {"tem o mesmo texto de uma nota a que você não tem mais acesso; não foi enviado. Se o texto mudar, será enviado como nota nova", "it has the same text as a note you no longer have access to; it was not sent. If its text changes, it will be sent as a new note"},
	})
	defN(map[Key][2][2]string{
		CliFeedLostUnsent: {{"Você não tem mais acesso a %q desde %s; %d texto não enviado continua em %s (rascunhos por 30 dias)", "Você não tem mais acesso a %q desde %s; %d textos não enviados continuam em %s (rascunhos por 30 dias)"},
			{"You have had no access to %q since %s; %d unsent text is still in %s (drafts for 30 days)", "You have had no access to %q since %s; %d unsent texts are still in %s (drafts for 30 days)"}},
		CliFeedLostExpired: {{"Você não tem mais acesso a %q; %d rascunho sem mudanças há mais de 30 dias foi apagado", "Você não tem mais acesso a %q; %d rascunhos sem mudanças há mais de 30 dias foram apagados"},
			{"You no longer have access to %q; %d draft unchanged for more than 30 days was deleted", "You no longer have access to %q; %d drafts unchanged for more than 30 days were deleted"}},
		CliFeedRevokedUnsent: {{"Você não tem mais acesso a %q; %d texto não enviado foi apagado", "Você não tem mais acesso a %q; %d textos não enviados foram apagados"},
			{"You no longer have access to %q; %d unsent text was deleted", "You no longer have access to %q; %d unsent texts were deleted"}},
		CliFeedNotChecked: {{"%s: não deu para conferir se %d nota tem texto não enviado; o texto guardado dela fica neste aparelho", "%s: não deu para conferir se %d notas têm texto não enviado; os textos guardados delas ficam neste aparelho"},
			{"%s: could not check whether %d note has unsent text; its stored text stays on this device", "%s: could not check whether %d notes have unsent text; their stored texts stay on this device"}},
		CliFeedCanvasWaits: {{"%s: %d canvas não foi enviado e espera a sua resposta (%s); veja nos detalhes do livro", "%s: %d canvas não foram enviados e esperam a sua resposta (%s, …); veja nos detalhes do livro"},
			{"%s: %d canvas was not sent and waits for your answer (%s); see the book details", "%s: %d canvases were not sent and wait for your answer (%s, …); see the book details"}},
		CliFeedRestored: {{"O servidor de %q voltou a um estado mais antigo e não tem mais %d nota daqui. O arquivo ficou neste aparelho e não foi enviado; lumi vault sync mostra qual é", "O servidor de %q voltou a um estado mais antigo e não tem mais %d notas daqui. Os arquivos ficaram neste aparelho e não foram enviados; lumi vault sync mostra quais são"},
			{"The server of %q went back to an older state and no longer has %d note from here. The file stays on this device and was not sent; lumi vault sync shows which", "The server of %q went back to an older state and no longer has %d notes from here. The files stay on this device and were not sent; lumi vault sync shows which"}},
		CliFeedBooksAdded: {{"%d livro adicionado de %s", "%d livros adicionados de %s"}, {"%d book added from %s", "%d books added from %s"}},
	})
}

const (
	CliErrNoSignedInAccount Key = "cli.err_no_signed_in_account"
	CliErrAmbiguousAccount  Key = "cli.err_ambiguous_account"
	CliErrRegistryLost      Key = "cli.err_registry_lost"
	CliErrTokensBlank       Key = "cli.err_tokens_blank"
	CliErrBooksDamaged      Key = "cli.err_books_damaged"
	CliErrLinkGone          Key = "cli.err_link_gone"
	CliErrLinkEnded         Key = "cli.err_link_ended"
	CliErrLinkNotIssued     Key = "cli.err_link_not_issued"
	CliErrFilesUnsupported  Key = "cli.err_files_unsupported"
	CliErrFileExists        Key = "cli.err_file_exists"
	CliErrFeedUnsupported   Key = "cli.err_feed_unsupported"
	CliErrServerURLRequired Key = "cli.err_server_url_required"
	CliErrParseServerURL    Key = "cli.err_parse_server_url"
	CliErrServerURLScheme   Key = "cli.err_server_url_scheme"
	CliErrServerURLHost     Key = "cli.err_server_url_host"
	CliErrLockOther         Key = "cli.err_lock_other"
	CliFileTooLarge         Key = "cli.file.too_large"
	CliFileBadType          Key = "cli.file.bad_type"
	CliFileNoPerm           Key = "cli.file.no_perm"
	CliFileAppeared         Key = "cli.file.appeared"
	CliFileChecksum         Key = "cli.file.checksum"
	CliLinkNotBound         Key = "cli.link.not_bound"
	CliLinkGone             Key = "cli.link.gone"
	CliLinkAlready          Key = "cli.link.already"
	CliErrNoAnswer          Key = "cli.err_no_answer"
)

func init() {
	def(map[Key][2]string{
		CliErrNoSignedInAccount: {"nenhuma conta conectada", "no signed-in account"},
		CliErrAmbiguousAccount:  {"mais de uma conta neste servidor; passe --account <usuário>", "more than one account on this server; pass --account <username>"},
		CliErrRegistryLost:      {"accounts.yaml sumiu ou está incompleto, mas tokens.yaml ainda guarda sessões; nada foi apagado. Restaure accounts.yaml, ou apague tokens.yaml para entrar de novo; as sessões antigas continuam valendo até expirarem, a senha mudar ou o administrador encerrá-las", "accounts.yaml is missing or incomplete, but tokens.yaml still holds sessions; nothing was deleted. Restore accounts.yaml, or delete tokens.yaml to sign in again; the old sessions stay valid until they expire, the password changes or the administrator ends them"},
		CliErrTokensBlank:       {"tokens.yaml está vazio; nada foi apagado. Restaure o arquivo, ou apague-o para entrar de novo", "tokens.yaml is empty; nothing was deleted. Restore the file, or delete it to sign in again"},
		CliErrBooksDamaged:      {"books.yaml está vazio ou incompleto; nada foi mudado. Restaure o arquivo, ou apague-o para começar uma lista nova", "books.yaml is empty or incomplete; nothing was changed. Restore the file, or delete it to start a new list"},
		CliErrLinkGone:          {"o pedido não vale mais", "the request is no longer open"},
		CliErrLinkEnded:         {"a sessão desta conta acabou; entre de novo antes de permitir", "this account's session is over; sign in again before allowing it"},
		CliErrLinkNotIssued:     {"não foi possível permitir: o servidor não criou o acesso", "could not allow it: the server did not create the access"},
		CliErrFilesUnsupported:  {"o servidor ainda não aceita anexos", "server does not support attachments yet"},
		CliErrFileExists:        {"o arquivo já existe no servidor", "file already exists on the server"},
		CliErrFeedUnsupported:   {"o servidor ainda não tem o feed de livros", "server does not support the book feed yet"},
		CliErrServerURLRequired: {"a URL do servidor é obrigatória", "server URL is required"},
		CliErrParseServerURL:    {"ler a URL do servidor: %w", "parse server URL: %w"},
		CliErrServerURLScheme:   {"a URL do servidor precisa usar http ou https, veio %q", "server URL must use http or https, got %q"},
		CliErrServerURLHost:     {"a URL do servidor precisa de um host", "server URL must include a host"},
		CliErrLockOther:         {"o tempo de espera por outro processo do lumi acabou", "timed out waiting for another lumi process"},
		CliFileTooLarge:         {"arquivo maior do que o servidor aceita: %w", "file larger than the server allows: %w"},
		CliFileBadType:          {"tipo de arquivo não aceito, ou o conteúdo não bate com a extensão: %w", "file type not supported, or content does not match the extension: %w"},
		CliFileNoPerm:           {"sem permissão para enviar arquivos a este livro: %w", "no permission to upload to this book: %w"},
		CliFileAppeared:         {"um arquivo com este nome apareceu no servidor enquanto isso; sincronize de novo", "a file with this name appeared on the server meanwhile; sync again"},
		CliFileChecksum:         {"o checksum não bate (o arquivo mudou no servidor enquanto isso?)", "checksum mismatch (file changed on the server meanwhile?)"},
		CliLinkNotBound:         {"o livro %q não está ligado a um servidor", "the book %q is not bound to a server"},
		CliLinkGone:             {"livro %q não está mais na lista", "book %q is no longer in the list"},
		CliLinkAlready:          {"a pasta já é o livro %q", "the folder already is the book %q"},
		CliErrNoAnswer:          {"o servidor respondeu sem o conteúdo pedido; tente de novo", "the server answered without what was asked for; try again"},
	})
}
