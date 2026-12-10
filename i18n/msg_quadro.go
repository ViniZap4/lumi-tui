package i18n

// Quadro vivo (docs/SPEC-QUADRO-VIVO.md): the flow board, the issue panel,
// comments, the recurrence box, and the CLI verbs `lumi comment …`,
// `lumi issue flow`, `lumi links convert --frontmatter`.

const (
	QvEmptyStage      Key = "qv.empty_stage"
	QvReturnArrow     Key = "qv.return_arrow"
	QvNoForward       Key = "qv.no_forward"
	QvFlowStart       Key = "qv.flow_start"
	QvStackEdge       Key = "qv.stack_edge"
	QvBlocked         Key = "qv.blocked"
	QvConfirmMove     Key = "qv.confirm_move"
	QvReopened        Key = "qv.reopened"
	QvOutOfFlowMoved  Key = "qv.out_of_flow_moved"
	QvReturned        Key = "qv.returned"
	QvPickTitle       Key = "qv.pick_title"
	QvInFlow          Key = "qv.in_flow"
	QvOffFlow         Key = "qv.off_flow"
	QvThreadResolved  Key = "qv.thread_resolved"
	QvThreadReopened  Key = "qv.thread_reopened"
	QvCommentSent     Key = "qv.comment_sent"
	QvRuleStarted     Key = "qv.rule_started"
	QvRuleAllDone     Key = "qv.rule_all_done"
	QvRuleReopened    Key = "qv.rule_reopened"
	QvRuleMoved       Key = "qv.rule_moved"
	QvAllDone         Key = "qv.all_done"
	QvRecurTitle      Key = "qv.recur_title"
	QvRecurDaily      Key = "qv.recur_daily"
	QvRecurWeekdays   Key = "qv.recur_weekdays"
	QvRecurWeekly     Key = "qv.recur_weekly"
	QvRecurMonthly    Key = "qv.recur_monthly"
	QvRecurYearly     Key = "qv.recur_yearly"
	QvRecurDailyDone  Key = "qv.recur_daily_done"
	QvRecurWeeklyDone Key = "qv.recur_weekly_done"
	QvRecurNone       Key = "qv.recur_none"
	QvRecurSet        Key = "qv.recur_set"
	QvRecurOnBoards   Key = "qv.recur_on_boards"
	QvRecurWeekOn     Key = "qv.recur_week_on"
	QvFlowInvalid     Key = "qv.flow_invalid"
	QvCardReturned    Key = "qv.card_returned"
	QvRecurEveryN     Key = "qv.recur_every_n"
	QvRecurMonthDay   Key = "qv.recur_month_day"
	QvRecurFromDone   Key = "qv.recur_from_done"
	QvRecurNext       Key = "qv.recur_next"
	QvRecurIncomplete Key = "qv.recur_incomplete"
	QvRecurOnDue      Key = "qv.recur_on_due"
	QvRecurFoot       Key = "qv.recur_foot"
	QvRecurOptsFoot   Key = "qv.recur_opts_foot"
	QvRecurDayN       Key = "qv.recur_day_n"
	QvRecurNoTask     Key = "qv.recur_no_task"
	QvUnitDay         Key = "qv.unit_day"
	QvUnitWeek        Key = "qv.unit_week"
	QvUnitMonth       Key = "qv.unit_month"
	QvUnitYear        Key = "qv.unit_year"
	QvPanelNoIssue    Key = "qv.panel_no_issue"
	QvPanelTasks      Key = "qv.panel_tasks"
	QvPanelPath       Key = "qv.panel_path"
	QvPanelGoesTo     Key = "qv.panel_goes_to"
	QvPanelComments   Key = "qv.panel_comments"
	QvPanelFields     Key = "qv.panel_fields"
	QvBefore          Key = "qv.before"
	QvReopenHint      Key = "qv.reopen_hint"
	QvNoComments      Key = "qv.no_comments"
	QvRootMissing     Key = "qv.root_missing"
	QvAgent           Key = "qv.agent"
	QvComposerAs      Key = "qv.composer_as"
	QvReplyingTo      Key = "qv.replying_to"
	QvComposerHint    Key = "qv.composer_hint"
	QvFieldType       Key = "qv.field_type"
	QvFieldProjects   Key = "qv.field_projects"
	QvLgPanel         Key = "qv.lg_panel"
	QvLgComment       Key = "qv.lg_comment"
	QvLgAdvance       Key = "qv.lg_advance"
	QvLgFlow          Key = "qv.lg_flow"
	QvLgCancelTask    Key = "qv.lg_cancel_task"
	QvLgRow           Key = "qv.lg_row"
	QvLgRowAct        Key = "qv.lg_row_act"
	QvLgReply         Key = "qv.lg_reply"
	QvLgSend          Key = "qv.lg_send"
	QvLgLeave         Key = "qv.lg_leave"
	QvLgBoard         Key = "qv.lg_board"
	QvLgExpand        Key = "qv.lg_expand"

	// plurals
	QvDoing        Key = "qv.doing"
	QvCanceledN    Key = "qv.canceled_n"
	QvLateN        Key = "qv.late_n"
	QvResolvedLine Key = "qv.resolved_line"

	// CLI
	QvCliNoComments    Key = "qv.cli_no_comments"
	QvCliResolved      Key = "qv.cli_resolved"
	QvCliOpenThreads   Key = "qv.cli_open_threads"
	QvCliCommentUsage  Key = "qv.cli_comment_usage"
	QvCliCommentIDArg  Key = "qv.cli_comment_id_arg"
	QvCliCommentBody   Key = "qv.cli_comment_body"
	QvCliFlowUsage     Key = "qv.cli_flow_usage"
	QvCliFlowStep      Key = "qv.cli_flow_step"
	QvCliFlowPolicy    Key = "qv.cli_flow_policy"
	QvCliFlowImplicit  Key = "qv.cli_flow_implicit"
	QvCliFlowBranch    Key = "qv.cli_flow_branch"
	QvCliFlowNeedsV2   Key = "qv.cli_flow_needs_v2"
	QvCliFlowOthers    Key = "qv.cli_flow_others"
	QvCliFlowCanceled  Key = "qv.cli_flow_canceled"
	QvCliRefsOnlyFlag  Key = "qv.cli_refs_only_flag"
	QvCliRefsChange    Key = "qv.cli_refs_change"
	QvCliRefsNone      Key = "qv.cli_refs_none"
	QvCliRefsSkipped   Key = "qv.cli_refs_skipped"
	QvCliRefsDone      Key = "qv.cli_refs_done"
	QvCliRefsDry       Key = "qv.cli_refs_dry"
	QvCliCommentReply  Key = "qv.cli_comment_reply"
	QvCliCommentEdited Key = "qv.cli_comment_edited"
)

func init() {
	def(map[Key][2]string{
		QvEmptyStage:      {"vazio", "empty"},
		QvReturnArrow:     {"%s volta · %s → %s", "%s return · %s → %s"},
		QvNoForward:       {"Sem próximo passo", "No next step"},
		QvFlowStart:       {"Começo do fluxo", "Start of the flow"},
		QvStackEdge:       {"Sem etapa empilhada nessa direção", "No stacked stage that way"},
		QvBlocked:         {"%s → %s não está no fluxo (bloqueado)", "%s → %s is not in the flow (blocked)"},
		QvConfirmMove:     {"%s → %s não está no fluxo. Mover? y / n", "%s → %s is not in the flow. Move? y / n"},
		QvReopened:        {"%s reaberto: %s → %s", "%s reopened: %s → %s"},
		QvOutOfFlowMoved:  {"%s → %s não está no fluxo · movido assim mesmo", "%s → %s is not in the flow · moved anyway"},
		QvReturned:        {"%s voltou para %s · %dª volta", "%s went back to %s · return %d"},
		QvPickTitle:       {"mover para", "move to"},
		QvInFlow:          {"no fluxo", "in flow"},
		QvOffFlow:         {"fora do fluxo", "out of flow"},
		QvThreadResolved:  {"conversa resolvida", "thread resolved"},
		QvThreadReopened:  {"conversa reaberta", "thread reopened"},
		QvCommentSent:     {"comentário enviado", "comment sent"},
		QvRuleStarted:     {"uma tarefa começou", "a task started"},
		QvRuleAllDone:     {"todas as tarefas concluídas", "every task done"},
		QvRuleReopened:    {"uma tarefa reabriu", "a task reopened"},
		QvRuleMoved:       {"Regra: %s → %s · u desfaz", "Rule: %s → %s · u undoes"},
		QvAllDone:         {"Todas as tarefas já estão concluídas", "Every task is already done"},
		QvRecurTitle:      {"repetir", "repeat"},
		QvRecurDaily:      {"Todo dia", "Every day"},
		QvRecurWeekdays:   {"Dias úteis", "Weekdays"},
		QvRecurWeekly:     {"Toda semana", "Every week"},
		QvRecurMonthly:    {"Todo mês", "Every month"},
		QvRecurYearly:     {"Todo ano", "Every year"},
		QvRecurDailyDone:  {"Todo dia, a partir da conclusão", "Every day, from completion"},
		QvRecurWeeklyDone: {"Toda semana, a partir da conclusão", "Every week, from completion"},
		QvRecurNone:       {"Não repetir", "Don't repeat"},
		QvFlowInvalid:     {"Fluxo inválido: abrindo como colunas", "Invalid flow: opening as columns"},
		QvCardReturned:    {"%s voltou para %s", "%s went back to %s"},
		QvRecurWeekOn:     {"Toda semana em %s", "Every week on %s"},
		QvRecurEveryN:     {"A cada %s %s", "Every %s %s"},
		QvRecurMonthDay:   {"Todo mês no dia %s", "Every month on day %s"},
		QvRecurFromDone:   {"A partir da conclusão", "From completion"},
		QvRecurNext:       {"próximas: %s", "next: %s"},
		QvRecurIncomplete: {"escolha as opções (l)", "pick the options (l)"},
		QvRecurOnDue:      {"repete no dia do prazo", "repeats on the due day"},
		QvRecurFoot:       {"j/k · l opções · ⏎ grava · esc", "j/k · l options · ⏎ write · esc"},
		QvRecurOptsFoot:   {"j/k · espaço marca · 0-9 número · ⏎ grava · h volta", "j/k · space toggles · 0-9 number · ⏎ write · h back"},
		QvRecurDayN:       {"dia %s", "day %s"},
		QvRecurNoTask:     {"nenhuma tarefa aqui para repetir", "no task here to repeat"},
		QvRecurSet:        {"repetição atualizada", "repeat updated"},
		QvRecurOnBoards:   {"o editor de repetição abre nos cartões do Quadro (aqui, escreva 🔁 every …)", "the repeat editor opens on Quadro cards (here, type 🔁 every …)"},
		QvPanelNoIssue:    {"nenhuma issue em foco", "no issue in focus"},
		QvPanelTasks:      {"tarefas", "tasks"},
		QvPanelPath:       {"caminho", "path"},
		QvPanelGoesTo:     {"daqui vai para", "goes to"},
		QvPanelComments:   {"comentários", "comments"},
		QvPanelFields:     {"propriedades", "properties"},
		QvBefore:          {"… %d antes", "… %d before"},
		QvReopenHint:      {"H reabrir (volta para onde veio)", "H reopen (back to where it came from)"},
		QvNoComments:      {"nenhum comentário (C comenta)", "no comments (C comments)"},
		QvRootMissing:     {"resposta a um comentário removido", "reply to a removed comment"},
		QvAgent:           {"agente", "agent"},
		QvComposerAs:      {"como @%s", "as @%s"},
		QvReplyingTo:      {"respondendo a @%s", "replying to @%s"},
		QvComposerHint:    {"Comentar em markdown… (⌃s envia, Esc sai)", "Comment in markdown… (⌃s sends, Esc leaves)"},
		QvFieldType:       {"tipo", "type"},
		QvFieldProjects:   {"projetos", "projects"},
		QvLgPanel:         {"painel", "panel"},
		QvLgComment:       {"comentar", "comment"},
		QvLgAdvance:       {"avançar tarefa", "advance task"},
		QvLgFlow:          {"fluxo ←→", "flow ←→"},
		QvLgCancelTask:    {"cancelar tarefa", "cancel task"},
		QvLgRow:           {"linha", "row"},
		QvLgRowAct:        {"status / resolver", "status / resolve"},
		QvLgReply:         {"responder", "reply"},
		QvLgSend:          {"enviar", "send"},
		QvLgLeave:         {"sair (guarda o rascunho)", "leave (keeps the draft)"},
		QvLgBoard:         {"quadro", "board"},
		QvLgExpand:        {"abrir conversa", "open thread"},

		QvCliNoComments:    {"nenhum comentário em %s", "no comments in %s"},
		QvCliResolved:      {"resolvida", "resolved"},
		QvCliCommentUsage:  {"uso: lumi comment list|add|reply|resolve|reopen|edit|delete <livro>/<nota> …", "usage: lumi comment list|add|reply|resolve|reopen|edit|delete <book>/<note> …"},
		QvCliCommentIDArg:  {"informe o comentário (ex.: c1)", "name the comment (e.g. c1)"},
		QvCliCommentBody:   {"informe o texto do comentário (ou - para ler da entrada)", "give the comment text (or - to read stdin)"},
		QvCliFlowUsage:     {"uso: lumi issue flow <livro> [--json]", "usage: lumi issue flow <book> [--json]"},
		QvCliFlowStep:      {"passo %d", "step %d"},
		QvCliFlowPolicy:    {"política fora do fluxo: %s", "out-of-flow policy: %s"},
		QvCliFlowImplicit:  {"fluxo implícito: cada status vai para o próximo", "implicit flow: each status goes to the next"},
		QvCliFlowBranch:    {"%s ↓ %s (mesmo passo)", "%s ↓ %s (same step)"},
		QvCliFlowNeedsV2:   {"este livro não usa projetos v2 (projects.model 2)", "this book does not use projects v2 (projects.model 2)"},
		QvCliFlowOthers:    {"status desconhecidos ficam em Outros, fora do fluxo", "unknown statuses go to Others, outside the flow"},
		QvCliFlowCanceled:  {"cancelados (nunca coluna): %s", "canceled (never a column): %s"},
		QvCliRefsOnlyFlag:  {"--frontmatter vale só para links convert", "--frontmatter only applies to links convert"},
		QvCliRefsChange:    {"  %s · %s: %s → %s", "  %s · %s: %s → %s"},
		QvCliRefsNone:      {"nenhuma referência de frontmatter a reescrever", "no frontmatter reference to rewrite"},
		QvCliRefsSkipped:   {"  pulada: %s · %s (%s) %s", "  skipped: %s · %s (%s) %s"},
		QvCliRefsDone:      {"%d referência(s) reescrita(s) como caminho em %d nota(s)", "%d reference(s) rewritten as paths in %d note(s)"},
		QvCliRefsDry:       {"simulação: nada foi gravado", "dry run: nothing was written"},
		QvCliCommentReply:  {"↳", "↳"},
		QvCliCommentEdited: {"editado", "edited"},
	})
	defN(map[Key][2][2]string{
		QvUnitDay:        {{"dia", "dias"}, {"day", "days"}},
		QvUnitWeek:       {{"semana", "semanas"}, {"week", "weeks"}},
		QvUnitMonth:      {{"mês", "meses"}, {"month", "months"}},
		QvUnitYear:       {{"ano", "anos"}, {"year", "years"}},
		QvDoing:          {{"%d fazendo", "%d fazendo"}, {"%d doing", "%d doing"}},
		QvCanceledN:      {{"%d cancelada", "%d canceladas"}, {"%d canceled", "%d canceled"}},
		QvLateN:          {{"%d atrasada", "%d atrasadas"}, {"%d overdue", "%d overdue"}},
		QvResolvedLine:   {{"resolvida · @%s: %s · %d mensagem", "resolvida · @%s: %s · %d mensagens"}, {"resolved · @%s: %s · %d message", "resolved · @%s: %s · %d messages"}},
		QvCliOpenThreads: {{"%d conversa aberta", "%d conversas abertas"}, {"%d open thread", "%d open threads"}},
	})
}
