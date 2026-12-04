package ui

// The settings screen (`,`): sections on the left, the section's settings
// on the right, and under them the focused setting's explanation and its
// default. Every change is saved at once to ~/.config/lumi/config.yaml
// (TUI only: the Mac app keeps apple.yaml and the web localStorage, so the
// shared files are never touched here), and a calm "salvo" line confirms
// it. Names and values follow web Configurações and Mac Preferences where
// the clients share a setting (DESIGN-LANGUAGE §12, SPEC-PARTE2).
//
// Keys: j k move · Tab ⇧Tab or 1–9 change section · h l change the value
// · space ⏎ toggle or edit · r restore the default · / filter every
// setting · q Esc , close.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/muesli/termenv"
	"github.com/vinizap/lumi/tui-client/booktpl"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/editor"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/vim"
)

// AppVersion is the lumi version the "Sobre" section shows (main sets
// it from its link-time Version).
var AppVersion = "dev"

type settingsSection struct{ id, label string }

// settingsSections are the sections, in order (1–9 jump to them).
var settingsSections = []settingsSection{
	{"geral", "Geral"},
	{"aparencia", "Aparência"},
	{"editor", "Editor"},
	{"leitura", "Leitura"},
	{"teclado", "Teclado e Vim"},
	{"livros", "Livros e contas"},
	{"sync", "Sincronização"},
	{"ia", "IA"},
	{"sobre", "Sobre"},
}

// settingsState is the screen's own state.
type settingsState struct {
	filter    string
	filtering bool // typing the filter
	editing   bool // typing a value (ConfigInput / ConfigNumber)
	edit      string
	editErr   string
	flash     string // "salvo · Tema escuro: nord"
	flashErr  bool
}

// settingsReloadMsg comes back after $EDITOR closes on a settings file.
type settingsReloadMsg struct{ err error }

// enterConfig sets up the config view and transitions to it.
func (m *Model) enterConfig() { m.enterConfigAt("") }

// enterConfigAt opens settings on a section (`:settings ia`); "" or an
// unknown name opens the first one.
func (m *Model) enterConfigAt(section string) {
	cfg := config.Load()
	m.configCfg = cfg
	m.set = settingsState{}
	m.overlayBeforeConfig = m.floatExp
	if m.floatExp {
		m.closeOverlay()
	}
	if m.start != nil {
		m.start.beforeConfig = m.viewMode == ViewStart
	}
	m.viewMode = ViewConfig
	m.configItems = m.buildConfigItems(cfg)
	m.configCursor = 0
	if id := settingsSectionID(section); id != "" {
		m.configCursor = m.firstInSection(id)
	}
}

// settingsSectionID resolves a section name typed after :settings.
func settingsSectionID(name string) string {
	n := foldPT(strings.TrimSpace(name))
	if n == "" {
		return ""
	}
	for _, s := range settingsSections {
		if strings.HasPrefix(foldPT(s.id), n) || strings.HasPrefix(foldPT(s.label), n) {
			return s.id
		}
	}
	switch n {
	case "ai":
		return "ia"
	case "vim", "keys", "teclas":
		return "teclado"
	case "theme", "tema", "appearance":
		return "aparencia"
	case "accounts", "contas", "books":
		return "livros"
	case "about":
		return "sobre"
	}
	return ""
}

func orStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

var (
	onOff      = []string{"off", "on"}
	onOffLabel = map[string]string{"off": "desligado", "on": "ligado"}
)

func (m Model) buildConfigItems(cfg *config.Config) []ConfigItem {
	d := config.Defaults()
	darkNames := theme.ThemeNamesForMode("dark")
	lightNames := theme.ThemeNamesForMode("light")

	editorFull := cfg.Editor
	if len(cfg.EditorArgs) > 0 {
		editorFull += " " + strings.Join(cfg.EditorArgs, " ")
	}
	toggle := func(sec, key, label string, v, def bool, desc, kw string) ConfigItem {
		return ConfigItem{Section: sec, Kind: ConfigToggle, Key: key, Label: label, Value: boolStr(v),
			Default: boolStr(def), Options: onOff, Labels: onOffLabel, Desc: desc, Keywords: kw}
	}
	extEditor := "Comando para `E` e para o editor padrão externo. $EDITOR, quando definido, tem prioridade."
	if e := os.Getenv("EDITOR"); e != "" {
		extEditor = "Comando para `E` e o editor externo. Agora $EDITOR=" + e + " tem prioridade sobre este."
	}

	items := []ConfigItem{
		// Geral (web Configurações → Geral, Mac Preferences → Geral)
		{Section: "geral", Kind: ConfigCycle, Key: "on_launch", Label: "Ao abrir o lumi",
			Value: orStr(cfg.OnLaunch, config.OnLaunchHome), Default: d.OnLaunch,
			Options:  []string{config.OnLaunchHome, config.OnLaunchLast},
			Labels:   map[string]string{config.OnLaunchHome: "Início", config.OnLaunchLast: "Último livro e nota"},
			Desc:     "O que `lumi` sem argumentos abre. Início mostra hoje, as notas recentes e os livros. Um link sempre abre a nota.",
			Keywords: "launch startup home inicio start"},
		{Section: "geral", Kind: ConfigCycle, Key: "on_book_open", Label: "Ao abrir um livro",
			Value: orStr(cfg.OnBookOpen, config.OnBookOpenRoot), Default: d.OnBookOpen,
			Options: []string{config.OnBookOpenRoot, config.OnBookOpenLastFolder, config.OnBookOpenLastNote},
			Labels: map[string]string{config.OnBookOpenRoot: "Raiz", config.OnBookOpenLastFolder: "Pasta da última nota",
				config.OnBookOpenLastNote: "Última nota"},
			Desc:     "Raiz: o explorador na raiz do livro. Pasta: na pasta da última nota, com ela marcada. Última nota: a nota e as divisões.",
			Keywords: "book open root folder last note explorer"},

		// Aparência
		{Section: "aparencia", Kind: ConfigCycle, Key: "theme_mode", Label: "Tema",
			Value: cfg.ThemeMode, Default: d.ThemeMode, Options: []string{"auto", "dark", "light"},
			Labels:   map[string]string{"auto": "automático", "dark": "escuro", "light": "claro"},
			Desc:     "Automático segue o fundo do terminal: escuro usa o tema escuro, claro o tema claro.",
			Keywords: "theme mode dark light auto escuro claro"},
		{Section: "aparencia", Kind: ConfigCycle, Key: "dark_theme", Label: "Tema escuro",
			Value: cfg.DarkTheme, Default: d.DarkTheme, Options: darkNames,
			Desc:     "Usado no modo escuro. A tela muda enquanto você passa pelos temas; cada um fica salvo.",
			Keywords: "theme dark palette tokyo catppuccin dracula nord"},
		{Section: "aparencia", Kind: ConfigCycle, Key: "light_theme", Label: "Tema claro",
			Value: cfg.LightTheme, Default: d.LightTheme, Options: lightNames,
			Desc:     "Usado no modo claro. A tela muda enquanto você passa pelos temas; cada um fica salvo.",
			Keywords: "theme light palette latte"},
		{Section: "aparencia", Kind: ConfigCycle, Key: "background", Label: "Fundo",
			Value: orStr(cfg.Background, config.BackgroundAuto), Default: d.Background,
			Options:  []string{config.BackgroundAuto, config.BackgroundTerminal, config.BackgroundTheme},
			Labels:   map[string]string{config.BackgroundAuto: "automático", config.BackgroundTerminal: "do terminal", config.BackgroundTheme: "do tema"},
			Desc:     "Quem pinta a tela. Automático: o fundo do terminal, salvo se o tema pedir o dele. Do tema: sempre o do tema.",
			Keywords: "background terminal fill"},
		{Section: "aparencia", Kind: ConfigCycle, Key: "reduce_motion", Label: "Movimento",
			Value: boolStr(cfg.ReduceMotion), Default: boolStr(d.ReduceMotion), Options: onOff,
			Labels:   map[string]string{"off": "completo", "on": "reduzido"},
			Desc:     "Reduzido tira as molas e as animações. --reduce-motion e REDUCE_MOTION também reduzem.",
			Keywords: "reduce motion animation movimento acessibilidade"},
		toggle("aparencia", "show_legend", "Legenda de comandos", m.legendOn, d.ShowLegend,
			"Uma linha acima da barra de status com as teclas do que você está fazendo agora. `?` mostra todas.",
			"command legend hints which-key bar"),
		toggle("aparencia", "zen", "Modo zen", m.zen, d.Zen,
			"Sem legenda nem barra de status em repouso; elas voltam quando você precisa. `Space z` alterna.",
			"zen focus distraction chrome"),

		// Editor
		{Section: "editor", Kind: ConfigCycle, Key: "default_editor", Label: "Editor padrão",
			Value: cfg.DefaultEditor, Default: d.DefaultEditor, Options: []string{"internal", "external"},
			Labels:   map[string]string{"internal": "interno (vim)", "external": "externo"},
			Desc:     "O que `i` e `e` usam para editar. `E` sempre abre o editor externo.",
			Keywords: "editor internal external vim nvim"},
		{Section: "editor", Kind: ConfigInput, Key: "editor", Label: "Editor externo",
			Value: editorFull, Default: d.Editor, Desc: extEditor, Keywords: "editor command external nvim EDITOR"},
		toggle("editor", "autosave", "Salvar sozinho", cfg.Autosave, d.Autosave,
			"O editor interno salva cerca de 1 s depois da última tecla. Desligado: salve com :w.",
			"autosave save"),
		toggle("editor", "clipboard_sync", "Área de transferência", cfg.ClipboardSync, d.ClipboardSync,
			"`y` e `d` também vão para a área de transferência do sistema.",
			"yank clipboard copy"),
		toggle("editor", "show_line_numbers", "Números de linha", cfg.ShowLineNumbers, d.ShowLineNumbers,
			"Números na margem do editor interno. `set number` no vimrc também liga.",
			"line numbers gutter"),
		{Section: "editor", Kind: ConfigCycle, Key: "cursor_style", Label: "Cursor",
			Value: cfg.CursorStyle, Default: d.CursorStyle, Options: []string{"block", "underline", "bar"},
			Labels:   map[string]string{"block": "bloco", "underline": "sublinhado", "bar": "barra"},
			Desc:     "Forma do cursor no modo normal. No modo inserção ele vira barra, como no vim.",
			Keywords: "cursor shape block bar underline"},
		{Section: "editor", Kind: ConfigCycle, Key: "link_format", Label: "Formato dos links",
			Value: orStr(cfg.LinkFormat, config.LinkFormatMarkdown), Default: d.LinkFormat,
			Options:  []string{config.LinkFormatMarkdown, config.LinkFormatWiki},
			Labels:   map[string]string{config.LinkFormatMarkdown: "Markdown — caminho explícito", config.LinkFormatWiki: "Wikilink — estilo Obsidian"},
			Desc:     "Como ficam os links que o lumi escreve (mover nota, modelos, copiar link). Markdown é o recomendado.",
			Keywords: "link format wiki wikilink markdown obsidian"},

		// Leitura
		{Section: "leitura", Kind: ConfigCycle, Key: "open_in", Label: "Abrir uma nota mostra",
			Value: cfg.OpenIn, Default: d.OpenIn, Options: []string{"reader", "source"},
			Labels:   map[string]string{"reader": "Leitura", "source": "Source"},
			Desc:     "O que ⏎ numa nota abre. Leitura desenha o markdown; Source mostra o texto cru no editor.",
			Keywords: "open reader reading source note"},
		toggle("leitura", "show_preview", "Coluna de prévia", !m.previewHidden, d.ShowPreview,
			"A prévia da nota marcada no explorador. `zp` alterna só nesta sessão.",
			"preview column explorer"),
		toggle("leitura", "show_hidden", "Arquivos ocultos", m.showHidden, d.ShowHidden,
			"Mostra pastas e arquivos que começam com ponto. `.` alterna no explorador.",
			"hidden dot files"),
		{Section: "leitura", Kind: ConfigCycle, Key: "default_search_type", Label: "Busca padrão",
			Value: cfg.SearchType, Default: d.SearchType, Options: []string{"filename", "content"},
			Labels:   map[string]string{"filename": "nome do arquivo", "content": "conteúdo"},
			Desc:     "Onde a busca procura primeiro. Tab troca dentro da busca.",
			Keywords: "search find filename content"},

		// Teclado e Vim
		{Section: "teclado", Kind: ConfigInput, Key: "escape", Label: "Sair do modo inserção com",
			Value: strings.Join(cfg.EscapeSequences, ","), Default: "", Labels: map[string]string{"": "nenhuma"},
			Desc:     "Duas a quatro letras digitadas rápido no modo inserção valem Esc. Separe com vírgula: jj,jk.",
			Keywords: "escape sequences jj jk insert esc"},
		{Section: "teclado", Kind: ConfigNumber, Key: "escape_timeout_ms", Label: "Tempo da sequência",
			Value: strconv.Itoa(cfg.EscapeTimeoutMs), Default: strconv.Itoa(d.EscapeTimeoutMs), Min: 100, Max: 1000, Step: 50, Unit: "ms",
			Desc:     "Quanto a segunda letra da sequência pode demorar (100 a 1000 ms).",
			Keywords: "escape timeout delay ms"},
		toggle("teclado", "vimrc", "Usar o vimrc", cfg.Vimrc, d.Vimrc,
			"~/.config/lumi/vimrc, um subconjunto seguro: lido, nunca executado. "+vimrcSummary()+".",
			"vimrc map nnoremap leader set"),
		{Section: "teclado", Kind: ConfigAction, Key: "vimrc_edit", Label: "Editar o vimrc",
			Desc: "Abre ~/.config/lumi/vimrc no editor externo; ao voltar, os mapeamentos valem na hora.", Keywords: "vimrc edit map"},
		toggle("teclado", "pane_nav", "Ctrl-h/j/k/l entre painéis", m.paneNav, d.PaneNav,
			"Move o foco entre divisões e colunas como janelas do vim. `Ctrl-w h/j/k/l` sempre funciona.",
			"pane navigation ctrl tmux window split"),
		toggle("teclado", "mouse", "Mouse", m.mouseOn, d.Mouse,
			"Clique, roda e duplo clique. Desligado, o terminal volta a selecionar texto.",
			"mouse click wheel"),
		{Section: "teclado", Kind: ConfigAction, Key: "help", Label: "Todas as teclas",
			Desc: "O mapa completo, o mesmo de `?`.", Keywords: "keymap shortcuts keys help atalhos"},
	}
	items = append(items, m.bookSettingsItems(cfg, d)...)
	items = append(items, m.syncSettingsItems()...)
	items = append(items,
		ConfigItem{Section: "ia", Kind: ConfigInfo, Key: "ai_tokens", Label: "Tokens de agente",
			Value:    "lumi ai token list",
			Desc:     "Crie, liste e revogue tokens lpk_ para o Claude Code e outros agentes (lumi ai token create).",
			Keywords: "ai ia agents tokens lpk mcp claude"},
		ConfigItem{Section: "ia", Kind: ConfigInfo, Key: "ai_pending", Label: "Aprovações",
			Value:    "lumi ai pending",
			Desc:     "Escritas de agentes que esperam uma pessoa. Aprove com lumi ai approve <id> num terminal.",
			Keywords: "ai ia approve confirm pending"},
		ConfigItem{Section: "ia", Kind: ConfigInfo, Key: "ai_policy", Label: "Política do livro",
			Value:    "lumi ai policy <livro>",
			Desc:     "off, read ou on por livro (admin do livro). Consentimentos: lumi ai consent list.",
			Keywords: "ai ia policy consent lgpd"},

		ConfigItem{Section: "sobre", Kind: ConfigInfo, Key: "version", Label: "Versão", Value: AppVersion,
			Desc: "lumi no terminal. `lumi --version` mostra o mesmo.", Keywords: "version about"},
		ConfigItem{Section: "sobre", Kind: ConfigInfo, Key: "colors", Label: "Cores", Value: colorProfileName(),
			Desc: "O que o terminal oferece. NO_COLOR deixa só negrito, sublinhado e inverso.", Keywords: "color colour truecolor 256 no_color"},
		ConfigItem{Section: "sobre", Kind: ConfigAction, Key: "open_editor", Label: "Arquivo de ajustes",
			Value:    tildePath(config.Path()),
			Desc:     "Abre o config.yaml no editor externo. Só o terminal usa este arquivo; o app do Mac tem o apple.yaml.",
			Keywords: "config yaml file edit"},
	)
	return items
}

// bookSettingsItems is "Livros e contas": accounts, where clones go, and
// what the open book's settings say (Configurações do livro).
func (m Model) bookSettingsItems(cfg *config.Config, d *config.Config) []ConfigItem {
	items := []ConfigItem{
		{Section: "livros", Kind: ConfigAction, Key: "accounts", Label: "Contas e servidores",
			Desc: "Entrar, sair e ver o estado de cada servidor. O mesmo de `ga`.", Keywords: "accounts servers login sign in contas"},
		{Section: "livros", Kind: ConfigInput, Key: "books_dir", Label: "Pasta dos livros",
			Value: cfg.BooksDir, Default: d.BooksDir,
			Desc:     "Onde um livro clonado de um servidor ganha a sua pasta (<pasta>/<nome>).",
			Keywords: "books dir folder clone"},
	}
	b := m.activeBook()
	if b == nil && m.rootDir == "" {
		return items
	}
	name, where := filepath.Base(m.rootDir), "pasta local"
	if b != nil {
		name = b.Name
		if b.IsBound() {
			where = "servidor " + hostOf(b.ServerURL)
		} else {
			where = "livro local"
		}
	}
	items = append(items, ConfigItem{Section: "livros", Kind: ConfigInfo, Key: "book", Label: "Este livro",
		Value: name, Desc: "Aberto agora · " + where + ".", Keywords: "book livro current"})

	var s booktpl.Settings
	var err error
	bound := b != nil && b.IsBound()
	if bound {
		s, _ = booktpl.Cached(b.ID)
	} else {
		s, err = booktpl.Local(m.rootDir)
	}
	folder := s.Folder
	if folder == "" {
		folder = "Modelos"
	}
	rules := "nenhuma"
	switch n := len(s.Rules); {
	case err != nil:
		rules = "inválidas"
	case n == 1:
		rules = "1 regra"
	case n > 1:
		rules = fmt.Sprintf("%d regras", n)
	}
	var ruleDesc []string
	for i, r := range s.Rules {
		if i == 3 {
			ruleDesc = append(ruleDesc, "…")
			break
		}
		f := r.Folder
		if f == "" {
			f = "(livro todo)"
		}
		t := r.Template
		if t == "" {
			t = "sem modelo"
		}
		ruleDesc = append(ruleDesc, f+" → "+t)
	}
	where = "Edite em Configurações do livro → Pastas (web ou Mac)."
	if !bound {
		where = "Edite em .lumi/book.yaml (abaixo)."
	}
	rd := "Pastas cujas notas novas usam um modelo e um padrão de nome. " + where
	if err != nil {
		rd = "O .lumi/book.yaml não é válido: " + err.Error()
	} else if len(ruleDesc) > 0 {
		rd = strings.Join(ruleDesc, " · ") + ". " + where
	}
	items = append(items,
		ConfigItem{Section: "livros", Kind: ConfigInfo, Key: "templates_folder", Label: "Pasta de modelos", Value: folder,
			Desc:     "Onde ficam os modelos deste livro (`Space n t` cria uma nota a partir de um). " + where,
			Keywords: "templates modelos folder"},
		ConfigItem{Section: "livros", Kind: ConfigInfo, Key: "folder_rules", Label: "Regras de pasta", Value: rules,
			Desc: rd, Keywords: "rules folder templates regras"},
		ConfigItem{Section: "livros", Kind: ConfigInfo, Key: "task_statuses", Label: "Marcações de tarefa", Value: countPT(len(statusSet.List()), "marcação", "marcações"),
			Desc:     taskStatusSummary() + ". O que `gS` oferece; as do livro: lumi task statuses.",
			Keywords: "task status statuses tarefas marcações"},
	)
	if !bound {
		items = append(items, ConfigItem{Section: "livros", Kind: ConfigAction, Key: "book_yaml", Label: "Editar .lumi/book.yaml",
			Desc: "As configurações deste livro local (modelos, regras de pasta, marcações) no editor externo.", Keywords: "book yaml settings local"})
	}
	return items
}

// syncSettingsItems is "Sincronização": the open book's state. The TUI
// syncs on its own (SSE feed + 3-way push); nothing here is a switch.
func (m Model) syncSettingsItems() []ConfigItem {
	how := ConfigItem{Section: "sync", Kind: ConfigInfo, Key: "sync_how", Label: "Como sincroniza", Value: "sozinho",
		Desc:     "Livros ligados recebem mudanças do servidor na hora e enviam cada nota salva. `gs` mostra o estado.",
		Keywords: "sync sincronizar feed push"}
	b := m.activeBook()
	if b == nil || m.bookMgr == nil {
		return []ConfigItem{how}
	}
	v, ok := m.bookMgr.View(b.ID)
	if !ok {
		return []ConfigItem{how}
	}
	st := ConfigItem{Section: "sync", Kind: ConfigInfo, Key: "sync_state", Label: "Este livro",
		Value: v.Status.State.Glyph() + " " + v.Status.State.Label(), Desc: orStr(v.Status.Reason, "O estado agora."),
		Keywords: "sync state status estado"}
	last := "nunca"
	if !v.LastSynced.IsZero() {
		last = v.LastSynced.Local().Format("02/01 15:04")
	}
	items := []ConfigItem{how, st,
		{Section: "sync", Kind: ConfigInfo, Key: "sync_last", Label: "Última sincronização", Value: last,
			Desc: "Quando o livro alcançou o servidor pela última vez.", Keywords: "sync last"},
		{Section: "sync", Kind: ConfigInfo, Key: "sync_pending", Label: "Pendentes", Value: strconv.Itoa(len(v.Pending)),
			Desc:     "Notas salvas aqui que ainda não chegaram ao servidor. Elas vão sozinhas quando a conexão volta.",
			Keywords: "pending pendente offline"},
	}
	if b.IsBound() {
		items = append(items, ConfigItem{Section: "sync", Kind: ConfigInfo, Key: "sync_cli", Label: "Forçar agora", Value: "lumi vault sync",
			Desc: "Busca e envia tudo de uma vez, pela linha de comando.", Keywords: "sync force cli"})
	}
	return items
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.TrimRight(u, "/")
}

func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && p != "" && strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return "~" + p[len(home):]
	}
	return p
}

// taskStatusSummary is the status registry the TUI uses, as markers.
func taskStatusSummary() string {
	var b strings.Builder
	for i, st := range statusSet.List() {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("[" + st.Symbol + "]")
	}
	return b.String()
}

func colorProfileName() string {
	if noColorEnv() {
		return "sem cor (NO_COLOR)"
	}
	switch colorProfile() {
	case termenv.TrueColor:
		return "truecolor"
	case termenv.ANSI256:
		return "256 cores"
	case termenv.ANSI:
		return "16 cores"
	}
	return "sem cor"
}

// --- navigation -------------------------------------------------------

// settingsVisible is the rows the right pane lists: the cursor's section,
// or every match of the filter.
func (m Model) settingsVisible() []int {
	var out []int
	if q := foldPT(strings.TrimSpace(m.set.filter)); q != "" {
		words := strings.Fields(q)
		for i, it := range m.configItems {
			// every typed word starts a word of the row ("vim" finds
			// vimrc, not moVIMento)
			hay := strings.FieldsFunc(foldPT(it.Label+" "+it.Desc+" "+it.Keywords+" "+it.Key+" "+sectionLabel(it.Section)+" "+it.display()),
				func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
			ok := true
			for _, w := range words {
				found := false
				for _, h := range hay {
					if strings.HasPrefix(h, w) {
						found = true
						break
					}
				}
				if !found {
					ok = false
					break
				}
			}
			if ok {
				out = append(out, i)
			}
		}
		return out
	}
	sec := m.settingsSection()
	for i, it := range m.configItems {
		if it.Section == sec {
			out = append(out, i)
		}
	}
	return out
}

func sectionLabel(id string) string {
	for _, s := range settingsSections {
		if s.id == id {
			return s.label
		}
	}
	return id
}

// settingsSection is the section of the focused row.
func (m Model) settingsSection() string {
	if m.configCursor >= 0 && m.configCursor < len(m.configItems) {
		return m.configItems[m.configCursor].Section
	}
	return settingsSections[0].id
}

func (m Model) firstInSection(id string) int {
	for i, it := range m.configItems {
		if it.Section == id {
			return i
		}
	}
	return 0
}

// settingsJump moves to the next/previous section that has rows.
func (m *Model) settingsJump(dir int) {
	cur := 0
	for i, s := range settingsSections {
		if s.id == m.settingsSection() {
			cur = i
		}
	}
	n := len(settingsSections)
	for step := 1; step <= n; step++ {
		id := settingsSections[((cur+dir*step)%n+n)%n].id
		if i := m.firstInSection(id); m.configItems[i].Section == id {
			m.configCursor = i
			return
		}
	}
}

// settingsMove moves the cursor by dir rows: across sections without a
// filter, among the matches with one.
func (m *Model) settingsMove(dir int) {
	if m.set.filter == "" {
		m.configCursor = clamp(m.configCursor+dir, 0, len(m.configItems)-1)
		return
	}
	vis := m.settingsVisible()
	if len(vis) == 0 {
		return
	}
	pos := indexOf(vis, m.configCursor)
	if pos < 0 {
		m.configCursor = vis[0]
		return
	}
	m.configCursor = vis[clamp(pos+dir, 0, len(vis)-1)]
}

func indexOf(xs []int, v int) int {
	for i, x := range xs {
		if x == v {
			return i
		}
	}
	return -1
}

// configMoveDown / configMoveUp are the mouse wheel.
func (m *Model) configMoveDown() { m.settingsMove(1) }
func (m *Model) configMoveUp()   { m.settingsMove(-1) }

// closeConfig leaves settings for wherever they were opened from.
func (m Model) closeConfig() (tea.Model, tea.Cmd) {
	m.set = settingsState{}
	m.viewMode = ViewHome
	if m.ws != nil && m.ws.root != nil {
		m.viewMode = ViewFullNote
	}
	if m.start != nil && m.start.beforeConfig {
		m.start.beforeConfig = false
		m.viewMode = ViewStart
	}
	if m.overlayBeforeConfig {
		m.overlayBeforeConfig = false
		m.openOverlay()
	}
	return m, tea.Batch(m.loadItems, m.shapeCmd())
}

func (m Model) updateConfig(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.set.editing {
		return m.updateSettingsEdit(msg)
	}
	if m.set.filtering {
		return m.updateSettingsFilter(msg)
	}
	// any key but a value change clears the "salvo" line
	m.set.flash, m.set.flashErr = "", false
	switch key {
	case "esc":
		if m.set.filter != "" {
			m.set.filter = ""
			return m, nil
		}
		return m.closeConfig()
	case ",", "q":
		return m.closeConfig()
	case "/":
		m.set.filtering = true
		return m, nil
	case "g", "home":
		if vis := m.settingsVisible(); len(vis) > 0 {
			m.configCursor = vis[0]
		}
	case "G", "end":
		if vis := m.settingsVisible(); len(vis) > 0 {
			m.configCursor = vis[len(vis)-1]
		}
	case "j", "down":
		m.settingsMove(1)
	case "k", "up":
		m.settingsMove(-1)
	case "tab", "J", "ctrl+n":
		m.set.filter = ""
		m.settingsJump(1)
	case "shift+tab", "K", "ctrl+p":
		m.set.filter = ""
		m.settingsJump(-1)
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		i := int(key[0] - '1')
		if i < len(settingsSections) {
			m.set.filter = ""
			m.configCursor = m.firstInSection(settingsSections[i].id)
		}
	case "l", "right":
		return m.settingsChange(1, false)
	case "h", "left":
		return m.settingsChange(-1, false)
	case " ", "enter":
		return m.settingsChange(1, true)
	case "r":
		return m.settingsReset()
	}
	return m, nil
}

// updateSettingsFilter is typing after `/`: ⏎ keeps the filter and goes
// back to the rows, Esc drops it.
func (m Model) updateSettingsFilter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.set.filter, m.set.filtering = "", false
	case "enter":
		m.set.filtering = false
	case "down", "ctrl+n", "ctrl+j":
		m.settingsMove(1)
		return m, nil
	case "up", "ctrl+p", "ctrl+k":
		m.settingsMove(-1)
		return m, nil
	case "backspace":
		if r := []rune(m.set.filter); len(r) > 0 {
			m.set.filter = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.set.filter = ""
	default:
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			m.set.filter += string(msg.Runes)
			if msg.Type == tea.KeySpace {
				m.set.filter += " "
			}
		}
	}
	if vis := m.settingsVisible(); len(vis) > 0 && indexOf(vis, m.configCursor) < 0 {
		m.configCursor = vis[0]
	}
	return m, nil
}

// updateSettingsEdit is typing a value: ⏎ validates and saves, Esc
// cancels. A refused value keeps the field open with the reason.
func (m Model) updateSettingsEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.set.editing, m.set.edit, m.set.editErr = false, "", ""
		return m, nil
	case "enter":
		it := m.configItems[m.configCursor]
		v, err := validateSetting(it, m.set.edit)
		if err != nil {
			m.set.editErr = err.Error()
			return m, nil
		}
		m.set.editing, m.set.edit, m.set.editErr = false, "", ""
		return m.settingsApply(v, "salvo")
	case "backspace":
		if r := []rune(m.set.edit); len(r) > 0 {
			m.set.edit = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.set.edit = ""
	case "ctrl+w":
		s := strings.TrimRight(m.set.edit, " ")
		if i := strings.LastIndexAny(s, " ,/"); i >= 0 {
			m.set.edit = s[:i+1]
		} else {
			m.set.edit = ""
		}
	default:
		if msg.Type == tea.KeyRunes {
			m.set.edit += string(msg.Runes)
		} else if msg.Type == tea.KeySpace {
			m.set.edit += " "
		}
	}
	m.set.editErr = ""
	return m, nil
}

// settingsChange is h/l (dir ∓1) and space/⏎ (activate) on the row.
func (m Model) settingsChange(dir int, activate bool) (tea.Model, tea.Cmd) {
	if m.configCursor >= len(m.configItems) || (m.set.filter != "" && indexOf(m.settingsVisible(), m.configCursor) < 0) {
		return m, nil
	}
	it := m.configItems[m.configCursor]
	switch it.Kind {
	case ConfigCycle, ConfigToggle:
		return m.settingsApply(cycleOption(it.Options, it.Value, dir), "salvo")
	case ConfigNumber:
		if activate {
			m.set.editing, m.set.edit = true, it.Value
			return m, nil
		}
		n, _ := strconv.Atoi(it.Value)
		n = clamp(n+dir*it.Step, it.Min, it.Max)
		if strconv.Itoa(n) == it.Value {
			return m, nil
		}
		return m.settingsApply(strconv.Itoa(n), "salvo")
	case ConfigInput:
		if dir < 0 {
			return m, nil
		}
		m.set.editing, m.set.edit = true, it.Value
		return m, nil
	case ConfigAction:
		if dir < 0 {
			return m, nil
		}
		return m.settingsAction(it.Key)
	}
	return m, nil
}

// settingsReset is `r`: the focused setting back to its default.
func (m Model) settingsReset() (tea.Model, tea.Cmd) {
	if m.configCursor >= len(m.configItems) {
		return m, nil
	}
	it := m.configItems[m.configCursor]
	switch it.Kind {
	case ConfigAction, ConfigInfo, ConfigHeader:
		m.set.flash = "isto não tem padrão"
		return m, nil
	}
	if it.Value == it.Default {
		m.set.flash = "já está no padrão"
		return m, nil
	}
	return m.settingsApply(it.Default, "padrão restaurado")
}

// settingsApply stores v in the focused row, saves and confirms.
func (m Model) settingsApply(v, verb string) (tea.Model, tea.Cmd) {
	it := &m.configItems[m.configCursor]
	it.Value = v
	key, label := it.Key, it.Label
	shown := it.display()
	cmd, err := m.applyConfigChange(key, v)
	if key == "theme_mode" || key == "vimrc" {
		// the theme lists / vimrc summary follow the change
		cur := m.configCursor
		m.configItems = m.buildConfigItems(m.configCfg)
		m.configCursor = clamp(cur, 0, len(m.configItems)-1)
	}
	if err != nil {
		m.set.flash, m.set.flashErr = "não foi possível salvar: "+err.Error(), true
		return m, cmd
	}
	m.set.flash = verb + " · " + label + ": " + shown
	return m, cmd
}

// display is the value as the screen shows it.
func (it ConfigItem) display() string {
	return it.displayOf(it.Value)
}

func (it ConfigItem) displayOf(v string) string {
	if l, ok := it.Labels[v]; ok {
		return l
	}
	if it.Kind == ConfigNumber && it.Unit != "" {
		return v + " " + it.Unit
	}
	if it.Key == "escape" {
		return strings.ReplaceAll(v, ",", ", ")
	}
	return v
}

// modified reports a setting that differs from its default.
func (it ConfigItem) modified() bool {
	switch it.Kind {
	case ConfigCycle, ConfigToggle, ConfigNumber, ConfigInput:
		return it.Value != it.Default
	}
	return false
}

// validateSetting checks a typed value; the result is what is stored.
func validateSetting(it ConfigItem, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	switch it.Key {
	case "editor":
		f := strings.Fields(v)
		if len(f) == 0 {
			return "", fmt.Errorf("escreva um comando, por exemplo nvim")
		}
		if _, err := exec.LookPath(f[0]); err != nil {
			return "", fmt.Errorf("não encontrei %q no PATH", f[0])
		}
		return strings.Join(f, " "), nil
	case "escape":
		var out []string
		seen := map[string]bool{}
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
			s, err := vim.ValidateEscapeSequence(part)
			switch n := len([]rune(part)); {
			case n < 2:
				return "", fmt.Errorf("“%s”: use de 2 a 4 letras, como jk", part)
			case n > 4:
				return "", fmt.Errorf("“%s”: no máximo 4 letras", part)
			case strings.Contains(part, "<"):
				return "", fmt.Errorf("“%s”: sem notação de tecla (<…>)", part)
			case err != nil:
				return "", fmt.Errorf("“%s”: só letras e sinais visíveis", part)
			}
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
		if len(out) > 8 {
			return "", fmt.Errorf("no máximo 8 sequências")
		}
		return strings.Join(out, ","), nil
	case "books_dir":
		if v == "" {
			return "", fmt.Errorf("escreva uma pasta, por exemplo ~/lumi")
		}
		if strings.Contains(v, "..") {
			return "", fmt.Errorf("sem .. no caminho")
		}
		if t := strings.TrimRight(v, "/"); t != "" {
			v = t
		}
		return v, nil
	}
	if it.Kind == ConfigNumber {
		n, err := strconv.Atoi(v)
		if err != nil {
			return "", fmt.Errorf("escreva um número")
		}
		if n < it.Min || n > it.Max {
			return "", fmt.Errorf("de %d a %d %s", it.Min, it.Max, it.Unit)
		}
		return strconv.Itoa(n), nil
	}
	return v, nil
}

// settingsAction runs an action row.
func (m Model) settingsAction(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "accounts":
		m.openAccounts()
		return m, nil
	case "help":
		m.showHelp, m.helpScroll = true, 0
		return m, nil
	case "open_editor":
		p := config.Path()
		if p == "" {
			m.set.flash, m.set.flashErr = "sem pasta pessoal: não há config.yaml", true
			return m, nil
		}
		if _, err := os.Stat(p); os.IsNotExist(err) {
			// a full file with comments, so every key is there to edit
			_ = m.configCfg.Save()
		}
		return m, m.editSettingsFile(p)
	case "vimrc_edit":
		p := config.VimrcPath()
		if p == "" {
			return m, nil
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		return m, m.editSettingsFile(p)
	case "book_yaml":
		if m.rootDir == "" {
			return m, nil
		}
		p := filepath.Join(m.rootDir, ".lumi", "book.yaml")
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		return m, m.editSettingsFile(p)
	}
	return m, nil
}

// editSettingsFile hands a settings file to the external editor.
func (m Model) editSettingsFile(path string) tea.Cmd {
	return tea.Sequence(cursorShapeCmd(vim.ResetCursorShape),
		tea.ExecProcess(editor.OpenCmd(&domain.Note{Path: path}), func(err error) tea.Msg {
			return settingsReloadMsg{err: err}
		}))
}

// onSettingsReload re-reads config.yaml (and the vimrc) after $EDITOR.
func (m Model) onSettingsReload(msg settingsReloadMsg) (tea.Model, tea.Cmd) {
	cfg := config.Load()
	m.configCfg, m.cfg = cfg, cfg
	m.legendOn, m.zen, m.paneNav, m.showHidden = cfg.ShowLegend, cfg.Zen, cfg.PaneNav, cfg.ShowHidden
	m.previewHidden, m.searchType = !cfg.ShowPreview, cfg.SearchType
	m.mo.setReduced(cfg.ReduceMotion)
	m.applyTheme(cfg)
	m.applyEditorSettings()
	var cmds []tea.Cmd
	if cfg.Mouse != m.mouseOn {
		m.mouseOn = cfg.Mouse
	}
	if m.mouseOn {
		cmds = append(cmds, tea.EnableMouseCellMotion)
	}
	if m.viewMode == ViewConfig {
		cur := m.configCursor
		m.configItems = m.buildConfigItems(cfg)
		m.configCursor = clamp(cur, 0, len(m.configItems)-1)
		m.set.flash, m.set.flashErr = "arquivo relido", false
		if msg.err != nil {
			m.set.flash, m.set.flashErr = "editor: "+msg.err.Error(), true
		}
	}
	cmds = append(cmds, m.shapeCmd())
	return m, tea.Batch(cmds...)
}

func (m *Model) applyConfigChange(key, value string) (tea.Cmd, error) {
	cfg := m.configCfg
	if cfg == nil {
		cfg = config.Load()
		m.configCfg = cfg
	}
	themeChanged := false
	var cmd tea.Cmd

	switch key {
	case "theme_mode":
		cfg.ThemeMode = value
		themeChanged = true
	case "dark_theme":
		cfg.DarkTheme = value
		themeChanged = true
	case "background":
		cfg.Background = value
		themeChanged = true
	case "light_theme":
		cfg.LightTheme = value
		themeChanged = true
	case "show_line_numbers":
		cfg.ShowLineNumbers = value == "on"
	case "cursor_style":
		cfg.CursorStyle = value
		cmd = m.shapeCmd()
	case "default_search_type":
		cfg.SearchType = value
		m.searchType = value
	case "editor":
		if parts := strings.Fields(value); len(parts) > 0 {
			cfg.Editor, cfg.EditorArgs = parts[0], parts[1:]
		}
	case "show_preview":
		cfg.ShowPreview = value == "on"
		m.previewHidden = !cfg.ShowPreview
	case "show_legend":
		cfg.ShowLegend = value == "on"
		m.legendOn = cfg.ShowLegend
	case "zen":
		cfg.Zen = value == "on"
		m.zen = cfg.Zen
	case "pane_nav":
		cfg.PaneNav = value == "on"
		m.paneNav = cfg.PaneNav
		if !m.paneNav {
			m.pane = PaneList
		}
	case "mouse":
		cfg.Mouse = value == "on"
		m.mouseOn = cfg.Mouse
		cmd = tea.DisableMouse
		if m.mouseOn {
			cmd = tea.EnableMouseCellMotion
		}
	case "show_hidden":
		cfg.ShowHidden = value == "on"
		m.showHidden = cfg.ShowHidden
	case "on_launch":
		cfg.OnLaunch = value
	case "on_book_open":
		cfg.OnBookOpen = value
	case "books_dir":
		if v := strings.TrimSpace(value); v != "" && !strings.Contains(v, "..") {
			cfg.BooksDir = strings.TrimRight(v, "/")
		}
	case "link_format":
		cfg.LinkFormat = value
	case "default_editor":
		cfg.DefaultEditor = value
	case "open_in":
		cfg.OpenIn = value
	case "escape":
		cfg.EscapeSequences = nil
		for _, part := range strings.Split(value, ",") {
			if v, err := vim.ValidateEscapeSequence(part); err == nil && len(cfg.EscapeSequences) < 8 {
				cfg.EscapeSequences = append(cfg.EscapeSequences, v)
			}
		}
	case "escape_timeout_ms":
		if n, err := strconv.Atoi(value); err == nil && n >= 100 && n <= 1000 {
			cfg.EscapeTimeoutMs = n
		}
	case "autosave":
		cfg.Autosave = value == "on"
	case "clipboard_sync":
		cfg.ClipboardSync = value == "on"
	case "vimrc":
		cfg.Vimrc = value == "on"
	case "reduce_motion":
		cfg.ReduceMotion = value == "on"
		m.mo.setReduced(cfg.ReduceMotion)
	}

	err := cfg.Save()
	m.cfg = cfg
	m.applyEditorSettings()
	if themeChanged {
		m.applyTheme(cfg)
	}
	return cmd, err
}

// applyTheme resolves and applies the configured theme.
func (m *Model) applyTheme(cfg *config.Config) {
	theme.Resolve(cfg.ThemeMode, cfg.DarkTheme, cfg.LightTheme)
	SetBackgroundMode(cfg.Background)
	ApplyTheme()
	// Rebuild the glamour renderer with the new theme style
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStylePath(glamourStyle()),
		glamour.WithWordWrap(100),
		glamour.WithColorProfile(colorProfile()),
	)
	if err == nil {
		m.renderer = renderer
	}
}

// vimrcSummary is "3 mapeamentos, 1 erro" (read when settings open,
// never while drawing).
func vimrcSummary() string {
	data, err := os.ReadFile(config.VimrcPath())
	if err != nil {
		return "Ainda não existe"
	}
	rc := vim.ParseVimrc(string(data), vim.DefaultOptions())
	s := countPT(len(rc.Maps), "mapeamento", "mapeamentos")
	if n := rc.ErrorCount(); n > 0 {
		s += ", " + countPT(n, "erro", "erros")
	}
	return "Agora: " + s
}

// applyEditorSettings pushes changed settings into the open buffers.
func (m *Model) applyEditorSettings() {
	if m.ws == nil {
		return
	}
	for _, b := range m.ws.bufs {
		b.eng.Opts = m.engineOptions()
	}
}

func cycleOption(options []string, current string, direction int) string {
	if len(options) == 0 {
		return current
	}
	idx := 0
	for i, o := range options {
		if o == current {
			idx = i
			break
		}
	}
	idx += direction
	if idx < 0 {
		idx = len(options) - 1
	}
	if idx >= len(options) {
		idx = 0
	}
	return options[idx]
}

func boolStr(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// foldPT lowercases and drops Portuguese accents, so "aparencia" finds
// "Aparência" in the filter.
func foldPT(s string) string {
	s = strings.ToLower(s)
	return accentFolder.Replace(s)
}

var accentFolder = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i",
	"ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c",
)
