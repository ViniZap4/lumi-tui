package i18n

// Kanban board view (ui/board_view.go, ui/keys_board.go).

const (
	BoardEmptyHintRead   Key = "board.empty_hint_read"
	BoardEmptyHintEdit   Key = "board.empty_hint_edit"
	BoardEmpty           Key = "board.empty"
	BoardUntitled        Key = "board.untitled"
	BoardNoMatch         Key = "board.no_match"
	BoardLaneEmpty       Key = "board.lane_empty"
	BoardAbove           Key = "board.above"
	BoardBelow           Key = "board.below"
	BoardInNewCard       Key = "board.in_new_card"
	BoardInEdit          Key = "board.in_edit"
	BoardInNewLane       Key = "board.in_new_lane"
	BoardInRenameLane    Key = "board.in_rename_lane"
	BoardInFilter        Key = "board.in_filter"
	BoardConfirmDelete   Key = "board.confirm_delete"
	BoardFilterOn        Key = "board.filter_on"
	BoardDropHint        Key = "board.drop_hint"
	BoardFootRead        Key = "board.foot_read"
	BoardFootEdit        Key = "board.foot_edit"
	BoardLanesOf         Key = "board.lanes_of"
	BoardArchived        Key = "board.archived"
	BoardLaneUnfolded    Key = "board.lane_unfolded"
	BoardLaneFolded      Key = "board.lane_folded"
	BoardNoCardFocus     Key = "board.no_card_focus"
	BoardCreateLaneFirst Key = "board.create_lane_first"
	BoardViewEscBack     Key = "board.view_esc_back"
	BoardViewIs          Key = "board.view_is"
	BoardUndone          Key = "board.undone"
	BoardRedone          Key = "board.redone"
	BoardNothingUndo     Key = "board.nothing_undo"
	BoardNothingRedo     Key = "board.nothing_redo"
	BoardModeEdit        Key = "board.mode_edit"
	BoardModeRead        Key = "board.mode_read"
	BoardReadOnlyHint    Key = "board.read_only_hint"
	BoardNoLinkInCard    Key = "board.no_link_in_card"
	BoardUndoInEdit      Key = "board.undo_in_edit"
)

func init() {
	def(map[Key][2]string{
		BoardEmptyHintRead:   {"i e depois A cria uma coluna.", "i then A creates a lane."},
		BoardEmptyHintEdit:   {"A cria uma coluna.", "A creates a lane."},
		BoardEmpty:           {"Quadro vazio", "Empty board"},
		BoardUntitled:        {"(sem título)", "(untitled)"},
		BoardNoMatch:         {"nada com «%s»", "nothing matches «%s»"},
		BoardLaneEmpty:       {"vazio · a cria um cartão", "empty · a creates a card"},
		BoardAbove:           {"  %s %d acima", "  %s %d above"},
		BoardBelow:           {"  %s %d abaixo", "  %s %d below"},
		BoardInNewCard:       {"novo cartão", "new card"},
		BoardInEdit:          {"editar", "edit"},
		BoardInNewLane:       {"nova coluna", "new lane"},
		BoardInRenameLane:    {"renomear coluna", "rename lane"},
		BoardInFilter:        {"filtro", "filter"},
		BoardConfirmDelete:   {" apagar este cartão? y/n", " delete this card? y/n"},
		BoardFilterOn:        {" filtro: %s  (Esc limpa)", " filter: %s  (Esc clears)"},
		BoardDropHint:        {" solte o cartão na coluna de destino", " drop the card on the target lane"},
		BoardFootRead:        {" leitura · ⏎ detalhes · H L J K move · x avança · Tab painel · i edita", " reading · ⏎ details · H L J K move · x advance · Tab panel · i edit"},
		BoardFootEdit:        {" edição · a o O novo · ⏎ i edita · dd apaga · r renomeia · Esc leitura", " editing · a o O new · ⏎ i edit · dd delete · r rename · Esc reading"},
		BoardLanesOf:         {"colunas %d–%d de %d", "lanes %d–%d of %d"},
		BoardArchived:        {"arquivo %d", "archive %d"},
		BoardLaneUnfolded:    {"coluna aberta", "lane unfolded"},
		BoardLaneFolded:      {"coluna dobrada · za abre", "lane folded · za unfolds"},
		BoardNoCardFocus:     {"nenhum cartão em foco", "no card in focus"},
		BoardCreateLaneFirst: {"crie uma coluna com A", "create a lane with A"},
		BoardViewEscBack:     {"vista: %s (Esc volta à leitura)", "view: %s (Esc goes back to Reading)"},
		BoardViewIs:          {"vista: %s", "view: %s"},
		BoardUndone:          {"desfeito", "undone"},
		BoardRedone:          {"refeito", "redone"},
		BoardNothingUndo:     {"nada a desfazer", "nothing to undo"},
		BoardNothingRedo:     {"nada a refazer", "nothing to redo"},
		BoardModeEdit:        {"quadro · edição", "board · editing"},
		BoardModeRead:        {"quadro · leitura", "board · reading"},
		BoardReadOnlyHint:    {"leitura: texto, cartões novos e exclusões ficam na edição — i edita", "reading: text, new cards and deletions happen in editing — i edits"},
		BoardNoLinkInCard:    {"nenhum link neste cartão", "no link in this card"},
		BoardUndoInEdit:      {"desfazer fica na edição: i e depois u", "undo happens in editing: i then u"},
	})
}
