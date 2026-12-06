package i18n

// Início rendering, its row menu and status picker (ui/view_start.go, ui/start_extra.go).

const (
	StartFilterHint       Key = "start.filter_hint"
	StartLoading          Key = "start.loading"
	StartMoreInAgenda     Key = "start.more_in_agenda"
	StartAgendaErr        Key = "start.agenda_err"
	StartNoMatch          Key = "start.no_match"
	StartNothingToday     Key = "start.nothing_today"
	StartOverdueOn        Key = "start.overdue_on"
	StartAllBooks         Key = "start.all_books"
	StartRecent           Key = "start.recent"
	StartRecentKey        Key = "start.recent_key"
	StartNoRecentBook     Key = "start.no_recent_book"
	StartNoRecent         Key = "start.no_recent"
	StartBooks            Key = "start.books"
	StartTitle            Key = "start.title"
	StartBadgeOpen        Key = "start.badge_open"
	StartWaySearch        Key = "start.way_search"
	StartNoBooksCreate    Key = "start.no_books_create"
	StartNoBookMatch      Key = "start.no_book_match"
	StartNoBooks          Key = "start.no_books"
	StartNoFolderSuffix   Key = "start.no_folder_suffix"
	StartHeroKeys         Key = "start.hero_keys"
	StartActions          Key = "start.actions"
	StartOnlyThisDevice   Key = "start.only_this_device"
	StartStatusOnlyTasks  Key = "start.status_only_tasks"
	StartStatusTitle      Key = "start.status_title"
	StartStatusSet        Key = "start.status_set"
	StartUnavailable      Key = "start.unavailable"
	StartOpErr            Key = "start.op_err"
	StartDailyStays       Key = "start.daily_stays"
	StartRescheduled      Key = "start.rescheduled"
	StartMenuOpen         Key = "start.menu.open"
	StartMenuBeside       Key = "start.menu.beside"
	StartMenuOpenNote     Key = "start.menu.open_note"
	StartMenuComplete     Key = "start.menu.complete"
	StartMenuReopen       Key = "start.menu.reopen"
	StartMenuStatus       Key = "start.menu.status"
	StartMenuToday        Key = "start.menu.today"
	StartMenuTomorrow     Key = "start.menu.tomorrow"
	StartMenuNextWeek     Key = "start.menu.next_week"
	StartMenuPromote      Key = "start.menu.promote"
	StartMenuBookRecents  Key = "start.menu.book_recents"
	StartMenuRun          Key = "start.menu.run"
	StartOnlyTasksPromote Key = "start.only_tasks_promote"
	StartPromoteErr       Key = "start.promote_err"
	StartPromoted         Key = "start.promoted"
	StartPromotedTo       Key = "start.promoted_to"
)

func init() {
	def(map[Key][2]string{
		StartFilterHint:       {"   n N próximo · Esc limpa", "   n N next · Esc clears"},
		StartLoading:          {" · carregando…", " · loading…"},
		StartMoreInAgenda:     {" · +%d na agenda (␣da)", " · +%d in the agenda (␣da)"},
		StartAgendaErr:        {"  agenda indisponível: %s", "  agenda unavailable: %s"},
		StartNoMatch:          {"  nada corresponde ao filtro", "  nothing matches the filter"},
		StartNothingToday:     {"  nada para hoje", "  nothing for today"},
		StartOverdueOn:        {"atrasada %s", "overdue %s"},
		StartAllBooks:         {"Todos os livros", "All books"},
		StartRecent:           {"Recentes", "Recent"},
		StartRecentKey:        {"   b livro", "   b book"},
		StartNoRecentBook:     {"  nenhuma nota deste livro aberta aqui ainda", "  no note of this book opened here yet"},
		StartNoRecent:         {"  as notas que você abrir aparecem aqui", "  the notes you open show up here"},
		StartBooks:            {"Livros", "Books"},
		StartTitle:            {"Início", "Home"},
		StartBadgeOpen:        {"aberto", "open"},
		StartWaySearch:        {"buscar", "search"},
		StartNoBooksCreate:    {"  Nenhum livro ainda · a cria um livro · gb liga um livro de um servidor", "  No books yet · a creates a book · gb links a server book"},
		StartNoBookMatch:      {"  nenhum livro corresponde ao filtro", "  no book matches the filter"},
		StartNoBooks:          {"  nenhum livro ainda — lumi books link <pasta> ou gb", "  no books yet — lumi books link <folder> or gb"},
		StartNoFolderSuffix:   {" (sem pasta)", " (no folder)"},
		StartHeroKeys:         {"⏎ abrir · b recentes", "⏎ open · b recent"},
		StartActions:          {"Ações", "Actions"},
		StartOnlyThisDevice:   {"▫ só este aparelho", "▫ this device only"},
		StartStatusOnlyTasks:  {"g S: só tarefas e cartões de Hoje têm status", "g S: only Today tasks and cards have a status"},
		StartStatusTitle:      {"Status · %s", "Status · %s"},
		StartStatusSet:        {"Status: %s", "Status: %s"},
		StartUnavailable:      {"indisponível neste terminal", "unavailable in this terminal"},
		StartOpErr:            {"não foi possível: %s", "could not do it: %s"},
		StartDailyStays:       {"a nota diária fica no dia dela", "the daily note stays on its day"},
		StartRescheduled:      {"Reagendado para %s", "Rescheduled to %s"},
		StartMenuOpen:         {"abrir", "open"},
		StartMenuBeside:       {"abrir ao lado", "open beside"},
		StartMenuOpenNote:     {"abrir nota", "open note"},
		StartMenuComplete:     {"concluir", "complete"},
		StartMenuReopen:       {"reabrir", "reopen"},
		StartMenuStatus:       {"mudar status", "change status"},
		StartMenuToday:        {"reagendar para hoje", "reschedule to today"},
		StartMenuTomorrow:     {"amanhã", "tomorrow"},
		StartMenuNextWeek:     {"próxima semana", "next week"},
		StartMenuPromote:      {"transformar em nota", "turn into a note"},
		StartMenuBookRecents:  {"recentes do livro", "recent in this book"},
		StartMenuRun:          {"executar", "run"},
		StartOnlyTasksPromote: {"só tarefas e cartões viram nota", "only tasks and cards turn into notes"},
		StartPromoteErr:       {"não virou nota: %s", "did not become a note: %s"},
		StartPromoted:         {"Virou nota", "Turned into a note"},
		StartPromotedTo:       {"Virou nota: %s", "Turned into a note: %s"},
	})
}
