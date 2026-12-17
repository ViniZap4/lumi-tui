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
	P2GroupParent    Key = "p2.group_parent"
	P2NoParent       Key = "p2.no_parent"
	P2GroupTitle     Key = "p2.group_title"
	P2GroupListOnly  Key = "p2.group_list_only"
	P2FilterSaved    Key = "p2.filter_saved"
	P2FilterCleared  Key = "p2.filter_cleared"
	P2LensIs         Key = "p2.lens_is"
	P2TypeTitle      Key = "p2.type_title"
	P2NoCanceled     Key = "p2.no_canceled"
	P2NeedProject    Key = "p2.need_project"
	P2NoOverview     Key = "p2.no_overview"
	P2Others         Key = "p2.others"
	P2NoProject      Key = "p2.no_project"
	P2NoCycle        Key = "p2.no_cycle"
	P2Loading        Key = "p2.loading"
	P2Empty          Key = "p2.empty"
	P2Count          Key = "p2.count"
	P2Overview       Key = "p2.overview"
	P2RoadEmpty      Key = "p2.road_empty"
	P2RoadToday      Key = "p2.road_today"
	P2Visual         Key = "p2.visual"
	P2LgLens         Key = "p2.lg_lens"
	P2LgFold         Key = "p2.lg_fold"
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
		P2GroupStatus:    {"categoria", "category"},
		P2GroupFlat:      {"nenhum", "none"},
		P2GroupProject:   {"projeto", "project"},
		P2GroupType:      {"tipo", "type"},
		P2GroupCycle:     {"ciclo", "cycle"},
		P2GroupParent:    {"pai", "parent"},
		P2NoParent:       {"sem pai", "no parent"},
		P2GroupTitle:     {"agrupar", "group by"},
		P2GroupListOnly:  {"agrupar: só na Lista", "grouping: List only"},
		P2FilterSaved:    {"filtro salvo como padrão do projeto", "filter saved as the project default"},
		P2FilterCleared:  {"filtro padrão do projeto removido", "project default filter removed"},
		P2LensIs:         {"lente: %s", "lens: %s"},
		P2TypeTitle:      {"tipo de %s", "type of %s"},
		P2NoCanceled:     {"este livro não tem um status cancelado", "this book has no canceled status"},
		P2NeedProject:    {"na visão geral informe +Projeto na linha", "in the overview add +Project to the line"},
		P2NoOverview:     {"este livro não tem visão geral (projects.overview)", "this book has no overview (projects.overview)"},
		P2Others:         {"Outros", "Others"},
		P2NoProject:      {"sem projeto", "no project"},
		P2NoCycle:        {"sem ciclo", "no cycle"},
		P2Loading:        {"carregando…", "loading…"},
		P2Empty:          {"nenhuma issue (a captura uma nova)", "no issues (a captures one)"},
		P2Overview:       {"visão geral", "overview"},
		P2RoadEmpty:      {"nada com datas ainda", "nothing with dates yet"},
		P2RoadToday:      {"hoje %s", "today %s"},
		P2Visual:         {"VISUAL", "VISUAL"},
		P2LgLens:         {"lentes", "lenses"},
		P2LgFold:         {"dobrar", "fold"},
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
