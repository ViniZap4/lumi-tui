package i18n

// Core UI copy (generated from the F2 spec, edit freely).

const (
	CorePromptNew          Key = "core.prompt_new"
	CorePromptRename       Key = "core.prompt_rename"
	CorePromptRenameFolder Key = "core.prompt_rename_folder"
	CorePromptFind         Key = "core.prompt_find"
	CorePromptNewTask      Key = "core.prompt_new_task"
	CorePromptFilter       Key = "core.prompt_filter"
	CorePromptNewIssue     Key = "core.prompt_new_issue"
	CorePromptNewMilestone Key = "core.prompt_new_milestone"
	CorePromptNewEpic      Key = "core.prompt_new_epic"
	CorePromptNewSprint    Key = "core.prompt_new_sprint"
	CorePromptNewProject   Key = "core.prompt_new_project"
	CorePromptNewNote      Key = "core.prompt_new_note"
	CorePromptNewBook      Key = "core.prompt_new_book"
	CorePromptEdit         Key = "core.prompt_edit"
	CoreConfirmHint        Key = "core.confirm_hint"
	CoreCreateHint         Key = "core.create_hint"
	CoreFilterCount        Key = "core.filter_count"
	CoreModeFilter         Key = "core.mode_filter"
	CoreModeInput          Key = "core.mode_input"
	CoreModeConfirm        Key = "core.mode_confirm"
	CoreModePalette        Key = "core.mode_palette"
	CoreModeHelp           Key = "core.mode_help"
	CoreModeBooks          Key = "core.mode_books"
	CoreModeSettings       Key = "core.mode_settings"
	CoreModeHome           Key = "core.mode_home"
	CoreModeStart          Key = "core.mode_start"
	CoreModeAgenda         Key = "core.mode_agenda"
	CoreModeCalendar       Key = "core.mode_calendar"
	CoreModeProject        Key = "core.mode_project"
	CoreModeEdit           Key = "core.mode_edit"
	CoreModeCanvas         Key = "core.mode_canvas"
	CoreModeWindow         Key = "core.mode_window"
	CoreModeLink           Key = "core.mode_link"
	CoreModeCard           Key = "core.mode_card"
	CoreModeAccounts       Key = "core.mode_accounts"
	CoreModeSignIn         Key = "core.mode_sign_in"
	CoreModeClone          Key = "core.mode_clone"
	CoreModeParent         Key = "core.mode_parent"
	CoreModeRead           Key = "core.mode_read"
	CoreModePreview        Key = "core.mode_preview"
	CoreModeExplore        Key = "core.mode_explore"
	CoreStatusBooks        Key = "core.status_books"
	CoreStatusHidden       Key = "core.status_hidden"
	CoreStatusYanked       Key = "core.status_yanked"
	CoreStatusStart        Key = "core.status_start"
	CoreStatusLnCol        Key = "core.status_ln_col"
	CoreStatusLnColPct     Key = "core.status_ln_col_pct"
	CoreStatusUnsaved      Key = "core.status_unsaved"
	CoreStatusRecording    Key = "core.status_recording"
	CoreStatusPanes        Key = "core.status_panes"
	CoreStatusLocal        Key = "core.status_local"
)

func init() {
	def(map[Key][2]string{
		CorePromptNew:          {"novo", "new"},
		CorePromptRename:       {"renomear", "rename"},
		CorePromptRenameFolder: {"renomear pasta", "rename folder"},
		CorePromptFind:         {"buscar", "find"},
		CorePromptNewTask:      {"nova tarefa", "new task"},
		CorePromptFilter:       {"filtrar", "filter"},
		CorePromptNewIssue:     {"nova issue", "new issue"},
		CorePromptNewMilestone: {"novo marco", "new milestone"},
		CorePromptNewEpic:      {"novo épico", "new epic"},
		CorePromptNewSprint:    {"novo sprint (nome opcional)", "new sprint (optional name)"},
		CorePromptNewProject:   {"novo projeto (CHAVE nome)", "new project (KEY name)"},
		CorePromptNewNote:      {"nova nota (pasta/nome)", "new note (folder/name)"},
		CorePromptNewBook:      {"novo livro (nome)", "new book (name)"},
		CorePromptEdit:         {"editar %s", "edit %s"},
		CoreConfirmHint:        {"  y confirmar · n cancelar", "  y confirm · n cancel"},
		CoreCreateHint:         {"   a/b/nome · pasta/ · ⏎ ok · Esc cancelar", "   a/b/name · dir/ · ⏎ ok · Esc cancel"},
		CoreFilterCount:        {"   %d/%d · ⏎ manter · Esc limpar", "   %d/%d · ⏎ keep · Esc clear"},
		CoreModeFilter:         {"FILTRO", "FILTER"},
		CoreModeInput:          {"ENTRADA", "INPUT"},
		CoreModeConfirm:        {"CONFIRMAR", "CONFIRM"},
		CoreModePalette:        {"PALETA", "PALETTE"},
		CoreModeHelp:           {"AJUDA", "HELP"},
		CoreModeBooks:          {"LIVROS", "BOOKS"},
		CoreModeSettings:       {"AJUSTES", "SETTINGS"},
		CoreModeHome:           {"INÍCIO", "HOME"},
		CoreModeStart:          {"INÍCIO", "HOME"},
		CoreModeAgenda:         {"AGENDA", "AGENDA"},
		CoreModeCalendar:       {"CALENDÁRIO", "CALENDAR"},
		CoreModeProject:        {"PROJETO", "PROJECT"},
		CoreModeEdit:           {"EDIÇÃO", "EDIT"},
		CoreModeCanvas:         {"CANVAS", "CANVAS"},
		CoreModeWindow:         {"JANELA", "WINDOW"},
		CoreModeLink:           {"LINK", "LINK"},
		CoreModeCard:           {"CARTÃO", "CARD"},
		CoreModeAccounts:       {"CONTAS", "ACCOUNTS"},
		CoreModeSignIn:         {"ENTRAR", "SIGN IN"},
		CoreModeClone:          {"CLONAR", "CLONE"},
		CoreModeParent:         {"ACIMA", "PARENT"},
		CoreModeRead:           {"LEITURA", "READ"},
		CoreModePreview:        {"PRÉVIA", "PREVIEW"},
		CoreModeExplore:        {"EXPLORAR", "EXPLORE"},
		CoreStatusBooks:        {"livros", "books"},
		CoreStatusHidden:       {"ocultos", "hidden"},
		CoreStatusYanked:       {"copiado: %s", "yanked: %s"},
		CoreStatusStart:        {"Início", "Home"},
		CoreStatusLnCol:        {"Ln %d Col %d", "Ln %d Col %d"},
		CoreStatusLnColPct:     {"Ln %d Col %d · %d%%", "Ln %d Col %d · %d%%"},
		CoreStatusUnsaved:      {"não salvo", "unsaved"},
		CoreStatusRecording:    {"gravando @%s", "recording @%s"},
		CoreStatusPanes:        {"%d painéis", "%d panes"},
		CoreStatusLocal:        {"local", "local"},
	})
}
