package i18n

// Enterprise wave E8 (docs/SPEC-ENTERPRISE.md §5.5, §6.6, §8.8, §11,
// §13.4): folder loss, device-flow sign-in, access info, step-up.

const (
	EntNoteUnsynced    Key = "ent.note_unsynced"
	EntFeedUnsynced    Key = "ent.feed_unsynced"
	EntSyncUnsynced    Key = "ent.sync_unsynced"
	EntCanvasWaits     Key = "ent.canvas_waits"
	EntSyncTakenOver   Key = "ent.sync_taken_over"
	EntSyncHeaderKept  Key = "ent.sync_header_kept"
	EntSyncRekeyBoth   Key = "ent.sync_rekey_both"
	EntNoAccessMark    Key = "ent.no_access_mark"
	EntDeclassify      Key = "ent.declassify"
	EntFolderHasFiles  Key = "ent.folder_has_files"
	EntRuleExists      Key = "ent.rule_exists"
	EntFolderConflict  Key = "ent.folder_conflict"
	EntInvalidFolder   Key = "ent.invalid_folder"
	EntFolderNotFound  Key = "ent.folder_not_found"
	EntDeviceStart     Key = "ent.device.start"
	EntDeviceCode      Key = "ent.device.code"
	EntDeviceURL       Key = "ent.device.url"
	EntDeviceURLFull   Key = "ent.device.url_full"
	EntDeviceWaiting   Key = "ent.device.waiting"
	EntDeviceDenied    Key = "ent.device.denied"
	EntDeviceExpired   Key = "ent.device.expired"
	EntDeviceInvalid   Key = "ent.device.invalid"
	EntDeviceUnsupp    Key = "ent.device.unsupported"
	EntDeviceSignedIn  Key = "ent.device.signed_in"
	EntDeviceLabel     Key = "ent.device.label"
	EntAccessVia       Key = "ent.access.via"
	EntAccessViaGroup  Key = "ent.access.via_group"
	EntAccessViaOwner  Key = "ent.access.via_owner"
	EntAccessViaDirect Key = "ent.access.via_direct"
	EntAccessViaOrg    Key = "ent.access.via_org"
	EntAccessViaGrpOwn Key = "ent.access.via_group_owner"
	EntAccessNone      Key = "ent.access.none"
	EntKindPersonal    Key = "ent.kind.personal"
	EntKindGroup       Key = "ent.kind.group"
	EntKindOrg         Key = "ent.kind.org"
	EntKindStandard    Key = "ent.kind.standard"
	EntCeilingArchived Key = "ent.ceiling.archived"
	EntCeilingReadOnly Key = "ent.ceiling.read_only_book"
	EntCeilingMirror   Key = "ent.ceiling.mirror"
	EntCeilingAgent    Key = "ent.ceiling.agent"
	EntStepUpPrompt    Key = "ent.stepup.prompt"
	EntStepUpWhy       Key = "ent.stepup.why"
	EntStepUpWrong     Key = "ent.stepup.wrong"
	EntStepUpRateLimit Key = "ent.stepup.rate_limited"
	EntStepUpNeedsTTY  Key = "ent.stepup.needs_tty"
)

func init() {
	def(map[Key][2]string{
		EntCanvasWaits: {"não foi enviado: pode ser um canvas do servidor que mudou de nome ou de pasta, e o servidor não guarda mais essa mudança",
			"not sent: it may be a canvas of the server that got another name or folder, and the server no longer has that change"},
		EntNoteUnsynced: {"esta nota não está mais visível para você; o arquivo local deixou de sincronizar",
			"this note is no longer visible to you; the local file stopped syncing"},
		EntFeedUnsynced: {"%s: você não tem mais acesso a esta nota no servidor; o arquivo local foi mantido e não sincroniza mais",
			"%s: you no longer have access to this note on the server; the local file was kept and no longer syncs"},
		EntSyncUnsynced: {"  sem acesso  %s (não sincroniza mais; o arquivo é seu: para enviar o que você escreveu, cole na nota original ou duplique a nota)\n",
			"  no access   %s (no longer syncs; the file is yours: to send what you wrote, paste it into the original note or duplicate the note)\n"},
		EntNoAccessMark: {"sem acesso", "no access"},
		EntFolderHasFiles: {"a pasta tem anexos que o servidor ainda não move; mova-os antes",
			"the folder holds attachments the server cannot move yet; move them first"},
		EntRuleExists: {"já existe uma regra de pasta restrita no destino", "a restricted-folder rule already exists at the destination"},
		EntFolderConflict: {"o destino já existe ou mudou no servidor; atualize e tente de novo",
			"the destination already exists or changed on the server; refresh and try again"},
		EntInvalidFolder:  {"nome de pasta inválido", "invalid folder name"},
		EntFolderNotFound: {"nada para mover: a pasta não existe no servidor", "nothing to move: the folder does not exist on the server"},
		EntDeclassify: {"tirar notas de uma pasta restrita exige permissão para gerenciar pastas (folder.manage)",
			"moving notes out of a restricted folder needs permission to manage folders (folder.manage)"},
		EntSyncRekeyBoth: {"  conflito    %s: o servidor deu a esta nota o id de %s, que já existe aqui; as duas ficaram (sua versão em %s)\n",
			"  conflict    %s: the server gave this note the id of %s, which already exists here; both were kept (yours in %s)\n"},
		EntSyncHeaderKept: {"  conflito    %s: o título, as tags e as propriedades agora são os do servidor; os que estavam aqui ficaram em %s\n",
			"  conflict    %s: the title, tags and properties are the server's now; the ones that were here are kept in %s\n"},
		EntSyncTakenOver: {"  conflito    %s: há outra nota neste lugar; o texto que estava aqui não foi enviado e ficou em %s\n",
			"  conflict    %s: another note is at this path now; the text that was here was not sent and is kept in %s\n"},
		EntDeviceStart: {"Entrar em %s pelo navegador (SSO)\n", "Signing in to %s through the browser (SSO)\n"},
		EntDeviceCode:  {"Código: %s\n", "Code: %s\n"},
		EntDeviceURL: {"Abra %s em qualquer navegador, confira o código e aprove.\n",
			"Open %s in any browser, check the code and approve.\n"},
		EntDeviceURLFull: {"Ou abra direto: %s\n", "Or open directly: %s\n"},
		EntDeviceWaiting: {"Aguardando a aprovação (expira em %d min)…\n", "Waiting for approval (expires in %d min)…\n"},
		EntDeviceDenied:  {"o pedido de entrada foi recusado no navegador", "the sign-in request was denied in the browser"},
		EntDeviceExpired: {"o código expirou antes da aprovação; rode o comando de novo", "the code expired before it was approved; run the command again"},
		EntDeviceInvalid: {"o código não vale mais; rode o comando de novo", "the code is no longer valid; run the command again"},
		EntDeviceUnsupp: {"este servidor não oferece entrada pelo navegador (SSO)",
			"this server does not offer browser sign-in (SSO)"},
		EntDeviceSignedIn:  {"Conectado em %s como %s (SSO)\n", "Signed in to %s as %s (SSO)\n"},
		EntDeviceLabel:     {"lumi no terminal", "lumi in the terminal"},
		EntAccessVia:       {"via %s", "via %s"},
		EntAccessViaGroup:  {"grupo %s", "group %s"},
		EntAccessViaOwner:  {"dono", "owner"},
		EntAccessViaDirect: {"direto", "direct"},
		EntAccessViaOrg:    {"organização", "organization"},
		EntAccessViaGrpOwn: {"dono do grupo %s", "owner of group %s"},
		EntAccessNone: {"sem acesso: este livro não está mais disponível para esta conta",
			"no access: this book is no longer available to this account"},
		EntKindPersonal:    {"pessoal", "personal"},
		EntKindGroup:       {"grupo", "group"},
		EntKindOrg:         {"organização", "organization"},
		EntKindStandard:    {"padrão", "standard"},
		EntCeilingArchived: {"arquivado", "archived"},
		EntCeilingReadOnly: {"livro somente leitura", "read-only book"},
		EntCeilingMirror:   {"espelho", "mirror"},
		EntCeilingAgent:    {"agente", "agent"},
		EntStepUpPrompt:    {"Senha para confirmar: ", "Password to confirm: "},
		EntStepUpWhy: {"Esta ação pede que você confirme sua senha.\n",
			"This action asks you to confirm your password.\n"},
		EntStepUpWrong: {"senha incorreta", "wrong password"},
		EntStepUpRateLimit: {"muitas tentativas; espere alguns minutos e tente de novo",
			"too many attempts; wait a few minutes and try again"},
		EntStepUpNeedsTTY: {"esta ação pede confirmação de senha; rode-a em um terminal interativo",
			"this action needs a password confirmation; run it in an interactive terminal"},
	})
}
