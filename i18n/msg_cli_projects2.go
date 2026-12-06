package i18n

// lumi issue / project / roadmap / cycle / release on a projects.model 2
// book (docs/SPEC-PROJECTS-V2.md §8).

const (
	CliP2IssueCreateUsage Key = "cli.p2.issue_create_usage"
	CliP2IssueSetUsage    Key = "cli.p2.issue_set_usage"
	CliP2IssueMoveUsage   Key = "cli.p2.issue_move_usage"
	CliP2RemapUsage       Key = "cli.p2.remap_usage"
	CliP2BadField         Key = "cli.p2.bad_field"
	CliP2BadFieldValue    Key = "cli.p2.bad_field_value"
	CliP2IssueCreated     Key = "cli.p2.issue_created"
	CliP2CaptureWarn      Key = "cli.p2.capture_warn"
	CliP2NoIssues         Key = "cli.p2.no_issues"
	CliP2ListTotal        Key = "cli.p2.list_total"
	CliP2ListGhost        Key = "cli.p2.list_ghost"
	CliP2NoProjects       Key = "cli.p2.no_projects"
	CliP2ProjectCreated   Key = "cli.p2.project_created"
	CliP2ProjectCreateUse Key = "cli.p2.project_create_usage"
	CliP2StatusIssues     Key = "cli.p2.status_issues"
	CliP2StatusTypes      Key = "cli.p2.status_types"
	CliP2StatusCycle      Key = "cli.p2.status_cycle"
	CliP2StatusRelease    Key = "cli.p2.status_release"
	CliP2StatusVelocity   Key = "cli.p2.status_velocity"
	CliP2StatusRerank     Key = "cli.p2.status_rerank"
	CliP2Overview         Key = "cli.p2.overview"
	CliP2RoadmapTitle     Key = "cli.p2.roadmap_title"
	CliP2RoadmapReleases  Key = "cli.p2.roadmap_releases"
	CliP2RoadmapCycles    Key = "cli.p2.roadmap_cycles"
	CliP2RoadmapIssues    Key = "cli.p2.roadmap_issues"
	CliP2RoadmapEmpty     Key = "cli.p2.roadmap_empty"
	CliP2Maintenance      Key = "cli.p2.maintenance"
	CliP2NeedsModel2      Key = "cli.p2.needs_model2"
	CliP2MigrateUsage     Key = "cli.p2.migrate_usage"
	CliP2MigrateBadMap    Key = "cli.p2.migrate_bad_map"
	CliP2MigrateDry       Key = "cli.p2.migrate_dry"
	CliP2MigrateNeeds     Key = "cli.p2.migrate_needs"
	CliP2MigrateConflict  Key = "cli.p2.migrate_conflict"
	CliP2MigrateDone      Key = "cli.p2.migrate_done"
	CliP2MigrateFinished  Key = "cli.p2.migrate_finished"
	CliP2MigrateNoProject Key = "cli.p2.migrate_no_project"
	CliP2MigrateBoundAll  Key = "cli.p2.migrate_bound_all"
	CliP2MigrateWindow    Key = "cli.p2.migrate_window"
	CliP2RevertDone       Key = "cli.p2.revert_done"
	CliP2RevertNothing    Key = "cli.p2.revert_nothing"
	CliP2RevertStale      Key = "cli.p2.revert_stale"
	CliP2RevertBound      Key = "cli.p2.revert_bound"
	CliP2MigrateBadPrefix Key = "cli.p2.migrate_bad_prefix"
	CliP2CycleUsage       Key = "cli.p2.cycle_usage"
	CliP2CyclePlanned     Key = "cli.p2.cycle_planned"
	CliP2Created          Key = "cli.p2.created"
	CliP2Set              Key = "cli.p2.set"
	CliP2Moved            Key = "cli.p2.moved"
)

func init() {
	def(map[Key][2]string{
		CliP2IssueCreateUsage: {"uso: lumi issue create <livro>[/<projeto>] <linha de captura> [--project P …] [--type T] [--parent K] [--status S] [--before K | --after K]\n  captura: !tipo @pessoa p1 #rótulo +Projeto >CHAVE ~5 título…",
			"usage: lumi issue create <book>[/<project>] <capture line> [--project P …] [--type T] [--parent K] [--status S] [--before K | --after K]\n  capture: !type @person p1 #label +Project >KEY ~5 title…"},
		CliP2IssueSetUsage: {"uso: lumi issue set <livro>/<chave> <campo> <valor|+v|-v|nenhum>\n  campos: título, tipo, status, prioridade, estimativa, responsável, início, prazo, rótulos, ciclo, release, pai, projetos, chave",
			"usage: lumi issue set <book>/<key> <field> <value|+v|-v|none>\n  fields: title, type, status, priority, est, assignee, start, due, labels, cycle, release, parent, projects, key"},
		CliP2IssueMoveUsage: {"uso: lumi issue move <livro>/<chave> [<status>] [--before K | --after K]", "usage: lumi issue move <book>/<key> [<status>] [--before K | --after K]"},
		CliP2RemapUsage:     {"uso: lumi issue remap <livro> status|type <de> <para>", "usage: lumi issue remap <book> status|type <from> <to>"},
		CliP2BadField:       {"campo desconhecido %q (lumi issue set --help)", "unknown field %q (lumi issue set --help)"},
		CliP2BadFieldValue:  {"valor inválido para %s: %q", "invalid value for %s: %q"},
		CliP2IssueCreated:   {"issue criada", "issue created"},
		CliP2CaptureWarn:    {"aviso na linha de captura: %s\n", "capture line warning: %s\n"},
		CliP2NoIssues:       {"nenhuma issue encontrada em %s\n", "no issues found in %s\n"},
		CliP2ListTotal:      {"%d de %d issues\n", "%d of %d issues\n"},
		CliP2ListGhost:      {"(entre parênteses: ancestrais fora do filtro)\n", "(in parentheses: ancestors outside the filter)\n"},
		CliP2NoProjects:     {"nenhum projeto em %s (lumi project create %s <título>)\n", "no project in %s (lumi project create %s <title>)\n"},
		CliP2ProjectCreated: {"projeto criado", "project created"},
		CliP2ProjectCreateUse: {"uso: lumi project create <livro> <título> [--owner O] [--color C] [--start D] [--target D]",
			"usage: lumi project create <book> <title> [--owner O] [--color C] [--start D] [--target D]"},
		CliP2StatusIssues:    {"  issues: %v no total, %v abertas, %v no backlog, %v ativas, %v concluídas\n", "  issues: %v total, %v open, %v backlog, %v active, %v done\n"},
		CliP2StatusTypes:     {"  tipos: %s\n", "  types: %s\n"},
		CliP2StatusCycle:     {"  ciclo: %s (%s a %s) %v/%v issues, %v/%v pts, %v%%, %s\n", "  cycle: %s (%s to %s) %v/%v issues, %v/%v pts, %v%%, %s\n"},
		CliP2StatusRelease:   {"  release: %s vence %s, %v/%v issues, %v%%\n", "  release: %s due %s, %v/%v issues, %v%%\n"},
		CliP2StatusVelocity:  {"  velocidade: média %v pts em %d ciclos fechados\n", "  velocity: average %v pts over %d closed cycles\n"},
		CliP2StatusRerank:    {"  ordem longa demais: rode lumi issue rerank %s\n", "  order drifting: run lumi issue rerank %s\n"},
		CliP2Overview:        {"Visão geral", "Overview"},
		CliP2RoadmapTitle:    {"Roadmap de %s (%s a %s, hoje %s)\n", "Roadmap of %s (%s to %s, today %s)\n"},
		CliP2RoadmapReleases: {"Releases\n", "Releases\n"},
		CliP2RoadmapCycles:   {"Ciclos\n", "Cycles\n"},
		CliP2RoadmapIssues:   {"Issues com datas\n", "Dated issues\n"},
		CliP2RoadmapEmpty:    {"nada com datas ainda: dê início, prazo, ciclo ou release às issues\n", "nothing dated yet: give issues a start, due, cycle or release\n"},
		CliP2Maintenance:     {"%s: %d reescritas em %d pedidos\n", "%s: %d rewritten in %d requests\n"},
		CliP2NeedsModel2:     {"este livro está no modelo de projetos 1; use lumi project migrate %s --dry-run para ver a conversão", "this book is on projects model 1; use lumi project migrate %s --dry-run to preview the conversion"},
		CliP2MigrateUsage: {"uso: lumi project migrate <livro> [--project P] [--map \"Bloqueado=doing\" …] [--prefix KEY] [--no-promote-cards] [--finish] [--dry-run]\n       lumi project migrate <livro> --revert",
			"usage: lumi project migrate <book> [--project P] [--map \"Blocked=doing\" …] [--prefix KEY] [--no-promote-cards] [--finish] [--dry-run]\n       lumi project migrate <book> --revert"},
		CliP2MigrateBadMap:    {"--map espera \"estado v1=id\", recebi %q", "--map expects \"v1 status=id\", got %q"},
		CliP2MigrateDry:       {"migração (simulação, nada foi escrito)", "migration (dry run, nothing written)"},
		CliP2MigrateNeeds:     {"  precisa de mapeamento: %s = %q (use --map)\n", "  needs a mapping: %s = %q (use --map)\n"},
		CliP2MigrateBadPrefix: {"--prefix: %q não serve (letras e números, até 10, começando por letra)", "--prefix: %q is not valid (letters and digits, up to 10, starting with a letter)"},
		CliP2MigrateConflict:  {"  conflito: %s\n", "  conflict: %s\n"},
		CliP2MigrateDone:      {"%s: %d notas editadas, %d criadas, %d cartões promovidos\n", "%s: %d notes edited, %d created, %d cards promoted\n"},
		CliP2MigrateFinished:  {"livro convertido: projects.model = 2 (%d projetos movidos)\n", "book converted: projects.model = 2 (%d projects moved)\n"},
		CliP2MigrateNoProject: {"nenhum projeto v1 encontrado em %s\n", "no v1 project found in %s\n"},
		CliP2MigrateBoundAll:  {"num livro ligado, informe --project P (veja os projetos com --dry-run)", "on a bound book, pass --project P (see the projects with --dry-run)"},
		CliP2MigrateWindow:    {"desfazer a migração é possível por 30 dias: lumi project migrate <livro> --revert\n", "the migration can be reverted for 30 days: lumi project migrate <book> --revert\n"},
		CliP2RevertDone:       {"migração desfeita: projects.model = 1 (%d pedidos revertidos)\n", "migration reverted: projects.model = 1 (%d requests reverted)\n"},
		CliP2RevertNothing:    {"nenhuma migração local para desfazer; projects.model = 1\n", "no local migration to revert; projects.model = 1\n"},
		CliP2RevertStale:      {"  não revertido (mudou depois): %s\n", "  not reverted (changed since): %s\n"},
		CliP2RevertBound:      {"num livro ligado, desfaça cada pedido da migração com lumi undo <id> (lumi changes <livro>) ou pelo app", "on a bound book, undo each migration request with lumi undo <id> (lumi changes <book>) or from the app"},
		CliP2CycleUsage: {"uso: lumi cycle create <livro> <título> [--start D] [--end D] [--goal T]\n     lumi cycle plan <livro> <ciclo> <chave> … [--remove]\n     lumi cycle close <livro> <ciclo> [--carry next|backlog]\n     lumi cycle set <livro> <ciclo> <campo> <valor>\n     lumi release create <livro> <título> [--due D] [--goal T]\n     lumi release set <livro> <release> <campo> <valor>",
			"usage: lumi cycle create <book> <title> [--start D] [--end D] [--goal T]\n     lumi cycle plan <book> <cycle> <key> … [--remove]\n     lumi cycle close <book> <cycle> [--carry next|backlog]\n     lumi cycle set <book> <cycle> <field> <value>\n     lumi release create <book> <title> [--due D] [--goal T]\n     lumi release set <book> <release> <field> <value>"},
		CliP2CyclePlanned: {"ciclo atualizado", "cycle updated"},
		CliP2Created:      {"criado", "created"},
		CliP2Set:          {"%s: %s = %s\n", "%s: %s = %s\n"},
		CliP2Moved:        {"%s: %s\n", "%s: %s\n"},
	})
}
