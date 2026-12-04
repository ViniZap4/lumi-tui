package i18n

// CLI copy (lumi subcommands' human output and errors).

const (
	CliCopyExpected           Key = "cli.copy.expected"
	CliErrExtraArgs           Key = "cli.err_extra_args"
	CliErrorV2                Key = "cli.error_v2"
	CliCopyErr                Key = "cli.copy.err"
	CliCopyShared             Key = "cli.copy.shared"
	CliCopyIndependent        Key = "cli.copy.independent"
	CliSessionExpired         Key = "cli.session_expired"
	CliCopyNoUser             Key = "cli.copy.no_user"
	CliCopyNeedsExport        Key = "cli.copy.needs_export"
	CliTransferExpected       Key = "cli.transfer.expected"
	CliErrTokenExpired        Key = "cli.err_token_expired"
	CliErrSlugNotFound        Key = "cli.err_slug_not_found"
	CliErrListMembers         Key = "cli.err_list_members"
	CliTransferNotMember      Key = "cli.transfer.not_member"
	CliTransferMembers        Key = "cli.transfer.members"
	CliTransferAlreadyOwner   Key = "cli.transfer.already_owner"
	CliTransferNeedsConfirm   Key = "cli.transfer.needs_confirm"
	CliTransferPrompt         Key = "cli.transfer.prompt"
	CliErrReadConfirm         Key = "cli.err_read_confirm"
	CliTransferAborted        Key = "cli.transfer.aborted"
	CliTransferErr            Key = "cli.transfer.err"
	CliTransferDone           Key = "cli.transfer.done"
	CliTransferOwnerOnly      Key = "cli.transfer.owner_only"
	CliTransferRejected       Key = "cli.transfer.rejected"
	CliVaultErrUnknownSub     Key = "cli.vault.err_unknown_sub"
	CliErrNameNeedsValue      Key = "cli.err_name_needs_value"
	CliErrServerNeedsValue    Key = "cli.err_server_needs_value"
	CliErrUnexpectedExtraQ    Key = "cli.err_unexpected_extra_q"
	CliErrPathRequired        Key = "cli.err_path_required"
	CliErrAccountNeedsServer  Key = "cli.err_account_needs_server"
	CliErrResolvePath         Key = "cli.err_resolve_path"
	CliErrCannotStat          Key = "cli.err_cannot_stat"
	CliVaultWarnNoAccount     Key = "cli.vault.warn_no_account"
	CliVaultCannotDeriveName  Key = "cli.vault.cannot_derive_name"
	CliErrGenerateID          Key = "cli.err_generate_id"
	CliErrWriteVaultsYaml     Key = "cli.err_write_vaults_yaml"
	CliVaultLinked            Key = "cli.vault.linked"
	CliVaultUnlinkNeedsArg    Key = "cli.vault.unlink_needs_arg"
	CliVaultUnlinkUnknownFlag Key = "cli.vault.unlink_unknown_flag"
	CliErrUnexpectedExtra     Key = "cli.err_unexpected_extra"
	CliVaultNoID              Key = "cli.vault.no_id"
	CliVaultUnlinked          Key = "cli.vault.unlinked"
	CliVaultNoneAt            Key = "cli.vault.none_at"
	CliVaultUnlinkedAt        Key = "cli.vault.unlinked_at"
	CliErrSlugNeedsValue      Key = "cli.err_slug_needs_value"
	CliErrServerConflicts     Key = "cli.err_server_conflicts"
	CliErrSlugConflicts       Key = "cli.err_slug_conflicts"
	CliErrServerRequired      Key = "cli.err_server_required"
	CliErrSlugRequired        Key = "cli.err_slug_required"
	CliErrExpectedURLSlug     Key = "cli.err_expected_url_slug"
	CliErrURLScheme           Key = "cli.err_url_scheme"
	CliErrSlugEmpty           Key = "cli.err_slug_empty"
	CliErrResolve             Key = "cli.err_resolve"
	CliCloneCloning           Key = "cli.clone.cloning"
	CliWarnAttachment         Key = "cli.warn_attachment"
	CliErrCreate              Key = "cli.err_create"
	CliCloneWrote             Key = "cli.clone.wrote"
	CliWarnRegistryWrite      Key = "cli.warn_registry_write"
	CliCloneReregister        Key = "cli.clone.reregister"
	CliCloneAttachments       Key = "cli.clone.attachments"
	CliCloneRegistered        Key = "cli.clone.registered"
	CliCloneNoBase            Key = "cli.clone.no_base"
)

func init() {
	def(map[Key][2]string{
		CliCopyExpected: {"esperava `<url-do-servidor>/<slug> <usuário-destinatário>`", "expected `<server-url>/<slug> <recipient-username>`"},
		CliErrExtraArgs: {"argumentos a mais inesperados: %v", "unexpected extra arguments: %v"},
		CliErrorV2: {`Erro: %v

`, `Error: %v

`},
		CliCopyErr: {`Erro: copiar livro: %s
`, `Error: copy vault: %s
`},
		CliCopyShared: {`Cópia de %q compartilhada: novo livro %q (slug %s), de %s.
`, `Shared a copy of %q: new vault %q (slug %s), owned by %s.
`},
		CliCopyIndependent:  {"A cópia é independente — as edições não voltam para o original.", "The copy is independent — edits will not sync back to the original."},
		CliSessionExpired:   {"sessão vencida — rode 'lumi login' de novo", "session expired — run 'lumi login' again"},
		CliCopyNoUser:       {"nenhum usuário %q em %s — o destinatário precisa ter conta lá antes", "no user named %q on %s — the recipient needs an account there first"},
		CliCopyNeedsExport:  {"você precisa da capacidade 'vault.export' neste livro para compartilhar uma cópia", "you need the 'vault.export' capability on this vault to share a copy"},
		CliTransferExpected: {"esperava `<url-do-servidor>/<slug> <usuário>`", "expected `<server-url>/<slug> <username>`"},
		CliErrTokenExpired: {`Erro: o token da conta em %s venceu. Rode 'lumi login %s' para renovar.
`, `Error: account token for %s is expired. Run 'lumi login %s' to refresh.
`},
		CliErrSlugNotFound: {`Erro: slug %q não encontrado em %s (você vê %d livro(s)).
`, `Error: vault slug %q not found at %s (you have %d vault(s) visible).
`},
		CliErrListMembers: {`Erro: listar membros: %v
`, `Error: list members: %v
`},
		CliTransferNotMember: {`Erro: %q não é membro do livro %q. A posse só pode ir para um membro — convide antes.
`, `Error: %q is not a member of vault %q. Ownership can only be transferred to an existing member — invite them first.
`},
		CliTransferMembers: {`Membros atuais: %s
`, `Current members: %s
`},
		CliTransferAlreadyOwner: {`%s já é dono do livro %q — nada a fazer.
`, `%s already owns vault %q — nothing to do.
`},
		CliTransferNeedsConfirm: {`Erro: a transferência de posse exige confirmação. Passe --yes, ou rode de forma interativa para responder y/N.
`, `Error: ownership transfer requires confirmation. Pass --yes, or run interactively for a y/N prompt.
`},
		CliTransferPrompt: {"Passar a posse de %q (%s) de %s para %s? Só %s vai poder desfazer isso. [y/N] ", "Transfer ownership of %q (%s) from %s to %s? Only %s will be able to reverse this. [y/N] "},
		CliErrReadConfirm: {`Erro: ler a confirmação: %v
`, `Error: read confirmation: %v
`},
		CliTransferAborted: {"Cancelado — a posse não mudou.", "Aborted — ownership unchanged."},
		CliTransferErr: {`Erro: passar a posse: %s
`, `Error: transfer ownership: %s
`},
		CliTransferDone: {`Posse do livro %q (%s) transferida: %s -> %s.
`, `Ownership of vault %q (%s) transferred: %s -> %s.
`},
		CliTransferOwnerOnly: {"só o dono do livro pode passar a posse", "only the vault owner can transfer ownership"},
		CliTransferRejected:  {"o servidor recusou a transferência (%s) — o destino ainda é membro?", "the server rejected the transfer (%s) — is the target still a member?"},
		CliVaultErrUnknownSub: {`Erro: subcomando de vault desconhecido %q

`, `Error: unknown vault subcommand %q

`},
		CliErrNameNeedsValue:     {"--name precisa de um valor", "--name requires a value"},
		CliErrServerNeedsValue:   {"--server precisa de um valor", "--server requires a value"},
		CliErrUnexpectedExtraQ:   {"argumento a mais inesperado %q", "unexpected extra argument %q"},
		CliErrPathRequired:       {"a pasta é obrigatória", "path is required"},
		CliErrAccountNeedsServer: {"--account precisa de --server", "--account requires --server"},
		CliErrResolvePath: {`Erro: resolver a pasta %q: %v
`, `Error: resolve path %q: %v
`},
		CliErrCannotStat: {`Erro: não foi possível ler %q: %v
`, `Error: cannot stat %q: %v
`},
		CliVaultWarnNoAccount: {"Aviso: %q não tem conta correspondente em ~/.config/lumi/accounts.yaml. Rode `lumi login %s` depois se for sincronizar.\n", "Warning: %q has no matching account in ~/.config/lumi/accounts.yaml. Run `lumi login %s` later if you intend to sync.\n"},
		CliVaultCannotDeriveName: {`Erro: não deu para tirar um nome de %q; passe --name
`, `Error: cannot derive a name from %q; pass --name explicitly
`},
		CliErrGenerateID: {`Erro: gerar id: %v
`, `Error: generate id: %v
`},
		CliErrWriteVaultsYaml: {`Erro: gravar o vaults.yaml: %v
`, `Error: write vaults.yaml: %v
`},
		CliVaultLinked: {`Livro %q (%s) ligado em %s
`, `Linked vault %q (%s) at %s
`},
		CliVaultUnlinkNeedsArg: {`Erro: unlink precisa de um id ou pasta

`, `Error: unlink requires an id-or-path argument

`},
		CliVaultUnlinkUnknownFlag: {`Erro: opção desconhecida %q para unlink
`, `Error: unknown flag %q for unlink
`},
		CliErrUnexpectedExtra: {`Erro: argumento a mais inesperado %q
`, `Error: unexpected extra argument %q
`},
		CliVaultNoID: {`Nenhum livro com o id %q no vaults.yaml.
`, `No vault with id %q found in vaults.yaml.
`},
		CliVaultUnlinked: {`Livro %s desligado (%d restantes).
`, `Unlinked vault %s (%d remaining).
`},
		CliVaultNoneAt: {`Nenhum livro registrado em %q.
`, `No vault registered at %q.
`},
		CliVaultUnlinkedAt: {`Livro em %s desligado (%d restantes).
`, `Unlinked vault at %s (%d remaining).
`},
		CliErrSlugNeedsValue:  {"--slug precisa de um valor", "--slug requires a value"},
		CliErrServerConflicts: {"--server %q conflita com o argumento %q", "--server %q conflicts with positional %q"},
		CliErrSlugConflicts:   {"--slug %q conflita com o argumento %q", "--slug %q conflicts with positional %q"},
		CliErrServerRequired:  {"a URL do servidor é obrigatória (argumento <url>/<slug> ou --server)", "server URL is required (positional <url>/<slug> or --server)"},
		CliErrSlugRequired:    {"o slug do livro é obrigatório (argumento <url>/<slug> ou --slug)", "vault slug is required (positional <url>/<slug> or --slug)"},
		CliErrExpectedURLSlug: {"esperava `<url-do-servidor>/<slug>`, veio %q", "expected `<server-url>/<slug>`, got %q"},
		CliErrURLScheme:       {"a URL do servidor precisa começar com http:// ou https://, veio %q", "server URL must start with http:// or https://, got %q"},
		CliErrSlugEmpty:       {"o slug está vazio em %q", "slug is empty in %q"},
		CliErrResolve: {`Erro: resolver %q: %v
`, `Error: resolve %q: %v
`},
		CliCloneCloning: {`Clonando %d nota(s) de %s/%s em %s
`, `Cloning %d note(s) from %s/%s into %s
`},
		CliWarnAttachment: {`Aviso: anexo %s: %v
`, `Warning: attachment %s: %v
`},
		CliErrCreate: {`Erro: criar %q: %v
`, `Error: create %q: %v
`},
		CliCloneWrote: {`%d arquivo(s) gravado(s); %d existente(s) pulado(s).
`, `Wrote %d file(s); skipped %d existing.
`},
		CliWarnRegistryWrite: {`Aviso: falhou ao gravar o registro de livros: %v
`, `Warning: vault registry write failed: %v
`},
		CliCloneReregister: {`Registre de novo com: lumi vault link %s --server %s --account %s
`, `Re-register with: lumi vault link %s --server %s --account %s
`},
		CliCloneAttachments: {`Anexos: %d baixado(s), %d já aqui, %d com falha.
`, `Attachments: %d downloaded, %d already here, %d failed.
`},
		CliCloneRegistered: {`%q registrado em %s.
`, `Registered %q at %s.
`},
		CliCloneNoBase: {`Aviso: nenhuma base de sincronização para %d nota(s); o primeiro envio delas vai comparar com a cópia do servidor.
`, `Warning: no sync base recorded for %d note(s); their first push will compare with the server copy.
`},
	})
}
