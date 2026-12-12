package i18n

// Typed properties (docs/SPEC-PROPRIEDADES.md): the issue panel's
// property rows and their editors (ui/prop_editor.go, ui/p2_props.go).

const (
	PropReadOnly    Key = "prop.read_only"
	PropBadDate     Key = "prop.bad_date"
	PropBadNumber   Key = "prop.bad_number"
	PropDateHint    Key = "prop.date_hint"
	PropDateTimeHnt Key = "prop.datetime_hint"
	PropDateClear   Key = "prop.date_clear"
	PropPickHint    Key = "prop.pick_hint"
	PropPickOne     Key = "prop.pick_one"
	PropTextHint    Key = "prop.text_hint"
	PropNoMatch     Key = "prop.no_match"
	PropCreate      Key = "prop.create"
	PropAddTitle    Key = "prop.add_title"
	PropAddHint     Key = "prop.add_hint"
	PropBadKey      Key = "prop.bad_key"
	PropExists      Key = "prop.exists"
	PropCantRemove  Key = "prop.cant_remove"
	PropRemoved     Key = "prop.removed"
	PropOnlyOptions Key = "prop.only_options"
	PropNoBook      Key = "prop.no_book"
	PropRowGone     Key = "prop.row_gone"
)

func init() {
	def(map[Key][2]string{
		PropReadOnly:    {"%s é só de leitura aqui", "%s is read-only here"},
		PropBadDate:     {"Data não reconhecida: %s", "Date not recognised: %s"},
		PropBadNumber:   {"Número inválido: %s", "Not a number: %s"},
		PropDateHint:    {"hoje, amanhã, sex, +3, 2s, 24/12 · ⏎ grava · vazio limpa · Esc cancela", "today, tomorrow, fri, +3, 2w, 24/12 · ⏎ saves · empty clears · Esc cancels"},
		PropDateTimeHnt: {"amanhã 14:30, sex às 9:00, 24/12 · ⏎ grava · vazio limpa · Esc cancela", "tomorrow 14:30, fri at 9:00, 24/12 · ⏎ saves · empty clears · Esc cancels"},
		PropDateClear:   {"→ limpar", "→ clear"},
		PropPickHint:    {"Tab adiciona · ⏎ grava · ⌫ remove o último · Esc cancela", "Tab adds · ⏎ saves · ⌫ removes the last · Esc cancels"},
		PropPickOne:     {"⏎ escolhe · vazio limpa · Esc cancela", "⏎ picks · empty clears · Esc cancels"},
		PropTextHint:    {"⏎ grava · vazio limpa · Esc cancela", "⏎ saves · empty clears · Esc cancels"},
		PropNoMatch:     {"nenhuma sugestão", "no suggestions"},
		PropCreate:      {"novo: %s", "new: %s"},
		PropAddTitle:    {"Nova propriedade", "New property"},
		PropAddHint:     {"nome (letras, números, _ . -) · Tab/⏎ segue · Esc cancela", "name (letters, digits, _ . -) · Tab/⏎ next · Esc cancels"},
		PropBadKey:      {"Nome inválido: %s (ASCII, fora de lumi*)", "Invalid name: %s (ASCII, outside lumi*)"},
		PropExists:      {"%s já existe nesta nota", "%s is already on this note"},
		PropCantRemove:  {"%s não pode ser removido", "%s cannot be removed"},
		PropRemoved:     {"%s removida · u desfaz", "%s removed · u undoes"},
		PropOnlyOptions: {"%s aceita só as opções do esquema", "%s only takes the schema's options"},
		PropNoBook:      {"Propriedades precisam do arquivo da nota neste aparelho", "Properties need the note's file on this device"},
		PropRowGone:     {"A issue saiu da lista; nada foi gravado", "The issue left the list; nothing was written"},
	})
}
