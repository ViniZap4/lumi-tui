package ui

import (
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/kindstyle"
	"github.com/vinizap/lumi/tui-client/linkmove"
	"github.com/vinizap/lumi/tui-client/theme"
)

// ViewMode represents the current screen.
type ViewMode int

// There is no full-screen explorer: the floating explorer overlay
// (floatExp) is the only navigation and opens over either view
// (SPEC-PARTE2 §2).
const (
	ViewHome     ViewMode = iota // empty book home (no note open)
	ViewFullNote                 // the notes workspace (panes)
	ViewConfig                   // in-app settings
	ViewStart                    // Início: books, recents, today (HOME.md)
	ViewSolo                     // a pane view (calendar) with no note pane
)

// ConfigItemKind represents the kind of config item.
type ConfigItemKind int

const (
	ConfigHeader ConfigItemKind = iota // section label, not selectable
	ConfigCycle                        // h/l (and ⏎ space) cycle Options
	ConfigAction                       // ⏎ runs the action
	ConfigInput                        // ⏎ edits the value inline (validated)
	ConfigToggle                       // space / ⏎ / h l switch on ↔ off
	ConfigNumber                       // h/l step by Step in Min..Max; ⏎ types a number
	ConfigInfo                         // read-only: what is, where to change it
)

// ConfigItem is one row of the settings screen.
type ConfigItem struct {
	Label string
	// ID is the registry id (settings/registry.yaml) of the row, "" for the
	// rows the registry does not hold (this book, sync state, about).
	ID string
	// Help is the one-line help drawn under the row (the registry's, in
	// the UI language; other rows reuse their Desc).
	Help    string
	Kind    ConfigItemKind
	Key     string // config field key (the config.yaml key where one exists)
	Value   string
	Options []string // for Cycle kind
	// Section is the settings section the row lives in (a registry section id).
	Section string
	// Desc is the one-line pt-BR explanation shown under the list.
	Desc string
	// Default is the value `r` restores (Cycle, Toggle, Number and Input
	// rows; "" can be a real default, as for the escape sequences).
	Default string
	// Labels maps a stored value to what the screen shows ("dark" →
	// "escuro"); values without an entry show as they are.
	Labels map[string]string
	// Keywords widen the `/` filter (English names, config keys).
	Keywords string
	// Min, Max and Step bound a ConfigNumber; Unit follows its value.
	Min, Max, Step int
	Unit           string
}

// Item represents a folder or note in listings.
type Item struct {
	Name     string
	IsFolder bool
	Path     string
	Note     *domain.Note
	// kind is the note kind when kindKnown (set by the listing, so a
	// row never stats its file while drawing).
	kind      noteKind
	kindKnown bool
	// meta is the kind-index frontmatter subset (SPEC-CORES-TIPOS §3.1),
	// read with the note.
	meta kindstyle.Meta
}

// Model is the main Bubbletea model for the TUI.
type Model struct {
	// headings are the books' comments.heading by book (note_sheet.go)
	headings map[string]string
	// Core state
	rootDir    string
	currentDir string
	items      []Item
	cursor     int
	width      int
	height     int
	viewMode   ViewMode
	renderer   *glamour.TermRenderer

	// fullNote is the focused pane's note (link resolution).
	fullNote *domain.Note

	// Transient status message (e.g. "3 lines yanked"), cleared on next keypress
	statusMsg string

	// Modals
	showNav    bool
	showSearch bool
	showInput  bool

	// Move picker modal state (own cursor, dir, items)
	navCursor int
	navDir    string
	navItems  []Item

	// Yazi-style navigation history (explorer). histBack holds the
	// locations the user came from; histFwd holds locations they went
	// "back" out of and can return to with `L`. Any fresh navigation
	// clears histFwd — same contract as a browser. Both stacks are
	// capped at navHistoryCap entries (see history.go).
	histBack []navEntry
	histFwd  []navEntry

	// treePrefix holds a pending multi-key prefix in the explorer
	// ("g" or "z"). Empty means no prefix is pending. The next key
	// either completes a chord (gg / gh / zp) or cancels the prefix
	// and dispatches normally.
	treePrefix string

	// previewHidden toggles the preview column off in the explorer
	// (`zp`). Session-only by design — not persisted to config.
	previewHidden bool

	// Split view
	splitMode string
	splitNote *domain.Note

	// Link insertion mode (L key opens nav to pick a note for link)
	linkInsertMode bool

	// Search state
	searchQuery   string
	searchType    string
	searchResults []Item
	searchCursor  int
	// searchGen is bumped on every dispatchSearch call so stale
	// results from earlier rapid keystrokes are discarded in Update.
	// Without this guard, a slow walk for query "lum" could overwrite
	// the fresh results for query "lumi" if it returned later.
	searchGen int

	// Input modal
	inputMode  string
	inputValue string

	// Confirm modal (delete confirmation)
	showConfirm         bool
	confirmMsg          string
	pendingDeleteNote   *domain.Note
	pendingDeleteFolder string
	// fsPick is the open folder style picker (folderstyle.go).
	fsPick *folderPick

	// confirmHint replaces the confirm bar's "y confirm · n cancel".
	confirmHint string
	// pendingLinkMove is a note move waiting for "Atualizar N links em M
	// notas?" (y: move and rewrite, s: move only, n/Esc: cancel), plus the
	// title a frontmatter note takes after it.
	pendingLinkMove  *linkmove.Plan
	pendingLinkNote  *domain.Note
	pendingLinkTitle string
	// pendingLeave waits for "could not save, leave anyway?" (quit.go).
	pendingLeave func(Model) (Model, tea.Cmd)

	// Pending move operation
	pendingMoveNote   *domain.Note
	pendingMoveFolder string

	// Books (SPEC-LIVROS): registry + per-account feed. Nil when the
	// model runs without a manager (tests, single-file mode).
	bookMgr         *feed.Manager
	activeBookID    string
	showBookDetails bool
	lastMirrorGen   uint64
	lastSettingsGen uint64
	lastFoldersGen  uint64
	// headProps is the book's property schema for a header typed by hand
	// (askHeadProps).
	headProps             map[string]any
	headAsked, headAsking bool
	// p2ref throttles the project screens' reloads on feed events (§6.1.1).
	p2ref p2Refresh
	// noChip: the chip row is not counted (mouse handling works in body
	// coordinates; chip.go topRows).
	noChip bool
	// clone is the clone-in-place / link-folder card (nil when closed).
	clone *cloneFlow
	// switchTo is set when the user picked another book: the program
	// quits and main restarts the model on that folder.
	switchTo string

	// Toast notifications
	toastMsg   string
	toastLevel ToastLevel
	toastID    int

	// Config view state
	configCursor int
	configItems  []ConfigItem
	configCfg    *config.Config
	// set is the settings screen's own state (filter, inline edit, the
	// "salvo" line, scroll and the facts it shows).
	set settingsState

	// --- Explorer v2 (web/Apple parity) ---

	// pane is the focused explorer column (Ctrl-h/l).
	pane Pane
	// parentCursor is the selection in the parent column when it has
	// focus; previewScroll the first visible preview line.
	parentCursor  int
	previewScroll int
	// count is a pending numeric prefix ("5" in 5j).
	count string
	// showHidden lists dot files and folders (`.`).
	showHidden bool
	// showProjectFolders lists a model 2 book's project folders.
	showProjectFolders bool
	// legendOn / paneNav / mouseOn mirror the settings.
	legendOn bool
	paneNav  bool
	mouseOn  bool
	// tellRecovered: this program is lumi's first (flush.go).
	tellRecovered bool
	// zen: Modo zen, no legend / status line at rest (zen.go).
	zen bool
	// filter narrows the current folder in place (`/`). allItems is the
	// unfiltered listing; filterTyping is true while the prompt is open.
	filter       string
	filterTyping bool
	allItems     []Item
	// yanked is the note `y` copied; `p` pastes a copy.
	yanked *Item
	// Palette (`:` / space), help (`?`).
	showPalette   bool
	paletteQuery  string
	paletteCursor int
	paletteNotes  []paletteEntry
	// paletteSettings are the "Ajustes: …" entries, built when it opens.
	paletteSettings []paletteEntry
	// bar: the smart command bar's chip, preview and search (bar.go)
	bar        barState
	showHelp   bool
	helpScroll int
	// lastClick drives double-click detection.
	lastClick clickInfo
	// pendingSelect is a path to put the cursor on after the next
	// listing load (create, paste, palette jump).
	pendingSelect string
	// prose caches rendered markdown previews (shared across copies).
	prose *proseCache
	// vc caches listings and marks the explorer draws (dircache.go).
	vc *viewCache
	// empty opens the explorer when the book shows nothing (emptybook.go).
	empty *emptyBookGuard
	// trans caches note transclusions' link resolutions and renders.
	trans *transCache
	// nav is the history observer's state (nav.go), shared by Model copies.
	nav *navState

	// --- Part 2: notes workspace (splits, built-in editor, views) ---

	// ws is the pane layout; nil until a note is opened. Shared by
	// Model copies (pointer).
	ws *workspace
	// cfg is the loaded settings (reloaded when settings change).
	cfg *config.Config
	// winPending: Ctrl-w was pressed, the next key is a window command.
	winPending bool
	// notePrefix is a pending g/z/leader chord in reader/board/canvas.
	notePrefix string
	// floatExp shows the floating explorer (the only navigation).
	floatExp bool
	// mo drives the springs (motion.go); shared by Model copies.
	mo *motion
	// edits is what main saves when the program ends (flush.go).
	edits *Edits
	// overlayBeforeConfig: settings were opened from the explorer,
	// which comes back when they close.
	overlayBeforeConfig bool
	// lastRemembered is the note last written to last-notes.json.
	lastRemembered string
	// hover is the K link card.
	hover *hoverCard
	// lastShape is the last DECSCUSR sent.
	lastShape string
	// accounts screen and sign-in form.
	acct *accountsScreen
	// linkAsk is another program's request for a session, not answered yet.
	linkAsk *LinkAskMsg
	// ctxMenu is the explorer's right-click menu (float_mouse.go).
	ctxMenu *ctxMenu
	// start is Início's state (start.go); nil until first shown.
	start *startState
	// switchNote is the note to open with switchTo (Início's Recentes
	// and Hoje across books).
	switchNote string
	// popup is the row menu / status picker / quick picker (popup.go).
	popup *popup
	// recur is the recurrence rule editor (Space t r).
	recur *recurEditor
	// propEd is the typed property editor (prop_editor.go).
	propEd *propEditor
	// solo is the calendar shown without any note pane (calendar.go);
	// soloBack the view it returns to.
	solo     *calView
	soloBack ViewMode
	// opRec collects the files the project ops write (undo, project_view.go).
	opRec *[]fileChange
	half  *halfOp // an op on a board that stopped midway
	// newProj is the project a `Space n …` prompt creates in.
	newProj string
	// tplPick is the template `Space n t` picked (the name prompt follows).
	tplPick string
	// prefixAt is when the explorer's pending chord (treePrefix) started.
	prefixAt time.Time
}

// NewModelWithInitialNote builds the model for the book at rootDir.
// When notePath is set (`lumi <file.md>`, an absolute path) that note
// opens; otherwise the book's last opened note does, or, with none,
// the empty home with the floating explorer open.
func NewModelWithInitialNote(rootDir, notePath string) Model {
	m := newBaseModel(rootDir)
	if notePath != "" {
		if note, err := filesystem.ReadNote(notePath); err == nil && note != nil {
			m.currentDir = filepath.Dir(notePath)
			if !pathIsInsideVault(rootDir, m.currentDir) {
				m.currentDir = rootDir
			}
			m.pendingSelect = notePath
			m.openNoteIn(note, "replace")
			return m
		}
	}
	m.openBook()
	return m
}

// newBaseModel is the model for the book at rootDir before it lands
// anywhere (a note, the book's home or Início).
func newBaseModel(rootDir string) Model {
	cfg := config.Load()

	// Resolve the theme based on config
	theme.Resolve(cfg.ThemeMode, cfg.DarkTheme, cfg.LightTheme)
	SetBackgroundMode(cfg.Background)
	ApplyTheme()
	setIcons(cfg.Icons)
	setKindStyleToggles(cfg)

	renderer, _ := glamour.NewTermRenderer(
		glamour.WithStylePath(glamourStyle()),
		glamour.WithWordWrap(100),
		glamour.WithColorProfile(colorProfile()),
	)

	m := Model{
		cfg:                cfg,
		rootDir:            rootDir,
		currentDir:         rootDir,
		navDir:             rootDir,
		items:              []Item{},
		viewMode:           ViewHome,
		renderer:           renderer,
		searchType:         cfg.SearchType,
		pane:               PaneList,
		previewHidden:      !cfg.ShowPreview,
		showHidden:         cfg.ShowHidden,
		showProjectFolders: cfg.ShowProjectFolders,
		legendOn:           cfg.ShowLegend,
		zen:                cfg.Zen,
		paneNav:            cfg.PaneNav,
		mouseOn:            cfg.Mouse,
		prose:              newProseCache(),
		vc:                 newViewCache(),
		empty:              &emptyBookGuard{},
		trans:              newTransCache(),
		mo:                 newMotion(cfg.ReduceMotion),
		edits:              &Edits{},
		headings:           map[string]string{},
	}
	return m
}
