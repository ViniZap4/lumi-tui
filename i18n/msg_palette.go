package i18n

// Command palette labels (ui/palette.go). Search aliases (detail) stay
// as written.

const (
	PalInicio         Key = "pal.inicio"
	PalAgenda         Key = "pal.agenda"
	PalCalendar       Key = "pal.calendar"
	PalDaily          Key = "pal.daily"
	PalProjHome       Key = "pal.proj:home"
	PalProjBacklog    Key = "pal.proj:backlog"
	PalProjPlan       Key = "pal.proj:plan"
	PalProjSprint     Key = "pal.proj:sprint"
	PalProjRoadmap    Key = "pal.proj:roadmap"
	PalProjIssues     Key = "pal.proj:issues"
	PalProjReports    Key = "pal.proj:reports"
	PalNewProject     Key = "pal.new:project"
	PalNewSprint      Key = "pal.new:sprint"
	PalNewMilestone   Key = "pal.new:milestone"
	PalNewEpic        Key = "pal.new:epic"
	PalNewIssue       Key = "pal.new:issue"
	PalTemplateNew    Key = "pal.template:new"
	PalTemplateInsert Key = "pal.template:insert"
	PalTaskPromote    Key = "pal.task:promote"
	PalTaskToggle     Key = "pal.task:toggle"
	PalTaskStatus     Key = "pal.task:status"
	PalCreate         Key = "pal.create"
	PalRename         Key = "pal.rename"
	PalDelete         Key = "pal.delete"
	PalEdit           Key = "pal.edit"
	PalEditOther      Key = "pal.edit-other"
	PalViewReader     Key = "pal.view-reader"
	PalViewSource     Key = "pal.view-source"
	PalViewPreview    Key = "pal.view-preview"
	PalViewBoard      Key = "pal.view-board"
	PalVsplit         Key = "pal.vsplit"
	PalHsplit         Key = "pal.hsplit"
	PalZoom           Key = "pal.zoom"
	PalFloat          Key = "pal.float"
	PalLayout         Key = "pal.layout"
	PalAccounts       Key = "pal.accounts"
	PalFilter         Key = "pal.filter"
	PalSearch         Key = "pal.search"
	PalRefresh        Key = "pal.refresh"
	PalPreview        Key = "pal.preview"
	PalHidden         Key = "pal.hidden"
	PalLegend         Key = "pal.legend"
	PalZen            Key = "pal.zen"
	PalRoot           Key = "pal.root"
	PalBooks          Key = "pal.books"
	PalSync           Key = "pal.sync"
	PalPrevbook       Key = "pal.prevbook"
	PalNextbook       Key = "pal.nextbook"
	PalSettings       Key = "pal.settings"
	PalHelp           Key = "pal.help"
	PalQuit           Key = "pal.quit"
	PalTagCmd         Key = "pal.tag.cmd"
	PalTagSet         Key = "pal.tag.set"
	PalTagBook        Key = "pal.tag.book"
	PalTagNote        Key = "pal.tag.note"
	PalNothing        Key = "pal.nothing"
)

func init() {
	def(map[Key][2]string{
		PalInicio:         {"Início", "Home"},
		PalAgenda:         {"Agenda", "Agenda"},
		PalCalendar:       {"Calendário", "Calendar"},
		PalDaily:          {"Nota de hoje", "Today's note"},
		PalProjHome:       {"Projeto", "Project"},
		PalProjBacklog:    {"Backlog", "Backlog"},
		PalProjPlan:       {"Planejar sprint", "Plan sprint"},
		PalProjSprint:     {"Sprint", "Sprint"},
		PalProjRoadmap:    {"Roadmap", "Roadmap"},
		PalProjIssues:     {"Issues", "Issues"},
		PalProjReports:    {"Relatórios", "Reports"},
		PalNewProject:     {"Novo projeto", "New project"},
		PalNewSprint:      {"Novo sprint", "New sprint"},
		PalNewMilestone:   {"Novo marco", "New milestone"},
		PalNewEpic:        {"Novo épico", "New epic"},
		PalNewIssue:       {"Nova issue", "New issue"},
		PalTemplateNew:    {"Nova nota a partir de modelo…", "New note from a template…"},
		PalTemplateInsert: {"Inserir modelo…", "Insert template…"},
		PalTaskPromote:    {"Transformar tarefa em nota", "Turn task into a note"},
		PalTaskToggle:     {"Marcar tarefa", "Toggle task"},
		PalTaskStatus:     {"Status da tarefa…", "Task status…"},
		PalCreate:         {"Nova nota ou pasta", "New note or folder"},
		PalRename:         {"Renomear / mover", "Rename / move"},
		PalDelete:         {"Apagar", "Delete"},
		PalEdit:           {"Editar (editor padrão)", "Edit (default editor)"},
		PalEditOther:      {"Editar com o outro editor (interno ↔ $EDITOR)", "Edit with the other editor (built-in ↔ $EDITOR)"},
		PalViewReader:     {"Visão: leitura", "View: reader"},
		PalViewSource:     {"Visão: fonte (editor vim interno)", "View: source (built-in vim editor)"},
		PalViewPreview:    {"Visão: fonte + prévia", "View: source + preview"},
		PalViewBoard:      {"Visão: quadro kanban", "View: kanban board"},
		PalVsplit:         {"Dividir na vertical", "Split vertically"},
		PalHsplit:         {"Dividir na horizontal", "Split horizontally"},
		PalZoom:           {"Zoom no painel (alternar)", "Zoom pane (toggle)"},
		PalFloat:          {"Explorar notas (explorador flutuante)", "Explore notes (floating explorer)"},
		PalLayout:         {"Restaurar o último layout dos painéis", "Restore the last pane layout"},
		PalAccounts:       {"Contas e servidores (entrar / sair)", "Accounts and servers (sign in / out)"},
		PalFilter:         {"Filtrar esta pasta", "Filter this folder"},
		PalSearch:         {"Buscar no conteúdo das notas", "Search note contents"},
		PalRefresh:        {"Atualizar", "Refresh"},
		PalPreview:        {"Alternar coluna de prévia", "Toggle preview column"},
		PalHidden:         {"Alternar arquivos ocultos", "Toggle hidden files"},
		PalLegend:         {"Alternar legenda de comandos", "Toggle command legend"},
		PalZen:            {"Modo zen (sem legenda / barra de status)", "Zen mode (no legend / status line)"},
		PalRoot:           {"Ir à raiz do livro", "Go to book root"},
		PalBooks:          {"Livros — trocar de livro (Início)", "Books — switch book (Home)"},
		PalSync:           {"Detalhes da sincronização", "Sync details"},
		PalPrevbook:       {"Livro anterior", "Previous book"},
		PalNextbook:       {"Próximo livro", "Next book"},
		PalSettings:       {"Ajustes", "Settings"},
		PalHelp:           {"Teclas (ajuda)", "Keys (help)"},
		PalQuit:           {"Sair", "Quit"},
		PalTagCmd:         {"cmd", "cmd"},
		PalTagSet:         {"conf", "set"},
		PalTagBook:        {"livro", "book"},
		PalTagNote:        {"nota", "note"},
		PalNothing:        {"nada corresponde", "nothing matches"},
	})
}
