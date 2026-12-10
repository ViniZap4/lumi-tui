package i18n

// The smart command bar (ui/bar*.go, docs/SPEC-COMMAND-BAR.md): scope
// labels (§3), the notice rows, the footer and the legend. Scope ids,
// aliases and command ids are never translated.

const (
	BarScopeProjeto Key = "bar.scope.projeto"
	BarScopeIssue   Key = "bar.scope.issue"
	BarScopeIA      Key = "bar.scope.ia"
	BarScopeLivro   Key = "bar.scope.livro"
	BarScopeNota    Key = "bar.scope.nota"
	BarScopePaineis Key = "bar.scope.paineis"
	BarScopeTema    Key = "bar.scope.tema"
	BarScopeConta   Key = "bar.scope.conta"
	BarScopeAgenda  Key = "bar.scope.agenda"
	BarScopeModelo  Key = "bar.scope.modelo"
	BarScopeConfig  Key = "bar.scope.config"
	BarScopeAjuda   Key = "bar.scope.ajuda"

	BarNoScope   Key = "bar.no_scope"
	BarTooShort  Key = "bar.too_short"
	BarSearching Key = "bar.searching"
	BarNothingX  Key = "bar.nothing_x"
	BarPartial   Key = "bar.partial"
	BarJumpText  Key = "bar.jump_text"
	BarCount     Key = "bar.count"
	BarNHits     Key = "bar.n_hits"
	BarNNotes    Key = "bar.n_notes"
	BarScopeChip Key = "bar.scope_chip"

	BarFtScopes   Key = "bar.ft.scopes"
	BarFtPaths    Key = "bar.ft.paths"
	BarFtText     Key = "bar.ft.text"
	BarFtOpen     Key = "bar.ft.open"
	BarFtRun      Key = "bar.ft.run"
	BarFtEnter    Key = "bar.ft.enter"
	BarFtLeave    Key = "bar.ft.leave"
	BarFtBack     Key = "bar.ft.back"
	BarFtComplete Key = "bar.ft.complete"
	BarFtUp       Key = "bar.ft.up"
	BarFtSplit    Key = "bar.ft.split"
	BarFtPreview  Key = "bar.ft.preview"
	BarFtOpenLine Key = "bar.ft.open_line"
	BarFtClose    Key = "bar.ft.close"

	PalTagScope  Key = "pal.tag.scope"
	PalTagFolder Key = "pal.tag.folder"
	PalTagTheme  Key = "pal.tag.theme"
	PalTagText   Key = "pal.tag.text"

	LgBarComplete Key = "lg.bar.complete"
	LgBarLeave    Key = "lg.bar.leave"
	LgBarPrefixes Key = "lg.bar.prefixes"
)

func init() {
	def(map[Key][2]string{
		BarScopeProjeto: {"Projeto", "Project"},
		BarScopeIssue:   {"Issue", "Issue"},
		BarScopeIA:      {"IA", "AI"},
		BarScopeLivro:   {"Livro", "Book"},
		BarScopeNota:    {"Nota", "Note"},
		BarScopePaineis: {"Painéis", "Panes"},
		BarScopeTema:    {"Tema", "Theme"},
		BarScopeConta:   {"Conta", "Account"},
		BarScopeAgenda:  {"Agenda", "Agenda"},
		BarScopeModelo:  {"Modelo", "Template"},
		BarScopeConfig:  {"Ajustes", "Settings"},
		BarScopeAjuda:   {"Ajuda", "Help"},

		BarNoScope:   {"Nenhum escopo «%s»", "No scope «%s»"},
		BarTooShort:  {"Digite ao menos 2 letras", "Type at least 2 letters"},
		BarSearching: {"Buscando…", "Searching…"},
		BarNothingX:  {"Nada encontrado para «%s»", "Nothing found for «%s»"},
		BarPartial:   {"Resultado parcial (limite atingido)", "Partial results (limit reached)"},
		BarJumpText:  {"Buscar «%s» no texto", "Search «%s» in the text"},
		BarCount:     {"%d de %d", "%d of %d"},
		BarScopeChip: {"Escopo: %s", "Scope: %s"},

		BarFtScopes:   {"escopos", "scopes"},
		BarFtPaths:    {"caminhos", "paths"},
		BarFtText:     {"texto", "text"},
		BarFtOpen:     {"abrir", "open"},
		BarFtRun:      {"executar", "run"},
		BarFtEnter:    {"entrar", "enter"},
		BarFtLeave:    {"sair", "leave"},
		BarFtBack:     {"voltar aos escopos", "back to scopes"},
		BarFtComplete: {"completa pasta", "complete folder"},
		BarFtUp:       {"sobe", "up"},
		BarFtSplit:    {"dividir", "split"},
		BarFtPreview:  {"prévia", "preview"},
		BarFtOpenLine: {"abrir na linha", "open at the line"},
		BarFtClose:    {"fechar", "close"},

		PalTagScope:  {"escopo", "scope"},
		PalTagFolder: {"pasta", "folder"},
		PalTagTheme:  {"tema", "theme"},
		PalTagText:   {"texto", "text"},

		LgBarComplete: {"completar", "complete"},
		LgBarLeave:    {"sair do escopo", "leave scope"},
		LgBarPrefixes: {"escopos / caminhos / texto", "scopes / paths / text"},
	})
	defN(map[Key][2][2]string{
		BarNHits:  {{"%d ocorrência", "%d ocorrências"}, {"%d hit", "%d hits"}},
		BarNNotes: {{"%d nota", "%d notas"}, {"%d note", "%d notes"}},
	})
}
