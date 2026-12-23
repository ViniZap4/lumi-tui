package i18n

// Project note view (ui/project_view.go, ui/project_board.go).

const (
	ProjTabProject           Key = "proj.tab_project"
	ProjTabBacklog           Key = "proj.tab_backlog"
	ProjTabSprint            Key = "proj.tab_sprint"
	ProjTabRoadmap           Key = "proj.tab_roadmap"
	ProjTabIssues            Key = "proj.tab_issues"
	ProjTabReports           Key = "proj.tab_reports"
	ProjColKey               Key = "proj.col_key"
	ProjColTitle             Key = "proj.col_title"
	ProjColStatus            Key = "proj.col_status"
	ProjColAssignee          Key = "proj.col_assignee"
	ProjColEst               Key = "proj.col_est"
	ProjColDue               Key = "proj.col_due"
	ProjColPriority          Key = "proj.col_priority"
	ProjColSprint            Key = "proj.col_sprint"
	ProjColEpic              Key = "proj.col_epic"
	ProjColMilestone         Key = "proj.col_milestone"
	ProjColLabels            Key = "proj.col_labels"
	ProjOpenBookFirst        Key = "proj.open_book_first"
	ProjNoProject            Key = "proj.no_project"
	ProjWhichProject         Key = "proj.which_project"
	ProjRootLabel            Key = "proj.root_label"
	ProjMdNotFound           Key = "proj.md_not_found"
	ProjPathOutside          Key = "proj.path_outside"
	ProjNothingUndo          Key = "proj.nothing_undo"
	ProjNothingRedo          Key = "proj.nothing_redo"
	ProjNoteChanged          Key = "proj.note_changed"
	ProjHalfDone             Key = "proj.half_done"
	ProjUngrouped            Key = "proj.ungrouped"
	ProjGroupedBy            Key = "proj.grouped_by"
	ProjArchiveConfirm       Key = "proj.archive_confirm"
	ProjZoomMonths           Key = "proj.zoom_months"
	ProjZoomWeeks            Key = "proj.zoom_weeks"
	ProjSortedBy             Key = "proj.sorted_by"
	ProjViewIs               Key = "proj.view_is"
	ProjNothingToOpen        Key = "proj.nothing_to_open"
	ProjNoteNotFound         Key = "proj.note_not_found"
	ProjPicked               Key = "proj.picked"
	ProjXDoneIssues          Key = "proj.x_done_issues"
	ProjClearFilterToMove    Key = "proj.clear_filter_to_move"
	ProjNoActiveSprintCreate Key = "proj.no_active_sprint_create"
	ProjNoNextSprintCreate   Key = "proj.no_next_sprint_create"
	ProjCardsInto            Key = "proj.cards_into"
	ProjNoDates              Key = "proj.no_dates"
	ProjCardNoIssue          Key = "proj.card_no_issue"
	ProjEditInNote           Key = "proj.edit_in_note"
	ProjCopyErr              Key = "proj.copy_err"
	ProjLinkCopied           Key = "proj.link_copied"
	ProjNothingRepeat        Key = "proj.nothing_repeat"
	ProjGSPickIssue          Key = "proj.g_s_pick_issue"
	ProjNoLanes              Key = "proj.no_lanes"
	ProjStatusTitle          Key = "proj.status_title"
	ProjFieldEmpty           Key = "proj.field_empty"
	ProjEstNumber            Key = "proj.est_number"
	ProjBadDate              Key = "proj.bad_date"
	ProjIssueCreated         Key = "proj.issue_created"
	ProjMilestoneCreated     Key = "proj.milestone_created"
	ProjEpicCreated          Key = "proj.epic_created"
	ProjSprintCreated        Key = "proj.sprint_created"
	ProjNoActiveSprint       Key = "proj.no_active_sprint"
	ProjUnknownCommand       Key = "proj.unknown_command"
	ProjChartVelocity        Key = "proj.chart_velocity"
	ProjChartCurrentSprint   Key = "proj.chart_current_sprint"
	ProjChartIssuesByStatus  Key = "proj.chart_issues_by_status"
	ProjChartMilestones      Key = "proj.chart_milestones"
	ProjPlanning             Key = "proj.planning"
	ProjIssuesOpenDone       Key = "proj.issues_open_done"
	ProjHealthOnTrack        Key = "proj.health_on_track"
	ProjHealthAtRisk         Key = "proj.health_at_risk"
	ProjHealthBehind         Key = "proj.health_behind"
	ProjSprintHealth         Key = "proj.sprint_health"
	ProjSectEpics            Key = "proj.sect_epics"
	ProjSectRecentIssues     Key = "proj.sect_recent_issues"
	ProjHomeEmpty            Key = "proj.home_empty"
	ProjNoBacklog            Key = "proj.no_backlog"
	ProjNoOpenSprint         Key = "proj.no_open_sprint"
	ProjRoadmapEmpty         Key = "proj.roadmap_empty"
	ProjNoIssues             Key = "proj.no_issues"
	ProjGroupEmpty           Key = "proj.group_empty"
	ProjReportsKeys          Key = "proj.reports_keys"
	ProjVelocityAvg          Key = "proj.velocity_avg"
	ProjNoSprintRunning      Key = "proj.no_sprint_running"
	ProjBarDone              Key = "proj.bar_done"
	ProjBarExpected          Key = "proj.bar_expected"
	ProjBarTotal             Key = "proj.bar_total"
	ProjBarAdded             Key = "proj.bar_added"
	ProjSprintDayOf          Key = "proj.sprint_day_of"
	ProjNoStatus             Key = "proj.no_status"
	ProjNoData               Key = "proj.no_data"
	ProjNewIssueErr          Key = "proj.new_issue_err"
	ProjIssueKeyCreated      Key = "proj.issue_key_created"
	ProjMoveErr              Key = "proj.move_err"
	ProjStatusIs             Key = "proj.status_is"
	ProjBoardNotProject      Key = "proj.board_not_project"
	ProjNoLinkInCard         Key = "proj.no_link_in_card"
)

func init() {
	def(map[Key][2]string{
		ProjTabProject:           {"Projeto", "Project"},
		ProjTabBacklog:           {"Backlog", "Backlog"},
		ProjTabSprint:            {"Sprint", "Sprint"},
		ProjTabRoadmap:           {"Roadmap", "Roadmap"},
		ProjTabIssues:            {"Issues", "Issues"},
		ProjTabReports:           {"Relatórios", "Reports"},
		ProjColKey:               {"chave", "key"},
		ProjColTitle:             {"título", "title"},
		ProjColStatus:            {"status", "status"},
		ProjColAssignee:          {"pessoa", "assignee"},
		ProjColEst:               {"est", "est"},
		ProjColDue:               {"prazo", "due"},
		ProjColPriority:          {"prio", "prio"},
		ProjColSprint:            {"sprint", "sprint"},
		ProjColEpic:              {"épico", "epic"},
		ProjColMilestone:         {"marco", "milestone"},
		ProjColLabels:            {"rótulos", "labels"},
		ProjOpenBookFirst:        {"abra um livro primeiro (gb)", "open a book first (gb)"},
		ProjNoProject:            {"nenhum projeto neste livro (Space n p cria um)", "no project in this book (Space n p creates one)"},
		ProjWhichProject:         {"Qual projeto?", "Which project?"},
		ProjRootLabel:            {"%s (raiz)", "%s (root)"},
		ProjMdNotFound:           {"project.md não encontrado", "project.md not found"},
		ProjPathOutside:          {"caminho fora do livro: %s", "path outside the book: %s"},
		ProjNothingUndo:          {"nada para desfazer", "nothing to undo"},
		ProjNothingRedo:          {"nada para refazer", "nothing to redo"},
		ProjHalfDone:             {"%s — só parte foi gravada: %s", "%s — only part was written: %s"},
		ProjNoteChanged:          {"a nota mudou desde então: %s", "the note changed since: %s"},
		ProjUngrouped:            {"sem agrupar", "ungrouped"},
		ProjGroupedBy:            {"agrupado por %s", "grouped by %s"},
		ProjZoomMonths:           {"zoom: meses", "zoom: months"},
		ProjZoomWeeks:            {"zoom: semanas", "zoom: weeks"},
		ProjSortedBy:             {"ordenado por %s", "sorted by %s"},
		ProjViewIs:               {"vista: %s", "view: %s"},
		ProjNothingToOpen:        {"nada para abrir aqui", "nothing to open here"},
		ProjNoteNotFound:         {"nota não encontrada: %s", "note not found: %s"},
		ProjXDoneIssues:          {"x conclui issues", "x completes issues"},
		ProjClearFilterToMove:    {"limpe o filtro para mover (Esc)", "clear the filter to move (Esc)"},
		ProjNoActiveSprintCreate: {"nenhum sprint ativo (Space n s cria)", "no active sprint (Space n s creates one)"},
		ProjNoNextSprintCreate:   {"nenhum próximo sprint (Space n s cria)", "no next sprint (Space n s creates one)"},
		ProjNoDates:              {"sem datas para mover (defina na nota)", "no dates to move (set them in the note)"},
		ProjCardNoIssue:          {"cartão sem issue", "card without an issue"},
		ProjEditInNote:           {"edite na nota (⏎)", "edit in the note (⏎)"},
		ProjCopyErr:              {"copiar: %s", "copy: %s"},
		ProjLinkCopied:           {"link copiado: %s", "link copied: %s"},
		ProjNothingRepeat:        {"nada para repetir", "nothing to repeat"},
		ProjGSPickIssue:          {"g S: escolha uma issue", "g S: pick an issue"},
		ProjNoLanes:              {"o projeto não tem raias (backlog.md)", "the project has no lanes (backlog.md)"},
		ProjStatusTitle:          {"Status · %s", "Status · %s"},
		ProjFieldEmpty:           {"%s não pode ficar vazio", "%s cannot be empty"},
		ProjEstNumber:            {"est é um número", "est is a number"},
		ProjBadDate:              {"data inválida %q (hoje, amanhã, +3d, 25/12, 2026-12-25)", "invalid date %q (today, tomorrow, +3d, 25/12, 2026-12-25)"},
		ProjIssueCreated:         {"issue criada", "issue created"},
		ProjMilestoneCreated:     {"marco criado", "milestone created"},
		ProjEpicCreated:          {"épico criado", "epic created"},
		ProjSprintCreated:        {"sprint criado", "sprint created"},
		ProjNoActiveSprint:       {"nenhum sprint ativo", "no active sprint"},
		ProjUnknownCommand:       {"comando desconhecido: %s", "unknown command: %s"},
		ProjChartVelocity:        {"Velocidade", "Velocity"},
		ProjChartCurrentSprint:   {"Sprint atual", "Current sprint"},
		ProjChartIssuesByStatus:  {"Issues por status", "Issues by status"},
		ProjChartMilestones:      {"Marcos", "Milestones"},
		ProjPlanning:             {"planejar", "plan"},
		ProjIssuesOpenDone:       {" issues %d abertas · %d concluídas", " issues %d open · %d done"},
		ProjHealthOnTrack:        {"no ritmo", "on track"},
		ProjHealthAtRisk:         {"em risco", "at risk"},
		ProjHealthBehind:         {"atrasado", "behind"},
		ProjSprintHealth:         {" sprint %s · %s · %s/%s pts · faltam %d dias", " sprint %s · %s · %s/%s pts · %d days left"},
		ProjSectEpics:            {"Épicos", "Epics"},
		ProjSectRecentIssues:     {"Issues recentes", "Recent issues"},
		ProjHomeEmpty:            {" nada ainda · a nova issue · Space n m marco · Space n e épico", " nothing yet · a new issue · Space n m milestone · Space n e epic"},
		ProjNoBacklog:            {" o projeto não tem backlog.md", " the project has no backlog.md"},
		ProjNoOpenSprint:         {" nenhum sprint aberto · Space n s cria um", " no open sprint · Space n s creates one"},
		ProjRoadmapEmpty:         {" nada com datas · a novo marco · Space n e épico · Space n s sprint", " nothing with dates · a new milestone · Space n e epic · Space n s sprint"},
		ProjNoIssues:             {" nenhuma issue · a nova", " no issues · a new"},
		ProjGroupEmpty:           {"(vazio)", "(empty)"},
		ProjReportsKeys:          {"   h l gráfico · t tabela", "   h l chart · t table"},
		ProjVelocityAvg:          {" média %s pts por sprint", " average %s pts per sprint"},
		ProjNoSprintRunning:      {" nenhum sprint em andamento", " no sprint in progress"},
		ProjBarDone:              {"feito", "done"},
		ProjBarExpected:          {"esperado", "expected"},
		ProjBarTotal:             {"total", "total"},
		ProjBarAdded:             {"adicionado", "added"},
		ProjSprintDayOf:          {" %s · dia %d de %d", " %s · day %d of %d"},
		ProjNoStatus:             {"(sem status)", "(no status)"},
		ProjNoData:               {" sem dados ainda", " no data yet"},
		ProjNewIssueErr:          {"nova issue: %s", "new issue: %s"},
		ProjIssueKeyCreated:      {"issue %v criada", "issue %v created"},
		ProjMoveErr:              {"mover: %s", "move: %s"},
		ProjStatusIs:             {"status: %s", "status: %s"},
		ProjBoardNotProject:      {"este quadro não é de um projeto", "this board is not a project's"},
		ProjNoLinkInCard:         {"nenhum link neste cartão", "no link in this card"},
	})
	defN(map[Key][2][2]string{
		ProjArchiveConfirm: {{"arquivar %d item(ns)? y / n", "arquivar %d item(ns)? y / n"}, {"archive %d item? y / n", "archive %d items? y / n"}},
		ProjPicked:         {{"%d cartão(ões) escolhido(s) · p sprint ativo · P próximo", "%d cartão(ões) escolhido(s) · p sprint ativo · P próximo"}, {"%d card picked · p active sprint · P next", "%d cards picked · p active sprint · P next"}},
		ProjCardsInto:      {{"%d cartão(ões) no %s", "%d cartão(ões) no %s"}, {"%d card into %s", "%d cards into %s"}},
	})
}
