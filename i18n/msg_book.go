package i18n

// Book states and reasons (books/status.go, SPEC-LIVROS §4) and the
// book detail card (ui/books.go, ui/bookmeta.go).

const (
	BookStateLocal         Key = "book.state.local"
	BookStateSignIn        Key = "book.state.sign_in"
	BookStateError         Key = "book.state.error"
	BookStateOffline       Key = "book.state.offline"
	BookStateSyncing       Key = "book.state.syncing"
	BookStateReadOnly      Key = "book.state.read_only"
	BookStateUpToDate      Key = "book.state.up_to_date"
	BookReasonIncomplete   Key = "book.reason.incomplete"
	BookReasonRevoked      Key = "book.reason.revoked"
	BookReasonServerErrors Key = "book.reason.server_errors"
)

func init() {
	def(map[Key][2]string{
		BookStateLocal:         {"não ligado", "not linked"},
		BookStateSignIn:        {"precisa entrar", "sign-in needed"},
		BookStateError:         {"erro", "error"},
		BookStateOffline:       {"offline", "offline"},
		BookStateSyncing:       {"sincronizando", "syncing"},
		BookStateReadOnly:      {"somente leitura", "read-only"},
		BookStateUpToDate:      {"atualizado", "up to date"},
		BookReasonIncomplete:   {"ligação incompleta", "incomplete link"},
		BookReasonRevoked:      {"sem acesso a este livro", "no access to this book"},
		BookReasonServerErrors: {"o servidor está respondendo com erro", "the server is answering with errors"},
	})
}
