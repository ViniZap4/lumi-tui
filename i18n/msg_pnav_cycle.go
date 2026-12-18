package i18n

// Ciclo and Relatórios (docs/SPEC-NAVEGACAO-PROJETOS.md §6, wave N3): the
// sprint ruler, the two columns, the cycle picker, the carry prompt, the
// cycle notices and the report charts.

const (
	PnavCycFirst         Key = "pnav.cyc_first"
	PnavCycLast          Key = "pnav.cyc_last"
	PnavCycNone          Key = "pnav.cyc_none"
	PnavCycMissing       Key = "pnav.cyc_missing"
	PnavCycEmpty         Key = "pnav.cyc_empty"
	PnavCycAll           Key = "pnav.cyc_all"
	PnavCycBacklog       Key = "pnav.cyc_backlog"
	PnavCycPlanned       Key = "pnav.cyc_planned"
	PnavCycActive        Key = "pnav.cyc_active"
	PnavCycClosed        Key = "pnav.cyc_closed"
	PnavCycInCycle       Key = "pnav.cyc_in_cycle"
	PnavCycInBacklog     Key = "pnav.cyc_in_backlog"
	PnavCycIsClosed      Key = "pnav.cyc_is_closed"
	PnavCycIsActive      Key = "pnav.cyc_is_active"
	PnavCycStillActive   Key = "pnav.cyc_still_active"
	PnavCycStarted       Key = "pnav.cyc_started"
	PnavCycCreated       Key = "pnav.cyc_created"
	PnavCycPlannedIn     Key = "pnav.cyc_planned_in"
	PnavCycReturned      Key = "pnav.cyc_returned"
	PnavCycCloseTitle    Key = "pnav.cyc_close_title"
	PnavCycCarryNext     Key = "pnav.cyc_carry_next"
	PnavCycCarryNoNext   Key = "pnav.cyc_carry_no_next"
	PnavCycCarryBacklog  Key = "pnav.cyc_carry_backlog"
	PnavCycClosedDone    Key = "pnav.cyc_closed_done"
	PnavCycDelivered     Key = "pnav.cyc_delivered"
	PnavCycPlannedPts    Key = "pnav.cyc_planned_pts"
	PnavCycLoad          Key = "pnav.cyc_load"
	PnavCycCarriedOut    Key = "pnav.cyc_carried_out"
	PnavCycPickerTitle   Key = "pnav.cyc_picker_title"
	PnavCycPickerFoot    Key = "pnav.cyc_picker_foot"
	PnavCycPickerPlanned Key = "pnav.cyc_picker_planned"
	PnavCycPickerClosed  Key = "pnav.cyc_picker_closed"
	PnavCycQuarter       Key = "pnav.cyc_quarter"
	PnavCycNoDate        Key = "pnav.cyc_no_date"
	PnavCycPromptNew     Key = "pnav.cyc_prompt_new"
	PnavCycNoCycle       Key = "pnav.cyc_no_cycle"
	PnavLgCycStep        Key = "pnav.lg_cyc_step"
	PnavLgCycPlan        Key = "pnav.lg_cyc_plan"
	PnavLgCycles         Key = "pnav.lg_cycles"
	PnavLgChart          Key = "pnav.lg_chart"
	PnavLgTable          Key = "pnav.lg_table"
	PnavLgNewCycle       Key = "pnav.lg_new_cycle"

	PnavRepBurndown   Key = "pnav.rep_burndown"
	PnavRepVelocity   Key = "pnav.rep_velocity"
	PnavRepFlow       Key = "pnav.rep_flow"
	PnavRepCounts     Key = "pnav.rep_counts"
	PnavRepNoData     Key = "pnav.rep_no_data"
	PnavRepNoDates    Key = "pnav.rep_no_dates"
	PnavRepAverage    Key = "pnav.rep_average"
	PnavRepRemaining  Key = "pnav.rep_remaining"
	PnavRepIdeal      Key = "pnav.rep_ideal"
	PnavRepDate       Key = "pnav.rep_date"
	PnavRepDone       Key = "pnav.rep_done"
	PnavRepPlanned    Key = "pnav.rep_planned"
	PnavRepClosedWeek Key = "pnav.rep_closed_week"
	PnavRepTotal      Key = "pnav.rep_total"
	PnavRepOpen       Key = "pnav.rep_open"
	PnavRepBacklog    Key = "pnav.rep_backlog"
	PnavRepActive     Key = "pnav.rep_active"
	PnavRepFlowNote   Key = "pnav.rep_flow_note"
	PnavRepWeek       Key = "pnav.rep_week"
	PnavRepNobody     Key = "pnav.rep_nobody"
	PnavRepByPerson   Key = "pnav.rep_by_person"
)

func init() {
	def(map[Key][2]string{
		PnavCycFirst:         {"primeiro ciclo", "first cycle"},
		PnavCycLast:          {"último ciclo", "last cycle"},
		PnavCycNone:          {"nenhum ciclo neste livro", "no cycles in this book"},
		PnavCycMissing:       {"ciclo %d não existe (%s)", "cycle %d does not exist (%s)"},
		PnavCycEmpty:         {"Novo ciclo (C)", "New cycle (C)"},
		PnavCycAll:           {"todos os ciclos (%d)", "all cycles (%d)"},
		PnavCycBacklog:       {"Backlog", "Backlog"},
		PnavCycPlanned:       {"planejado", "planned"},
		PnavCycActive:        {"ativo", "active"},
		PnavCycClosed:        {"encerrado", "closed"},
		PnavCycInCycle:       {"já está no ciclo", "already in the cycle"},
		PnavCycInBacklog:     {"já está no backlog", "already in the backlog"},
		PnavCycIsClosed:      {"ciclo encerrado", "cycle closed"},
		PnavCycIsActive:      {"já está ativo", "already active"},
		PnavCycStillActive:   {"%s continua ativo", "%s is still active"},
		PnavCycStarted:       {"%s ativo", "%s active"},
		PnavCycCreated:       {"ciclo criado: %s", "cycle created: %s"},
		PnavCycPlannedIn:     {"planejado em %s", "planned into %s"},
		PnavCycReturned:      {"devolvido ao backlog", "returned to the backlog"},
		PnavCycCloseTitle:    {"encerrar %s", "close %s"},
		PnavCycCarryNoNext:   {"crie o próximo ciclo (C)", "create the next cycle (C)"},
		PnavCycDelivered:     {"%s/%s pts entregues", "%s/%s pts delivered"},
		PnavCycPlannedPts:    {"planejado: %s pts", "planned: %s pts"},
		PnavCycLoad:          {"carga %d%%", "load %d%%"},
		PnavCycPickerTitle:   {"ciclos", "cycles"},
		PnavCycPickerFoot:    {"j k · h l dobra · ⏎ · / busca · Esc fecha", "j k · h l fold · ⏎ · / search · Esc closes"},
		PnavCycPickerPlanned: {"planejados · %d", "planned · %d"},
		PnavCycPickerClosed:  {"encerrados · %d", "closed · %d"},
		PnavCycPromptNew:     {"novo ciclo (nome início fim): ", "new cycle (name start end): "},
		PnavCycNoCycle:       {"nenhum ciclo à vista", "no cycle in view"},
		PnavLgCycStep:        {"ciclo", "cycle"},
		PnavLgCycPlan:        {"planejar", "plan"},
		PnavLgCycles:         {"ciclos", "cycles"},
		PnavLgChart:          {"gráfico", "chart"},
		PnavLgTable:          {"tabela", "table"},
		PnavLgNewCycle:       {"novo ciclo", "new cycle"},

		PnavRepBurndown:   {"Burndown", "Burndown"},
		PnavRepVelocity:   {"Velocidade", "Velocity"},
		PnavRepFlow:       {"Fluxo", "Flow"},
		PnavRepCounts:     {"Contagens", "Counts"},
		PnavRepNoData:     {"sem dados ainda", "no data yet"},
		PnavRepNoDates:    {"%s não tem datas: sem burndown", "%s has no dates: no burndown"},
		PnavRepAverage:    {"média dos últimos %d: %s pts", "average of the last %d: %s pts"},
		PnavRepRemaining:  {"restante", "remaining"},
		PnavRepIdeal:      {"ideal", "ideal"},
		PnavRepDate:       {"data", "date"},
		PnavRepDone:       {"entregue", "done"},
		PnavRepPlanned:    {"planejado", "planned"},
		PnavRepClosedWeek: {"concluídas", "closed"},
		PnavRepTotal:      {"total", "total"},
		PnavRepOpen:       {"abertas", "open"},
		PnavRepBacklog:    {"backlog", "backlog"},
		PnavRepActive:     {"em andamento", "in progress"},
		PnavRepFlowNote:   {"concluídas por semana · %d de %d", "closed per week · %d of %d"},
		PnavRepWeek:       {"semana de %s", "week of %s"},
		PnavRepNobody:     {"sem responsável", "unassigned"},
		PnavRepByPerson:   {"por pessoa", "by person"},
	})
	defN(map[Key][2][2]string{
		PnavCycCarryNext:    {{"Levar %d aberta para %s", "Levar %d abertas para %s"}, {"Carry %d open to %s", "Carry %d open to %s"}},
		PnavCycCarryBacklog: {{"Devolver %d ao backlog", "Devolver %d ao backlog"}, {"Return %d to the backlog", "Return %d to the backlog"}},
		PnavCycClosedDone:   {{"%s encerrado · %d levada", "%s encerrado · %d levadas"}, {"%s closed · %d carried", "%s closed · %d carried"}},
		PnavCycCarriedOut:   {{"%d levada", "%d levadas"}, {"%d carried out", "%d carried out"}},
		PnavCycQuarter:      {{"%s T%s · %d ciclo", "%s T%s · %d ciclos"}, {"%s Q%s · %d cycle", "%s Q%s · %d cycles"}},
		PnavCycNoDate:       {{"sem data · %d ciclo", "sem data · %d ciclos"}, {"no date · %d cycle", "no date · %d cycles"}},
	})
}
