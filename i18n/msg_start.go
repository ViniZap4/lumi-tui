package i18n

// Início (ui/start.go, ui/start_extra.go, ui/view_start.go).

const (
	StartActNewNote       Key = "start.act.new_note"
	StartActAgenda        Key = "start.act.agenda"
	StartActCalendar      Key = "start.act.calendar"
	StartActToday         Key = "start.act.today"
	StartActPalette       Key = "start.act.palette"
	StartActSearch        Key = "start.act.search"
	StartGoodMorning      Key = "start.good_morning"
	StartGoodAfternoon    Key = "start.good_afternoon"
	StartGoodEvening      Key = "start.good_evening"
	StartSecNoDate        Key = "start.sec.no_date"
	StartSecOverdue       Key = "start.sec.overdue"
	StartSecToday         Key = "start.sec.today"
	StartSecTomorrow      Key = "start.sec.tomorrow"
	StartSecNext7         Key = "start.sec.next7"
	StartSecLater         Key = "start.sec.later"
	StartNoFolder         Key = "start.no_folder"
	StartNoteNotFound     Key = "start.note_not_found"
	StartOpenBookFirst    Key = "start.open_book_first"
	StartOnlyTasks        Key = "start.only_tasks"
	StartToggleErr        Key = "start.toggle_err"
	StartDone             Key = "start.done"
	StartReopened         Key = "start.reopened"
	StartDailyUnavailable Key = "start.daily_unavailable"
	StartReorderFiltering Key = "start.reorder_filtering"
)

func init() {
	def(map[Key][2]string{
		StartActNewNote:       {"Nova nota", "New note"},
		StartReorderFiltering: {"Limpe o filtro para reordenar", "Clear the filter to reorder"},
		StartActAgenda:        {"Agenda", "Agenda"},
		StartActCalendar:      {"Calendário", "Calendar"},
		StartActToday:         {"Hoje", "Today"},
		StartActPalette:       {"Paleta", "Palette"},
		StartActSearch:        {"Buscar", "Search"},
		StartGoodMorning:      {"Bom dia", "Good morning"},
		StartGoodAfternoon:    {"Boa tarde", "Good afternoon"},
		StartGoodEvening:      {"Boa noite", "Good evening"},
		StartSecNoDate:        {"Sem data", "No date"},
		StartSecOverdue:       {"Atrasadas", "Overdue"},
		StartSecToday:         {"Hoje", "Today"},
		StartSecTomorrow:      {"Amanhã", "Tomorrow"},
		StartSecNext7:         {"Próximos 7 dias", "Next 7 days"},
		StartSecLater:         {"Mais tarde", "Later"},
		StartNoFolder:         {"este livro não tem pasta neste terminal (gb → clonar)", "this book has no folder in this terminal (gb → clone)"},
		StartNoteNotFound:     {"nota não encontrada: %s", "note not found: %s"},
		StartOpenBookFirst:    {"abra um livro primeiro (gb)", "open a book first (gb)"},
		StartOnlyTasks:        {"só tarefas e cartões se marcam", "only tasks and cards can be checked"},
		StartToggleErr:        {"não foi possível marcar: %s", "could not check it: %s"},
		StartDone:             {"Concluída: %s", "Done: %s"},
		StartReopened:         {"Reaberta: %s", "Reopened: %s"},
		StartDailyUnavailable: {"nota do dia indisponível", "daily note unavailable"},
	})
}
