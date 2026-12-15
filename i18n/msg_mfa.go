package i18n

// Second factor (docs/SPEC-ENTERPRISE.md §13): `lumi login` with a
// factor, `lumi mfa status|enable|disable|recovery-codes`, step-up codes.

const (
	MfaUseCLI           Key = "mfa.use_cli"
	MfaUnsupported      Key = "mfa.unsupported"
	MfaInvalidCode      Key = "mfa.invalid_code"
	MfaChallengeGone    Key = "mfa.challenge_gone"
	MfaStepUpNeedsCode  Key = "mfa.stepup_needs_code"
	MfaCodePrompt       Key = "mfa.code_prompt"
	MfaCodeRetry        Key = "mfa.code_retry"
	MfaCodeRequired     Key = "mfa.code_required"
	MfaRestrictedLogin  Key = "mfa.restricted_login"
	MfaUsage            Key = "mfa.usage"
	MfaUnknownVerb      Key = "mfa.unknown_verb"
	MfaNoSession        Key = "mfa.no_session"
	MfaManyServers      Key = "mfa.many_servers"
	MfaStatusHeader     Key = "mfa.status.header"
	MfaStatusPolicy     Key = "mfa.status.policy"
	MfaStatusRequired   Key = "mfa.status.required"
	MfaStatusNone       Key = "mfa.status.none"
	MfaStatusFactor     Key = "mfa.status.factor"
	MfaStatusLastUsed   Key = "mfa.status.last_used"
	MfaStatusRecovery   Key = "mfa.status.recovery"
	MfaStatusNoEnrol    Key = "mfa.status.no_enrol"
	MfaStatusRestricted Key = "mfa.status.restricted"
	MfaEnableSecret     Key = "mfa.enable.secret"
	MfaEnableURI        Key = "mfa.enable.uri"
	MfaEnableCode       Key = "mfa.enable.code"
	MfaEnableDone       Key = "mfa.enable.done"
	MfaEnableNoKey      Key = "mfa.enable.no_key"
	MfaRecoveryHeader   Key = "mfa.recovery.header"
	MfaRecoveryDone     Key = "mfa.recovery.done"
	MfaDisableConfirm   Key = "mfa.disable.confirm"
	MfaDisableYes       Key = "mfa.disable.yes"
	MfaDisableCancelled Key = "mfa.disable.cancelled"
	MfaDisableDone      Key = "mfa.disable.done"
	MfaDisableNone      Key = "mfa.disable.none"
	MfaDisableMany      Key = "mfa.disable.many"
	MfaDisablePolicy    Key = "mfa.disable.policy"
	MfaDisableNoFactor  Key = "mfa.disable.no_factor"
	MfaRestrictedOnly   Key = "mfa.restricted_only"
	MfaNotTTY           Key = "mfa.not_tty"
)

func init() {
	def(map[Key][2]string{
		MfaUseCLI: {"esta conta tem segundo fator: entre pelo terminal com 'lumi login <url-do-servidor>'",
			"this account has a second factor: sign in from the terminal with 'lumi login <server-url>'"},
		MfaUnsupported: {"este servidor não tem segundo fator", "this server has no second factor"},
		MfaInvalidCode: {"código inválido", "invalid code"},
		MfaChallengeGone: {"o pedido de código expirou ou esgotou as tentativas; entre de novo",
			"the code request expired or ran out of tries; sign in again"},
		MfaStepUpNeedsCode: {"esta ação pede o segundo fator; rode o comando no terminal",
			"this action needs your second factor; run the command in a terminal"},
		MfaCodePrompt: {"Código do app autenticador (ou um código de recuperação): ",
			"Code from your authenticator app (or a recovery code): "},
		MfaCodeRetry:    {"Código inválido, tente de novo.\n", "Invalid code, try again.\n"},
		MfaCodeRequired: {"o código é obrigatório", "a code is required"},
		MfaRestrictedLogin: {"Este servidor exige um segundo fator: a sessão só serve para cadastrá-lo. Rode 'lumi mfa enable %s'.\n",
			"This server requires a second factor: the session can only enrol one. Run 'lumi mfa enable %s'.\n"},
		MfaUsage: {`lumi mfa — segundo fator da sua conta

Uso:
  lumi mfa status [<url-do-servidor>] [--account <usuário>] [--json]
  lumi mfa enable [<url-do-servidor>] [--account <usuário>] [--name <nome>] [--show-secrets]
  lumi mfa disable [<url-do-servidor>] [--account <usuário>] [--id <id>] [--yes]
  lumi mfa recovery-codes [<url-do-servidor>] [--account <usuário>] [--show-secrets]

  enable cadastra um app autenticador (TOTP): mostra a chave em grupos de
  4 e o endereço otpauth://, pede o código de 6 dígitos e mostra os
  códigos de recuperação uma única vez. disable e recovery-codes pedem a
  senha e o código de novo. Sem servidor, usa a única conta com sessão.
  Fora de um terminal (pipe, CI), enable e recovery-codes recusam imprimir
  a chave e os códigos, a menos que receba --show-secrets.
`, `lumi mfa — your account's second factor

Usage:
  lumi mfa status [<server-url>] [--account <username>] [--json]
  lumi mfa enable [<server-url>] [--account <username>] [--name <name>] [--show-secrets]
  lumi mfa disable [<server-url>] [--account <username>] [--id <id>] [--yes]
  lumi mfa recovery-codes [<server-url>] [--account <username>] [--show-secrets]

  enable enrols an authenticator app (TOTP): it shows the key in groups
  of 4 and the otpauth:// address, asks for the 6-digit code and shows
  the recovery codes once. disable and recovery-codes ask for your
  password and code again. Without a server, uses the only signed-in
  account. Outside a terminal (pipe, CI), enable and recovery-codes refuse
  to print the key and codes unless given --show-secrets.
`},
		MfaUnknownVerb:    {"comando desconhecido: lumi mfa %s", "unknown command: lumi mfa %s"},
		MfaNoSession:      {"nenhuma conta com sessão; rode 'lumi login <url-do-servidor>'", "no signed-in account; run 'lumi login <server-url>'"},
		MfaManyServers:    {"mais de um servidor com sessão (%s); passe a url do servidor", "more than one signed-in server (%s); pass the server url"},
		MfaStatusHeader:   {"Segundo fator — %s em %s\n", "Second factor — %s on %s\n"},
		MfaStatusPolicy:   {"  política do servidor: %s\n", "  server policy: %s\n"},
		MfaStatusRequired: {"  exigido para a sua conta\n", "  required for your account\n"},
		MfaStatusNone:     {"  nenhum fator ativo\n", "  no active factor\n"},
		MfaStatusFactor:   {"  %s  %s  (id %s, criado em %s%s)\n", "  %s  %s  (id %s, created %s%s)\n"},
		MfaStatusLastUsed: {", último uso em %s", ", last used %s"},
		MfaStatusRecovery: {"  códigos de recuperação restantes: %d\n", "  recovery codes left: %d\n"},
		MfaStatusNoEnrol: {"  este servidor não pode cadastrar TOTP agora (falta LUMI_SECRET_KEY)\n",
			"  this server cannot enrol TOTP right now (LUMI_SECRET_KEY is not set)\n"},
		MfaStatusRestricted: {"  sessão restrita ao cadastro: rode 'lumi mfa enable'\n",
			"  enrolment-only session: run 'lumi mfa enable'\n"},
		MfaEnableSecret: {"Chave secreta (digite no app autenticador):\n\n  %s\n\n", "Secret key (type it into your authenticator app):\n\n  %s\n\n"},
		MfaEnableURI:    {"Ou importe este endereço:\n  %s\n\n", "Or import this address:\n  %s\n\n"},
		MfaEnableCode:   {"Código de 6 dígitos do app: ", "6-digit code from the app: "},
		MfaEnableDone:   {"Segundo fator ativado.\n", "Second factor enabled.\n"},
		MfaEnableNoKey: {"este servidor não pode cadastrar TOTP agora (o administrador precisa configurar LUMI_SECRET_KEY)",
			"this server cannot enrol TOTP right now (the administrator must set LUMI_SECRET_KEY)"},
		MfaRecoveryHeader: {"Códigos de recuperação — aparecem só agora; guarde-os em lugar seguro, cada um vale uma vez:\n\n",
			"Recovery codes — shown only now; keep them somewhere safe, each works once:\n\n"},
		MfaRecoveryDone:     {"\nOs códigos anteriores não valem mais.\n", "\nThe previous codes no longer work.\n"},
		MfaDisableConfirm:   {"Remover o fator %s (%s)? Digite 'sim' para confirmar: ", "Remove the factor %s (%s)? Type 'yes' to confirm: "},
		MfaDisableYes:       {"sim", "yes"},
		MfaDisableCancelled: {"Nada foi removido.\n", "Nothing was removed.\n"},
		MfaDisableDone:      {"Fator removido.\n", "Factor removed.\n"},
		MfaDisableNone:      {"esta conta não tem segundo fator", "this account has no second factor"},
		MfaDisableMany:      {"esta conta tem %d fatores; passe --id <id> (veja 'lumi mfa status')", "this account has %d factors; pass --id <id> (see 'lumi mfa status')"},
		MfaDisablePolicy: {"a política deste servidor exige um segundo fator: cadastre outro antes de remover o último",
			"this server's policy requires a second factor: enrol another before removing the last one"},
		MfaDisableNoFactor: {"nenhum fator com o id %s", "no factor with id %s"},
		MfaNotTTY: {"a saída não é um terminal: a chave e os códigos não são impressos (passe --show-secrets para imprimir mesmo assim)",
			"output is not a terminal: the key and codes are not printed (pass --show-secrets to print them anyway)"},
		MfaRestrictedOnly: {"esta sessão só serve para cadastrar o segundo fator: rode 'lumi mfa enable'",
			"this session can only enrol a second factor: run 'lumi mfa enable'"},
	})
}
