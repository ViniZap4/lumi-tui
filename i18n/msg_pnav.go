package i18n

// Moving around a v2 project (docs/SPEC-NAVEGACAO-PROJETOS.md §1–§5, §11):
// the six views, the view picker, the "em breve" bodies, the edge and
// refusal notices.

const (
	PnavViewBoard    Key = "pnav.view_board"
	PnavViewList     Key = "pnav.view_list"
	PnavViewTree     Key = "pnav.view_tree"
	PnavViewCycle    Key = "pnav.view_cycle"
	PnavViewRoadmap  Key = "pnav.view_roadmap"
	PnavViewReports  Key = "pnav.view_reports"
	PnavViewOverview Key = "pnav.view_overview"
	PnavPickerTitle  Key = "pnav.picker_title"
	PnavSoon         Key = "pnav.soon"
	PnavRNotice      Key = "pnav.r_notice"
	PnavVNotice      Key = "pnav.v_notice"
	PnavFirstColumn  Key = "pnav.first_column"
	PnavLastColumn   Key = "pnav.last_column"
	PnavTopLevel     Key = "pnav.top_level"
	PnavNoIssueHere  Key = "pnav.no_issue_here"
	PnavPanelRefuse  Key = "pnav.panel_refuse"
	PnavNoWindow     Key = "pnav.no_window"
	PnavNew          Key = "pnav.new"
	PnavFilterHint   Key = "pnav.filter_hint"
	PnavFilterNoRep  Key = "pnav.filter_no_reports"
	PnavLensChip     Key = "pnav.lens_chip"
	PnavGroupChip    Key = "pnav.group_chip"
	PnavLgViews      Key = "pnav.lg_views"
	PnavLgNew        Key = "pnav.lg_new"
	PnavLgFolds      Key = "pnav.lg_folds"
	PnavLgCycle      Key = "pnav.lg_cycle"
	PnavPickerFoot   Key = "pnav.picker_foot"
	PnavPickerQuery  Key = "pnav.picker_query"
	PnavHits         Key = "pnav.hits"
)

func init() {
	def(map[Key][2]string{
		PnavViewBoard:    {"Quadro", "Board"},
		PnavViewList:     {"Lista", "List"},
		PnavViewTree:     {"Árvore", "Tree"},
		PnavViewCycle:    {"Ciclo", "Cycle"},
		PnavViewRoadmap:  {"Roadmap", "Roadmap"},
		PnavViewReports:  {"Relatórios", "Reports"},
		PnavViewOverview: {"Visão geral", "Overview"},
		PnavPickerTitle:  {"visões · digite o número", "views · type the number"},
		PnavSoon:         {"%s chega em breve", "%s is coming soon"},
		PnavRNotice:      {"R agora é 6 · Relatórios", "R is now 6 · Reports"},
		PnavVNotice:      {"v agora abre as visões; 1–6 vão direto", "v now opens the views; 1–6 go straight there"},
		PnavFirstColumn:  {"primeira coluna", "first column"},
		PnavLastColumn:   {"última coluna", "last column"},
		PnavTopLevel:     {"primeiro nível", "top level"},
		PnavNoIssueHere:  {"sem issue aqui", "no issue here"},
		PnavPanelRefuse:  {"%s não age no painel", "%s does nothing in the panel"},
		PnavNoWindow:     {"sem janela ao lado", "no window beside it"},
		PnavNew:          {"+ Nova", "+ New"},
		PnavFilterHint:   {"/ filtrar", "/ filter"},
		PnavFilterNoRep:  {"filtro não se aplica aos relatórios", "the filter does not apply to reports"},
		PnavLensChip:     {"lente %s ×", "lens %s ×"},
		PnavGroupChip:    {"agrupar: %s", "group: %s"},
		PnavLgViews:      {"visões", "views"},
		PnavLgNew:        {"nova", "new"},
		PnavLgFolds:      {"dobrar", "fold"},
		PnavLgCycle:      {"ir ao ciclo", "go to cycle"},
		PnavPickerFoot:   {"1–6 escolhe · j k · ⏎ · Esc fecha", "1–6 picks · j k · ⏎ · Esc closes"},
		PnavPickerQuery:  {"/ %s", "/ %s"},
	})
	defN(map[Key][2][2]string{
		PnavHits: {{"%d issue", "%d issues"}, {"%d issue", "%d issues"}},
	})
}
