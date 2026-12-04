package i18n

// CLI copy (lumi subcommands' human output and errors).

const (
	CliOpFreshRead           Key = "cli.op.fresh_read"
	CliOpConfirmWith         Key = "cli.op.confirm_with"
	CliErrUnknownOptQ        Key = "cli.err_unknown_opt_q"
	CliErrDashFlagNeedsValue Key = "cli.err_dash_flag_needs_value"
	CliErrLinkFormat         Key = "cli.err_link_format"
	CliOpNoSuchArg           Key = "cli.op.no_such_arg"
	CliOpReadArgsStdin       Key = "cli.op.read_args_stdin"
	CliOpGivenTwice          Key = "cli.op.given_twice"
	CliErrReadStdin          Key = "cli.err_read_stdin"
	CliOpLeftoverArgs        Key = "cli.op.leftover_args"
	CliOpNeedsNote           Key = "cli.op.needs_note"
	CliOpIncompleteVerb      Key = "cli.op.incomplete_verb"
	CliOpDryRun              Key = "cli.op.dry_run"
	CliOpLaneComplete        Key = "cli.op.lane_complete"
	CliOpNothingFound        Key = "cli.op.nothing_found"
	CliOpMoreResults         Key = "cli.op.more_results"
	CliOpLinksWhichNote      Key = "cli.op.links_which_note"
	CliOpNoteMoveUsage       Key = "cli.op.note_move_usage"
	CliOpDestOutside         Key = "cli.op.dest_outside"
	CliOpMoved               Key = "cli.op.moved"
	CliOpSkippedManual       Key = "cli.op.skipped_manual"
	CliTargetNoBookHere      Key = "cli.target.no_book_here"
	CliTargetOutside         Key = "cli.target.outside"
	CliTargetWhichNote       Key = "cli.target.which_note"
	CliTargetNoFolder        Key = "cli.target.no_folder"
	CliLocalNoFolder         Key = "cli.local.no_folder"
	CliLocalChangedDuring    Key = "cli.local.changed_during"
)

func init() {
	def(map[Key][2]string{
		CliOpFreshRead: {"  uma leitura nova veio em details.fresh (use --json para vê-la)", "  a fresh read came in details.fresh (use --json to see it)"},
		CliOpConfirmWith: {`  confirme com: --confirm %s
`, `  confirm with: --confirm %s
`},
		CliErrUnknownOptQ:        {"opção desconhecida %q", "unknown option %q"},
		CliErrDashFlagNeedsValue: {"--%s precisa de um valor", "--%s requires a value"},
		CliErrLinkFormat:         {"--link-format é markdown ou wiki", "--link-format is markdown or wiki"},
		CliOpNoSuchArg:           {"%s não tem o argumento --%s (lumi help op %s)", "%s has no --%s argument (lumi help op %s)"},
		CliOpReadArgsStdin:       {"ler --args da entrada: %v", "read --args from stdin: %v"},
		CliOpGivenTwice:          {"%s dado duas vezes", "%s given twice"},
		CliErrReadStdin:          {"ler a entrada: %v", "read stdin: %v"},
		CliOpLeftoverArgs:        {"argumentos sobrando: %s", "leftover arguments: %s"},
		CliOpNeedsNote:           {"%s precisa de uma nota: lumi %s <livro>/<nota> (ou --book B <nota>)", "%s needs a note: lumi %s <book>/<note> (or --book B <note>)"},
		CliOpIncompleteVerb:      {"verbo incompleto; um destes: %s", "incomplete verb; one of: %s"},
		CliOpDryRun: {`simulação: %s em %s (nada aplicado)
`, `dry run: %s in %s (nothing applied)
`},
		CliOpLaneComplete:   {" · concluída", " · complete"},
		CliOpNothingFound:   {"nada encontrado", "nothing found"},
		CliOpMoreResults:    {"… mais resultados (use --limit)", "… more results (use --limit)"},
		CliOpLinksWhichNote: {"diga qual nota: lumi links convert <livro>/<nota> (ou o livro inteiro: lumi links convert <livro>)", "say which note: lumi links convert <book>/<note> (or the whole book: lumi links convert <book>)"},
		CliOpNoteMoveUsage:  {"uso: lumi note move <livro>/<nota> <destino>", "usage: lumi note move <book>/<note> <destination>"},
		CliOpDestOutside:    {"o destino %q fica fora do livro", "the destination %q is outside the book"},
		CliOpMoved: {`movida: %s → %s
`, `moved: %s → %s
`},
		CliOpSkippedManual: {`%d ignorados (resolva à mão):
`, `%d skipped (fix them by hand):
`},
		CliTargetNoBookHere:   {"nenhum livro aqui e nenhum livro ativo (use --book)", "no book here and no active book (use --book)"},
		CliTargetOutside:      {"o caminho %q fica fora do livro", "the path %q is outside the book"},
		CliTargetWhichNote:    {"diga qual nota de %q", "say which note of %q"},
		CliTargetNoFolder:     {"%q não tem pasta neste dispositivo", "%q has no folder on this device"},
		CliLocalNoFolder:      {"o livro não tem pasta neste dispositivo", "the book has no folder on this device"},
		CliLocalChangedDuring: {"a nota mudou durante a operação; rode de novo", "the note changed during the operation; run it again"},
	})
}
