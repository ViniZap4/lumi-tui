package i18n

// Clone / link-folder card and network errors (ui/clone.go).

const (
	CloneLocalBook        Key = "clone.local_book"
	CloneIncomplete       Key = "clone.incomplete"
	CloneHasFolder        Key = "clone.has_folder"
	CloneLinked           Key = "clone.linked"
	CloneDone             Key = "clone.done"
	CloneBooksYAML        Key = "clone.books_yaml"
	CloneCancelled        Key = "clone.cancelled"
	CloneSessionExpired   Key = "clone.session_expired"
	CloneErrNotFound      Key = "clone.err.not_found"
	CloneErrUnauthorized  Key = "clone.err.unauthorized"
	CloneErrTimeout       Key = "clone.err.timeout"
	CloneErrEpoch         Key = "clone.err.epoch"
	CloneErrForbidden     Key = "clone.err.forbidden"
	CloneErrMkdir         Key = "clone.err.mkdir"
	CloneErrVaultsYAML    Key = "clone.err.vaults_yaml"
	CloneErrTLS           Key = "clone.err.tls"
	CloneErrDNS           Key = "clone.err.dns"
	CloneErrUnreachable   Key = "clone.err.unreachable"
	CloneErrNoAnswer      Key = "clone.err.no_answer"
	CloneCloning          Key = "clone.cloning"
	CloneCancelling       Key = "clone.cancelling"
	CloneProgress         Key = "clone.progress"
	CloneVerbClone        Key = "clone.verb_clone"
	CloneHintClone        Key = "clone.hint_clone"
	CloneHintLink         Key = "clone.hint_link"
	CloneFoot             Key = "clone.foot"
	ClonePhaseConnecting  Key = "clone.phase.connecting"
	ClonePhaseDownloading Key = "clone.phase.downloading"
	ClonePhaseRegistering Key = "clone.phase.registering"
)

func init() {
	def(map[Key][2]string{
		CloneLocalBook:        {"%q é um livro local — não há o que clonar", "%q is a local book — nothing to clone"},
		CloneIncomplete:       {"%q tem uma ligação incompleta — religue com: lumi books link <pasta> --server %s", "%q has an incomplete link — relink with: lumi books link <folder> --server %s"},
		CloneHasFolder:        {"%q já tem pasta: %s", "%q already has a folder: %s"},
		CloneLinked:           {"%q ligado a %s", "%q linked to %s"},
		CloneDone:             {"%q clonado — %s em %s", "%q cloned — %s in %s"},
		CloneBooksYAML:        {"books.yaml não foi atualizado: %s", "books.yaml was not updated: %s"},
		CloneCancelled:        {"clone cancelado — nada foi registrado", "clone cancelled — nothing was registered"},
		CloneSessionExpired:   {"sua sessão expirou — entre de novo para clonar", "your session expired — sign in again to clone"},
		CloneErrNotFound:      {"este livro não está mais visível para esta conta", "this book is no longer visible to this account"},
		CloneErrUnauthorized:  {"o servidor recusou a sessão — entre de novo (ga)", "the server refused the session — sign in again (ga)"},
		CloneErrTimeout:       {"o clone demorou demais — tente de novo", "the clone took too long — try again"},
		CloneErrEpoch:         {"uma nota mudou de linhagem (crdt_epoch) durante o download — tente de novo", "a note changed lineage (crdt_epoch) during the download — try again"},
		CloneErrForbidden:     {"sem permissão para ler este livro", "no permission to read this book"},
		CloneErrMkdir:         {"não foi possível criar a pasta: %s", "could not create the folder: %s"},
		CloneErrVaultsYAML:    {"notas baixadas, mas vaults.yaml falhou: %s", "notes downloaded, but vaults.yaml failed: %s"},
		CloneErrTLS:           {"erro de TLS: certificado do servidor não confiável", "TLS error: the server certificate is not trusted"},
		CloneErrDNS:           {"servidor não encontrado (DNS)", "server not found (DNS)"},
		CloneErrUnreachable:   {"servidor inacessível — sem conexão", "server unreachable — no connection"},
		CloneErrNoAnswer:      {"o servidor não respondeu a tempo", "the server did not answer in time"},
		CloneCloning:          {"clonando %s", "cloning %s"},
		CloneCancelling:       {"cancelando", "cancelling"},
		CloneProgress:         {"  %d/%d notas", "  %d/%d notes"},
		CloneVerbClone:        {"clonar", "clone"},
		CloneHintClone:        {"pasta nova ou vazia — o livro abre ao terminar", "a new or empty folder — the book opens when done"},
		CloneHintLink:         {"uma pasta que já existe — as notas do servidor chegam pelo feed", "an existing folder — the server notes arrive through the feed"},
		CloneFoot:             {"⌃u limpa · ~ = sua pasta pessoal", "⌃u clears · ~ = your home folder"},
		ClonePhaseConnecting:  {"conectando", "connecting"},
		ClonePhaseDownloading: {"baixando", "downloading"},
		ClonePhaseRegistering: {"registrando", "registering"},
	})
}
