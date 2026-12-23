package i18n

// CLI copy of `lumi books link --create|--into` (SPEC-LIVROS-SERVIDORES §2, §3.4).

const (
	LinkErrCreateInto     Key = "cli.link.err_create_into"
	LinkErrNeedsServer    Key = "cli.link.err_needs_server"
	LinkErrVaultFlag      Key = "cli.link.err_vault_flag"
	LinkErrNotDir         Key = "cli.link.err_not_dir"
	LinkErrNoJob          Key = "cli.link.err_no_job"
	LinkErrJobPending     Key = "cli.link.err_job_pending"
	LinkErrNoConfirm      Key = "cli.link.err_no_confirm"
	LinkErrBoundElsewhere Key = "cli.link.err_bound_elsewhere"
	LinkErrVaultNotFound  Key = "cli.link.err_vault_not_found"
	LinkErrReadOnlyVault  Key = "cli.link.err_read_only_vault"
	LinkErrScan           Key = "cli.link.err_scan"
	LinkErrEmpty          Key = "cli.link.err_empty"
	LinkErrJob            Key = "cli.link.err_job"
	LinkErrNeedsLogin     Key = "cli.link.err_needs_login"
	LinkErrInterrupted    Key = "cli.link.err_interrupted"
	LinkErrBook           Key = "cli.link.err_book"

	LinkDiscTitle      Key = "cli.link.disc_title"
	LinkDiscDest       Key = "cli.link.disc_dest"
	LinkDiscMembers    Key = "cli.link.disc_members"
	LinkDiscCounts     Key = "cli.link.disc_counts"
	LinkDiscSkipped    Key = "cli.link.disc_skipped"
	LinkDiscCopies     Key = "cli.link.disc_copies"
	LinkDiscCopiesSent Key = "cli.link.disc_copies_sent"
	LinkDiscLargest    Key = "cli.link.disc_largest"
	LinkDiscSends      Key = "cli.link.disc_sends"
	LinkDiscNotSent    Key = "cli.link.disc_not_sent"
	LinkDiscSensitive  Key = "cli.link.disc_sensitive"
	LinkDiscRetention  Key = "cli.link.disc_retention"
	LinkDiscAccepted   Key = "cli.link.disc_accepted"
	LinkDiscGrown      Key = "cli.link.disc_grown"

	LinkAskSend      Key = "cli.link.ask_send"
	LinkAskExclude   Key = "cli.link.ask_exclude"
	LinkAskWriteIDs  Key = "cli.link.ask_write_ids"
	LinkAskConflict  Key = "cli.link.ask_conflict"
	LinkConflictItem Key = "cli.link.conflict_item"
	LinkDeclined     Key = "cli.link.declined"
	LinkIDsWritten   Key = "cli.link.ids_written"

	LinkDryCreate     Key = "cli.link.dry_create"
	LinkDryMerge      Key = "cli.link.dry_merge"
	LinkProgressNote  Key = "cli.link.progress_note"
	LinkProgressFile  Key = "cli.link.progress_file"
	LinkResuming      Key = "cli.link.resuming"
	LinkCreated       Key = "cli.link.created"
	LinkKeepServer    Key = "cli.link.keep_server"
	LinkKeepBothMoved Key = "cli.link.keep_both_moved"
	LinkSeedMissed    Key = "cli.link.seed_missed"
	LinkSettingsSent  Key = "cli.link.settings_sent"
	LinkSettingsFail  Key = "cli.link.settings_fail"
	LinkSettingsKept  Key = "cli.link.settings_kept"

	LinkRepTitleDone Key = "cli.link.rep_title_done"
	LinkRepTitleInc  Key = "cli.link.rep_title_inc"
	LinkRepFiles     Key = "cli.link.rep_files"
	LinkRepCounts    Key = "cli.link.rep_counts"
	LinkRepBytes     Key = "cli.link.rep_bytes"
	LinkRepEpochs    Key = "cli.link.rep_epochs"
	LinkRepProblems  Key = "cli.link.rep_problems"
	LinkRepProblem   Key = "cli.link.rep_problem"
	LinkRepCopy      Key = "cli.link.rep_copy"
	LinkRepResume    Key = "cli.link.rep_resume"
	LinkRepJobFile   Key = "cli.link.rep_job_file"
	LinkRepDupEntry  Key = "cli.link.rep_dup_entry"

	SyncCreating    Key = "cli.sync.creating"
	SyncCreated     Key = "cli.sync.created"
	SyncCreatedLine Key = "cli.sync.created_line"
	SyncCreatePlan  Key = "cli.sync.create_plan"
	SyncCreateErr   Key = "cli.sync.create_err"
	SyncCreatedSum  Key = "cli.sync.created_sum"
)

func init() {
	def(map[Key][2]string{
		LinkErrCreateInto:     {"--create e --into são excludentes", "--create and --into are mutually exclusive"},
		LinkErrNeedsServer:    {"informe --server <url> (ou --resume em uma pasta com job pendente)", "pass --server <url> (or --resume on a folder with a pending job)"},
		LinkErrVaultFlag:      {"--vault só liga sem enviar; para enviar a pasta use --into <slug|id>", "--vault only binds without uploading; to upload the folder use --into <slug|id>"},
		LinkErrNotDir:         {"%s não é uma pasta\n", "%s is not a folder\n"},
		LinkErrNoJob:          {"nenhum job de ligação para retomar em %s\n", "no link job to resume for %s\n"},
		LinkErrJobPending:     {"há um envio inacabado desta pasta (%s). Use --resume para continuar.\n", "this folder has an unfinished upload (%s). Use --resume to continue.\n"},
		LinkErrNoConfirm:      {"o aviso de envio precisa de confirmação: rode em um terminal ou passe --yes\n", "the upload notice needs confirmation: run in a terminal or pass --yes\n"},
		LinkErrBoundElsewhere: {"o livro %q já está ligado a %s; desligue-o primeiro (lumi books unlink)\n", "book %q is already bound to %s; unlink it first (lumi books unlink)\n"},
		LinkErrVaultNotFound:  {"livro %q não encontrado em %s (você é membro dele?)\n", "book %q not found on %s (are you a member?)\n"},
		LinkErrReadOnlyVault:  {"você não pode editar o livro %q (precisa de note.create e note.edit)\n", "you cannot edit book %q (needs note.create and note.edit)\n"},
		LinkErrScan:           {"erro ao ler a pasta: %v\n", "could not read the folder: %v\n"},
		LinkErrEmpty:          {"nada para enviar: a pasta não tem notas nem anexos aceitos\n", "nothing to upload: the folder has no notes or supported attachments\n"},
		LinkErrJob:            {"erro no job de ligação: %v\n", "link job error: %v\n"},
		LinkErrNeedsLogin:     {"Precisa entrar: a sessão expirou. Rode 'lumi login %s' e depois 'lumi books link %s --resume'.\n", "Sign-in needed: the session expired. Run 'lumi login %s' then 'lumi books link %s --resume'.\n"},
		LinkErrInterrupted:    {"envio interrompido: %v\nO job foi guardado em %s; continue com --resume.\n", "upload interrupted: %v\nThe job was kept at %s; continue with --resume.\n"},
		LinkErrBook:           {"erro ao registrar o livro: %v\n", "could not register the book: %v\n"},

		LinkDiscTitle:      {"Enviar este livro para o servidor\n", "Upload this book to the server\n"},
		LinkDiscDest:       {"  Destino: %s (%s), conta %s\n  Todos com acesso, agora e depois, poderão ler estas notas.\n", "  Destination: %s (%s), account %s\n  Everyone with access, now and later, will be able to read these notes.\n"},
		LinkDiscMembers:    {"  Membros atuais: %s\n", "  Current members: %s\n"},
		LinkDiscCounts:     {"  Conteúdo: %d nota(s), %d canvas, %d anexo(s); %d byte(s) no total\n", "  Contents: %d note(s), %d canvas(es), %d attachment(s); %d byte(s) in total\n"},
		LinkDiscSkipped:    {"  Não serão enviados (limite ou formato): %d arquivo(s)\n", "  Will not be sent (limit or format): %d file(s)\n"},
		LinkDiscCopies:     {"  Ficam só neste aparelho: %d cópia(s) de conflito (*.conflict-*)\n", "  Stay on this device only: %d conflict copy(ies) (*.conflict-*)\n"},
		LinkDiscCopiesSent: {"  Já enviadas por uma versão anterior do lumi: %d cópia(s) de conflito\n", "  Already sent by an earlier version of lumi: %d conflict copy(ies)\n"},
		LinkDiscLargest:    {"  Maiores arquivos:\n", "  Largest files:\n"},
		LinkDiscSends:      {"  Sai do aparelho: o conteúdo dos arquivos, o frontmatter (inclusive dados pessoais nele), os caminhos e as datas.\n", "  Leaves the device: file contents, frontmatter (including any personal data in it), paths and timestamps.\n"},
		LinkDiscNotSent:    {"  Não sai: o resto do disco, tokens, ajustes, .obsidian e arquivos ocultos.\n", "  Does not leave: the rest of the disk, tokens, settings, .obsidian and hidden files.\n"},
		LinkDiscSensitive:  {"  Atenção: %d arquivo(s) com nome ou frontmatter que lembra senha/token/CPF:\n", "  Heads-up: %d file(s) whose name or frontmatter looks like password/token/CPF:\n"},
		LinkDiscRetention:  {"  Retenção e apagamento: %s\n", "  Retention and erasure: %s\n"},
		LinkDiscAccepted:   {"  (aviso já aceito para este livro e servidor em %s)\n", "  (notice already accepted for this book and server on %s)\n"},
		LinkDiscGrown:      {"  O livro cresceu desde o último aviso aceito; confirme de novo.\n", "  The book grew since the last accepted notice; please confirm again.\n"},

		LinkAskSend:      {"Enviar? [s/N] ", "Upload? [y/N] "},
		LinkAskExclude:   {"Excluir esses arquivos do envio? [s/N] ", "Leave those files out of the upload? [y/N] "},
		LinkAskWriteIDs:  {"%d nota(s) sem 'id:' no frontmatter. Gravar o id no arquivo local? [S/n] ", "%d note(s) have no 'id:' in the frontmatter. Write the id into the local file? [Y/n] "},
		LinkAskConflict:  {"  [b]ambos [l]ocal [s]ervidor [p]ular (maiúscula ou ! = aplicar aos demais) [b]: ", "  [b]oth [l]ocal [s]erver s[k]ip (capital or ! = apply to the rest) [b]: "},
		LinkConflictItem: {"Conflito (%s): %s  (servidor: %s)\n", "Conflict (%s): %s  (server: %s)\n"},
		LinkDeclined:     {"Nada foi enviado.\n", "Nothing was uploaded.\n"},
		LinkIDsWritten:   {"  id gravado em %d nota(s).\n", "  id written into %d note(s).\n"},

		LinkDryCreate:     {"Simulação: criaria o livro %q com %d nota(s)/canvas e %d anexo(s) (%d bytes). Nada foi enviado.\n", "Dry run: would create book %q with %d note(s)/canvas(es) and %d attachment(s) (%d bytes). Nothing was sent.\n"},
		LinkDryMerge:      {"Simulação: %d nota(s) novas ou idênticas, %d conflito(s). Nada foi gravado no servidor.\n", "Dry run: %d new or identical note(s), %d conflict(s). Nothing was written on the server.\n"},
		LinkProgressNote:  {"  notas %d/%d, %d byte(s) enviados\n", "  notes %d/%d, %d byte(s) sent\n"},
		LinkProgressFile:  {"  anexos %d/%d\n", "  attachments %d/%d\n"},
		LinkResuming:      {"Retomando o job %s: %d arquivo(s) pendente(s).\n", "Resuming job %s: %d file(s) pending.\n"},
		LinkCreated:       {"Livro %q criado no servidor.\n", "Book %q created on the server.\n"},
		LinkKeepBothMoved: {"  mantidas as duas versões: o seu %s agora é %s (o do servidor ocupa o caminho original)\n", "  kept both versions: your %s is now %s (the server's takes the original path)\n"},
		LinkKeepServer:    {"  mantida a versão do servidor em %s (a sua foi guardada em %s)\n", "  kept the server version of %s (yours was saved at %s)\n"},
		LinkSeedMissed:    {"  %d nota(s) sem base de sync; o primeiro 'lumi vault sync' a recria.\n", "  %d note(s) without a sync base; the first 'lumi vault sync' recreates it.\n"},
		LinkSettingsSent:  {"  Configurações do livro enviadas (.lumi/book.yaml): %s.\n", "  Book settings sent (.lumi/book.yaml): %s.\n"},
		LinkSettingsFail:  {"  Configurações do livro não enviadas (.lumi/book.yaml): %v\n", "  Book settings not sent (.lumi/book.yaml): %v\n"},
		LinkSettingsKept:  {"  Configurações do livro não enviadas: o livro do servidor mantém as dele (.lumi/book.yaml fica na pasta).\n", "  Book settings not sent: the server book keeps its own (.lumi/book.yaml stays in the folder).\n"},

		LinkRepTitleDone: {"Livro %q ligado a %s@%s (livro %s).\n", "Book %q linked to %s@%s (vault %s).\n"},
		LinkRepTitleInc:  {"Subida incompleta: o livro %q está ligado a %s@%s (livro %s), mas há arquivos pendentes ou com erro.\n", "Incomplete upload: book %q is bound to %s@%s (vault %s), but some files are pending or failed.\n"},
		LinkRepFiles:     {"  %d nota(s), %d canvas, %d anexo(s)\n", "  %d note(s), %d canvas(es), %d attachment(s)\n"},
		LinkRepCounts:    {"  enviados %d; já existiam %d; conflitos %d; pulados %d; falhas %d; pendentes %d\n", "  sent %d; already there %d; conflicts %d; skipped %d; failed %d; pending %d\n"},
		LinkRepBytes:     {"  %d byte(s) enviados em %d ms\n", "  %d byte(s) sent in %d ms\n"},
		LinkRepEpochs:    {"  épocas CRDT: %s .. %s\n", "  CRDT epochs: %s .. %s\n"},
		LinkRepProblems:  {"Para revisar:\n", "To review:\n"},
		LinkRepProblem:   {"  %-9s %s  %s\n", "  %-9s %s  %s\n"},
		LinkRepCopy:      {"  guardado ao lado como %s\n", "  also kept as %s\n"},
		LinkRepResume:    {"Continue com: lumi books link %s --resume\n", "Continue with: lumi books link %s --resume\n"},
		LinkRepJobFile:   {"Job: %s\n", "Job: %s\n"},
		LinkRepDupEntry:  {"Aviso: esta pasta aparece em mais de uma entrada do books.yaml.\n", "Warning: this folder appears in more than one books.yaml entry.\n"},

		SyncCreating:    {"  enviando %d nota(s) nova(s) pelo import…\n", "  uploading %d new note(s) through import…\n"},
		SyncCreated:     {"  criada                       %s\n", "  created                       %s\n"},
		SyncCreatedLine: {"  já no servidor               %s\n", "  already on the server         %s\n"},
		SyncCreatePlan:  {"  criaria                      %s\n", "  would create                  %s\n"},
		SyncCreateErr:   {"erro ao enviar notas novas: %v\n", "could not upload new notes: %v\n"},
		SyncCreatedSum:  {"Criadas %d nota(s) nova(s) (%d já estavam no servidor, %d recusada(s)).\n", "Created %d new note(s) (%d were already on the server, %d refused).\n"},
	})
}
