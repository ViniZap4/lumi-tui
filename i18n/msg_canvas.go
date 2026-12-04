package i18n

// JSON Canvas view (ui/canvas_view.go, ui/keys_board.go, canvas/).

const (
	CanvasModeRead           Key = "canvas.mode_read"
	CanvasOutlineOn          Key = "canvas.outline_on"
	CanvasDrawingOn          Key = "canvas.drawing_on"
	CanvasNoNodeLeft         Key = "canvas.no_node_left"
	CanvasNoNodeRight        Key = "canvas.no_node_right"
	CanvasNoNodeBelow        Key = "canvas.no_node_below"
	CanvasNoNodeAbove        Key = "canvas.no_node_above"
	CanvasNoSelection        Key = "canvas.no_selection"
	CanvasEditElsewhere      Key = "canvas.edit_elsewhere"
	CanvasNothingSelected    Key = "canvas.nothing_selected"
	CanvasGroupFit           Key = "canvas.group_fit"
	CanvasFileNotFound       Key = "canvas.file_not_found"
	CanvasFileOutside        Key = "canvas.file_outside"
	CanvasOpenedBrowser      Key = "canvas.opened_browser"
	CanvasEnterOpensFiles    Key = "canvas.enter_opens_files"
	CanvasInvalidShowingLast Key = "canvas.invalid_showing_last"
	CanvasEmpty              Key = "canvas.empty"
	CanvasEditInAppWeb       Key = "canvas.edit_in_app_web"
	CanvasUnreadable         Key = "canvas.unreadable"
	CanvasFileMissing        Key = "canvas.file_missing"
	CanvasEmptyText          Key = "canvas.empty_text"
	CanvasEdgesN             Key = "canvas.edges_n"
	CanvasFootFile           Key = "canvas.foot_file"
	CanvasFootLink           Key = "canvas.foot_link"
	CanvasFootGroup          Key = "canvas.foot_group"
	CanvasFootText           Key = "canvas.foot_text"
	CanvasTooLarge           Key = "canvas.too_large"
	CanvasInvalid            Key = "canvas.invalid"
	CanvasGroupUnnamed       Key = "canvas.group_unnamed"
	CanvasEdgesHeader        Key = "canvas.edges_header"
)

func init() {
	def(map[Key][2]string{
		CanvasModeRead:           {"canvas · leitura", "canvas · reading"},
		CanvasOutlineOn:          {"canvas: contorno (gO desenha)", "canvas: outline (gO draws)"},
		CanvasDrawingOn:          {"canvas: desenho (gO contorno)", "canvas: drawing (gO outline)"},
		CanvasNoNodeLeft:         {"nenhum nó à esquerda", "no node to the left"},
		CanvasNoNodeRight:        {"nenhum nó à direita", "no node to the right"},
		CanvasNoNodeBelow:        {"nenhum nó abaixo", "no node below"},
		CanvasNoNodeAbove:        {"nenhum nó acima", "no node above"},
		CanvasNoSelection:        {"sem seleção · hjkl movem a vista · Tab seleciona", "nothing selected · hjkl pan · Tab selects"},
		CanvasEditElsewhere:      {"editar o canvas: no app ou na web · zv / :source mostra o JSON", "edit the canvas in the app or on the web · zv / :source shows the JSON"},
		CanvasNothingSelected:    {"nada selecionado · Tab seleciona um nó", "nothing selected · Tab selects a node"},
		CanvasGroupFit:           {"grupo: %s · 0 enquadra tudo", "group: %s · 0 fits everything"},
		CanvasFileNotFound:       {"arquivo não encontrado: %s", "file not found: %s"},
		CanvasFileOutside:        {"arquivo fora do livro: %s", "file outside the book: %s"},
		CanvasOpenedBrowser:      {"aberto no navegador", "opened in the browser"},
		CanvasEnterOpensFiles:    {"⏎ abre nós de arquivo", "⏎ opens file nodes"},
		CanvasInvalidShowingLast: {"JSON inválido — mostrando a última versão boa", "invalid JSON — showing the last good version"},
		CanvasEmpty:              {"Canvas vazio", "Empty canvas"},
		CanvasEditInAppWeb:       {"a edição fica no app ou na web · zv mostra o JSON", "editing happens in the app or on the web · zv shows the JSON"},
		CanvasUnreadable:         {"Canvas ilegível", "Unreadable canvas"},
		CanvasFileMissing:        {"arquivo não encontrado", "file not found"},
		CanvasEmptyText:          {"(texto vazio)", "(empty text)"},
		CanvasFootFile:           {" · ⏎ abre · K prévia", " · ⏎ opens · K preview"},
		CanvasFootLink:           {" · ⏎ navegador", " · ⏎ browser"},
		CanvasFootGroup:          {" · ⏎ enquadra", " · ⏎ fits"},
		CanvasFootText:           {" · K lê", " · K reads"},
		CanvasTooLarge:           {"canvas maior que %d MB", "canvas larger than %d MB"},
		CanvasInvalid:            {"JSON Canvas inválido", "invalid JSON Canvas"},
		CanvasGroupUnnamed:       {"(grupo)", "(group)"},
		CanvasEdgesHeader:        {"ligações (%d)", "edges (%d)"},
	})
	defN(map[Key][2][2]string{
		CanvasEdgesN: {{"%d ligação", "%d ligações"}, {"%d edge", "%d edges"}},
	})
}
