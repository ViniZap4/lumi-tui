package i18n

// Default messages for lumi-cli/1 error codes (SPEC-OPS §6, SPEC-AI §8).
// The JSON envelope always carries the pt-BR text as message_pt; people
// read the current language.

const (
	ErrCodeInvalidArgs          Key = "err.code.invalid_args"
	ErrCodeImmutableKey         Key = "err.code.immutable_key"
	ErrCodeWrongKind            Key = "err.code.wrong_kind"
	ErrCodeUnknownOp            Key = "err.code.unknown_op"
	ErrCodeStaleAddress         Key = "err.code.stale_address"
	ErrCodeAmbiguous            Key = "err.code.ambiguous"
	ErrCodeConflict             Key = "err.code.conflict"
	ErrCodeUnparseable          Key = "err.code.unparseable"
	ErrCodeNotFound             Key = "err.code.not_found"
	ErrCodeLineageChanged       Key = "err.code.lineage_changed"
	ErrCodeForbidden            Key = "err.code.forbidden"
	ErrCodeMirrorReadOnly       Key = "err.code.mirror_read_only"
	ErrCodeSealedClientOnly     Key = "err.code.sealed_client_only"
	ErrCodeNeedsConfirmation    Key = "err.code.needs_confirmation"
	ErrCodeIdempotencyMismatch  Key = "err.code.idempotency_mismatch"
	ErrCodeRateLimited          Key = "err.code.rate_limited"
	ErrCodeAuth                 Key = "err.code.auth"
	ErrCodeOffline              Key = "err.code.offline"
	ErrCodeUsage                Key = "err.code.usage"
	ErrCodeInternal             Key = "err.code.internal"
	ErrCodeResyncRequired       Key = "err.code.resync_required"
	ErrCodeAgentForbidden       Key = "err.code.agent_forbidden"
	ErrCodeAgentRunRequired     Key = "err.code.agent_run_required"
	ErrCodeAiPolicyOff          Key = "err.code.ai_policy_off"
	ErrCodeAiPolicyReadOnly     Key = "err.code.ai_policy_read_only"
	ErrCodeAiConsentRequired    Key = "err.code.ai_consent_required"
	ErrCodeAiConsentDenied      Key = "err.code.ai_consent_denied"
	ErrCodeConfirmationPending  Key = "err.code.confirmation_pending"
	ErrCodeConfirmationDenied   Key = "err.code.confirmation_denied"
	ErrCodeConfirmationExpired  Key = "err.code.confirmation_expired"
	ErrCodeConfirmationNeedsApp Key = "err.code.confirmation_needs_app"
	ErrCodeNotATerminal         Key = "err.code.not_a_terminal"
	ErrCodeTokenExpired         Key = "err.code.token_expired"
	ErrCodeUnsupportedModel     Key = "err.code.unsupported_model"
)

// ErrCodeKeys maps an error code to its default message.
var ErrCodeKeys = map[string]Key{
	"invalid_args":           ErrCodeInvalidArgs,
	"immutable_key":          ErrCodeImmutableKey,
	"wrong_kind":             ErrCodeWrongKind,
	"unknown_op":             ErrCodeUnknownOp,
	"stale_address":          ErrCodeStaleAddress,
	"ambiguous":              ErrCodeAmbiguous,
	"conflict":               ErrCodeConflict,
	"unparseable":            ErrCodeUnparseable,
	"not_found":              ErrCodeNotFound,
	"lineage_changed":        ErrCodeLineageChanged,
	"forbidden":              ErrCodeForbidden,
	"mirror_read_only":       ErrCodeMirrorReadOnly,
	"sealed_client_only":     ErrCodeSealedClientOnly,
	"needs_confirmation":     ErrCodeNeedsConfirmation,
	"idempotency_mismatch":   ErrCodeIdempotencyMismatch,
	"rate_limited":           ErrCodeRateLimited,
	"auth":                   ErrCodeAuth,
	"offline":                ErrCodeOffline,
	"usage":                  ErrCodeUsage,
	"internal":               ErrCodeInternal,
	"resync_required":        ErrCodeResyncRequired,
	"agent_forbidden":        ErrCodeAgentForbidden,
	"agent_run_required":     ErrCodeAgentRunRequired,
	"ai_policy_off":          ErrCodeAiPolicyOff,
	"ai_policy_read_only":    ErrCodeAiPolicyReadOnly,
	"ai_consent_required":    ErrCodeAiConsentRequired,
	"ai_consent_denied":      ErrCodeAiConsentDenied,
	"confirmation_pending":   ErrCodeConfirmationPending,
	"confirmation_denied":    ErrCodeConfirmationDenied,
	"confirmation_expired":   ErrCodeConfirmationExpired,
	"confirmation_needs_app": ErrCodeConfirmationNeedsApp,
	"not_a_terminal":         ErrCodeNotATerminal,
	"token_expired":          ErrCodeTokenExpired,
	"unsupported_model":      ErrCodeUnsupportedModel,
}

func init() {
	def(map[Key][2]string{
		ErrCodeInvalidArgs:          {"Argumentos inválidos.", "Invalid arguments."},
		ErrCodeImmutableKey:         {"Essa chave do frontmatter não pode mudar.", "That frontmatter key cannot change."},
		ErrCodeWrongKind:            {"Essa operação não vale para este tipo de nota.", "This operation does not apply to this kind of note."},
		ErrCodeUnknownOp:            {"Operação desconhecida.", "Unknown operation."},
		ErrCodeStaleAddress:         {"O alvo mudou desde a última leitura. Leia de novo.", "The target changed since the last read. Read it again."},
		ErrCodeAmbiguous:            {"O endereço aponta para mais de um alvo.", "The address points to more than one target."},
		ErrCodeConflict:             {"Conflito: o alvo já existe ou mudou.", "Conflict: the target already exists or changed."},
		ErrCodeUnparseable:          {"Não foi possível ler a nota para esta operação.", "Could not read the note for this operation."},
		ErrCodeNotFound:             {"Não encontrado.", "Not found."},
		ErrCodeLineageChanged:       {"A nota recomeçou outra história (época mudou).", "The note started a new history (epoch changed)."},
		ErrCodeForbidden:            {"Sem permissão para esta operação.", "Not allowed to do this operation."},
		ErrCodeMirrorReadOnly:       {"Este livro é um espelho somente leitura.", "This book is a read-only mirror."},
		ErrCodeSealedClientOnly:     {"Livro selado: planeje no cliente.", "Sealed book: plan it in the client."},
		ErrCodeNeedsConfirmation:    {"Confirmação de uma pessoa necessária: aprove no app lumi ou com lumi ai approve <id>.", "A person must confirm: approve it in the lumi app or with lumi ai approve <id>."},
		ErrCodeIdempotencyMismatch:  {"Mesma chave de idempotência com outro pedido.", "Same idempotency key with a different request."},
		ErrCodeRateLimited:          {"Muitas operações; tente de novo em instantes.", "Too many operations; try again in a moment."},
		ErrCodeAuth:                 {"Sessão ausente ou expirada: rode lumi login.", "Session missing or expired: run lumi login."},
		ErrCodeOffline:              {"Servidor inacessível; nada foi enviado.", "Server unreachable; nothing was sent."},
		ErrCodeUsage:                {"Uso inválido.", "Invalid usage."},
		ErrCodeInternal:             {"Erro interno.", "Internal error."},
		ErrCodeResyncRequired:       {"O cursor ficou para trás: leia tudo de novo (sem --after).", "The cursor fell behind: read everything again (without --after)."},
		ErrCodeAgentForbidden:       {"Tokens de IA não podem fazer isto (rota, livro fora do escopo do token ou piso fixo).", "AI tokens cannot do this (route, book outside the token's scope, or a fixed floor)."},
		ErrCodeAgentRunRequired:     {"Pedido de token de IA sem o cabeçalho Lumi-Agent-Run.", "AI token request without the Lumi-Agent-Run header."},
		ErrCodeAiPolicyOff:          {"A IA está desativada neste livro: um administrador do livro pode ligar com lumi ai policy <livro> on.", "AI is off in this book: a book admin can turn it on with lumi ai policy <book> on."},
		ErrCodeAiPolicyReadOnly:     {"Neste livro a IA só pode ler.", "In this book AI can only read."},
		ErrCodeAiConsentRequired:    {"Autorize o uso de IA neste livro: lumi ai consent set --book <livro> always (ou no app lumi).", "Allow AI in this book: lumi ai consent set --book <book> always (or in the lumi app)."},
		ErrCodeAiConsentDenied:      {"Você recusou o uso de IA neste livro (lumi ai consent list).", "You declined AI in this book (lumi ai consent list)."},
		ErrCodeConfirmationPending:  {"Aguardando aprovação de uma pessoa no app lumi (ou lumi ai approve <id>).", "Waiting for a person to approve in the lumi app (or lumi ai approve <id>)."},
		ErrCodeConfirmationDenied:   {"A alteração da IA foi recusada.", "The AI change was declined."},
		ErrCodeConfirmationExpired:  {"A confirmação venceu sem aprovação; nada foi aplicado.", "The confirmation expired without approval; nothing was applied."},
		ErrCodeConfirmationNeedsApp: {"Aprove pelo app lumi ou pelo TUI num terminal de verdade.", "Approve in the lumi app or in the TUI on a real terminal."},
		ErrCodeNotATerminal:         {"Aprovar ou recusar exige um terminal interativo (/dev/tty); scripts e agentes não decidem por uma pessoa.", "Approving or declining needs an interactive terminal (/dev/tty); scripts and agents never decide for a person."},
		ErrCodeTokenExpired:         {"Token de agente vencido: crie outro com lumi ai token create.", "Agent token expired: create another with lumi ai token create."},
		ErrCodeUnsupportedModel:     {"Esta operação não vale para o modelo de projetos deste livro (lumi project migrate).", "This operation does not apply to this book's projects model (lumi project migrate)."},
	})
}
