package ui

// Folder styles in the explorer (docs/SPEC-CORES-TIPOS.md §7, wave CT3).
// `s` on a folder opens the picker inline under the row: two lines, Cor
// and Ícone; h/l move within a line, j/k switch lines, the row (and every
// subfolder that inherits) previews live, Enter applies (one settings
// write), Esc reverts, x clears the style, i toggles "Aplicar às
// subpastas" (inherit). A local book edits explorer.folders in its
// .lumi/book.yaml; a bound book writes through the server (vault.manage:
// a refusal says who may change it) and caches the list for offline
// paints. Renaming or deleting a folder of a local book rewrites its
// entries here; the server does it for bound books (§7.4).

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/text/unicode/norm"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/bookyaml"
	"github.com/vinizap/lumi/tui-client/folderstyle"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kindstyle"
)

// pickTones are the picker's tone choices ("" = no tone of its own).
var pickTones = []string{"", "ink", "muted", "primary", "secondary", "accent", "success", "warning", "danger", "info"}

var toneLabels = map[string]i18n.Key{
	"": i18n.FsToneNone, "ink": i18n.FsToneInk, "muted": i18n.FsToneMuted, "primary": i18n.FsTonePrimary,
	"secondary": i18n.FsToneSecondary, "accent": i18n.FsToneAccent, "success": i18n.FsToneSuccess,
	"warning": i18n.FsToneWarning, "danger": i18n.FsToneDanger, "info": i18n.FsToneInfo,
}

var iconLabels = map[string]i18n.Key{
	"folder": i18n.FsIconFolder, "folder.star": i18n.FsIconStar, "folder.archive": i18n.FsIconArchive,
	"folder.inbox": i18n.FsIconInbox, "folder.people": i18n.FsIconPeople, "folder.code": i18n.FsIconCode,
	"folder.media": i18n.FsIconMedia, "folder.journal": i18n.FsIconJournal,
}

// folderPick is the open picker.
type folderPick struct {
	rel     string // book-relative folder path
	line    int    // 0 Cor, 1 Ícone
	tone    int    // index in pickTones
	icon    int    // index in kindstyle.FolderIcons
	inherit bool
	was     [3]any               // tone, icon and inherit when it opened
	orig    []folderstyle.Folder // the list when the picker opened
	bound   *books.Book          // nil: a local book
}

func (p *folderPick) toneID() string { return pickTones[p.tone] }
func (p *folderPick) iconID() string { return kindstyle.FolderIcons[p.icon].ID }

func (p *folderPick) now() [3]any { return [3]any{p.toneID(), p.iconID(), p.inherit} }

// change is what the person changed since the picker opened. The entry may
// have changed elsewhere meanwhile, or hold a tone this version does not
// know: what they did not touch stays.
func (p *folderPick) change() folderstyle.Change {
	var ch folderstyle.Change
	tone, icon, inh := p.toneID(), p.iconID(), p.inherit
	if p.was[0] != tone {
		ch.Tone = &tone
	}
	if p.was[1] != icon {
		ch.Icon = &icon
	}
	if p.was[2] != inh {
		ch.Inherit = &inh
	}
	return ch
}

// list is the book's list with the picker's choice applied, for the
// preview; it is never written.
func (p *folderPick) list() ([]folderstyle.Folder, error) {
	tone, icon, inh := p.toneID(), p.iconID(), p.inherit
	return folderstyle.Apply(p.orig, p.rel, folderstyle.Change{Tone: &tone, Icon: &icon, Inherit: &inh})
}

// ---- the kind index side: bound books and the live preview -----------------

// kindBound maps a bound book's folder to its book id (set each frame).
var kindBound sync.Map // root → bookID

// boundFolders is each bound book's list (server, cached on disk).
var boundFolders sync.Map // bookID → []folderstyle.Folder

// folderPreview is the open picker's list for the book root it edits.
type folderPreviewState struct {
	root    string
	folders []kindstyle.Folder
}

var folderPreview atomic.Pointer[folderPreviewState]

func setKindBound(root, bookID string) {
	if root == "" {
		return
	}
	if bookID == "" {
		kindBound.Delete(root)
		return
	}
	if v, ok := kindBound.Load(root); !ok || v.(string) != bookID {
		kindBound.Store(root, bookID)
	}
}

// boundFolderList is a bound book's list: memory, else the disk cache.
func boundFolderList(bookID string) []folderstyle.Folder {
	if v, ok := boundFolders.Load(bookID); ok {
		return v.([]folderstyle.Folder)
	}
	list, _ := folderstyle.Cached(bookID)
	boundFolders.Store(bookID, list)
	return list
}

// kindFolders overrides the folders kindBook read for root: the picker's
// preview, else a bound book's server list.
func kindFolders(root string, b kindstyle.Book) kindstyle.Book {
	id, bound := kindBound.Load(root)
	if bound {
		// the locks of SPEC-ENTERPRISE §8 (restricted.go)
		b.Restricted = restrictedList(id.(string))
	}
	if p := folderPreview.Load(); p != nil && p.root == root {
		b.Folders = p.folders
		return b
	}
	if bound {
		b.Folders = boundFolderList(id.(string))
	}
	return b
}

// syncKindState publishes the frame's book binding and preview.
func (m Model) syncKindState() {
	if b := m.activeBook(); b != nil && b.IsBound() {
		setKindBound(m.rootDir, b.ID)
	} else {
		setKindBound(m.rootDir, "")
	}
	if m.fsPick == nil {
		if folderPreview.Load() != nil {
			folderPreview.Store(nil)
		}
		return
	}
	list, err := m.fsPick.list()
	if err != nil {
		list = m.fsPick.orig
	}
	folderPreview.Store(&folderPreviewState{root: m.rootDir, folders: list})
}

// ---- opening, keys, applying -------------------------------------------------

// currentFolders is the active book's list as stored.
func (m Model) currentFolders() []folderstyle.Folder {
	if b := m.activeBook(); b != nil && b.IsBound() {
		return boundFolderList(b.ID)
	}
	return folderstyle.ReadLocal(m.rootDir)
}

// openFolderStyle runs folder.style on the selected row.
func (m Model) openFolderStyle() (Model, tea.Cmd) {
	it, ok := m.currentItem()
	if !ok || !it.IsFolder {
		return m, m.showToast(i18n.T(i18n.FsOnlyFolders), ToastInfo, 2*time.Second)
	}
	rel := norm.NFC.String(filepath.ToSlash(m.relOf(it.Path)))
	p := &folderPick{rel: rel, inherit: true, orig: m.currentFolders()}
	if b := m.activeBook(); b != nil && b.IsBound() {
		bb := *b
		p.bound = &bb
	}
	if f, ok := folderstyle.Find(p.orig, rel); ok {
		for i, t := range pickTones {
			if t == f.Tone {
				p.tone = i
			}
		}
		for i, ic := range kindstyle.FolderIcons {
			if ic.ID == f.Icon {
				p.icon = i
			}
		}
		p.inherit = f.Inherit == nil || *f.Inherit
	}
	p.was = p.now()
	m.fsPick = p
	return m, m.refreshFolderStylesCmd()
}

// updateFolderPick handles a key while the picker is open.
func (m Model) updateFolderPick(key string) (tea.Model, tea.Cmd) {
	p := m.fsPick
	step := func(d int) {
		if p.line == 0 {
			p.tone = (p.tone + d + len(pickTones)) % len(pickTones)
		} else {
			n := len(kindstyle.FolderIcons)
			p.icon = (p.icon + d + n) % n
		}
	}
	switch key {
	case "h", "left":
		step(-1)
	case "l", "right":
		step(1)
	case "j", "down", "tab":
		p.line = (p.line + 1) % 2
	case "k", "up", "shift+tab":
		p.line = (p.line + 1) % 2
	case "i":
		p.inherit = !p.inherit
	case "x":
		p.tone, p.icon, p.inherit = 0, 0, true
		return m.applyFolderPick(folderstyle.Change{Clear: true})
	case "enter":
		return m.applyFolderPick(p.change())
	case "esc", "q", "ctrl+c":
		m.closeFolderPick()
	}
	return m, nil
}

// closeFolderPick closes the picker and drops its preview.
func (m *Model) closeFolderPick() {
	m.fsPick = nil
	folderPreview.Store(nil)
}

// folderStylesMsg carries a bound book's list from the server.
type folderStylesMsg struct {
	bookID string
	list   []folderstyle.Folder
	err    error
	// put: the answer of a write (prev is the list to restore on failure)
	put  bool
	prev []folderstyle.Folder
}

func (m Model) applyFolderPick(ch folderstyle.Change) (tea.Model, tea.Cmd) {
	p := m.fsPick
	m.closeFolderPick()
	list, err := p.list()
	if err != nil {
		return m, m.showToast(i18n.T(i18n.FsInvalid, err.Error()), ToastError, 4*time.Second)
	}
	if p.bound == nil {
		if _, err := folderstyle.ChangeLocal(m.rootDir, p.rel, bookyaml.WaitUI, ch); err != nil {
			return m, m.showToast(i18n.T(i18n.FsInvalid, bookyaml.Message(err)), ToastError, 6*time.Second)
		}
		bookKindCache.Delete(m.rootDir)
		return m, nil
	}
	// bound: paint at once, write through the server
	book := *p.bound
	boundFolders.Store(book.ID, list)
	prev := p.orig
	return m, func() tea.Msg {
		c, err := folderStyleClient(book)
		if err != nil {
			return folderStylesMsg{bookID: book.ID, err: err, put: true, prev: prev}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		got, err := folderstyle.ChangeBound(ctx, c, book.ID, book.VaultID, p.rel, ch)
		return folderStylesMsg{bookID: book.ID, list: got, err: err, put: true, prev: prev}
	}
}

func folderStyleClient(book books.Book) (*account.Client, error) {
	acc, err := bookAccount(book)
	if err != nil {
		return nil, err
	}
	c, err := account.NewClient(book.ServerURL)
	if err != nil {
		return nil, err
	}
	c.SetToken(acc.Token)
	return c, nil
}

// refreshFolderStylesCmd fetches the active bound book's list in the
// background (errors keep the cached copy).
func (m Model) refreshFolderStylesCmd() tea.Cmd {
	b := m.activeBook()
	if b == nil || !b.IsBound() || b.VaultID == "" {
		return nil
	}
	book := *b
	return func() tea.Msg {
		c, err := folderStyleClient(book)
		if err != nil {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		list, err := folderstyle.Refresh(ctx, c, book.ID, book.VaultID)
		if err != nil {
			return nil
		}
		return folderStylesMsg{bookID: book.ID, list: list}
	}
}

func (m Model) onFolderStyles(msg folderStylesMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		// back to the last list the server gave
		list, ok := folderstyle.Cached(msg.bookID)
		if !ok {
			list = msg.prev
		}
		boundFolders.Store(msg.bookID, list)
		if folderstyle.Forbidden(msg.err) {
			return m, m.showToast(i18n.T(i18n.FsNeedManage), ToastError, 4*time.Second)
		}
		return m, m.showToast(i18n.T(i18n.FsInvalid, msg.err.Error()), ToastError, 4*time.Second)
	}
	boundFolders.Store(msg.bookID, msg.list)
	return m, nil
}

// followFolderLocal rewrites a local book's entries after the explorer
// renamed (to != nil) or deleted a folder, and says so when they could not
// follow. Bound books: the server.
func (m *Model) followFolderLocal(fromAbs string, toAbs *string) tea.Cmd {
	if b := m.activeBook(); b != nil && b.IsBound() {
		return nil
	}
	var to *string
	if toAbs != nil {
		r := filepath.ToSlash(m.relOf(*toAbs))
		to = &r
	}
	if err := folderstyle.FollowLocal(m.rootDir, filepath.ToSlash(m.relOf(fromAbs)), bookyaml.WaitUI, to); err != nil {
		return m.showToast(i18n.T(i18n.FsNotFollowed, bookyaml.Message(err)), ToastError, 6*time.Second)
	}
	bookKindCache.Delete(m.rootDir)
	return nil
}

// ---- rendering -----------------------------------------------------------------

// folderPickLines is the picker under the selected folder row.
func (m Model) folderPickLines(width int) []string {
	p := m.fsPick
	if p == nil {
		return nil
	}
	label := lipgloss.NewStyle().Foreground(mutedColor)
	on := lipgloss.NewStyle().Foreground(accentColor).Bold(true)
	mark := func(line int) string {
		if p.line == line {
			return on.Render("›")
		}
		return " "
	}
	tone := p.toneID()
	swatch := "·"
	if tone != "" {
		swatch = toned(tone, "●")
	}
	inh := i18n.T(i18n.FsInheritYes)
	if !p.inherit {
		inh = i18n.T(i18n.FsInheritNo)
	}
	cor := " " + mark(0) + " " + label.Render(padVisual(i18n.T(i18n.FsTone), 6)) + " ◂ " + swatch + " " + i18n.T(toneLabels[tone]) + " ▸"
	icon := p.iconID()
	glyph := ""
	if iconsExplicit() {
		glyph = toned(tone, iconGlyph(icon)) + " "
	}
	ico := " " + mark(1) + " " + label.Render(padVisual(i18n.T(i18n.FsIcon), 6)) + " ◂ " + glyph + i18n.T(iconLabels[icon]) + " ▸"
	sub := "   " + label.Render("↳ "+i18n.T(i18n.FsInherit, inh))
	return []string{padVisual(cor, width), padVisual(ico, width), padVisual(sub, width)}
}

// folderPickLegend is the picker's legend (context folderstyle).
var folderPickLegend = []LegendItem{
	{"h l", i18n.FsLgChoose}, {"j k", i18n.FsLgLine}, {"⏎", i18n.FsLgApply}, {"Esc", i18n.LgCancel},
	{"x", i18n.FsLgClear}, {"i", i18n.FsLgInherit},
}
