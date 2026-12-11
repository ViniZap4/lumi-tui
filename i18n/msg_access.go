package i18n

// Access level, read-only seal and Início's book actions
// (docs/SPEC-PARTE2.md §2.1, §2.2; LUMI-144, LUMI-165).

const (
	AccessMirror     Key = "access.mirror"
	AccessComments   Key = "access.comments"
	AccessRead       Key = "access.read"
	AccessEdit       Key = "access.edit"
	AccessAdmin      Key = "access.admin"
	AccessReadOnly   Key = "access.read_only"
	AccessMenuLine   Key = "access.menu_line"
	AccessMenuNoRole Key = "access.menu_line_no_role"
	PalNewBook       Key = "pal.new_book"
	PalLinkBook      Key = "pal.link_book"
	LgLinkBook       Key = "legend.link_book"
	LgAccountsSrv    Key = "legend.accounts_servers"
	LgAgenda         Key = "legend.agenda"
)

func init() {
	def(map[Key][2]string{
		AccessMirror:     {"espelho", "mirror"},
		AccessComments:   {"comentários", "comments"},
		AccessRead:       {"leitura", "read"},
		AccessEdit:       {"edição", "edit"},
		AccessAdmin:      {"admin", "admin"},
		AccessReadOnly:   {"Somente leitura", "Read-only"},
		AccessMenuLine:   {"Acesso: %s (%s)", "Access: %s (%s)"},
		AccessMenuNoRole: {"Acesso: %s", "Access: %s"},
		PalNewBook:       {"Novo livro", "New book"},
		PalLinkBook:      {"Ligar livro de um servidor", "Link a book from a server"},
		LgLinkBook:       {"ligar livro", "link book"},
		LgAccountsSrv:    {"contas e servidores", "accounts and servers"},
		LgAgenda:         {"agenda", "agenda"},
	})
}
