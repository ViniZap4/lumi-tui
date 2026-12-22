package i18n

// Settings screen (ui/keys_config.go, ui/view_config.go).

const (
	SetLanguage            Key = "set.language"
	SetLangAuto            Key = "set.lang_auto"
	SetLanguageDesc        Key = "set.language_desc"
	SetLicense             Key = "set.license"
	SetLicenseDesc         Key = "set.license_desc"
	SetResults             Key = "set.results"
	SetOneResult           Key = "set.one_result"
	SetSample              Key = "set.sample"
	SetRulesCount          Key = "set.rules_count"
	SetStatusesCount       Key = "set.statuses_count"
	SetMappingsCount       Key = "set.mappings_count"
	SetErrorsCount         Key = "set.errors_count"
	SetSecGeneral          Key = "set.sec_general"
	SetSecAppearance       Key = "set.sec_appearance"
	SetSecEditor           Key = "set.sec_editor"
	SetSecReading          Key = "set.sec_reading"
	SetSecKeyboard         Key = "set.sec_keyboard"
	SetSecBooks            Key = "set.sec_books"
	SetSecSync             Key = "set.sec_sync"
	SetSecAI               Key = "set.sec_a_i"
	SetSecAbout            Key = "set.sec_about"
	SetOff                 Key = "set.off"
	SetOn                  Key = "set.on"
	SetExtEditorDesc       Key = "set.ext_editor_desc"
	SetExtEditorEnvDesc1   Key = "set.ext_editor_env_desc1"
	SetExtEditorEnvDesc2   Key = "set.ext_editor_env_desc2"
	SetOnLaunch            Key = "set.on_launch"
	SetHome                Key = "set.home"
	SetLastBookNote        Key = "set.last_book_note"
	SetOnLaunchDesc        Key = "set.on_launch_desc"
	SetOnBookOpen          Key = "set.on_book_open"
	SetRoot                Key = "set.root"
	SetLastNoteFolder      Key = "set.last_note_folder"
	SetLastNote            Key = "set.last_note"
	SetOnBookOpenDesc      Key = "set.on_book_open_desc"
	SetTheme               Key = "set.theme"
	SetAutomatic           Key = "set.automatic"
	SetDark                Key = "set.dark"
	SetLight               Key = "set.light"
	SetThemeDesc           Key = "set.theme_desc"
	SetDarkTheme           Key = "set.dark_theme"
	SetDarkThemeDesc       Key = "set.dark_theme_desc"
	SetLightTheme          Key = "set.light_theme"
	SetLightThemeDesc      Key = "set.light_theme_desc"
	SetBackground          Key = "set.background"
	SetBgTerminal          Key = "set.bg_terminal"
	SetBgTheme             Key = "set.bg_theme"
	SetBackgroundDesc      Key = "set.background_desc"
	SetMotion              Key = "set.motion"
	SetMotionFull          Key = "set.motion_full"
	SetMotionReduced       Key = "set.motion_reduced"
	SetMotionDesc          Key = "set.motion_desc"
	SetLegend              Key = "set.legend"
	SetLegendDesc          Key = "set.legend_desc"
	SetZen                 Key = "set.zen"
	SetZenDesc             Key = "set.zen_desc"
	SetDefaultEditor       Key = "set.default_editor"
	SetEditorInternal      Key = "set.editor_internal"
	SetEditorExternal      Key = "set.editor_external"
	SetDefaultEditorDesc   Key = "set.default_editor_desc"
	SetExtEditor           Key = "set.ext_editor"
	SetAutosave            Key = "set.autosave"
	SetAutosaveDesc        Key = "set.autosave_desc"
	SetClipboard           Key = "set.clipboard"
	SetClipboardDesc       Key = "set.clipboard_desc"
	SetLineNumbers         Key = "set.line_numbers"
	SetLineNumbersDesc     Key = "set.line_numbers_desc"
	SetCursorBlock         Key = "set.cursor_block"
	SetCursorUnderline     Key = "set.cursor_underline"
	SetCursorBar           Key = "set.cursor_bar"
	SetCursorDesc          Key = "set.cursor_desc"
	SetLinkFormat          Key = "set.link_format"
	SetLinkMarkdown        Key = "set.link_markdown"
	SetLinkWiki            Key = "set.link_wiki"
	SetLinkFormatDesc      Key = "set.link_format_desc"
	SetOpenIn              Key = "set.open_in"
	SetSource              Key = "set.source"
	SetOpenInDesc          Key = "set.open_in_desc"
	SetPreviewCol          Key = "set.preview_col"
	SetPreviewColDesc      Key = "set.preview_col_desc"
	SetHidden              Key = "set.hidden"
	SetHiddenDesc          Key = "set.hidden_desc"
	SetProjFolders         Key = "set.proj_folders"
	SetProjFoldersDesc     Key = "set.proj_folders_desc"
	SetSearch              Key = "set.search"
	SetSearchFilename      Key = "set.search_filename"
	SetSearchContent       Key = "set.search_content"
	SetSearchDesc          Key = "set.search_desc"
	SetEscape              Key = "set.escape"
	SetNoneF               Key = "set.none_f"
	SetEscapeDesc          Key = "set.escape_desc"
	SetEscapeTimeout       Key = "set.escape_timeout"
	SetEscapeTimeoutDesc   Key = "set.escape_timeout_desc"
	SetVimrc               Key = "set.vimrc"
	SetVimrcDesc           Key = "set.vimrc_desc"
	SetVimrcEdit           Key = "set.vimrc_edit"
	SetVimrcEditDesc       Key = "set.vimrc_edit_desc"
	SetPaneNav             Key = "set.pane_nav"
	SetPaneNavDesc         Key = "set.pane_nav_desc"
	SetMouse               Key = "set.mouse"
	SetMouseDesc           Key = "set.mouse_desc"
	SetAllKeys             Key = "set.all_keys"
	SetAllKeysDesc         Key = "set.all_keys_desc"
	SetAITokens            Key = "set.a_i_tokens"
	SetAITokensDesc        Key = "set.a_i_tokens_desc"
	SetAIPending           Key = "set.a_i_pending"
	SetAIPendingDesc       Key = "set.a_i_pending_desc"
	SetAIPolicy            Key = "set.a_i_policy"
	SetAIPolicyCmd         Key = "set.a_i_policy_cmd"
	SetAIPolicyDesc        Key = "set.a_i_policy_desc"
	SetVersion             Key = "set.version"
	SetVersionDesc         Key = "set.version_desc"
	SetColors              Key = "set.colors"
	SetColorsDesc          Key = "set.colors_desc"
	SetConfigFile          Key = "set.config_file"
	SetConfigFileDesc      Key = "set.config_file_desc"
	SetAccounts            Key = "set.accounts"
	SetAccountsDesc        Key = "set.accounts_desc"
	SetBooksDir            Key = "set.books_dir"
	SetBooksDirDesc        Key = "set.books_dir_desc"
	SetLocalFolder         Key = "set.local_folder"
	SetServerPrefix        Key = "set.server_prefix"
	SetLocalBook           Key = "set.local_book"
	SetThisBook            Key = "set.this_book"
	SetOpenNow             Key = "set.open_now"
	SetRulesInvalid        Key = "set.rules_invalid"
	SetWholeBook           Key = "set.whole_book"
	SetNoTemplate          Key = "set.no_template"
	SetEditInBookSettings  Key = "set.edit_in_book_settings"
	SetEditInBookYaml      Key = "set.edit_in_book_yaml"
	SetRulesDesc           Key = "set.rules_desc"
	SetBookYamlInvalid     Key = "set.book_yaml_invalid"
	SetTemplatesFolder     Key = "set.templates_folder"
	SetTemplatesFolderDesc Key = "set.templates_folder_desc"
	SetFolderRules         Key = "set.folder_rules"
	SetTaskStatuses        Key = "set.task_statuses"
	SetTaskStatusesDesc    Key = "set.task_statuses_desc"
	SetEditBookYaml        Key = "set.edit_book_yaml"
	SetEditBookYamlDesc    Key = "set.edit_book_yaml_desc"
	SetSyncHow             Key = "set.sync_how"
	SetSyncAuto            Key = "set.sync_auto"
	SetSyncHowDesc         Key = "set.sync_how_desc"
	SetStateNow            Key = "set.state_now"
	SetNever               Key = "set.never"
	SetSyncLast            Key = "set.sync_last"
	SetSyncLastDesc        Key = "set.sync_last_desc"
	SetSyncPending         Key = "set.sync_pending"
	SetSyncPendingDesc     Key = "set.sync_pending_desc"
	SetSyncForce           Key = "set.sync_force"
	SetSyncForceDesc       Key = "set.sync_force_desc"
	SetNoColorEnv          Key = "set.no_color_env"
	SetColors256           Key = "set.colors256"
	SetColors16            Key = "set.colors16"
	SetNoColor             Key = "set.no_color"
	SetSaved               Key = "set.saved"
	SetNoDefault           Key = "set.no_default"
	SetAlreadyDefault      Key = "set.already_default"
	SetDefaultRestored     Key = "set.default_restored"
	SetSaveFailed          Key = "set.save_failed"
	SetErrCommand          Key = "set.err_command"
	SetErrNotInPath        Key = "set.err_not_in_path"
	SetErrSeqLen           Key = "set.err_seq_len"
	SetErrSeqMax           Key = "set.err_seq_max"
	SetErrSeqNotation      Key = "set.err_seq_notation"
	SetErrSeqVisible       Key = "set.err_seq_visible"
	SetErrSeqCount         Key = "set.err_seq_count"
	SetErrFolder           Key = "set.err_folder"
	SetErrDotDot           Key = "set.err_dot_dot"
	SetErrNumber           Key = "set.err_number"
	SetErrControl          Key = "set.err_control"
	SetErrRejected         Key = "set.err_rejected"
	SetErrUnreadable       Key = "set.err_unreadable"
	SetErrNotWritten       Key = "set.err_not_written"
	SetErrCopyNotWritten   Key = "set.err_copy_not_written"
	SetErrRange            Key = "set.err_range"
	SetErrNoHome           Key = "set.err_no_home"
	SetFileReloaded        Key = "set.file_reloaded"
	SetVimrcMissing        Key = "set.vimrc_missing"
	SetVimrcNow            Key = "set.vimrc_now"
	SetTitle               Key = "set.title"
	SetFilterLabel         Key = "set.filter_label"
	SetEscClears           Key = "set.esc_clears"
	SetSlashFilter         Key = "set.slash_filter"
	SetNoMatch             Key = "set.no_match"
	SetDotOn               Key = "set.dot_on"
	SetDotOff              Key = "set.dot_off"
	SetOpenArrow           Key = "set.open_arrow"
	SetDefaultLabel        Key = "set.default_label"
	SetChanged             Key = "set.changed"
	SetReadOnly            Key = "set.read_only"
	SetEditHint            Key = "set.edit_hint"
	SetConfirmOne          Key = "set.confirm_one"
	SetConfirmSection      Key = "set.confirm_section"
	SetNothingToReset      Key = "set.nothing_to_reset"
	SetNothingToUndo       Key = "set.nothing_to_undo"
	SetNothingToRedo       Key = "set.nothing_to_redo"
	SetUndone              Key = "set.undone"
	SetRedone              Key = "set.redone"
	SetSrcDefault          Key = "set.src_default"
	SetSrcDevice           Key = "set.src_device"
	SetScopeNote           Key = "set.scope_note"
	SetUnknownSetting      Key = "set.unknown_setting"
	SetPalPrefix           Key = "set.pal_prefix"
	SetPalSet              Key = "set.pal_set"
	SetStepperHint         Key = "set.stepper_hint"
	SetSectionCount        Key = "set.section_count"
	SetDevOnlyBook         Key = "set.dev_only_book"
	SetOnlyOnApps          Key = "set.only_on_apps"
	SetCmdSection          Key = "set.cmd_section"
	SetAutosaveMsDesc      Key = "set.autosave_ms_desc"
	SetPreviewLinesDesc    Key = "set.preview_lines_desc"
	SetWebOriginsDesc      Key = "set.web_origins_desc"
)

func init() {
	def(map[Key][2]string{
		SetLanguage:            {"Idioma / Language", "Idioma / Language"},
		SetLangAuto:            {"Automático", "Automatic"},
		SetLanguageDesc:        {"Automático segue o idioma do sistema (LANG): português quando ele começa com pt, senão inglês. Muda na hora.", "Automatic follows the system language (LANG): Portuguese when it starts with pt, else English. Applies at once."},
		SetLicense:             {"Licença", "License"},
		SetLicenseDesc:         {"lumi é software livre, sob a GNU Affero General Public License 3.0.", "lumi is free software under the GNU Affero General Public License 3.0."},
		SetResults:             {"%d resultado(s) para “%s”", "%d results for “%s”"},
		SetOneResult:           {"1 resultado para “%s”", "1 result for “%s”"},
		SetSample:              {"## Amostra\n\nTexto com **negrito**, *itálico*, `código` e um [[link]].\n\n- [ ] uma tarefa\n- [x] uma feita\n\n> [!note] Nota\n> Um destaque.", "## Sample\n\nText with **bold**, *italic*, `code` and a [[link]].\n\n- [ ] a task\n- [x] a done one\n\n> [!note] Note\n> A callout."},
		SetSecGeneral:          {"Geral", "General"},
		SetSecAppearance:       {"Aparência", "Appearance"},
		SetSecEditor:           {"Editor", "Editor"},
		SetSecReading:          {"Leitura", "Reading"},
		SetSecKeyboard:         {"Teclado e Vim", "Keyboard and Vim"},
		SetSecBooks:            {"Livros e contas", "Books and accounts"},
		SetSecSync:             {"Sincronização", "Sync"},
		SetSecAI:               {"IA", "AI"},
		SetSecAbout:            {"Sobre", "About"},
		SetOff:                 {"desligado", "off"},
		SetOn:                  {"ligado", "on"},
		SetExtEditorDesc:       {"Comando para `E` e para o editor padrão externo. $EDITOR, quando definido, tem prioridade.", "Command for `E` and for the external default editor. $EDITOR, when set, takes priority."},
		SetExtEditorEnvDesc1:   {"Comando para `E` e o editor externo. Agora $EDITOR=", "Command for `E` and the external editor. Right now $EDITOR="},
		SetExtEditorEnvDesc2:   {" tem prioridade sobre este.", " takes priority over this one."},
		SetOnLaunch:            {"Ao abrir o lumi", "When lumi opens"},
		SetHome:                {"Início", "Home"},
		SetLastBookNote:        {"Último livro e nota", "Last book and note"},
		SetOnLaunchDesc:        {"O que `lumi` sem argumentos abre. Início mostra hoje, as notas recentes e os livros. Um link sempre abre a nota.", "What `lumi` with no arguments opens. Home shows today, recent notes and the books. A link always opens the note."},
		SetOnBookOpen:          {"Ao abrir um livro", "When a book opens"},
		SetRoot:                {"Raiz", "Root"},
		SetLastNoteFolder:      {"Pasta da última nota", "Last note's folder"},
		SetLastNote:            {"Última nota", "Last note"},
		SetOnBookOpenDesc:      {"Raiz: o explorador na raiz do livro. Pasta: na pasta da última nota, com ela marcada. Última nota: a nota e as divisões.", "Root: the explorer at the book root. Folder: in the last note's folder, with that note selected. Last note: the note and its splits."},
		SetTheme:               {"Tema", "Theme"},
		SetAutomatic:           {"automático", "automatic"},
		SetDark:                {"escuro", "dark"},
		SetLight:               {"claro", "light"},
		SetThemeDesc:           {"Automático segue o fundo do terminal: escuro usa o tema escuro, claro o tema claro.", "Automatic follows the terminal background: dark uses the dark theme, light the light theme."},
		SetDarkTheme:           {"Tema escuro", "Dark theme"},
		SetDarkThemeDesc:       {"Usado no modo escuro. A tela muda enquanto você passa pelos temas; cada um fica salvo.", "Used in dark mode. The screen changes as you step through the themes; each one is saved."},
		SetLightTheme:          {"Tema claro", "Light theme"},
		SetLightThemeDesc:      {"Usado no modo claro. A tela muda enquanto você passa pelos temas; cada um fica salvo.", "Used in light mode. The screen changes as you step through the themes; each one is saved."},
		SetBackground:          {"Fundo", "Background"},
		SetBgTerminal:          {"do terminal", "the terminal's"},
		SetBgTheme:             {"do tema", "the theme's"},
		SetBackgroundDesc:      {"Quem pinta a tela. Automático: o fundo do terminal, salvo se o tema pedir o dele. Do tema: sempre o do tema.", "Who paints the screen. Automatic: the terminal's background, unless the theme asks for its own. The theme's: always the theme's."},
		SetMotion:              {"Movimento", "Motion"},
		SetMotionFull:          {"completo", "full"},
		SetMotionReduced:       {"reduzido", "reduced"},
		SetMotionDesc:          {"Reduzido tira as molas e as animações. --reduce-motion e REDUCE_MOTION também reduzem.", "Reduced removes the springs and animations. --reduce-motion and REDUCE_MOTION reduce it too."},
		SetLegend:              {"Legenda de comandos", "Command legend"},
		SetLegendDesc:          {"Uma linha acima da barra de status com as teclas do que você está fazendo agora. `?` mostra todas.", "A line above the status bar with the keys for what you are doing now. `?` shows them all."},
		SetZen:                 {"Modo zen", "Zen mode"},
		SetZenDesc:             {"Sem legenda nem barra de status em repouso; elas voltam quando você precisa. `Space z` alterna.", "No legend or status bar at rest; they come back when you need them. `Space z` toggles it."},
		SetDefaultEditor:       {"Editor padrão", "Default editor"},
		SetEditorInternal:      {"interno (vim)", "built-in (vim)"},
		SetEditorExternal:      {"externo", "external"},
		SetDefaultEditorDesc:   {"O que `i` e `e` usam para editar. `E` sempre abre o editor externo.", "What `i` and `e` use to edit. `E` always opens the external editor."},
		SetExtEditor:           {"Editor externo", "External editor"},
		SetAutosave:            {"Salvar sozinho", "Autosave"},
		SetAutosaveDesc:        {"O editor interno salva cerca de 1 s depois da última tecla. Desligado: salve com :w.", "The built-in editor saves about 1 s after the last key. Off: save with :w."},
		SetClipboard:           {"Área de transferência", "Clipboard"},
		SetClipboardDesc:       {"`y` e `d` também vão para a área de transferência do sistema.", "`y` and `d` also go to the system clipboard."},
		SetLineNumbers:         {"Números de linha", "Line numbers"},
		SetLineNumbersDesc:     {"Números na margem do editor interno. `set number` no vimrc também liga.", "Numbers in the built-in editor's gutter. `set number` in the vimrc turns them on too."},
		SetCursorBlock:         {"bloco", "block"},
		SetCursorUnderline:     {"sublinhado", "underline"},
		SetCursorBar:           {"barra", "bar"},
		SetCursorDesc:          {"Forma do cursor no modo normal. No modo inserção ele vira barra, como no vim.", "Cursor shape in normal mode. In insert mode it becomes a bar, as in vim."},
		SetLinkFormat:          {"Formato dos links", "Link format"},
		SetLinkMarkdown:        {"Markdown — caminho explícito", "Markdown — explicit path"},
		SetLinkWiki:            {"Wikilink — estilo Obsidian", "Wikilink — Obsidian style"},
		SetLinkFormatDesc:      {"Como ficam os links que o lumi escreve (mover nota, modelos, copiar link). Markdown é o recomendado.", "How the links lumi writes look (moving a note, templates, copy link). Markdown is recommended."},
		SetOpenIn:              {"Abrir uma nota mostra", "Opening a note shows"},
		SetSource:              {"Source", "Source"},
		SetOpenInDesc:          {"O que ⏎ numa nota abre. Leitura desenha o markdown; Source mostra o texto cru no editor.", "What ⏎ on a note opens. Reading draws the markdown; Source shows the raw text in the editor."},
		SetPreviewCol:          {"Coluna de prévia", "Preview column"},
		SetPreviewColDesc:      {"A prévia da nota marcada no explorador. `zp` alterna só nesta sessão.", "The preview of the note selected in the explorer. `zp` toggles it for this session only."},
		SetHidden:              {"Arquivos ocultos", "Hidden files"},
		SetProjFolders:         {"Mostrar pastas de projetos", "Show project folders"},
		SetProjFoldersDesc:     {"Mostra Issues, Ciclos e Releases no explorador (ocultas por padrão).", "Shows Issues, Ciclos and Releases in the explorer (hidden by default)."},
		SetHiddenDesc:          {"Mostra pastas e arquivos que começam com ponto. `.` alterna no explorador.", "Shows folders and files that start with a dot. `.` toggles it in the explorer."},
		SetSearch:              {"Busca padrão", "Default search"},
		SetSearchFilename:      {"nome do arquivo", "file name"},
		SetSearchContent:       {"conteúdo", "content"},
		SetSearchDesc:          {"Onde a busca procura primeiro. Tab troca dentro da busca.", "Where search looks first. Tab switches inside search."},
		SetEscape:              {"Sair do modo inserção com", "Leave insert mode with"},
		SetNoneF:               {"nenhuma", "none"},
		SetEscapeDesc:          {"Duas a quatro letras digitadas rápido no modo inserção valem Esc. Separe com vírgula: jj,jk.", "Two to four letters typed quickly in insert mode count as Esc. Separate them with commas: jj,jk."},
		SetEscapeTimeout:       {"Tempo da sequência", "Sequence timeout"},
		SetEscapeTimeoutDesc:   {"Quanto a segunda letra da sequência pode demorar (100 a 1000 ms).", "How long the sequence's second letter may take (100 to 1000 ms)."},
		SetVimrc:               {"Usar o vimrc", "Use the vimrc"},
		SetVimrcDesc:           {"~/.config/lumi/vimrc, um subconjunto seguro: lido, nunca executado. ", "~/.config/lumi/vimrc, a safe subset: read, never executed. "},
		SetVimrcEdit:           {"Editar o vimrc", "Edit the vimrc"},
		SetVimrcEditDesc:       {"Abre ~/.config/lumi/vimrc no editor externo; ao voltar, os mapeamentos valem na hora.", "Opens ~/.config/lumi/vimrc in the external editor; when you come back, the mappings apply at once."},
		SetPaneNav:             {"Ctrl-h/j/k/l entre painéis", "Ctrl-h/j/k/l between panes"},
		SetPaneNavDesc:         {"Move o foco entre divisões e colunas como janelas do vim. `Ctrl-w h/j/k/l` sempre funciona.", "Moves focus between splits and columns like vim windows. `Ctrl-w h/j/k/l` always works."},
		SetMouse:               {"Mouse", "Mouse"},
		SetMouseDesc:           {"Clique, roda e duplo clique. Desligado, o terminal volta a selecionar texto.", "Click, wheel and double-click. Off, the terminal selects text again."},
		SetAllKeys:             {"Todas as teclas", "All keys"},
		SetAllKeysDesc:         {"O mapa completo, o mesmo de `?`.", "The full map, the same as `?`."},
		SetAITokens:            {"Tokens de agente", "Agent tokens"},
		SetAITokensDesc:        {"Crie, liste e revogue tokens lpk_ para o Claude Code e outros agentes (lumi ai token create).", "Create, list and revoke lpk_ tokens for Claude Code and other agents (lumi ai token create)."},
		SetAIPending:           {"Aprovações", "Approvals"},
		SetAIPendingDesc:       {"Escritas de agentes que esperam uma pessoa. Aprove com lumi ai approve <id> num terminal.", "Agent writes waiting for a person. Approve with lumi ai approve <id> in a terminal."},
		SetAIPolicy:            {"Política do livro", "Book policy"},
		SetAIPolicyCmd:         {"lumi ai policy <livro>", "lumi ai policy <book>"},
		SetAIPolicyDesc:        {"off, read ou on por livro (admin do livro). Consentimentos: lumi ai consent list.", "off, read or on per book (the book's admin). Consents: lumi ai consent list."},
		SetVersion:             {"Versão", "Version"},
		SetVersionDesc:         {"lumi no terminal. `lumi --version` mostra o mesmo.", "lumi in the terminal. `lumi --version` shows the same."},
		SetColors:              {"Cores", "Colors"},
		SetColorsDesc:          {"O que o terminal oferece. NO_COLOR deixa só negrito, sublinhado e inverso.", "What the terminal offers. NO_COLOR leaves only bold, underline and reverse."},
		SetConfigFile:          {"Arquivo de ajustes", "Settings file"},
		SetConfigFileDesc:      {"Abre o config.yaml no editor externo. Só o terminal usa este arquivo; o app do Mac tem o apple.yaml.", "Opens config.yaml in the external editor. Only the terminal uses this file; the Mac app has apple.yaml."},
		SetAccounts:            {"Contas e servidores", "Accounts and servers"},
		SetAccountsDesc:        {"Entrar, sair e ver o estado de cada servidor. O mesmo de `ga`.", "Sign in, sign out and see each server's state. The same as `ga`."},
		SetBooksDir:            {"Pasta dos livros", "Books folder"},
		SetBooksDirDesc:        {"Onde um livro clonado de um servidor ganha a sua pasta (<pasta>/<nome>).", "Where a book cloned from a server gets its folder (<folder>/<name>)."},
		SetLocalFolder:         {"pasta local", "local folder"},
		SetServerPrefix:        {"servidor ", "server "},
		SetLocalBook:           {"livro local", "local book"},
		SetThisBook:            {"Este livro", "This book"},
		SetOpenNow:             {"Aberto agora · ", "Open now · "},
		SetRulesInvalid:        {"inválidas", "invalid"},
		SetWholeBook:           {"(livro todo)", "(whole book)"},
		SetNoTemplate:          {"sem modelo", "no template"},
		SetEditInBookSettings:  {"Edite em Configurações do livro → Pastas (web ou Mac).", "Edit in Book settings → Folders (web or Mac)."},
		SetEditInBookYaml:      {"Edite em .lumi/book.yaml (abaixo).", "Edit in .lumi/book.yaml (below)."},
		SetRulesDesc:           {"Pastas cujas notas novas usam um modelo e um padrão de nome. ", "Folders whose new notes use a template and a name pattern. "},
		SetBookYamlInvalid:     {"O .lumi/book.yaml não é válido: ", "The .lumi/book.yaml is not valid: "},
		SetTemplatesFolder:     {"Pasta de modelos", "Templates folder"},
		SetTemplatesFolderDesc: {"Onde ficam os modelos deste livro (`Space n t` cria uma nota a partir de um). ", "Where this book's templates live (`Space n t` creates a note from one). "},
		SetFolderRules:         {"Regras de pasta", "Folder rules"},
		SetTaskStatuses:        {"Marcações de tarefa", "Task statuses"},
		SetTaskStatusesDesc:    {". O que `gS` oferece; as do livro: lumi task statuses.", ". What `gS` offers; the book's: lumi task statuses."},
		SetEditBookYaml:        {"Editar .lumi/book.yaml", "Edit .lumi/book.yaml"},
		SetEditBookYamlDesc:    {"As configurações deste livro local (modelos, regras de pasta, marcações) no editor externo.", "This local book's settings (templates, folder rules, statuses) in the external editor."},
		SetSyncHow:             {"Como sincroniza", "How it syncs"},
		SetSyncAuto:            {"sozinho", "on its own"},
		SetSyncHowDesc:         {"Livros ligados recebem mudanças do servidor na hora e enviam cada nota salva. `gs` mostra o estado.", "Linked books get the server's changes at once and send every saved note. `gs` shows the state."},
		SetStateNow:            {"O estado agora.", "The state right now."},
		SetNever:               {"nunca", "never"},
		SetSyncLast:            {"Última sincronização", "Last sync"},
		SetSyncLastDesc:        {"Quando o livro alcançou o servidor pela última vez.", "When the book last caught up with the server."},
		SetSyncPending:         {"Pendentes", "Pending"},
		SetSyncPendingDesc:     {"Notas salvas aqui que ainda não chegaram ao servidor. Elas vão sozinhas quando a conexão volta.", "Notes saved here that have not reached the server yet. They go on their own when the connection comes back."},
		SetSyncForce:           {"Forçar agora", "Force now"},
		SetSyncForceDesc:       {"Busca e envia tudo de uma vez, pela linha de comando.", "Fetches and sends everything at once, from the command line."},
		SetNoColorEnv:          {"sem cor (NO_COLOR)", "no color (NO_COLOR)"},
		SetColors256:           {"256 cores", "256 colors"},
		SetColors16:            {"16 cores", "16 colors"},
		SetNoColor:             {"sem cor", "no color"},
		SetSaved:               {"salvo", "saved"},
		SetNoDefault:           {"isto não tem padrão", "this has no default"},
		SetAlreadyDefault:      {"já está no padrão", "already at the default"},
		SetDefaultRestored:     {"padrão restaurado", "default restored"},
		SetSaveFailed:          {"não foi possível salvar: ", "could not save: "},
		SetErrCommand:          {"escreva um comando, por exemplo nvim", "type a command, for example nvim"},
		SetErrNotInPath:        {"não encontrei %q no PATH", "%q is not in PATH"},
		SetErrSeqLen:           {"“%s”: use de 2 a 4 letras, como jk", "“%s”: use 2 to 4 letters, like jk"},
		SetErrSeqMax:           {"“%s”: no máximo 4 letras", "“%s”: at most 4 letters"},
		SetErrSeqNotation:      {"“%s”: sem notação de tecla (<…>)", "“%s”: no key notation (<…>)"},
		SetErrSeqVisible:       {"“%s”: só letras e sinais visíveis", "“%s”: only visible letters and signs"},
		SetErrSeqCount:         {"no máximo 8 sequências", "at most 8 sequences"},
		SetErrFolder:           {"escreva uma pasta, por exemplo ~/lumi", "type a folder, for example ~/lumi"},
		SetErrDotDot:           {"sem .. no caminho", "no .. in the path"},
		SetErrNumber:           {"escreva um número", "type a number"},
		SetErrControl:          {"não use caracteres de controle", "do not use control characters"},
		SetErrUnreadable:       {"o settings.yaml não pôde ser lido e não foi alterado; as mudanças ficam só no config.yaml", "settings.yaml could not be read and was not changed; changes stay in config.yaml only"},
		SetErrNotWritten:       {"não foi possível atualizar os arquivos de configuração: ", "could not update the settings files: "},
		SetErrCopyNotWritten:   {"o config.yaml não pôde ser atualizado. As mudanças ficam no settings.yaml, mas uma configuração que você voltar ao padrão no Mac pode ter aqui o valor antigo de novo", "config.yaml could not be updated. Changes are kept in settings.yaml, but a setting you put back to its default on the Mac may get its old value again here"},
		SetErrRejected:         {"valor não aceito em %s; o anterior foi mantido", "value not accepted for %s; the previous one was kept"},
		SetErrRange:            {"de %d a %d %s", "%d to %d %s"},
		SetErrNoHome:           {"sem pasta pessoal: não há config.yaml", "no home folder: there is no config.yaml"},
		SetFileReloaded:        {"arquivo relido", "file reloaded"},
		SetVimrcMissing:        {"Ainda não existe", "Does not exist yet"},
		SetVimrcNow:            {"Agora: ", "Now: "},
		SetTitle:               {" Ajustes", " Settings"},
		SetFilterLabel:         {"filtro: ", "filter: "},
		SetEscClears:           {"  Esc limpa", "  Esc clears"},
		SetSlashFilter:         {"/ filtrar", "/ filter"},
		SetNoMatch:             {"Nenhum ajuste com esse nome. Esc limpa o filtro.", "No setting by that name. Esc clears the filter."},
		SetDotOn:               {"● ligado", "● on"},
		SetDotOff:              {"○ desligado", "○ off"},
		SetOpenArrow:           {"abrir ›", "open ›"},
		SetDefaultLabel:        {"padrão: ", "default: "},
		SetChanged:             {" · • alterado, R restaura", " · • changed, R restores"},
		SetReadOnly:            {"só leitura", "read-only"},
		SetEditHint:            {"⏎ salva · Esc cancela", "⏎ saves · Esc cancels"},
		SetConfirmOne:          {"Restaurar “%s” ao padrão?  y confirma · n cancela", "Reset “%s” to its default?  y confirms · n cancels"},
		SetConfirmSection:      {"Restaurar %d ajustes de “%s” ao padrão?  y confirma · n cancela", "Reset %d settings in “%s” to their defaults?  y confirms · n cancels"},
		SetNothingToReset:      {"nada a restaurar: tudo já está no padrão", "nothing to reset: everything is at the default"},
		SetNothingToUndo:       {"nada a desfazer", "nothing to undo"},
		SetNothingToRedo:       {"nada a refazer", "nothing to redo"},
		SetUndone:              {"desfeito", "undone"},
		SetRedone:              {"refeito", "redone"},
		SetSrcDefault:          {"padrão", "default"},
		SetSrcDevice:           {"dispositivo", "device"},
		SetScopeNote:           {"escopo: dispositivo (conta e livro chegam com a sincronização de ajustes)", "scope: device (account and book arrive with settings sync)"},
		SetUnknownSetting:      {"ajuste desconhecido", "unknown setting"},
		SetPalPrefix:           {"Ajustes: %s", "Settings: %s"},
		SetPalSet:              {"%s: %s", "%s: %s"},
		SetStepperHint:         {"h l - + passo · H L ×10 · ⏎ Esc fechar", "h l - + step · H L ×10 · ⏎ Esc close"},
		SetSectionCount:        {"%s · %d", "%s · %d"},
		SetDevOnlyBook:         {"vale por livro: edite nas configurações do livro (web ou app)", "per-book setting: edit it in the book settings (web or app)"},
		SetOnlyOnApps:          {"ainda sem edição no terminal; o valor vale em todos os apps", "not editable in the terminal yet; the value applies in every app"},
		SetCmdSection:          {"abrir seção", "open section"},
		SetAutosaveMsDesc:      {"Quanto tempo depois da última tecla o rascunho é salvo.", "How long after the last keystroke the draft is saved."},
		SetPreviewLinesDesc:    {"Quantas linhas a coluna de prévia do explorador mostra: 5, 10, 15 ou 20.", "How many lines the explorer's preview column shows: 5, 10, 15 or 20."},
		SetWebOriginsDesc:      {"Endereço web de cada servidor, para `lumi open`: servidor=https://web.exemplo, separados por espaço.", "Web address of each server, for `lumi open`: server=https://web.example, space separated."},
	})
	defN(map[Key][2][2]string{
		SetRulesCount:    {{"%d regra", "%d regras"}, {"%d rule", "%d rules"}},
		SetStatusesCount: {{"%d marcação", "%d marcações"}, {"%d status", "%d statuses"}},
		SetMappingsCount: {{"%d mapeamento", "%d mapeamentos"}, {"%d mapping", "%d mappings"}},
		SetErrorsCount:   {{"%d erro", "%d erros"}, {"%d error", "%d errors"}},
	})
}
