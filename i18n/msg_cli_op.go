package i18n

// lumi op and the sugar verbs (read, board, search, links, note move…).

const (
	CliOpArgsNotObject      Key = "cli.op.args_not_object"
	CliOpUnknown            Key = "cli.op.unknown"
	CliOpInNotes            Key = "cli.op.in_notes"
	CliOpSkipMissing        Key = "cli.op.skip_missing"
	CliOpSkipAmbiguous      Key = "cli.op.skip_ambiguous"
	CliOpSkipUnsupported    Key = "cli.op.skip_unsupported"
	CliBooksYamlErr         Key = "cli.books_yaml_err"
	CliTargetNoBook         Key = "cli.target.no_book"
	CliTargetNoBookNoActive Key = "cli.target.no_book_no_active"
	CliTargetNoNote         Key = "cli.target.no_note"
	CliLocalLocked          Key = "cli.local.locked"
	CliLocalBookYaml        Key = "cli.local.book_yaml"
	CliLocalNoteNotFound    Key = "cli.local.note_not_found"
	CliLocalBadEdits        Key = "cli.local.bad_edits"
	CliLocalReadBook        Key = "cli.local.read_book"
	CliLocalOutside         Key = "cli.local.outside"
	CliLocalExists          Key = "cli.local.exists"
	CliLocalNoteExists      Key = "cli.local.note_exists"
	CliLocalNoteGone        Key = "cli.local.note_gone"

	CliOpLinksUpdated   Key = "cli.op.links_updated"
	CliOpLinksConverted Key = "cli.op.links_converted"
	CliOpNotesN         Key = "cli.op.notes_n"
)

func init() {
	def(map[Key][2]string{
		CliOpArgsNotObject:      {"--args não é um objeto JSON: %s", "--args is not a JSON object: %s"},
		CliOpUnknown:            {"operação desconhecida %q (lumi op --list)", "unknown operation %q (lumi op --list)"},
		CliOpInNotes:            {"%s em %s", "%s in %s"},
		CliOpSkipMissing:        {"não encontrado", "not found"},
		CliOpSkipAmbiguous:      {"ambíguo", "ambiguous"},
		CliOpSkipUnsupported:    {"sem forma equivalente", "no equivalent form"},
		CliBooksYamlErr:         {"books.yaml: %s", "books.yaml: %s"},
		CliTargetNoBook:         {"nenhum livro corresponde a %s (lumi books list)", "no book matches %s (lumi books list)"},
		CliTargetNoBookNoActive: {"nenhum livro corresponde a %s e não há livro ativo (lumi books list)", "no book matches %s and there is no active book (lumi books list)"},
		CliTargetNoNote:         {"nota %s não existe em %s", "note %s does not exist in %s"},
		CliLocalLocked:          {"outro processo do lumi está escrevendo neste livro: %s", "another lumi process is writing to this book: %s"},
		CliLocalBookYaml:        {".lumi/book.yaml: %s", ".lumi/book.yaml: %s"},
		CliLocalNoteNotFound:    {"nota %s não encontrada", "note %s not found"},
		CliLocalBadEdits:        {"edits inválidas: %s", "invalid edits: %s"},
		CliLocalReadBook:        {"ler o livro: %s", "read the book: %s"},
		CliLocalOutside:         {"caminho fora do livro: %s", "path outside the book: %s"},
		CliLocalExists:          {"já existe: %s", "already exists: %s"},
		CliLocalNoteExists:      {"a nota já existe: %s", "the note already exists: %s"},
		CliLocalNoteGone:        {"a nota sumiu: %s", "the note is gone: %s"},
	})
	defN(map[Key][2][2]string{
		CliOpLinksUpdated:   {{"%d link atualizado", "%d links atualizados"}, {"%d link updated", "%d links updated"}},
		CliOpLinksConverted: {{"%d link convertido", "%d links convertidos"}, {"%d link converted", "%d links converted"}},
		CliOpNotesN:         {{"%d nota", "%d notas"}, {"%d note", "%d notes"}},
	})
}
