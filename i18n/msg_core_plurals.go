package i18n

// Core UI counts.

const (
	CoreNItems       Key = "core.n_items"
	CoreNNotes       Key = "core.n_notes"
	CoreNLinks       Key = "core.n_links"
	CoreLinksUpdated Key = "core.links_updated"
	CoreLinesCopied  Key = "core.lines_copied"
	CoreCharsCopied  Key = "core.chars_copied"
)

func init() {
	defN(map[Key][2][2]string{
		CoreNItems:       {{"%d item", "%d itens"}, {"%d item", "%d items"}},
		CoreNNotes:       {{"%d nota", "%d notas"}, {"%d note", "%d notes"}},
		CoreNLinks:       {{"%d link", "%d links"}, {"%d link", "%d links"}},
		CoreLinksUpdated: {{"%d link atualizado", "%d links atualizados"}, {"%d link updated", "%d links updated"}},
		CoreLinesCopied:  {{"%d linha copiada", "%d linhas copiadas"}, {"%d line copied", "%d lines copied"}},
		CoreCharsCopied:  {{"%d caractere copiado", "%d caracteres copiados"}, {"%d character copied", "%d characters copied"}},
	})
}
