package i18n

// books package: sync states (SPEC-LIVROS §6), their reasons and the
// alternate-servers banner.

const (
	CliBannerAlsoOn Key = "cli.banner.also_on"
)

func init() {
	def(map[Key][2]string{
		CliBannerAlsoOn: {"Este livro também está em %s. Ele sincroniza por %s.", "This book is also on %s. It syncs through %s."},
	})
}

const (
	CliBooksIDRequired Key = "cli.books.id_required"
	CliBooksExists     Key = "cli.books.exists"
	CliBooksVaultBound Key = "cli.books.vault_bound"
	CliBooksNoBookQ    Key = "cli.books.no_book_q"
	CliLinkmoveExists  Key = "cli.linkmove.exists"
	CliLinkmoveNoNote  Key = "cli.linkmove.no_note"
	CliLinkmoveChanged Key = "cli.linkmove.changed"
)

func init() {
	def(map[Key][2]string{
		CliBooksIDRequired: {"o id do livro é obrigatório", "book id is required"},
		CliBooksExists:     {"o livro %s já existe", "book %s already exists"},
		CliBooksVaultBound: {"o livro do servidor %s já está ligado a outro livro", "vault %s is already bound to another book"},
		CliBooksNoBookQ:    {"nenhum livro %q", "no book %q"},
		CliLinkmoveExists:  {"%s já existe", "%s already exists"},
		CliLinkmoveNoNote:  {"a nota %s não existe", "the note %s does not exist"},
		CliLinkmoveChanged: {"%s mudou durante a operação; tente de novo", "%s changed during the operation; try again"},
	})
}
