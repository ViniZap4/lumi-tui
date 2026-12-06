package i18n

// Core UI counts.

const (
	CoreNItems       Key = "core.n_items"
	StartNBooks      Key = "start.n_books"
	StartNTasksToday Key = "start.n_tasks_today"
	CoreNNotes       Key = "core.n_notes"
	CoreNLinks       Key = "core.n_links"
	CoreLinksUpdated Key = "core.links_updated"
	CoreLinesCopied  Key = "core.lines_copied"
	CoreCharsCopied  Key = "core.chars_copied"
)

func init() {
	defN(map[Key][2][2]string{
		StartNBooks:      {{"%d livro", "%d livros"}, {"%d book", "%d books"}},
		StartNTasksToday: {{"%d tarefa hoje", "%d tarefas hoje"}, {"%d task today", "%d tasks today"}},
		CoreNItems:       {{"%d item", "%d itens"}, {"%d item", "%d items"}},
		CoreNNotes:       {{"%d nota", "%d notas"}, {"%d note", "%d notes"}},
		CoreNLinks:       {{"%d link", "%d links"}, {"%d link", "%d links"}},
		CoreLinksUpdated: {{"%d link atualizado", "%d links atualizados"}, {"%d link updated", "%d links updated"}},
		CoreLinesCopied:  {{"%d linha copiada", "%d linhas copiadas"}, {"%d line copied", "%d lines copied"}},
		CoreCharsCopied:  {{"%d caractere copiado", "%d caracteres copiados"}, {"%d character copied", "%d characters copied"}},
	})
}
