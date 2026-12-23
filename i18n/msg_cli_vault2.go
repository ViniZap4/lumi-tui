package i18n

// CLI copy (lumi subcommands' human output and errors).

const (
	CliSyncErrListNotes      Key = "cli.sync.err_list_notes"
	CliSyncErrScan           Key = "cli.sync.err_scan"
	CliSyncSkipPush          Key = "cli.sync.skip_push"
	CliSyncPushPlanned       Key = "cli.sync.push_planned"
	CliSyncErrPush           Key = "cli.sync.err_push"
	CliSyncPushed            Key = "cli.sync.pushed"
	CliSyncPulled            Key = "cli.sync.pulled"
	CliSyncConflict          Key = "cli.sync.conflict"
	CliSyncConflictEpoch     Key = "cli.sync.conflict_epoch"
	CliSyncConflictBoth      Key = "cli.sync.conflict_both"
	CliSyncRefusePull        Key = "cli.sync.refuse_pull"
	CliSyncPullPlanned       Key = "cli.sync.pull_planned"
	CliSyncPullExists        Key = "cli.sync.pull_exists"
	CliSyncLinkOutside       Key = "cli.sync.link_outside"
	CliSyncLinkNew           Key = "cli.sync.link_new"
	CliSyncSameID            Key = "cli.sync.same_id"
	CliSyncOldID             Key = "cli.sync.old_id"
	CliSyncOldIDGone         Key = "cli.sync.old_id_gone"
	CliSyncRetired           Key = "cli.sync.retired"
	CliSyncRestored          Key = "cli.sync.restored"
	CliSyncMarksLost         Key = "cli.sync.marks_lost"
	CliSyncMarksLostFile     Key = "cli.sync.marks_lost_file"
	CliSyncErrPull           Key = "cli.sync.err_pull"
	CliSyncErrMkdir          Key = "cli.sync.err_mkdir"
	CliSyncErrWrite          Key = "cli.sync.err_write"
	CliSyncBaseNotSaved      Key = "cli.sync.base_not_saved"
	CliSyncErrFile           Key = "cli.sync.err_file"
	CliSyncErrAttachments    Key = "cli.sync.err_attachments"
	CliSyncFileStateNotSaved Key = "cli.sync.file_state_not_saved"
	CliSyncSkippedNoID       Key = "cli.sync.skipped_no_id"
	CliSyncCacheNotSaved     Key = "cli.sync.cache_not_saved"
	CliErrResolvePathW       Key = "cli.err_resolve_path_w"
	CliSyncDryRun            Key = "cli.sync.dry_run"
	CliSyncDryRunFiles       Key = "cli.sync.dry_run_files"
	CliSyncSummary           Key = "cli.sync.summary"
	CliSyncConflicts         Key = "cli.sync.conflicts"
	CliSyncFilesSummary      Key = "cli.sync.files_summary"
	CliSyncFileConflicts     Key = "cli.sync.file_conflicts"
	CliManageSyncLocal       Key = "cli.manage.sync_local"
	CliManageSyncing         Key = "cli.manage.syncing"
	CliManageNotInRegistry   Key = "cli.manage.not_in_registry"
	CliManageUnlinked        Key = "cli.manage.unlinked"
	CliManageHeader          Key = "cli.manage.header"
	CliManageNone            Key = "cli.manage.none"
	CliManageConfirmUnlink   Key = "cli.manage.confirm_unlink"
	CliManageSyncingLine     Key = "cli.manage.syncing_line"
	CliManageSyncOK          Key = "cli.manage.sync_ok"
	CliManageSyncFailed      Key = "cli.manage.sync_failed"
	CliManageSyncFailedErr   Key = "cli.manage.sync_failed_err"
	CliErrReadVaultsYaml     Key = "cli.err_read_vaults_yaml"
	CliManageErr             Key = "cli.manage.err"
	CliManageOpenFailed      Key = "cli.manage.open_failed"
	CliErrUnexpectedArgUsage Key = "cli.err_unexpected_arg_usage"
	CliErrBooksYaml          Key = "cli.err_books_yaml"
	CliOpenOpened            Key = "cli.open.opened"
	CliOpenLocalOnlyApp      Key = "cli.open.local_only_app"
	CliOpenNoWebOrigin       Key = "cli.open.no_web_origin"
	CliOpenNoBook            Key = "cli.open.no_book"
	CliOpenNoMatch           Key = "cli.open.no_match"
	CliOpenIncomplete        Key = "cli.open.incomplete"
	CliOpenOutside           Key = "cli.open.outside"
	CliOpenNoFolder          Key = "cli.open.no_folder"
	CliOpenNoteNotFound      Key = "cli.open.note_not_found"
	CliOpenNoID              Key = "cli.open.no_id"
	CliOpenPathMissing       Key = "cli.open.path_missing"
	CliOpenPathType          Key = "cli.open.path_type"
	CliErrFlagNeedsValuePT   Key = "cli.err_flag_needs_value_pt"
	CliErrLineNumber         Key = "cli.err_line_number"
	CliErrUnknownOptS        Key = "cli.err_unknown_opt_s"
	CliTplNone               Key = "cli.tpl.none"
	CliTplIn                 Key = "cli.tpl.in"
	CliTplKindBoard          Key = "cli.tpl.kind_board"
	CliTplCut                Key = "cli.tpl.cut"
	CliTplCreated            Key = "cli.tpl.created"
	CliTplTemplate           Key = "cli.tpl.template"
	CliTplFolderRule         Key = "cli.tpl.folder_rule"
	CliTplItemLinks          Key = "cli.tpl.item_links"
	CliIssueMoveUsage        Key = "cli.issue.move_usage"
	CliErrIndexNumber        Key = "cli.err_index_number"
	CliIssueCardIn           Key = "cli.issue.card_in"
	CliUndoHint              Key = "cli.undo_hint"
	CliErrCardBadJSON        Key = "cli.err_card_bad_json"
	CliErrCardWhat           Key = "cli.err_card_what"
	CliCardPromoteUsage      Key = "cli.card.promote_usage"
	CliCardPromoteNone       Key = "cli.card.promote_none"
	CliCardPromoted          Key = "cli.card.promoted"
	CliCardWillPromote       Key = "cli.card.will_promote"

	CliSyncCanvasWaits        Key = "cli.sync.canvas_waits"
	CliSyncCanvasFirst        Key = "cli.sync.canvas_first"
	CliSyncNoCanvasWaits      Key = "cli.sync.no_canvas_waits"
	CliErrNewCanvasNeedsValue Key = "cli.err.new_canvas_needs_value"
)

func init() {
	def(map[Key][2]string{
		CliSyncErrListNotes: {`Erro: listar notas: %v
`, `Error: list notes: %v
`},
		CliSyncErrScan: {`Erro: ler as notas locais: %v
`, `Error: scan local notes: %v
`},
		CliSyncSkipPush: {`  pular (id fora do servidor)    %s
`, `  skip-push (id not on server)  %s
`},
		CliSyncPushPlanned: {`  enviar (planejado)             %s
`, `  push (planned)                %s
`},
		CliSyncErrPush: {`Erro: enviar %s: %v
`, `Error: push %s: %v
`},
		CliSyncPushed: {`  enviada                        %s
`, `  pushed                        %s
`},
		CliSyncPulled: {`  recebida                       %s
`, `  pulled                        %s
`},
		CliSyncConflict: {`  conflito                       %s
`, `  conflict                      %s
`},
		CliSyncConflictEpoch: {`Conflito: %s foi apagada e recriada no servidor (nova história CRDT). A sua edição offline não foi mesclada; ela foi salva como %s.
`, `Conflict: %s was deleted and recreated on the server (new CRDT history). Your offline edit was not merged; it was saved as %s.
`},
		CliSyncConflictBoth: {`Conflito: %s mudou aqui e no servidor. A versão do servidor agora está em %s; a sua foi salva como %s.
`, `Conflict: %s changed here and on the server. The server version is now in %s; your version was saved as %s.
`},
		CliSyncRefusePull: {`Erro: recusando receber %s (id %s): %v
`, `Error: refusing to pull %s (id %s): %v
`},
		CliSyncPullPlanned: {`  receber (planejado)            %s
`, `  pull (planned)                %s
`},
		CliSyncLinkOutside: {"  ignorado  %s: %v\n", "  skipped   %s: %v\n"},
		CliSyncLinkNew:     {"  ignorado  %s (é um link; não vira nota nova no servidor)\n", "  skipped   %s (a link; it does not become a new note on the server)\n"},
		CliSyncSameID: {"Erro: %s têm o mesmo id (%s); nenhum foi sincronizado. Mude o id de um deles e sincronize de novo.\n",
			"Error: %s have the same id (%s); none was synced. Change the id of one and sync again.\n"},
		CliSyncOldID: {"Erro: %s tem o mesmo id (%s) de %s; não foi enviado. Cole o que é novo no outro arquivo ou, se for outra nota, mude o id e sincronize de novo.\n",
			"Error: %s has the same id (%s) as %s; it was not sent. Paste what is new into the other file or, if it is another note, change its id and sync again.\n"},
		CliSyncOldIDGone: {"Erro: %s tem o mesmo id (%s) de uma nota cujo arquivo não está aqui; não foi enviado. Se for outra nota, mude o id e sincronize de novo.\n",
			"Error: %s has the same id (%s) as a note whose file is not here; it was not sent. If it is another note, change its id and sync again.\n"},
		CliSyncMarksLost: {"O registro do que este aparelho sincronizou estava danificado. Nenhuma nota nova foi criada agora: um arquivo daqui pode ser de uma nota que você não acessa mais. Confira os arquivos listados e tire daqui os que não quer enviar. Depois sincronize com --new-notes: os que ainda estiverem aqui serão enviados como notas novas.\n",
			"The record of what this device had synced was damaged. No new note was created this time: a file here may be of a note you can no longer open. Check the files listed and move away the ones you do not want to send. Then sync with --new-notes: the ones that are still here are sent as new notes.\n"},
		CliSyncRestored: {"O servidor voltou a um estado mais antigo (um backup restaurado) e não tem mais as notas destes arquivos. Eles ficam aqui e não foram enviados. Tire daqui os que não quer enviar e sincronize com --new-notes para enviar os outros como notas novas.\n",
			"The server went back to an older state (a restored backup) and no longer has the notes of these files. They stay here and were not sent. Move away the ones you do not want to send and sync with --new-notes to send the others as new notes.\n"},
		CliSyncMarksLostFile: {"  não criada  %s\n",
			"  not created %s\n"},
		CliSyncRetired: {"cópia antiga de uma nota que mudou de lugar; o arquivo fica aqui. Duplique-o para mantê-lo como uma nota própria",
			"an old copy of a note that has moved; the file stays here. Duplicate it to keep it as a note of its own"},
		CliSyncPullExists: {`Erro: receber %s: já existe outro arquivo local ali
`, `Error: pull %s: a different local file already exists there
`},
		CliSyncErrPull: {`Erro: receber %s: %v
`, `Error: pull %s: %v
`},
		CliSyncErrMkdir: {`Erro: criar a pasta %s: %v
`, `Error: mkdir %s: %v
`},
		CliSyncErrWrite: {`Erro: gravar %s: %v
`, `Error: write %s: %v
`},
		CliSyncBaseNotSaved: {`Aviso: a base de %s não foi salva: %v
`, `Warning: base for %s not saved: %v
`},
		CliSyncErrFile: {`Erro: arquivo %s: %v
`, `Error: file %s: %v
`},
		CliSyncErrAttachments: {`Erro: anexos: %v
`, `Error: attachments: %v
`},
		CliSyncFileStateNotSaved: {`Aviso: o estado de sincronização dos anexos não foi salvo: %v
`, `Warning: attachment sync state not saved: %v
`},
		CliSyncSkippedNoID: {`  (%d arquivo(s) local(is) pulado(s) — sem 'id:' no frontmatter; use 'lumi note create' para enviar como nova)
`, `  (%d local file(s) skipped — no 'id:' frontmatter; use 'lumi note create' to push as new)
`},
		CliSyncCacheNotSaved: {`Aviso: o cache de sincronização não foi salvo: %v
`, `Warning: sync cache not saved: %v
`},
		CliErrResolvePathW: {"resolver a pasta %q: %w", "resolve path %q: %w"},
		CliSyncDryRun: {`Simulação: %d envio(s), %d recebimento(s), %d pulado(s) (id desconhecido), %d pulado(s) (sem id).
`, `Dry-run: %d push, %d pull, %d skip (unknown id), %d skip (no id).
`},
		CliSyncDryRunFiles: {`Simulação: %d transferência(s) de anexo.
`, `Dry-run: %d attachment transfer(s).
`},
		CliSyncSummary: {`Enviadas %d; recebidas %d; puladas %d (sem id), %d (id desconhecido); %d erro(s) de envio, %d erro(s) de recebimento.
`, `Pushed %d; pulled %d; skipped %d (no id), %d (unknown id); %d push errors, %d pull errors.
`},
		CliSyncConflicts: {`%d conflito(s): as duas versões ficaram (veja *.conflict-*.md).
`, `%d conflict(s): both versions kept (see *.conflict-*.md).
`},
		CliSyncFilesSummary: {`Anexos: %d baixado(s), %d enviado(s), %d erro(s).
`, `Attachments: %d downloaded, %d uploaded, %d errors.
`},
		CliSyncFileConflicts: {`%d conflito(s) de anexo: a sua versão ficou como *.conflict-*.
`, `%d attachment conflict(s): your version kept as *.conflict-*.
`},
		CliManageSyncLocal:     {"A sincronização exige um livro ligado a servidor — este é local.", "Sync requires a server-bound vault — this one is local."},
		CliManageSyncing:       {"Sincronizando %q…", "Syncing %q…"},
		CliManageNotInRegistry: {"O livro %q não estava no registro.", "Vault %q was not in the registry."},
		CliManageUnlinked:      {"%q desligado (arquivos no disco intactos).", "Unlinked %q (files on disk untouched)."},
		CliManageHeader: {`Livros  (%d livros — j/k move, enter abre, d desliga, s sincroniza, r recarrega, q sai)

`, `Vault Manager  (%d vaults — j/k move, enter open, d unlink, s sync, r refresh, q quit)

`},
		CliManageNone: {`  Nenhum livro registrado. Adicione um com 'lumi vault link <pasta>' ou 'lumi vault clone <url>/<slug>'.
`, `  No vaults registered. Add one with 'lumi vault link <path>' or 'lumi vault clone <url>/<slug>'.
`},
		CliManageConfirmUnlink: {`Desligar %q? (y/n)
`, `Unlink %q? (y/n)
`},
		CliManageSyncingLine: {`Sincronizando %q…
`, `Syncing %q…
`},
		CliManageSyncOK:        {"Sincronizado.", "Sync OK."},
		CliManageSyncFailed:    {"A sincronização falhou (saída %d).", "Sync failed (exit %d)."},
		CliManageSyncFailedErr: {"A sincronização falhou (saída %d): %s", "Sync failed (exit %d): %s"},
		CliErrReadVaultsYaml: {`Erro ao ler o vaults.yaml: %v
`, `Error reading vaults.yaml: %v
`},
		CliManageErr: {`Erro: gerenciador de livros: %v
`, `Error: vault manager: %v
`},
		CliManageOpenFailed: {`Erro: não foi possível abrir o livro %q: %v
`, `Error: failed to open vault %q: %v
`},
		CliErrUnexpectedArgUsage: {`Erro: argumento inesperado %q

%s`, `Error: unexpected argument %q

%s`},
		CliErrBooksYaml: {`Erro: books.yaml: %v
`, `Error: books.yaml: %v
`},
		CliOpenOpened: {`Aberto: %s
`, `Opened %s
`},
		CliOpenLocalOnlyApp: {"Erro: %q é um livro local; só o app Lumi (macOS) consegue abri-lo.", "Error: %q is a local book; only the Lumi app (macOS) can open it."},
		CliOpenNoWebOrigin: {`Erro: o endereço web de %s é desconhecido. Defina nos ajustes do lumi (, → Servidores) ou adicione
  web_origins: %s=https://<host-web>
ao ~/.config/lumi/config.yaml.`, `Error: the web address of %s is unknown. Set it in lumi settings (, → Servers) or add
  web_origins: %s=https://<web-host>
to ~/.config/lumi/config.yaml.`},
		CliOpenNoBook:          {"nenhum livro aqui e nenhum livro ativo (lumi books list)", "no book here and no active book (lumi books list)"},
		CliOpenNoMatch:         {"nenhum livro corresponde a %q (lumi books list)", "no book matches %q (lumi books list)"},
		CliOpenIncomplete:      {"%q tem uma ligação incompleta (lumi books link)", "%q has an incomplete binding (lumi books link)"},
		CliOpenOutside:         {"o caminho %q fica fora do livro", "note path %q is outside the book"},
		CliOpenNoFolder:        {"%q não tem pasta neste aparelho; não dá para achar %q", "%q has no folder on this device; cannot resolve %q"},
		CliOpenNoteNotFound:    {"nota %q não encontrada em %s", "note %q not found in %s"},
		CliOpenPathMissing:     {"Erro: caminho não encontrado: %s\n", "Error: path not found: %s\n"},
		CliOpenPathType:        {"Erro: só .md, .markdown, .mdown e .txt (ou uma pasta) abrem como arquivo solto: %s\n", "Error: only .md, .markdown, .mdown and .txt files (or a folder) open as a loose file: %s\n"},
		CliOpenNoID:            {"a nota %q ainda não tem id (sincronize o livro antes)", "note %q has no id yet (sync the book first)"},
		CliErrFlagNeedsValuePT: {"%s precisa de um valor", "%s requires a value"},
		CliErrLineNumber:       {"--line é um número de linha (1, 2, …)", "--line is a line number (1, 2, …)"},
		CliErrUnknownOptS:      {"opção desconhecida %s", "unknown option %s"},
		CliTplNone: {`nenhum modelo em %s/
`, `no templates in %s/
`},
		CliTplIn: {`modelos em %s/
`, `templates in %s/
`},
		CliTplKindBoard: {"  [quadro]", "  [board]"},
		CliTplCut:       {"  … (lista cortada em 200)", "  … (list cut at 200)"},
		CliTplCreated: {`criada: %s
`, `created: %s
`},
		CliTplTemplate: {`  modelo: %s
`, `  template: %s
`},
		CliTplFolderRule: {`  regra da pasta: %s
`, `  folder rule: %s
`},
		CliTplItemLinks: {`  o item agora aponta para a nota: %s
`, `  the item now points to the note: %s
`},
		CliIssueMoveUsage: {"uso: lumi issue move <livro>/<issue> [<coluna>] [--board B] [--index N]", "usage: lumi issue move <book>/<issue> [<lane>] [--board B] [--index N]"},
		CliErrIndexNumber: {"--index é um número ≥ 0", "--index is a number ≥ 0"},
		CliIssueCardIn: {`cartão em %s
`, `card in %s
`},
		CliUndoHint: {`desfazer: lumi undo %s
`, `undo: lumi undo %s
`},
		CliErrCardBadJSON:   {"--card: JSON inválido: %v", "--card: invalid JSON: %v"},
		CliErrCardWhat:      {"--card: um ^id ou o endereço JSON de lumi card list", "--card: a ^id or the JSON address from lumi card list"},
		CliCardPromoteUsage: {"uso: lumi card promote --all <livro>/<quadro> [--dry-run]", "usage: lumi card promote --all <book>/<board> [--dry-run]"},
		CliCardPromoteNone:  {"nenhum cartão para converter (todos já apontam para notas)", "no card to convert (all already point to notes)"},
		CliCardPromoted: {`%d cartões convertidos em issues:
`, `%d cards converted into issues:
`},
		CliCardWillPromote: {`%d cartões viram issues:
`, `%d cards become issues:
`},
	})
}

const (
	CliManageRefreshFailed Key = "cli.manage.refresh_failed"
	CliManageUnlinkFailed  Key = "cli.manage.unlink_failed"
	CliManageSyncOKOut     Key = "cli.manage.sync_ok_out"
)

func init() {
	def(map[Key][2]string{
		CliManageRefreshFailed: {"Falha ao recarregar: %s", "Refresh failed: %s"},
		CliManageUnlinkFailed:  {"Falha ao desligar: %s", "Unlink failed: %s"},
		CliManageSyncOKOut:     {"Sincronizado — %s", "Sync OK — %s"},
	})
}

const (
	CliErrReadW     Key = "cli.err_read_w"
	CliErrEmptyPath Key = "cli.err_empty_path"
	CliErrAbsPath   Key = "cli.err_abs_path"
	CliErrTraversal Key = "cli.err_traversal"
)

func init() {
	def(map[Key][2]string{
		CliErrReadW:     {"ler %s: %w", "read %s: %w"},
		CliErrEmptyPath: {"caminho vazio", "empty path"},
		CliErrAbsPath:   {"caminho absoluto %q recusado", "absolute path %q rejected"},
		CliErrTraversal: {"caminho com .. %q recusado", "traversal path %q rejected"},

		CliSyncCanvasWaits: {"  espera      %s: %v. Se é um canvas novo, envie com o comando abaixo: todas as pessoas com acesso a essa pasta vão ver. Se não é, apague o arquivo ou tire-o do livro.\n              %s\n",
			"  waiting     %s: %v. If it is a new canvas, send it with the command below: everybody with access to that folder will see it. If it is not, delete the file or move it out of the book.\n              %s\n"},
		CliSyncCanvasFirst: {"  aviso       %s: esta primeira versão foi enviada; as próximas edições esperam uma atualização do servidor, que ainda não abre um canvas numa pasta\n",
			"  note        %s: this first version was sent; later edits wait for an update of the server, which cannot open a canvas in a folder yet\n"},
		CliSyncNoCanvasWaits:      {"--new-canvas: nenhum canvas espera em %s\n", "--new-canvas: no canvas waits at %s\n"},
		CliErrNewCanvasNeedsValue: {"--new-canvas precisa do arquivo do canvas", "--new-canvas needs the file of the canvas"},
	})
}
