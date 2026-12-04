package i18n

// lumi agenda, remind, daily, date set and calendar.

const (
	CliDatesWarnBook        Key = "cli.dates.warn_book"
	CliAgendaChipInProgress Key = "cli.agenda.chip_in_progress"
	CliDailyNote            Key = "cli.daily.note"
	CliDailyNoteCreated     Key = "cli.daily.note_created"
	CliDailyOnServer        Key = "cli.daily.on_server"
	CliDatesLineN           Key = "cli.dates.line_n"
	CliDatesNoItemAt        Key = "cli.dates.no_item_at"
	CliDatesAmbiguous       Key = "cli.dates.ambiguous"
	CliCalActive            Key = "cli.cal.active"
	CliCalRevoked           Key = "cli.cal.revoked"
	CliAgendaEarlier        Key = "cli.agenda.earlier"
	CliAgendaOverdue        Key = "cli.agenda.overdue"
	CliAgendaToday          Key = "cli.agenda.today"
	CliAgendaInProgress     Key = "cli.agenda.in_progress"
	CliAgendaTomorrow       Key = "cli.agenda.tomorrow"
	CliAgendaNext7          Key = "cli.agenda.next7"
	CliAgendaLater          Key = "cli.agenda.later"
	CliAgendaUndated        Key = "cli.agenda.undated"
)

func init() {
	def(map[Key][2]string{
		CliDatesWarnBook:        {"aviso: %s: %s", "warning: %s: %s"},
		CliAgendaChipInProgress: {"em andamento", "in progress"},
		CliDailyNote:            {"nota do dia", "daily note"},
		CliDailyNoteCreated:     {"nota do dia criada", "daily note created"},
		CliDailyOnServer:        {"no servidor (abrir: lumi open %s)", "on the server (open: lumi open %s)"},
		CliDatesLineN:           {"linha %d", "line %d"},
		CliDatesNoItemAt:        {"nenhuma tarefa ou cartão em %s", "no task or card at %s"},
		CliDatesAmbiguous:       {"%d itens correspondem a %s; seja mais específico", "%d items match %s; be more specific"},
		CliCalActive:            {"ativo", "active"},
		CliCalRevoked:           {"revogado", "revoked"},
		CliAgendaEarlier:        {"Anteriores", "Earlier"},
		CliAgendaOverdue:        {"Atrasadas", "Overdue"},
		CliAgendaToday:          {"Hoje", "Today"},
		CliAgendaInProgress:     {"Em andamento", "In progress"},
		CliAgendaTomorrow:       {"Amanhã", "Tomorrow"},
		CliAgendaNext7:          {"Próximos 7 dias", "Next 7 days"},
		CliAgendaLater:          {"Mais tarde", "Later"},
		CliAgendaUndated:        {"Sem data", "No date"},
	})
}

const (
	CliEmptyResponse     Key = "cli.empty_response"
	CliErrUnknownWatch   Key = "cli.err_unknown_watch"
	CliErrDaysRange      Key = "cli.err_days_range"
	CliErrUnknownDashOpt Key = "cli.err_unknown_dash_opt"
	CliDatesNoBook       Key = "cli.dates.no_book"
	CliAgendaEmpty       Key = "cli.agenda.empty"
	CliErrLeftoverArgs   Key = "cli.err_leftover_args"
	CliErrFromBadDate    Key = "cli.err_from_bad_date"
	CliRemindNone        Key = "cli.remind.none"
	CliRemindWatching    Key = "cli.remind.watching"
	CliErrBadDateDaily   Key = "cli.err_bad_date_daily"
	CliDateSetUsage      Key = "cli.date.set_usage"
	CliDateBadField      Key = "cli.date.bad_field"
	CliDateBadRemind     Key = "cli.date.bad_remind"
	CliErrBadDate        Key = "cli.err_bad_date"
	CliDateWhichItem     Key = "cli.date.which_item"
	CliDateBoardsMatch   Key = "cli.date.boards_match"
	CliDateCanvasNode    Key = "cli.date.canvas_node"
	CliCalLocalBook      Key = "cli.cal.local_book"
	CliCalWhichBooks     Key = "cli.cal.which_books"
	CliCalCreated        Key = "cli.cal.created"
	CliCalSubscribe      Key = "cli.cal.subscribe"
	CliCalNone           Key = "cli.cal.none"
	CliCalRevokeUsage    Key = "cli.cal.revoke_usage"
	CliCalRevokedDone    Key = "cli.cal.revoked_done"
)

func init() {
	def(map[Key][2]string{
		CliEmptyResponse:     {"resposta vazia", "empty response"},
		CliErrUnknownWatch:   {"opção desconhecida --watch", "unknown option --watch"},
		CliErrDaysRange:      {"--days vai de 1 a 366", "--days goes from 1 to 366"},
		CliErrUnknownDashOpt: {"opção desconhecida --%s", "unknown option --%s"},
		CliDatesNoBook:       {"nenhum livro neste terminal (lumi books list)", "no book in this terminal (lumi books list)"},
		CliAgendaEmpty:       {"Nada na agenda.", "Nothing on the agenda."},
		CliErrLeftoverArgs:   {"argumentos sobrando: %s", "leftover arguments: %s"},
		CliErrFromBadDate:    {"--from: data inválida %q", "--from: invalid date %q"},
		CliRemindNone:        {"Nenhum lembrete.", "No reminders."},
		CliRemindWatching:    {"lumi: vigiando lembretes (Ctrl-C para sair)…", "lumi: watching reminders (Ctrl-C to quit)…"},
		CliErrBadDateDaily:   {"data inválida %q (hoje, amanhã, ontem, +3d, 25/12, 2026-12-25)", "invalid date %q (today, tomorrow, yesterday, +3d, 25/12, 2026-12-25)"},
		CliDateSetUsage:      {"uso: lumi date set <livro>/<nota> <campo> <valor|nenhum> [--line N | --match TEXTO | --node ID | --note]", "usage: lumi date set <book>/<note> <field> <value|nenhum> [--line N | --match TEXT | --node ID | --note]"},
		CliDateBadField:      {"campo %q: due, scheduled, start, end, date, time, remind ou recurrence", "field %q: due, scheduled, start, end, date, time, remind or recurrence"},
		CliDateBadRemind:     {"lembrete: data inválida %q", "reminder: invalid date %q"},
		CliErrBadDate:        {"data inválida %q (hoje, amanhã, +3d, 25/12, 2026-12-25)", "invalid date %q (today, tomorrow, +3d, 25/12, 2026-12-25)"},
		CliDateWhichItem:     {"diga qual item: --line N, --match TEXTO, --node ID (canvas) ou --note", "say which item: --line N, --match TEXT, --node ID (canvas) or --note"},
		CliDateBoardsMatch:   {"em quadros use --match TEXTO", "on boards use --match TEXT"},
		CliDateCanvasNode:    {"em canvas use --node ID (lumi op canvas.read)", "on canvases use --node ID (lumi op canvas.read)"},
		CliCalLocalBook:      {"o livro %s é local: o calendário ICS é servido pelo servidor do livro", "the book %s is local: the ICS calendar is served by the book's server"},
		CliCalWhichBooks:     {"diga os livros: --book B [--book B2]", "say the books: --book B [--book B2]"},
		CliCalCreated: {`calendário %q criado (%s)
`, `calendar %q created (%s)
`},
		CliCalSubscribe:   {"assine esta URL no Calendário da Apple, Google ou Outlook (ela não aparece de novo):", "subscribe to this URL in Apple Calendar, Google or Outlook (it is not shown again):"},
		CliCalNone:        {"Nenhum calendário.", "No calendars."},
		CliCalRevokeUsage: {"uso: lumi calendar token revoke <id>", "usage: lumi calendar token revoke <id>"},
		CliCalRevokedDone: {"calendário revogado: a URL parou de funcionar", "calendar revoked: the URL stopped working"},
	})
}
