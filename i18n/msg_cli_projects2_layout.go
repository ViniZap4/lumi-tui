package i18n

// lumi issue adopt | release | relocate | tag and lumi project rules
// (docs/SPEC-PROJECTS-V2.md §3.6, §7.1).

const (
	CliP2AdoptUsage      Key = "cli.p2.adopt_usage"
	CliP2AdoptPreview    Key = "cli.p2.adopt_preview"
	CliP2AdoptReplaced   Key = "cli.p2.adopt_replaced"
	CliP2AdoptWarn       Key = "cli.p2.adopt_warn"
	CliP2AdoptAsk        Key = "cli.p2.adopt_ask"
	CliP2AdoptDone       Key = "cli.p2.adopt_done"
	CliP2AdoptMoved      Key = "cli.p2.adopt_moved"
	CliP2Cancelled       Key = "cli.p2.cancelled"
	CliP2ReleaseUsage    Key = "cli.p2.release_usage"
	CliP2ReleaseAsk      Key = "cli.p2.release_ask"
	CliP2ReleaseDone     Key = "cli.p2.release_done"
	CliP2ReleaseNoop     Key = "cli.p2.release_noop"
	CliP2RelocateUsage   Key = "cli.p2.relocate_usage"
	CliP2RelocateNothing Key = "cli.p2.relocate_nothing"
	CliP2RelocateMove    Key = "cli.p2.relocate_move"
	CliP2RelocateSummary Key = "cli.p2.relocate_summary"
	CliP2RelocateMonth   Key = "cli.p2.relocate_month"
	CliP2RelocateConf    Key = "cli.p2.relocate_conflict"
	CliP2RelocateAsk     Key = "cli.p2.relocate_ask"
	CliP2RelocateDone    Key = "cli.p2.relocate_done"
	CliP2TagUsage        Key = "cli.p2.tag_usage"
	CliP2TagDone         Key = "cli.p2.tag_done"
	CliP2RulesUsage      Key = "cli.p2.rules_usage"
	CliP2RulesBadDefault Key = "cli.p2.rules_bad_default"
	CliP2RulesDone       Key = "cli.p2.rules_done"
	CliP2RulesCleared    Key = "cli.p2.rules_cleared"
)

func init() {
	def(map[Key][2]string{
		CliP2AdoptUsage: {"uso: lumi issue adopt <livro> <nota> [--project P] [--type T] [--relocate] [--yes]",
			"usage: lumi issue adopt <book> <note> [--project P] [--type T] [--relocate] [--yes]"},
		CliP2AdoptPreview:  {"%s vira a issue %s (projetos: %s)\n", "%s becomes issue %s (projects: %s)\n"},
		CliP2AdoptReplaced: {"  substitui %s: %v\n", "  replaces %s: %v\n"},
		CliP2AdoptWarn:     {"  aviso: %s\n", "  warning: %s\n"},
		CliP2AdoptAsk:      {"Transformar em issue? [s/N] ", "Turn it into an issue? [y/N] "},
		CliP2AdoptDone:     {"issue %s: %s/%s\n", "issue %s: %s/%s\n"},
		CliP2AdoptMoved:    {"  movida para %s\n", "  moved to %s\n"},
		CliP2Cancelled:     {"cancelado\n", "cancelled\n"},
		CliP2ReleaseUsage: {"uso: lumi issue release <livro> <issue> [--keep-structure] [--orphan] [--yes]",
			"usage: lumi issue release <book> <issue> [--keep-structure] [--orphan] [--yes]"},
		CliP2ReleaseAsk:  {"Transformar %s em nota comum (a chave fica aposentada)? [s/N] ", "Turn %s back into a plain note (its key stays retired)? [y/N] "},
		CliP2ReleaseDone: {"%s agora é uma nota (chave %s aposentada)\n", "%s is now a note (key %s retired)\n"},
		CliP2ReleaseNoop: {"%s não é uma issue; nada a fazer\n", "%s is not an issue; nothing to do\n"},
		CliP2RelocateUsage: {"uso: lumi issue relocate <livro> [--dry-run] [--yes]",
			"usage: lumi issue relocate <book> [--dry-run] [--yes]"},
		CliP2RelocateNothing: {"nenhuma issue precisa mudar de pasta\n", "no issue needs to move\n"},
		CliP2RelocateMove:    {"  %s -> %s\n", "  %s -> %s\n"},
		CliP2RelocateSummary: {"%d issues para mover, %d links reescritos, %d já no lugar\n", "%d issues to move, %d links rewritten, %d already in place\n"},
		CliP2RelocateMonth:   {"  %s: %d\n", "  %s: %d\n"},
		CliP2RelocateConf:    {"  conflito: %s -> %s (já existe)\n", "  conflict: %s -> %s (already exists)\n"},
		CliP2RelocateAsk:     {"Mover %d issues? [s/N] ", "Move %d issues? [y/N] "},
		CliP2RelocateDone:    {"%d issues movidas, %d links reescritos em %d pedidos\n", "%d issues moved, %d links rewritten in %d requests\n"},
		CliP2TagUsage: {"uso: lumi issue tag <livro> <issue> +a -b …",
			"usage: lumi issue tag <book> <issue> +a -b …"},
		CliP2TagDone: {"%s: etiquetas %s\n", "%s: tags %s\n"},
		CliP2RulesUsage: {"uso: lumi project rules <livro> <projeto> [--folder P] [--template T] [--default campo=valor …] [--clear]",
			"usage: lumi project rules <book> <project> [--folder P] [--template T] [--default field=value …] [--clear]"},
		CliP2RulesBadDefault: {"--default espera campo=valor, recebi %q", "--default expects field=value, got %q"},
		CliP2RulesDone:       {"regras de %s atualizadas\n", "rules of %s updated\n"},
		CliP2RulesCleared:    {"regras de %s removidas\n", "rules of %s cleared\n"},
	})
}
