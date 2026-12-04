package i18n

// Core UI copy (generated from the F2 spec, edit freely).

const (
	CoreLoading        Key = "core.loading"
	CoreEmptyParen     Key = "core.empty_paren"
	CoreRootParen      Key = "core.root_paren"
	CoreDefaultProject Key = "core.default_project"
	CoreOpenStatus     Key = "core.open_status"
	CoreKindNote       Key = "core.kind_note"
	CoreKindBoard      Key = "core.kind_board"
	CoreKindCanvas     Key = "core.kind_canvas"
	CoreRowOpen        Key = "core.row_open"
	CoreRowRight       Key = "core.row_right"
	CoreRowBelow       Key = "core.row_below"
	CoreRowShortOpen   Key = "core.row_short_open"
	CoreMenuOpen       Key = "core.menu_open"
	CoreMenuOpenRight  Key = "core.menu_open_right"
	CoreMenuOpenBelow  Key = "core.menu_open_below"
	CoreDateTimeLayout Key = "core.date_time_layout"
)

func init() {
	def(map[Key][2]string{
		CoreLoading:        {"Carregando…", "Loading…"},
		CoreEmptyParen:     {"(vazio)", "(empty)"},
		CoreRootParen:      {"(raiz)", "(root)"},
		CoreDefaultProject: {"Projeto", "Project"},
		CoreOpenStatus:     {"aberto", "open"},
		CoreKindNote:       {"nota", "note"},
		CoreKindBoard:      {"quadro", "board"},
		CoreKindCanvas:     {"canvas", "canvas"},
		CoreRowOpen:        {"abrir", "open"},
		CoreRowRight:       {"⇥ à direita", "⇥ right"},
		CoreRowBelow:       {"⇩ abaixo", "⇩ below"},
		CoreRowShortOpen:   {"abrir", "open"},
		CoreMenuOpen:       {"Abrir", "Open"},
		CoreMenuOpenRight:  {"Abrir à direita", "Open right"},
		CoreMenuOpenBelow:  {"Abrir abaixo", "Open below"},
		CoreDateTimeLayout: {"02/01/2006 15:04", "01/02/2006 15:04"},
	})
}
