package i18n

// Templates, task promotion and the editor task status (ui/templates.go).

const (
	TplListErr          Key = "tpl.list_err"
	TplKindBoard        Key = "tpl.kind_board"
	TplKindCanvas       Key = "tpl.kind_canvas"
	TplNone             Key = "tpl.none"
	TplNewTitle         Key = "tpl.new_title"
	TplNameRequired     Key = "tpl.name_required"
	TplNewErr           Key = "tpl.new_err"
	TplCreated          Key = "tpl.created"
	TplInsertNeedsNote  Key = "tpl.insert_needs_note"
	TplInsertTitle      Key = "tpl.insert_title"
	TplInsertErr        Key = "tpl.insert_err"
	TplInserted         Key = "tpl.inserted"
	TplPromoteNeedsNote Key = "tpl.promote_needs_note"
	TplPromoteNoTask    Key = "tpl.promote_no_task"
	TplPromoteErr       Key = "tpl.promote_err"
	TplNoTask           Key = "tpl.no_task"
	TplPlaceChanged     Key = "tpl.place_changed"
	TplStatusNoTask     Key = "tpl.status_no_task"
	TplTaskStatus       Key = "tpl.task_status"
	TplNoStatus         Key = "tpl.no_status"
	TplStatusSet        Key = "tpl.status_set"
)

func init() {
	def(map[Key][2]string{
		TplListErr:          {"modelos: %s", "templates: %s"},
		TplKindBoard:        {"quadro", "board"},
		TplKindCanvas:       {"canvas", "canvas"},
		TplNone:             {"nenhum modelo em %s/ (toda nota lá é um modelo)", "no templates in %s/ (every note there is a template)"},
		TplNewTitle:         {"Nova nota a partir de modelo", "New note from a template"},
		TplNameRequired:     {"nome obrigatório", "a name is required"},
		TplNewErr:           {"nova nota: %s", "new note: %s"},
		TplCreated:          {"Nota criada: %s", "Note created: %s"},
		TplInsertNeedsNote:  {"Inserir modelo: abra uma nota de texto", "Insert template: open a text note"},
		TplInsertTitle:      {"Inserir modelo", "Insert template"},
		TplInsertErr:        {"inserir modelo: %s", "insert template: %s"},
		TplInserted:         {"modelo inserido: %s", "template inserted: %s"},
		TplPromoteNeedsNote: {"Transformar em nota: abra uma nota com a tarefa", "Turn into a note: open a note with the task"},
		TplPromoteNoTask:    {"Space t n: o cursor não está numa tarefa", "Space t n: the cursor is not on a task"},
		TplPromoteErr:       {"transformar em nota: %s", "turn into a note: %s"},
		TplPlaceChanged:     {"a nota mudou aqui; confira o cursor e escolha o modelo de novo", "the note changed here; check the cursor and pick the template again"},
		TplNoTask:           {"o cursor não está numa tarefa", "the cursor is not on a task"},
		TplStatusNoTask:     {"gS: o cursor não está numa tarefa", "gS: the cursor is not on a task"},
		TplTaskStatus:       {"Status da tarefa", "Task status"},
		TplNoStatus:         {"esta tarefa não aceita status", "this task takes no status"},
		TplStatusSet:        {"status: %s", "status: %s"},
	})
}
