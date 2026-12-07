package i18n

// The projects v2 screen (ui/p2_*.go, docs/SPEC-PROJECTS-V2.md §6).

const (
	P2Unavailable    Key = "p2.unavailable"
	P2CancelConfirm  Key = "p2.cancel_confirm"
	P2GroupedBy      Key = "p2.grouped_by"
	P2GroupStatus    Key = "p2.group_status"
	P2GroupFlat      Key = "p2.group_flat"
	P2GroupProject   Key = "p2.group_project"
	P2GroupType      Key = "p2.group_type"
	P2GroupCycle     Key = "p2.group_cycle"
	P2IssuesDisplay  Key = "p2.issues_display"
	P2DisplayList    Key = "p2.display_list"
	P2DisplayBoard   Key = "p2.display_board"
	P2DisplayTree    Key = "p2.display_tree"
	P2LensIs         Key = "p2.lens_is"
	P2TypeTitle      Key = "p2.type_title"
	P2NoCanceled     Key = "p2.no_canceled"
	P2NeedProject    Key = "p2.need_project"
	P2NoOverview     Key = "p2.no_overview"
	P2Others         Key = "p2.others"
	P2NoProject      Key = "p2.no_project"
	P2NoCycle        Key = "p2.no_cycle"
	P2TabIssues      Key = "p2.tab_issues"
	P2TabRoadmap     Key = "p2.tab_roadmap"
	P2Loading        Key = "p2.loading"
	P2Empty          Key = "p2.empty"
	P2Count          Key = "p2.count"
	P2Overview       Key = "p2.overview"
	P2RoadEmpty      Key = "p2.road_empty"
	P2RoadToday      Key = "p2.road_today"
	P2DrawerOpen     Key = "p2.drawer_open"
	P2DrawerDone     Key = "p2.drawer_done"
	P2DrawerCanceled Key = "p2.drawer_canceled"
	P2DrawerEst      Key = "p2.drawer_est"
	P2Visual         Key = "p2.visual"
	P2LgDisplay      Key = "p2.lg_display"
	P2LgLens         Key = "p2.lg_lens"
	P2LgFold         Key = "p2.lg_fold"
	P2LgReports      Key = "p2.lg_reports"
	P2LgColumn       Key = "p2.lg_column"
	P2LgRank         Key = "p2.lg_rank"
	P2LgStatusStep   Key = "p2.lg_status_step"
	P2LgHands        Key = "p2.lg_hands"
	P2LgCapture      Key = "p2.lg_capture"
	PromptP2Filter   Key = "p2.prompt_filter"
	PromptP2Add      Key = "p2.prompt_add"
	PromptP2AddChild Key = "p2.prompt_add_child"
	PromptP2Edit     Key = "p2.prompt_edit"
	PromptP2Set      Key = "p2.prompt_set"
)

func init() {
	def(map[Key][2]string{
		P2Unavailable:    {"projetos v2 indisponível neste modo", "projects v2 is not available in this mode"},
		P2GroupedBy:      {"agrupado por %s", "grouped by %s"},
		P2GroupStatus:    {"status", "status"},
		P2GroupFlat:      {"sem grupos", "no groups"},
		P2GroupProject:   {"projeto", "project"},
		P2GroupType:      {"tipo", "type"},
		P2GroupCycle:     {"ciclo", "cycle"},
		P2IssuesDisplay:  {"Issues · %s", "Issues · %s"},
		P2DisplayList:    {"Lista", "List"},
		P2DisplayBoard:   {"Quadro", "Board"},
		P2DisplayTree:    {"Árvore", "Tree"},
		P2LensIs:         {"lente: %s", "lens: %s"},
		P2TypeTitle:      {"tipo de %s", "type of %s"},
		P2NoCanceled:     {"este livro não tem um status cancelado", "this book has no canceled status"},
		P2NeedProject:    {"na visão geral informe +Projeto na linha", "in the overview add +Project to the line"},
		P2NoOverview:     {"este livro não tem visão geral (projects.overview)", "this book has no overview (projects.overview)"},
		P2Others:         {"Outros", "Others"},
		P2NoProject:      {"sem projeto", "no project"},
		P2NoCycle:        {"sem ciclo", "no cycle"},
		P2TabIssues:      {"Issues", "Issues"},
		P2TabRoadmap:     {"Roadmap", "Roadmap"},
		P2Loading:        {"carregando…", "loading…"},
		P2Empty:          {"nenhuma issue (a captura uma nova)", "no issues (a captures one)"},
		P2Overview:       {"visão geral", "overview"},
		P2RoadEmpty:      {"nada com datas ainda", "nothing with dates yet"},
		P2RoadToday:      {"hoje %s", "today %s"},
		P2DrawerOpen:     {"abertas", "open"},
		P2DrawerDone:     {"feitas", "done"},
		P2DrawerCanceled: {"canceladas", "canceled"},
		P2DrawerEst:      {"estimativa", "estimate"},
		P2Visual:         {"VISUAL", "VISUAL"},
		P2LgDisplay:      {"exibição", "display"},
		P2LgLens:         {"lentes", "lenses"},
		P2LgFold:         {"dobrar", "fold"},
		P2LgReports:      {"relatórios", "reports"},
		P2LgColumn:       {"coluna", "column"},
		P2LgRank:         {"ordem", "rank"},
		P2LgStatusStep:   {"status ←→", "status ←→"},
		P2LgHands:        {"tipo projetos pai ciclo release", "type projects parent cycle release"},
		P2LgCapture:      {"capturar", "capture"},
		PromptP2Filter:   {"filtro", "filter"},
		PromptP2Add:      {"nova issue", "new issue"},
		PromptP2AddChild: {"nova sub-issue", "new sub-issue"},
		PromptP2Edit:     {"título", "title"},
		PromptP2Set:      {"%s", "%s"},
	})
	defN(map[Key][2][2]string{
		P2CancelConfirm: {{"cancelar %d issue? y / n", "cancelar %d issues? y / n"}, {"cancel %d issue? y / n", "cancel %d issues? y / n"}},
		P2Count:         {{"%d aberta", "%d abertas"}, {"%d open", "%d open"}},
	})
}
