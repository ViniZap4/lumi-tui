package i18n

// Folder styles (docs/SPEC-CORES-TIPOS.md §7): the explorer picker
// (ui/folderstyle.go) and `lumi book folder-style` (alias `lumi folder style`, cmd_folder_style.go).

const (
	FsTone        Key = "fs.tone"
	FsIcon        Key = "fs.icon"
	FsInherit     Key = "fs.inherit"
	FsInheritYes  Key = "fs.inherit_yes"
	FsInheritNo   Key = "fs.inherit_no"
	FsOnlyFolders Key = "fs.only_folders"
	FsNeedManage  Key = "fs.need_manage"
	FsInvalid     Key = "fs.invalid"
	FsNotFollowed Key = "fs.not_followed"
	// writing .lumi/book.yaml (package bookyaml)
	BookYamlRefused    Key = "book_yaml.refused"
	BookYamlUnreadable Key = "book_yaml.unreadable"
	BookYamlBusy       Key = "book_yaml.busy"
	BookYamlReadOnly   Key = "book_yaml.read_only"
	BookYamlNoBook     Key = "book_yaml.no_book"
	BookYamlSeq        Key = "book_yaml.seq"
	FsLgChoose         Key = "fs.lg_choose"
	FsLgLine           Key = "fs.lg_line"
	FsLgApply          Key = "fs.lg_apply"
	FsLgClear          Key = "fs.lg_clear"
	FsLgInherit        Key = "fs.lg_inherit"
	FsToneNone         Key = "fs.tone_none"
	FsToneInk          Key = "fs.tone_ink"
	FsToneMuted        Key = "fs.tone_muted"
	FsTonePrimary      Key = "fs.tone_primary"
	FsToneSecondary    Key = "fs.tone_secondary"
	FsToneAccent       Key = "fs.tone_accent"
	FsToneSuccess      Key = "fs.tone_success"
	FsToneWarning      Key = "fs.tone_warning"
	FsToneDanger       Key = "fs.tone_danger"
	FsToneInfo         Key = "fs.tone_info"
	FsIconFolder       Key = "fs.icon_folder"
	FsIconStar         Key = "fs.icon_star"
	FsIconArchive      Key = "fs.icon_archive"
	FsIconInbox        Key = "fs.icon_inbox"
	FsIconPeople       Key = "fs.icon_people"
	FsIconCode         Key = "fs.icon_code"
	FsIconMedia        Key = "fs.icon_media"
	FsIconJournal      Key = "fs.icon_journal"
	PalFolderStyle     Key = "palette.folder_style"
	HelpFilesStyle     Key = "help.files.style"
	// CLI
	CliUsageFolder    Key = "cli.usage_folder"
	CliFolderNoPath   Key = "cli.folder_no_path"
	CliFolderNoChange Key = "cli.folder_no_change"
	CliFolderBadBool  Key = "cli.folder_bad_bool"
	CliFolderStyled   Key = "cli.folder_styled"
	CliFolderCleared  Key = "cli.folder_cleared"
	CliFolderNoFolder Key = "cli.folder_no_folder"
)

func init() {
	def(map[Key][2]string{
		FsTone:             {"Cor", "Colour"},
		FsIcon:             {"Ícone", "Icon"},
		FsInherit:          {"aplicar às subpastas: %s", "apply to subfolders: %s"},
		FsInheritYes:       {"sim", "yes"},
		FsInheritNo:        {"não", "no"},
		FsOnlyFolders:      {"Estilo só vale para pastas", "Styles apply to folders only"},
		FsNeedManage:       {"Só quem administra o livro muda o estilo das pastas", "Only book admins can change folder styles"},
		FsInvalid:          {"Estilo da pasta: %s", "Folder style: %s"},
		FsNotFollowed:      {"O estilo da pasta não acompanhou: %s", "The folder style did not follow: %s"},
		BookYamlRefused:    {"o lumi não edita %s como está escrito no .lumi/book.yaml (em uma linha, com âncora ou outro formato); o arquivo não foi alterado", "lumi does not edit %s as it is written in .lumi/book.yaml (on one line, with an anchor or another form); the file was not changed"},
		BookYamlUnreadable: {"o .lumi/book.yaml não pôde ser lido e não foi alterado: %s", ".lumi/book.yaml could not be read and was not changed: %s"},
		BookYamlBusy:       {"o .lumi/book.yaml está sendo alterado por outro programa; tente de novo", "another program is changing .lumi/book.yaml; try again"},
		BookYamlReadOnly:   {"o .lumi/book.yaml é somente leitura e não foi alterado", ".lumi/book.yaml is read-only and was not changed"},
		BookYamlNoBook:     {"a pasta do livro não existe", "the book's folder does not exist"},
		BookYamlSeq:        {"A numeração das issues não foi guardada (issues.seq): %s", "The issue numbering was not saved (issues.seq): %s"},
		FsLgChoose:         {"escolher", "choose"},
		FsLgLine:           {"cor/ícone", "colour/icon"},
		FsLgApply:          {"aplicar", "apply"},
		FsLgClear:          {"limpar", "clear"},
		FsLgInherit:        {"subpastas", "subfolders"},
		FsToneNone:         {"nenhuma", "none"},
		FsToneInk:          {"tinta", "ink"},
		FsToneMuted:        {"discreta", "muted"},
		FsTonePrimary:      {"primária", "primary"},
		FsToneSecondary:    {"secundária", "secondary"},
		FsToneAccent:       {"destaque", "accent"},
		FsToneSuccess:      {"sucesso", "success"},
		FsToneWarning:      {"aviso", "warning"},
		FsToneDanger:       {"perigo", "danger"},
		FsToneInfo:         {"informação", "info"},
		FsIconFolder:       {"pasta", "folder"},
		FsIconStar:         {"estrela", "star"},
		FsIconArchive:      {"arquivo", "archive"},
		FsIconInbox:        {"entrada", "inbox"},
		FsIconPeople:       {"pessoas", "people"},
		FsIconCode:         {"código", "code"},
		FsIconMedia:        {"mídia", "media"},
		FsIconJournal:      {"diário", "journal"},
		PalFolderStyle:     {"Estilo da pasta…", "Folder style…"},
		HelpFilesStyle:     {"estilo da pasta (cor e ícone)", "folder style (colour and icon)"},
		CliUsageFolder: {"uso: lumi book folder-style <livro>/<pasta> [--tone t] [--icon i] [--inherit=false | --no-inherit] [--json]\n       lumi book folder-style <livro>/<pasta> --clear\n  (alias: lumi folder style …)\n  tons: ink muted primary secondary accent success warning danger info (+ -strong), 1–6\n  ícones: folder folder.star folder.archive folder.inbox folder.people folder.code folder.media folder.journal\n",
			"usage: lumi book folder-style <book>/<folder> [--tone t] [--icon i] [--inherit=false | --no-inherit] [--json]\n       lumi book folder-style <book>/<folder> --clear\n  (alias: lumi folder style …)\n  tones: ink muted primary secondary accent success warning danger info (+ -strong), 1–6\n  icons: folder folder.star folder.archive folder.inbox folder.people folder.code folder.media folder.journal\n"},
		CliFolderNoPath:   {"diga a pasta: lumi book folder-style <livro>/<pasta>", "name the folder: lumi book folder-style <book>/<folder>"},
		CliFolderNoChange: {"nada a mudar: use --tone, --icon, --inherit ou --clear", "nothing to change: use --tone, --icon, --inherit or --clear"},
		CliFolderBadBool:  {"--inherit aceita true ou false, não %q", "--inherit takes true or false, not %q"},
		CliFolderStyled:   {"%s: %s\n", "%s: %s\n"},
		CliFolderCleared:  {"%s: sem estilo\n", "%s: no style\n"},
		CliFolderNoFolder: {"a pasta %s não existe em %s", "folder %s does not exist in %s"},
	})
}
