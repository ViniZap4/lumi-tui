package i18n

// The quiet note (docs/SPEC-QUADRO-VIVO.md §10.5, §11.1): the properties
// line and grid, the conversation line, the sheet and its composer.

const (
	NotaDue        Key = "nota.due"
	NotaOverdue    Key = "nota.overdue"
	NotaTarget     Key = "nota.target"
	NotaStart      Key = "nota.start"
	NotaAddProp    Key = "nota.add_prop"
	NotaPath       Key = "nota.path"
	NotaDraft      Key = "nota.draft"
	NotaAgentOf    Key = "nota.agent_of"
	NotaSheetHead  Key = "nota.sheet_head"
	NotaSheetBack  Key = "nota.sheet_back"
	NotaSheetEmpty Key = "nota.sheet_empty"
	NotaActResolve Key = "nota.act_resolve"
	NotaActReopen  Key = "nota.act_reopen"
	NotaEmptyBody  Key = "nota.empty_body"
	NotaUnverified Key = "nota.unverified"
	NotaLgConv     Key = "nota.lg_conv"
	NotaLgProps    Key = "nota.lg_props"
	NotaLgThread   Key = "nota.lg_thread"
	NotaLgBack     Key = "nota.lg_back"
	NotaLgResolve  Key = "nota.lg_resolve"
	NotaLgClose    Key = "nota.lg_close"
	NotaLgMention  Key = "nota.lg_mention"
	NotaLgNewLine  Key = "nota.lg_new_line"
)

// Plurals.
const (
	NotaConvN     Key = "nota.conv_n"
	NotaResolvedN Key = "nota.resolved_n"
	NotaPendingN  Key = "nota.pending_n"
)

func init() {
	def(map[Key][2]string{
		NotaDue:        {"vence %s", "due %s"},
		NotaOverdue:    {"venceu %s", "was due %s"},
		NotaTarget:     {"alvo %s", "target %s"},
		NotaStart:      {"início %s", "start %s"},
		NotaAddProp:    {"+ propriedade", "+ property"},
		NotaPath:       {"Caminho", "Path"},
		NotaDraft:      {"rascunho", "draft"},
		NotaAgentOf:    {"@%s (agente)", "@%s (agent)"},
		NotaSheetHead:  {"Conversas", "Conversations"},
		NotaSheetBack:  {"‹ Conversas", "‹ Conversations"},
		NotaSheetEmpty: {"Nenhuma conversa ainda · C para comentar", "No conversations yet · C to comment"},
		NotaActResolve: {"r responder · x resolver", "r reply · x resolve"},
		NotaActReopen:  {"r responder · x reabrir", "r reply · x reopen"},
		NotaEmptyBody:  {"comentário vazio: nada foi enviado", "empty comment: nothing was sent"},
		NotaUnverified: {"não verificado", "unverified"},
		NotaLgConv:     {"conversas", "conversations"},
		NotaLgProps:    {"propriedades", "properties"},
		NotaLgThread:   {"conversa", "thread"},
		NotaLgBack:     {"voltar às conversas", "back to conversations"},
		NotaLgResolve:  {"resolver / reabrir", "resolve / reopen"},
		NotaLgClose:    {"fechar conversas", "close conversations"},
		NotaLgMention:  {"mencionar", "mention"},
		NotaLgNewLine:  {"nova linha", "new line"},
	})
	defN(map[Key][2][2]string{
		NotaConvN:     {{"%d conversa", "%d conversas"}, {"%d conversation", "%d conversations"}},
		NotaResolvedN: {{"%d resolvida", "%d resolvidas"}, {"%d resolved", "%d resolved"}},
		NotaPendingN:  {{"%d pendente", "%d pendentes"}, {"%d pending", "%d pending"}},
	})
}
