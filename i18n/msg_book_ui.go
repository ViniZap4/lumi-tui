package i18n

// Book details card, book rows and shared count nouns (ui/books.go, ui/bookmeta.go).

const (
	BookPendingOne     Key = "book.pending_one"
	BookPendingMany    Key = "book.pending_many"
	BookToastErr       Key = "book.toast_err"
	BookDetailsTitle   Key = "book.details_title"
	BookNotRegistered  Key = "book.not_registered"
	BookLinkHint       Key = "book.link_hint"
	BookRowState       Key = "book.row.state"
	BookRowReason      Key = "book.row.reason"
	BookRowFolder      Key = "book.row.folder"
	BookRowServer      Key = "book.row.server"
	BookRowAccount     Key = "book.row.account"
	BookRowRole        Key = "book.row.role"
	BookRetryIn        Key = "book.retry_in"
	BookRowSynced      Key = "book.row.synced"
	BookNever          Key = "book.never"
	BookRowAlternates  Key = "book.row.alternates"
	BookPendingOffline Key = "book.pending_offline"
	BookPendingSending Key = "book.pending_sending"
	BookRowPending     Key = "book.row.pending"
	BookAndMore        Key = "book.and_more"
	BookRowUnsent      Key = "book.row.unsent"
	BookUnsentReadOnly Key = "book.unsent_read_only"
	BookRowConflicts   Key = "book.row.conflicts"
	BookUnsentLeft     Key = "book.unsent_left"
	BookConflictCopy   Key = "book.conflict_copy"
	BookRowErrors      Key = "book.row.errors"
	BookSignInHint     Key = "book.sign_in_hint"
	BookRelinkHint     Key = "book.relink_hint"
	BookUnlinkHint     Key = "book.unlink_hint"
	BookAnyKeyCloses   Key = "book.any_key_closes"
	BookThisDevice     Key = "book.this_device"
	BookBadgeServer    Key = "book.badge.server"
	BookBadgeLocal     Key = "book.badge.local"
	BookNounNote       Key = "book.noun.note"
	BookNounNotes      Key = "book.noun.notes"
	BookNounBook       Key = "book.noun.book"
	BookNounBooks      Key = "book.noun.books"
	BookNounServer     Key = "book.noun.server"
	BookNounServers    Key = "book.noun.servers"
)

func init() {
	def(map[Key][2]string{
		BookPendingOne:     {"1 pendente", "1 pending"},
		BookPendingMany:    {"%d pendentes", "%d pending"},
		BookToastErr:       {"Livro: %s", "Book: %s"},
		BookDetailsTitle:   {"estado do livro", "book status"},
		BookNotRegistered:  {"Esta pasta não é um livro registrado.", "This folder is not a registered book."},
		BookLinkHint:       {"lumi books link <pasta>", "lumi books link <folder>"},
		BookRowState:       {"estado", "status"},
		BookRowReason:      {"motivo", "reason"},
		BookRowFolder:      {"pasta", "folder"},
		BookRowServer:      {"servidor", "server"},
		BookRowAccount:     {"conta", "account"},
		BookRowRole:        {"papel", "role"},
		BookRetryIn:        {" (nova tentativa em %s)", " (retrying in %s)"},
		BookRowSynced:      {"sincronizou", "synced"},
		BookNever:          {"nunca", "never"},
		BookRowAlternates:  {"alternativas", "alternates"},
		BookPendingOffline: {"enviadas quando voltar a conexão", "sent when the connection is back"},
		BookPendingSending: {"enviando", "sending"},
		BookRowPending:     {"pendentes", "pending"},
		BookAndMore:        {"… e mais %d", "… and %d more"},
		BookRowUnsent:      {"não enviadas", "unsent"},
		BookUnsentReadOnly: {"%d nota(s) — livro somente leitura", "%d note(s) — read-only book"},
		BookRowConflicts:   {"conflitos", "conflicts"},
		BookUnsentLeft:     {"%d nota(s) — ficaram como estão neste aparelho", "%d note(s) — left as they are on this device"},
		BookConflictCopy:   {"%s → sua versão em %s", "%s → your version in %s"},
		BookRowErrors:      {"erros", "errors"},
		BookSignInHint:     {"Entre em %s para sincronizar: lumi login %s", "Sign in to %s to sync: lumi login %s"},
		BookRelinkHint:     {"[Religar] lumi books link %s --server %s", "[Relink] lumi books link %s --server %s"},
		BookUnlinkHint:     {"[Remover da lista] lumi books unlink %s", "[Remove from the list] lumi books unlink %s"},
		BookAnyKeyCloses:   {"qualquer tecla fecha", "any key closes"},
		BookThisDevice:     {"este aparelho", "this device"},
		BookBadgeServer:    {"servidor", "server"},
		BookBadgeLocal:     {"local", "local"},
		BookNounNote:       {"nota", "note"},
		BookNounNotes:      {"notas", "notes"},
		BookNounBook:       {"livro", "book"},
		BookNounBooks:      {"livros", "books"},
		BookNounServer:     {"servidor", "server"},
		BookNounServers:    {"servidores", "servers"},
	})
}
