package i18n

// Calendar and agenda pane (ui/calendar.go).

const (
	CalUnavailable         Key = "cal.unavailable"
	CalViewIs              Key = "cal.view_is"
	CalAllBooks            Key = "cal.all_books"
	CalOnlyBook            Key = "cal.only_book"
	CalNoItemDay           Key = "cal.no_item_day"
	CalUnavailableTerminal Key = "cal.unavailable_terminal"
	CalTabPicks            Key = "cal.tab_picks"
	CalMultiDayInNote      Key = "cal.multi_day_in_note"
	CalNoteTimeInNote      Key = "cal.note_time_in_note"
	CalTimeSet             Key = "cal.time_set"
	CalNothingToOpen       Key = "cal.nothing_to_open"
	CalOpenBookFirst       Key = "cal.open_book_first"
	CalTaskCreated         Key = "cal.task_created"
	CalNoteNotFound        Key = "cal.note_not_found"
	CalDailyUnavailable    Key = "cal.daily_unavailable"
	CalTitleMonth          Key = "cal.title_month"
	CalTitleWeek           Key = "cal.title_week"
	CalTitleDay            Key = "cal.title_day"
	CalTitleAgenda         Key = "cal.title_agenda"
	CalScopeBook           Key = "cal.scope_book"
	CalLoading             Key = "cal.loading"
	CalUnavailableErr      Key = "cal.unavailable_err"
	CalDayListKeys         Key = "cal.day_list_keys"
	CalNothing             Key = "cal.nothing"
	CalItemsN              Key = "cal.items_n"
	CalAllDay              Key = "cal.all_day"
	CalAgendaEmpty         Key = "cal.agenda_empty"
	CalOverdue             Key = "cal.overdue"
	CalTodayPrefix         Key = "cal.today_prefix"
)

func init() {
	def(map[Key][2]string{
		CalUnavailable:         {"agenda indisponível", "agenda unavailable"},
		CalViewIs:              {"vista: %s", "view: %s"},
		CalAllBooks:            {"todos os livros", "all books"},
		CalOnlyBook:            {"só %s", "only %s"},
		CalNoItemDay:           {"nenhum item neste dia", "no item on this day"},
		CalUnavailableTerminal: {"indisponível neste terminal", "unavailable in this terminal"},
		CalTabPicks:            {"Tab escolhe um item", "Tab picks an item"},
		CalMultiDayInNote:      {"itens de vários dias mudam na nota", "multi-day items change in the note"},
		CalNoteTimeInNote:      {"o horário de uma nota muda na nota", "a note's time changes in the note"},
		CalTimeSet:             {"Horário: %s", "Time: %s"},
		CalNothingToOpen:       {"nada para abrir aqui", "nothing to open here"},
		CalOpenBookFirst:       {"abra um livro primeiro (gb)", "open a book first (gb)"},
		CalTaskCreated:         {"Tarefa criada", "Task created"},
		CalNoteNotFound:        {"nota não encontrada: %s", "note not found: %s"},
		CalDailyUnavailable:    {"nota do dia indisponível", "daily note unavailable"},
		CalTitleMonth:          {"Calendário · %s", "Calendar · %s"},
		CalTitleWeek:           {"Semana · %s – %s", "Week · %s – %s"},
		CalTitleDay:            {"Dia · %s", "Day · %s"},
		CalTitleAgenda:         {"Agenda · a partir de %s", "Agenda · from %s"},
		CalScopeBook:           {"livro %s", "book %s"},
		CalLoading:             {"carregando…", "loading…"},
		CalUnavailableErr:      {"agenda indisponível: %s", "agenda unavailable: %s"},
		CalDayListKeys:         {"   Tab item · ⏎ abrir · a nova", "   Tab item · ⏎ open · a new"},
		CalNothing:             {"nada", "nothing"},
		CalAllDay:              {"dia", "day"},
		CalAgendaEmpty:         {"nada na agenda a partir deste dia", "nothing on the agenda from this day"},
		CalOverdue:             {"Atrasadas", "Overdue"},
		CalTodayPrefix:         {"Hoje · %s", "Today · %s"},
	})
	defN(map[Key][2][2]string{
		CalItemsN: {{"%d item", "%d itens"}, {"%d item", "%d items"}},
	})
}
