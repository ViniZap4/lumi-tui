package i18n

// More board, canvas and project copy (ui/board_view.go, ui/keys_board.go,
// ui/canvas_view.go, ui/project_view.go).

const (
	BoardLaneEmptyShort Key = "board.lane_empty_short"
	BoardCancelled      Key = "board.cancelled"
	CanvasKindNote      Key = "canvas.kind_note"
	CanvasKindLink      Key = "canvas.kind_link"
	CanvasKindGroup     Key = "canvas.kind_group"
	CanvasKindText      Key = "canvas.kind_text"
	ProjUndone          Key = "proj.undone"
	ProjRedone          Key = "proj.redone"
	ProjScaleMonths     Key = "proj.scale_months"
	ProjScaleWeeks      Key = "proj.scale_weeks"
)

func init() {
	def(map[Key][2]string{
		BoardLaneEmptyShort: {"vazio", "empty"},
		BoardCancelled:      {"cancelado", "cancelled"},
		CanvasKindNote:      {"nota", "note"},
		CanvasKindLink:      {"link", "link"},
		CanvasKindGroup:     {"grupo", "group"},
		CanvasKindText:      {"texto", "text"},
		ProjUndone:          {"desfeito", "undone"},
		ProjRedone:          {"refeito", "redone"},
		ProjScaleMonths:     {"meses", "months"},
		ProjScaleWeeks:      {"semanas", "weeks"},
	})
}
