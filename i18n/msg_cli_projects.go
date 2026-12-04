package i18n

// lumi project, milestone, epic, issue, roadmap and task.

const (
	CliProjOnTrack          Key = "cli.proj.on_track"
	CliProjAtRisk           Key = "cli.proj.at_risk"
	CliProjBehind           Key = "cli.proj.behind"
	CliProjPts              Key = "cli.proj.pts"
	CliProjDue              Key = "cli.proj.due"
	CliRoadmapTitle         Key = "cli.roadmap.title"
	CliProjMilestoneCreated Key = "cli.proj.milestone_created"
	CliProjEpicCreated      Key = "cli.proj.epic_created"
	CliProjIssueCreated     Key = "cli.proj.issue_created"
	CliTaskToggleUsage      Key = "cli.task.toggle_usage"
	CliTaskPromoteUsage     Key = "cli.task.promote_usage"
)

func init() {
	def(map[Key][2]string{
		CliProjOnTrack:          {"no prazo", "on track"},
		CliProjAtRisk:           {"em risco", "at risk"},
		CliProjBehind:           {"atrasado", "behind"},
		CliProjPts:              {"%s pts", "%s pts"},
		CliProjDue:              {"prazo %s", "due %s"},
		CliRoadmapTitle:         {"Roadmap — %s", "Roadmap — %s"},
		CliProjMilestoneCreated: {"marco criado", "milestone created"},
		CliProjEpicCreated:      {"épico criado", "epic created"},
		CliProjIssueCreated:     {"issue criada", "issue created"},
		CliTaskToggleUsage:      {"uso: lumi task toggle <livro>/<nota> (--match TEXTO | --line N) [--checked true|false] [--book B] [--json]", "usage: lumi task toggle <book>/<note> (--match TEXT | --line N) [--checked true|false] [--book B] [--json]"},
		CliTaskPromoteUsage:     {"uso: lumi task promote <livro>/<nota> (--line N | --match TEXTO) [--title T] [--folder F] [--template M] [--json]", "usage: lumi task promote <book>/<note> (--line N | --match TEXT) [--title T] [--folder F] [--template M] [--json]"},
	})
}

const (
	CliProjUnknownOpt      Key = "cli.proj.unknown_opt"
	CliProjBadDate         Key = "cli.proj.bad_date"
	CliProjNone            Key = "cli.proj.none"
	CliProjStatusUsage     Key = "cli.proj.status_usage"
	CliProjVelocityNumber  Key = "cli.proj.velocity_number"
	CliProjSprintNow       Key = "cli.proj.sprint_now"
	CliProjScopeAdded      Key = "cli.proj.scope_added"
	CliProjNoSprint        Key = "cli.proj.no_sprint"
	CliProjMilestones      Key = "cli.proj.milestones"
	CliProjEpics           Key = "cli.proj.epics"
	CliProjIssuesSummary   Key = "cli.proj.issues_summary"
	CliProjVelocity        Key = "cli.proj.velocity"
	CliProjOverdueCards    Key = "cli.proj.overdue_cards"
	CliProjRecent          Key = "cli.proj.recent"
	CliRoadmapUsage        Key = "cli.roadmap.usage"
	CliRoadmapNoDates      Key = "cli.roadmap.no_dates"
	CliRoadmapToday        Key = "cli.roadmap.today"
	CliMilestoneUsage      Key = "cli.milestone.usage"
	CliEpicUsage           Key = "cli.epic.usage"
	CliProjCardInLane      Key = "cli.proj.card_in_lane"
	CliIssueCreateUsage    Key = "cli.issue.create_usage"
	CliIssueEstNumber      Key = "cli.issue.est_number"
	CliIssueSetUsage       Key = "cli.issue.set_usage"
	CliIssueBadField       Key = "cli.issue.bad_field"
	CliIssueEstimateNumber Key = "cli.issue.estimate_number"
	CliIssueCardInV        Key = "cli.issue.card_in_v"
	CliIssueListUsage      Key = "cli.issue.list_usage"
	CliIssueOpenOrClosed   Key = "cli.issue.open_or_closed"
	CliIssueNone           Key = "cli.issue.none"
	CliTaskStatusUsage     Key = "cli.task.status_usage"
	CliTaskBadStatus       Key = "cli.task.bad_status"
	CliTaskBadModifier     Key = "cli.task.bad_modifier"
	CliTaskStatusIn        Key = "cli.task.status_in"
	CliTaskCheckedBool     Key = "cli.task.checked_bool"
	CliTaskToggledIn       Key = "cli.task.toggled_in"
	CliTaskNextOccurrence  Key = "cli.task.next_occurrence"
	CliTaskModifiers       Key = "cli.task.modifiers"
)

func init() {
	def(map[Key][2]string{
		CliProjUnknownOpt: {"opção desconhecida --%s (lumi project --help)", "unknown option --%s (lumi project --help)"},
		CliProjBadDate:    {"--%s: data inválida %q (hoje, amanhã, +3d, 25/12, 2026-12-25)", "--%s: invalid date %q (today, tomorrow, +3d, 25/12, 2026-12-25)"},
		CliProjNone: {`nenhum projeto em %s (lumi project create --path P --key KEY)
`, `no project in %s (lumi project create --path P --key KEY)
`},
		CliProjStatusUsage:    {"uso: lumi project status <livro>/<projeto> [--velocity N]", "usage: lumi project status <book>/<project> [--velocity N]"},
		CliProjVelocityNumber: {"--velocity é um número de sprints", "--velocity is a number of sprints"},
		CliProjSprintNow: {`Sprint atual: %s · %d de %d dias, %d restantes · %s/%s pts (ideal %s) · %s
`, `Current sprint: %s · day %d of %d, %d left · %s/%s pts (ideal %s) · %s
`},
		CliProjScopeAdded: {`  escopo adicionado depois do início: %s pts
`, `  scope added after the start: %s pts
`},
		CliProjNoSprint: {"Sem sprint ativo hoje", "No active sprint today"},
		CliProjMilestones: {`
Marcos`, `
Milestones`},
		CliProjEpics: {`
Épicos`, `
Epics`},
		CliProjIssuesSummary: {`
Issues: %d abertas, %d fechadas · backlog: %d cartões
`, `
Issues: %d open, %d closed · backlog: %d cards
`},
		CliProjVelocity: {`Velocidade: %s · média %s pts
`, `Velocity: %s · average %s pts
`},
		CliProjOverdueCards: {`Cartões atrasados: %d
`, `Overdue cards: %d
`},
		CliProjRecent: {`
Recentes`, `
Recent`},
		CliRoadmapUsage:   {"uso: lumi roadmap <livro>/<projeto> [--width N]", "usage: lumi roadmap <book>/<project> [--width N]"},
		CliRoadmapNoDates: {"sem datas: dê start/end aos sprints, due aos marcos, start/target aos épicos", "no dates: give sprints start/end, milestones due, epics start/target"},
		CliRoadmapToday: {`%-*s  hoje %s ┊ · %s → %s
`, `%-*s  today %s ┊ · %s → %s
`},
		CliMilestoneUsage: {"uso: lumi milestone create <livro>/<projeto> <nome> [--due D]", "usage: lumi milestone create <book>/<project> <name> [--due D]"},
		CliEpicUsage:      {"uso: lumi epic create <livro>/<projeto> <nome> [--milestone M]", "usage: lumi epic create <book>/<project> <name> [--milestone M]"},
		CliProjCardInLane: {`cartão em %s › %v
`, `card in %s › %v
`},
		CliIssueCreateUsage:    {"uso: lumi issue create <livro>/<projeto> <título> [--est N] [--sprint S]", "usage: lumi issue create <book>/<project> <title> [--est N] [--sprint S]"},
		CliIssueEstNumber:      {"--est é um número (pontos)", "--est is a number (points)"},
		CliIssueSetUsage:       {"uso: lumi issue set <livro>/<issue> <campo> <valor|nenhum>", "usage: lumi issue set <book>/<issue> <field> <value|nenhum>"},
		CliIssueBadField:       {"campo %q (título, status, responsável, estimativa, prazo, início, alvo, prioridade, rótulos, tags, épico, marco, sprint)", "field %q (título, status, responsável, estimativa, prazo, início, alvo, prioridade, rótulos, tags, épico, marco, sprint)"},
		CliIssueEstimateNumber: {"estimativa é um número", "the estimate is a number"},
		CliIssueCardInV: {`cartão em %v
`, `card in %v
`},
		CliIssueListUsage:    {"uso: lumi issue list <livro>/<projeto> [--open | --closed] [--sprint S]", "usage: lumi issue list <book>/<project> [--open | --closed] [--sprint S]"},
		CliIssueOpenOrClosed: {"--open ou --closed, não os dois", "--open or --closed, not both"},
		CliIssueNone:         {"nenhuma issue", "no issues"},
		CliTaskStatusUsage:   {"uso: lumi task status <livro>/<nota> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]", "usage: lumi task status <book>/<note> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]"},
		CliTaskBadStatus:     {"status %q: um símbolo, um nome (%s) ou próximo", "status %q: a symbol, a name (%s) or próximo"},
		CliTaskBadModifier:   {"--modifier é !, ?, * ou nenhum", "--modifier is !, ?, * or nenhum"},
		CliTaskStatusIn: {`[%s]%s em %s/%s
`, `[%s]%s in %s/%s
`},
		CliTaskCheckedBool: {"--checked é true ou false", "--checked is true or false"},
		CliTaskToggledIn: {`%s em %s/%s
`, `%s in %s/%s
`},
		CliTaskNextOccurrence: {"próxima ocorrência criada acima", "next occurrence created above"},
		CliTaskModifiers: {`modificadores ([x!], [/?]…): %s
`, `modifiers ([x!], [/?]…): %s
`},
	})
}

const (
	CliIssueColTitle    Key = "cli.issue.col_title"
	CliIssueColAssignee Key = "cli.issue.col_assignee"
	CliIssueColEpic     Key = "cli.issue.col_epic"
	CliIssueColDue      Key = "cli.issue.col_due"
)

func init() {
	def(map[Key][2]string{
		CliIssueColTitle:    {"TÍTULO", "TITLE"},
		CliIssueColAssignee: {"RESP.", "ASSIGNEE"},
		CliIssueColEpic:     {"ÉPICO", "EPIC"},
		CliIssueColDue:      {"PRAZO", "DUE"},
	})
}
