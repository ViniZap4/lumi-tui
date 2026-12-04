package i18n

// The book switcher (ui/switcher.go) and the book chip.

const (
	SwNewBook           Key = "sw.new_book"
	SwLinkFromServer    Key = "sw.link_from_server"
	SwAccounts          Key = "sw.accounts"
	SwNoBooks           Key = "sw.no_books"
	SwNewBookErr        Key = "sw.new_book_err"
	SwChipBooks         Key = "sw.chip_books"
	SwFilterPlaceholder Key = "sw.filter_placeholder"
	SwFilterEdit        Key = "sw.filter_edit"
	SwFilterIdle        Key = "sw.filter_idle"
	SwNoMatch           Key = "sw.no_match"
	SwThisDevice        Key = "sw.this_device"
	SwBadgeOpen         Key = "sw.badge.open"
	SwBadgeNoFolderKeys Key = "sw.badge.no_folder_keys"
	SwBadgeNoFolder     Key = "sw.badge.no_folder"
)

func init() {
	def(map[Key][2]string{
		SwNewBook:           {"Novo livro", "New book"},
		SwLinkFromServer:    {"Ligar livro de um servidor", "Link a book from a server"},
		SwAccounts:          {"Contas e servidores", "Accounts and servers"},
		SwNoBooks:           {"nenhum livro registrado (lumi books link <pasta>)", "no books registered (lumi books link <folder>)"},
		SwNewBookErr:        {"Novo livro: %s", "New book: %s"},
		SwChipBooks:         {"Livros", "Books"},
		SwFilterPlaceholder: {"filtrar livros ou contas", "filter books or accounts"},
		SwFilterEdit:        {"  / editar", "  / edit"},
		SwFilterIdle:        {" ⌕ / filtrar", " ⌕ / filter"},
		SwNoMatch:           {"  nenhum livro corresponde a “%s”", "  no book matches “%s”"},
		SwThisDevice:        {"Este aparelho", "This device"},
		SwBadgeOpen:         {"aberto", "open"},
		SwBadgeNoFolderKeys: {"sem pasta · c clonar · L ligar", "no folder · c clone · L link"},
		SwBadgeNoFolder:     {"sem pasta", "no folder"},
	})
}
