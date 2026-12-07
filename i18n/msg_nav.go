package i18n

// Navigation history notices (ui/nav.go, docs/SPEC-NAVEGACAO.md §1.3).

const (
	NavStart       Key = "nav.start"
	NavEnd         Key = "nav.end"
	NavStale       Key = "nav.stale"
	NavNothingHere Key = "nav.nothing_here"
)

func init() {
	def(map[Key][2]string{
		NavStart:       {"início do histórico", "start of history"},
		NavEnd:         {"fim do histórico", "end of history"},
		NavStale:       {"Nota removida", "Note removed"},
		NavNothingHere: {"nada para voltar aqui", "nothing to go back to here"},
	})
}
