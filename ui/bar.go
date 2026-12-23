package ui

// The smart command bar (docs/SPEC-COMMAND-BAR.md), the TUI side of the
// palette: one leading character picks the meaning of the query (§2).
//
//	(text)      commands, notes, books, settings (today's palette)
//	:           the scope registry (§3); :name␣ / Tab / Enter enters one
//	/           folders and notes as paths, Tab completes (§2.1)
//	"           full-text hits with line and snippet (§7, bar_search.go)
//	;           lumi's command line (`Space ;`), commands only
//
// A recognised prefix becomes a chip left of the input (m.bar.chip) and
// leaves the input text; Backspace on an empty input leaves the chip.
// `/`, `"` and item scopes use the split layout with a lazy preview
// (bar_view.go). `#tag` and `@person` (wave C2) are not wired yet: they
// stay plain text.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/vim"
)

type barMode int

const (
	bmAll barMode = iota
	bmScopes
	bmScope
	bmPath
	bmText
	bmCmdline
)

// barParse is parseBar's result (§2).
type barParse struct {
	mode    barMode
	scope   string // barScope: the scope id
	term    string
	path    string // barPath: the slash path ("/", "/Projetos/lu")
	unknown bool   // barScopes: no scope matches term
}

// barState is the bar's state beyond the query text.
type barState struct {
	// chip: "", ":" (scopes), "scope:<id>", "/" or `"`
	chip string
	// recents: the last entered scopes, most recent first (session only)
	recents []string
	// paths: the book's folders and notes for `/` (built on first use)
	paths []barPath
	// preview: pvKey is the entry whose preview is ready; scroll its
	// offset (Ctrl-d/u)
	pvGen  int
	pvKey  string
	pvNote *domain.Note
	scroll int
	// full-text: sTerm is the term of the running/last search
	sGen    int
	sTerm   string
	hits    []barHit
	sNotes  int
	sDone   bool
	sTrunc  bool
	sFresh  bool // the next batch replaces hits (a new term)
	cancel  context.CancelFunc
	pathsOf string // root the paths were built for
	// opened: when this device last opened each note of the book
	// (recents, local only) — the §4.2 recency boost
	opened map[string]time.Time
}

// barPath is one row of the `/` index.
type barPath struct {
	rel   string // slash path; folders end with "/"
	abs   string
	name  string // base name (folders without "/")
	dir   bool
	title string
}

// ---- scopes (§3) ------------------------------------------------------------

// barScopeDef binds a registry scope to the TUI's commands and items.
type barScopeDef struct {
	id        string
	label     i18n.Key
	aliases   []string
	needsBook bool
	cmds      []string // paletteCommands ids, in order
	items     string   // provider: notes, issues, projects, templates, books, themes, settings
}

// barScopes is the registry of SPEC-COMMAND-BAR §3 in its order. `ia`
// has no TUI commands yet (SPEC-AI runs on web/Mac): it is not listed.
var barScopes = []barScopeDef{
	{id: "projeto", label: i18n.BarScopeProjeto, aliases: []string{"proj", "project"}, needsBook: true, items: "projects",
		cmds: []string{"proj:home", "proj:backlog", "proj:plan", "proj:sprint", "proj:roadmap", "proj:issues", "proj:reports", "new:project", "new:sprint", "new:milestone", "new:epic"}},
	{id: "issue", label: i18n.BarScopeIssue, aliases: []string{"issues", "tarefa"}, needsBook: true, items: "issues",
		cmds: []string{"new:issue", "proj:issues"}},
	{id: "livro", label: i18n.BarScopeLivro, aliases: []string{"book", "vault"}, items: "books",
		cmds: []string{"books", "newbook", "linkbook", "sync", "prevbook", "nextbook", "root"}},
	{id: "nota", label: i18n.BarScopeNota, aliases: []string{"note", "notas"}, needsBook: true, items: "notes",
		cmds: []string{"create", "rename", "delete", "edit", "edit-other", "view-reader", "view-source", "view-preview", "view-board", "task:toggle", "task:status", "task:promote", "folder-style"}},
	{id: "paineis", label: i18n.BarScopePaineis, aliases: []string{"panes", "layout", "janela"}, needsBook: true,
		cmds: []string{"vsplit", "hsplit", "zoom", "float", "layout", "zen", "legend", "preview"}},
	{id: "tema", label: i18n.BarScopeTema, aliases: []string{"theme", "cor"}, items: "themes"},
	{id: "conta", label: i18n.BarScopeConta, aliases: []string{"account", "login"}, cmds: []string{"accounts"}},
	{id: "agenda", label: i18n.BarScopeAgenda, aliases: []string{"calendario", "hoje", "daily"}, needsBook: true,
		cmds: []string{"agenda", "calendar", "daily", "inicio"}},
	{id: "modelo", label: i18n.BarScopeModelo, aliases: []string{"template"}, needsBook: true, items: "templates",
		cmds: []string{"template:new", "template:insert"}},
	{id: "config", label: i18n.BarScopeConfig, aliases: []string{"settings", "ajustes"}, items: "settings", cmds: []string{"settings"}},
	{id: "ajuda", label: i18n.BarScopeAjuda, aliases: []string{"help"}, cmds: []string{"help", "legend"}},
}

func barScopeByID(id string) *barScopeDef {
	for i := range barScopes {
		if barScopes[i].id == id {
			return &barScopes[i]
		}
	}
	return nil
}

// noteItems: the scope lists notes (split layout with a preview).
func (s *barScopeDef) noteItems() bool {
	switch s.items {
	case "notes", "issues", "projects", "templates":
		return true
	}
	return false
}

// matchScopes is the scopes whose id, an alias or the label (either
// language) starts with term, accent- and case-insensitive.
func matchScopes(term string, hasBook bool) []*barScopeDef {
	t := foldString(strings.TrimSpace(term), true)
	var out []*barScopeDef
	for i := range barScopes {
		s := &barScopes[i]
		if s.needsBook && !hasBook {
			continue
		}
		names := append([]string{s.id, i18n.TIn(i18n.PtBR, s.label), i18n.TIn(i18n.En, s.label)}, s.aliases...)
		for _, n := range names {
			if strings.HasPrefix(foldString(n, true), t) {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

// scopeNamed resolves a typed `:name`: an exact id or alias, else the
// single scope it is a prefix of ("" when none or ambiguous).
func scopeNamed(name string, hasBook bool) string {
	n := foldString(strings.TrimSpace(name), true)
	if n == "" {
		return ""
	}
	ms := matchScopes(n, hasBook)
	for _, s := range ms {
		if s.id == n {
			return s.id
		}
		for _, a := range s.aliases {
			if foldString(a, true) == n {
				return s.id
			}
		}
	}
	if len(ms) == 1 {
		return ms[0].id
	}
	return ""
}

// ---- grammar (§2) -----------------------------------------------------------

// parseBar parses the bar: chip is the current chip ("" for a raw query
// as typed), input the text right of it.
func parseBar(chip, input string, hasBook bool) barParse {
	switch {
	case chip == ":":
		return parseBar("", ":"+input, hasBook)
	case strings.HasPrefix(chip, "scope:"):
		return barParse{mode: bmScope, scope: strings.TrimPrefix(chip, "scope:"), term: strings.TrimSpace(input)}
	case chip == "/":
		return parseBar("", "/"+input, hasBook)
	case chip == `"`:
		return barParse{mode: bmText, term: strings.TrimSpace(input)}
	}
	if input == "" {
		return barParse{mode: bmAll}
	}
	switch input[0] {
	case ' ':
		// the escape: a leading space is plain text
		return barParse{mode: bmAll, term: strings.TrimSpace(input)}
	case ';':
		return barParse{mode: bmCmdline, term: strings.TrimSpace(input[1:])}
	case ':':
		rest := input[1:]
		if i := strings.IndexByte(rest, ' '); i > 0 {
			if id := scopeNamed(rest[:i], hasBook); id != "" {
				return barParse{mode: bmScope, scope: id, term: strings.TrimSpace(rest[i+1:])}
			}
		}
		t := strings.TrimSpace(rest)
		return barParse{mode: bmScopes, term: t, unknown: t != "" && len(matchScopes(t, hasBook)) == 0}
	case '/':
		if hasBook {
			return barParse{mode: bmPath, term: input[1:], path: input}
		}
	case '"':
		if hasBook {
			return barParse{mode: bmText, term: strings.TrimSpace(input[1:])}
		}
	}
	return barParse{mode: bmAll, term: strings.TrimSpace(input)}
}

// barLayoutSplit: the mode lists items with a preview (§2 table).
func (p barParse) split() bool {
	switch p.mode {
	case bmPath, bmText:
		return true
	case bmScope:
		if s := barScopeByID(p.scope); s != nil {
			return s.noteItems()
		}
	}
	return false
}

func (m Model) barHasBook() bool { return m.rootDir != "" && m.hasBook() }

func (m Model) barParse() barParse { return parseBar(m.bar.chip, m.paletteQuery, m.barHasBook()) }

// ---- results ----------------------------------------------------------------

// barNotice is the list's first row when it says something (never blank).
func (m Model) barNotice(p barParse, n int) string {
	switch p.mode {
	case bmScopes:
		if p.unknown {
			return i18n.T(i18n.BarNoScope, p.term)
		}
	case bmText:
		switch {
		case len([]rune(p.term)) < 2:
			return i18n.T(i18n.BarTooShort)
		case m.bar.sTerm != p.term || !m.bar.sDone:
			return i18n.T(i18n.BarSearching)
		case n == 0:
			return i18n.T(i18n.BarNothingX, p.term)
		case m.bar.sTrunc:
			return i18n.T(i18n.BarPartial)
		}
	default:
		if n == 0 && p.term != "" {
			return i18n.T(i18n.BarNothingX, p.term)
		}
	}
	return ""
}

// paletteCap is the row cap per mode (§4.5).
func paletteCap(p barParse) int {
	switch p.mode {
	case bmPath:
		return 200
	case bmText:
		return barHitCap
	case bmScope:
		if p.scope == "tema" {
			return 300 // the catalogue and 200 files: a list to browse
		}
	}
	return 80
}

// paletteResults ranks the entries of the bar's current mode.
func (m Model) paletteResults() []paletteEntry {
	res, _ := m.barResults()
	return res
}

// barResults is the visible list and the total before the cap.
func (m Model) barResults() ([]paletteEntry, int) {
	p := m.barParse()
	var out []paletteEntry
	switch p.mode {
	case bmScopes:
		out = m.scopeRows(p)
	case bmScope:
		out = m.scopeResults(p)
	case bmPath:
		out = m.pathResults(p.term)
	case bmText:
		out = m.hitRows(p)
	case bmCmdline:
		out = m.rankEntries(p.term, m.commandEntries(nil), true)
	default:
		var all []paletteEntry
		all = append(all, m.commandEntries(nil)...)
		if m.bookMgr != nil {
			for i, b := range m.bookMgr.Registry() {
				all = append(all, paletteEntry{kind: palBook, label: b.Name, detail: i18n.T(i18n.PalTagBook), id: itoa(i)})
			}
		}
		all = append(all, m.paletteNotes...)
		all = append(all, m.paletteSettings...)
		out = m.rankEntries(p.term, all, false)
		// §14.2: the last row jumps to the full-text search
		if len([]rune(p.term)) >= 2 && m.barHasBook() {
			out = append(out, paletteEntry{kind: palJumpText, label: i18n.T(i18n.BarJumpText, p.term), id: p.term})
		}
	}
	total := len(out)
	if c := paletteCap(p); len(out) > c {
		out = out[:c]
	}
	return out, total
}

// commandEntries is paletteCommands translated (only ids when given).
func (m Model) commandEntries(ids []string) []paletteEntry {
	byID := map[string]paletteEntry{}
	var order []string
	for _, c := range paletteCommands {
		c.label = i18n.T(c.lk)
		// the other language's label stays searchable
		c.alt = i18n.TIn(i18n.PtBR, c.lk)
		if i18n.IsPT() {
			c.alt = i18n.TIn(i18n.En, c.lk)
		}
		byID[c.id] = c
		order = append(order, c.id)
	}
	if ids == nil {
		ids = order
	}
	out := make([]paletteEntry, 0, len(ids))
	for _, id := range ids {
		if c, ok := byID[id]; ok {
			out = append(out, c)
		}
	}
	return out
}

// kindOrder is the tie order of §4.4 (command, note, issue, book, theme).
func kindOrder(k paletteKind) int {
	switch k {
	case palCommand:
		return 0
	case palNote, palFolder:
		return 1
	case palBook:
		return 3
	case palTheme:
		return 4
	}
	return 5
}

// entryScore is the match score of q against an entry (-1: no match);
// a title match beats a group/path match (§4.1).
func entryScore(q string, e paletteEntry) int {
	s := fuzzyScore(q, e.label)
	if d := fuzzyScore(q, e.detail+"/"+e.label); d-5 > s {
		s = d - 5
	}
	if e.alt != "" {
		if a := fuzzyScore(q, e.alt); a-5 > s {
			s = a - 5
		}
	}
	return s
}

// recencyBoost is §4.2: notes opened in the last 14 days gain up to 9
// points (about one consecutive-letter run, so never more than a tier),
// decaying linearly; the last hour gets the full boost.
func recencyBoost(at, now time.Time) int {
	if at.IsZero() {
		return 0
	}
	age := now.Sub(at)
	const window = 14 * 24 * time.Hour
	switch {
	case age < time.Hour:
		return 9
	case age >= window:
		return 0
	}
	return int(9 * (window - age) / window)
}

// rankEntries filters and orders entries by score (stable on ties by
// kind, then title, then id); an empty query keeps the given order.
func (m Model) rankEntries(q string, all []paletteEntry, cmdsOnly bool) []paletteEntry {
	var out []paletteEntry
	now := time.Now()
	for _, e := range all {
		if cmdsOnly && e.kind != palCommand {
			continue
		}
		s := entryScore(q, e)
		if s < 0 {
			continue
		}
		if q != "" && e.kind == palNote {
			s += recencyBoost(m.bar.opened[e.id], now)
		}
		e.score = s
		out = append(out, e)
	}
	if q != "" {
		sort.SliceStable(out, func(i, j int) bool {
			a, b := out[i], out[j]
			if a.score != b.score {
				return a.score > b.score
			}
			if ka, kb := kindOrder(a.kind), kindOrder(b.kind); ka != kb {
				return ka < kb
			}
			if a.label != b.label {
				return a.label < b.label
			}
			return a.id < b.id
		})
	}
	return out
}

// scopeRows lists the scopes for `:` (recents first); an unknown name
// lists them all under the notice (LUMI-212: never an empty list).
func (m Model) scopeRows(p barParse) []paletteEntry {
	ms := matchScopes(p.term, m.barHasBook())
	if len(ms) == 0 {
		ms = matchScopes("", m.barHasBook())
	}
	rank := map[string]int{}
	for i, id := range m.bar.recents {
		rank[id] = i + 1
	}
	sort.SliceStable(ms, func(i, j int) bool {
		ri, rj := rank[ms[i].id], rank[ms[j].id]
		if (ri > 0) != (rj > 0) {
			return ri > 0
		}
		return ri < rj
	})
	out := make([]paletteEntry, 0, len(ms))
	for _, s := range ms {
		alias := ""
		if len(s.aliases) > 0 {
			alias = ":" + s.id + "  " + strings.Join(s.aliases, " ")
		}
		e := paletteEntry{kind: palScope, label: i18n.T(s.label), detail: alias, id: s.id}
		if n := m.scopeCount(s); n > 0 {
			e.keys = itoa(n)
		}
		out = append(out, e)
	}
	return out
}

// scopeCount is a scope's item count when cheap (already in memory).
func (m Model) scopeCount(s *barScopeDef) int {
	switch s.items {
	case "notes":
		return len(m.paletteNotes)
	case "books":
		if m.bookMgr != nil {
			return len(m.bookMgr.Registry())
		}
	case "themes":
		return len(theme.List())
	}
	return 0
}

// scopeResults is a scope's commands then items; with a term one ranked
// list, a "Novo …" command staying on top of an item scope (§3).
func (m Model) scopeResults(p barParse) []paletteEntry {
	s := barScopeByID(p.scope)
	if s == nil {
		return nil
	}
	if s.items == "themes" {
		return themeEntries(p.term) // no commands: only themes, in list order
	}
	cmds := m.commandEntries(s.cmds)
	items := m.scopeItems(s)
	if p.term == "" {
		return append(cmds, items...)
	}
	all := m.rankEntries(p.term, append(append([]paletteEntry{}, cmds...), items...), false)
	if s.items != "" {
		sort.SliceStable(all, func(i, j int) bool {
			return strings.HasPrefix(all[i].id, "new:") && !strings.HasPrefix(all[j].id, "new:")
		})
	}
	return all
}

// scopeItems is a scope's item provider.
func (m Model) scopeItems(s *barScopeDef) []paletteEntry {
	var out []paletteEntry
	switch s.items {
	case "notes":
		out = append(out, m.paletteNotes...)
		// recents first (§4.3), most recent first
		sort.SliceStable(out, func(i, j int) bool {
			return m.bar.opened[out[i].id].After(m.bar.opened[out[j].id])
		})
	case "issues", "projects":
		want := strings.TrimSuffix(s.items, "s")
		for _, e := range m.paletteNotes {
			if _, meta := kindAndMeta(e.id); meta != nil {
				if v, _ := meta["lumi"].(string); v == want {
					out = append(out, e)
				}
			}
		}
	case "templates":
		folder := m.templatesFolder()
		for _, e := range m.paletteNotes {
			rel, err := filepath.Rel(m.rootDir, e.id)
			if err == nil && strings.HasPrefix(filepath.ToSlash(rel), folder+"/") {
				out = append(out, e)
			}
		}
	case "books":
		if m.bookMgr != nil {
			for i, b := range m.bookMgr.Registry() {
				out = append(out, paletteEntry{kind: palBook, label: b.Name, detail: i18n.T(i18n.PalTagBook), id: itoa(i)})
			}
		}
	case "settings":
		out = append(out, m.paletteSettings...)
	}
	return out
}

// templatesFolder is the book's templates folder (SPEC-TEMPLATES).
func (m Model) templatesFolder() string {
	ctx := ops.Ctx{}
	m.bookCtx(&ctx)
	if ctx.Templates != nil && ctx.Templates.Folder != "" {
		return ctx.Templates.Folder
	}
	return ops.DefaultTemplatesFolder
}

// hitRows are the full-text hits as rows.
func (m Model) hitRows(p barParse) []paletteEntry {
	if len([]rune(p.term)) < 2 {
		return nil
	}
	out := make([]paletteEntry, 0, len(m.bar.hits))
	for _, h := range m.bar.hits {
		out = append(out, paletteEntry{kind: palHit, label: termsafe.Name(h.title), detail: termsafe.Name(h.rel), id: h.path, line: h.line, text: h.text, ranges: h.ranges})
	}
	return out
}

// ---- `/` paths (§2.1) -------------------------------------------------------

// buildBarPaths walks the book once for `/` (folders and notes, no note
// is read: titles come from the palette's note list).
func (m *Model) ensureBarPaths() {
	if m.bar.paths != nil && m.bar.pathsOf == m.rootDir {
		return
	}
	titles := map[string]string{}
	for _, e := range m.paletteNotes {
		titles[e.id] = e.label
	}
	root := m.rootDir
	paths := []barPath{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			paths = append(paths, barPath{rel: rel + "/", abs: p, name: d.Name(), dir: true})
			return nil
		}
		if !filesystem.IsNoteFile(d.Name()) && !isCanvasPath(p) {
			return nil
		}
		t := titles[p]
		if t == "" {
			t = strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		}
		paths = append(paths, barPath{rel: rel, abs: p, name: d.Name(), title: t})
		return nil
	})
	m.bar.paths, m.bar.pathsOf = paths, root
}

// parentOf is a path row's folder ("" at the root, else "a/b/").
func (bp barPath) parent() string {
	r := strings.TrimSuffix(bp.rel, "/")
	if i := strings.LastIndexByte(r, '/'); i >= 0 {
		return r[:i+1]
	}
	return ""
}

func (bp barPath) entry() paletteEntry {
	if bp.dir {
		return paletteEntry{kind: palFolder, label: bp.name + "/", detail: strings.TrimSuffix(bp.parent(), "/"), id: bp.abs, rel: bp.rel}
	}
	return paletteEntry{kind: palNote, label: bp.title, detail: bp.rel, id: bp.abs, rel: bp.rel}
}

// pathResults lists `/term`: the children of the typed folder filtered by
// the last segment, folders first; with no "/" in term every path of the
// book is a candidate (flat).
func (m Model) pathResults(term string) []paletteEntry {
	type scored struct {
		bp    barPath
		score int
	}
	var cands []scored
	if term != "" && !strings.Contains(term, "/") {
		for _, bp := range m.bar.paths {
			s := fuzzyScore(term, bp.name)
			if r := fuzzyScore(term, bp.rel) - 5; r > s {
				s = r
			}
			if t := fuzzyScore(term, bp.title); !bp.dir && t > s {
				s = t
			}
			if s >= 0 {
				cands = append(cands, scored{bp, s})
			}
		}
	} else {
		dir, seg := "", term
		if i := strings.LastIndexByte(term, '/'); i >= 0 {
			dir, seg = term[:i+1], term[i+1:]
		}
		for _, bp := range m.bar.paths {
			if !strings.EqualFold(bp.parent(), dir) {
				continue
			}
			s := 0
			if seg != "" {
				s = fuzzyScore(seg, bp.name)
				if t := fuzzyScore(seg, bp.title); !bp.dir && t > s {
					s = t
				}
				if s < 0 {
					continue
				}
			}
			cands = append(cands, scored{bp, s})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.bp.dir != b.bp.dir {
			return a.bp.dir
		}
		return strings.ToLower(a.bp.rel) < strings.ToLower(b.bp.rel)
	})
	out := make([]paletteEntry, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.bp.entry())
	}
	return out
}

// pathUp drops the last segment of a `/` input ("a/b/" → "a/", "a/b" → "a/").
func pathUp(in string) string {
	r := strings.TrimSuffix(in, "/")
	if i := strings.LastIndexByte(r, '/'); i >= 0 {
		return r[:i+1]
	}
	return ""
}

// ---- keys (§6) --------------------------------------------------------------

func (m *Model) openPalette(prefix string) {
	m.barCancelSearch()
	m.showPalette = true
	m.paletteQuery = ""
	m.paletteCursor = 0
	recents := m.bar.recents
	m.bar = barState{recents: recents, opened: openedIn(m.rootDir)}
	m.paletteSettings = m.settingsPaletteEntries()
	m.paletteNotes = collectNotes(m.rootDir)
	if prefix != "" {
		m.paletteQuery = prefix
		m.barPromote()
	}
}

// openedIn is when each note of the book at root was last opened here.
func openedIn(root string) map[string]time.Time {
	out := map[string]time.Time{}
	if root == "" {
		return out
	}
	for _, e := range recents.Load() {
		if filepath.Clean(e.Root) == filepath.Clean(root) {
			out[e.Abs()] = e.At
		}
	}
	return out
}

// closePalette closes the bar and stops its work.
func (m *Model) closePalette() {
	m.showPalette = false
	m.barCancelSearch()
	m.bar.chip = ""
}

func (m Model) updatePalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.barParse()
	res := m.paletteResults()
	cur := func() (paletteEntry, bool) {
		if m.paletteCursor < len(res) {
			return res[m.paletteCursor], true
		}
		return paletteEntry{}, false
	}
	switch key := msg.String(); key {
	case "esc", "ctrl+c":
		m.closePalette()
		return m, nil
	case "down", "ctrl+n", "ctrl+j":
		if len(res) > 0 {
			m.paletteCursor = (m.paletteCursor + 1) % len(res)
		}
		return m, m.barQueuePreview()
	case "up", "ctrl+p", "ctrl+k":
		if len(res) > 0 {
			m.paletteCursor = (m.paletteCursor - 1 + len(res)) % len(res)
		}
		return m, m.barQueuePreview()
	case "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b":
		g := m.barGeometry(p)
		if g.pvRows > 0 {
			step := max(1, g.pvRows/2)
			if key == "ctrl+f" || key == "ctrl+b" {
				step = max(1, g.pvRows-1)
			}
			if key == "ctrl+u" || key == "ctrl+b" {
				step = -step
			}
			m.bar.scroll += step
			if e, ok := cur(); ok && e.kind != palHit {
				m.bar.scroll = max(0, m.bar.scroll)
			}
			return m, nil
		}
		// no preview: the list moves half a page
		if len(res) > 0 {
			step := max(1, g.listRows/2)
			if key == "ctrl+u" || key == "ctrl+b" {
				step = -step
			}
			m.paletteCursor = clamp(m.paletteCursor+step, 0, len(res)-1)
		}
		return m, nil
	case "tab":
		e, ok := cur()
		switch {
		case p.mode == bmScopes && ok && e.kind == palScope:
			m.enterScope(e.id)
			return m, m.barQueuePreview()
		case p.mode == bmPath && ok:
			m.paletteQuery = e.rel
			m.paletteCursor = 0
			return m, m.barQueuePreview()
		}
		return m, nil
	case "shift+tab":
		switch {
		case p.mode == bmPath && m.paletteQuery != "":
			m.paletteQuery = pathUp(m.paletteQuery)
			m.paletteCursor = 0
			return m, m.barQueuePreview()
		case p.mode == bmScope:
			m.leaveChip()
			return m, nil
		}
		return m, nil
	case "backspace":
		if m.paletteQuery == "" && m.bar.chip != "" {
			m.leaveChip()
			return m, m.barSchedule()
		}
		if p.mode == bmPath && strings.HasSuffix(m.paletteQuery, "/") {
			m.paletteQuery = pathUp(m.paletteQuery)
			m.paletteCursor = 0
			return m, m.barQueuePreview()
		}
	case "ctrl+v", "ctrl+s":
		e, ok := cur()
		if !ok || (e.kind != palNote && e.kind != palHit) {
			return m, nil
		}
		m.closePalette()
		how := map[string]string{"ctrl+v": "vsplit", "ctrl+s": "hsplit"}[key]
		return m.barOpenNote(e.id, e.line, how)
	case "enter":
		e, ok := cur()
		if !ok {
			if p.mode == bmScopes || p.mode == bmText {
				return m, nil
			}
			m.closePalette()
			return m, nil
		}
		switch e.kind {
		case palScope:
			m.enterScope(e.id)
			return m, m.barQueuePreview()
		case palJumpText:
			m.bar.chip, m.paletteQuery, m.paletteCursor = `"`, e.id, 0
			return m, m.barSchedule()
		}
		m.closePalette()
		return m.runPaletteEntry(e)
	}
	if v, ok := editLine(m.paletteQuery, msg); ok {
		if v == m.paletteQuery {
			return m, nil
		}
		// The Space leader tree (SPEC-KEYMAP §3.1): a fresh query that is
		// exactly a sequence runs it (`Space g h` → Início); `all` only.
		if m.bar.chip == "" {
			if id, ok := leaderSequences[v]; ok {
				m.closePalette()
				return m.runCommand(id)
			}
		}
		m.paletteQuery = v
		m.paletteCursor = 0
		m.barPromote()
		return m, m.barSchedule()
	}
	return m, nil
}

// barPromote turns a leading prefix character into a chip (§2 "Chip"),
// and a typed `:name␣` into the entered scope.
func (m *Model) barPromote() {
	q := m.paletteQuery
	if m.bar.chip == "" && q != "" {
		switch c := q[0]; {
		case c == ':', (c == '/' || c == '"') && m.barHasBook():
			m.bar.chip, m.paletteQuery = q[:1], q[1:]
		}
		if m.bar.chip == "/" {
			m.ensureBarPaths()
		}
	}
	if m.bar.chip == ":" {
		if p := parseBar(":", m.paletteQuery, m.barHasBook()); p.mode == bmScope {
			m.enterScope(p.scope)
			m.paletteQuery = p.term
		}
	}
}

// enterScope sets the scope chip and remembers the scope (§3 recents).
func (m *Model) enterScope(id string) {
	m.bar.chip = "scope:" + id
	m.paletteQuery, m.paletteCursor = "", 0
	r := []string{id}
	for _, x := range m.bar.recents {
		if x != id && len(r) < 3 {
			r = append(r, x)
		}
	}
	m.bar.recents = r
}

// leaveChip: a scope chip goes back to the scope list, any other chip
// (and the scope list) to `all` (§2 "Leaving").
func (m *Model) leaveChip() {
	if strings.HasPrefix(m.bar.chip, "scope:") {
		m.bar.chip = ":"
	} else {
		m.bar.chip = ""
	}
	m.paletteQuery, m.paletteCursor = "", 0
	m.bar.pvKey = ""
}

// barSchedule is the work after the query changed: the debounced
// full-text search (`"` only) and the preview.
func (m *Model) barSchedule() tea.Cmd {
	p := m.barParse()
	var search tea.Cmd
	if p.mode == bmText {
		search = m.barQueueSearch(p.term)
	} else {
		m.barCancelSearch()
	}
	return tea.Batch(search, m.barQueuePreview())
}

// barCancelSearch stops a running scan (the next keystroke, close).
func (m *Model) barCancelSearch() {
	if m.bar.cancel != nil {
		m.bar.cancel()
		m.bar.cancel = nil
	}
}

// barQueueSearch debounces the scan of term (§7.1: 120 ms rest).
func (m *Model) barQueueSearch(term string) tea.Cmd {
	if term == m.bar.sTerm && (m.bar.cancel != nil || m.bar.sDone) {
		return nil
	}
	m.barCancelSearch()
	m.bar.sGen++
	m.bar.sTerm = term
	m.bar.sDone, m.bar.sTrunc, m.bar.sFresh = false, false, true
	if len([]rune(term)) < 2 {
		m.bar.hits, m.bar.sNotes, m.bar.sDone = nil, 0, true
		return nil
	}
	gen := m.bar.sGen
	return tea.Tick(barSearchRest, func(time.Time) tea.Msg { return barSearchTickMsg{gen: gen} })
}

// onBarSearchTick starts the scan when the term rested.
func (m Model) onBarSearchTick(msg barSearchTickMsg) (Model, tea.Cmd) {
	if !m.showPalette || msg.gen != m.bar.sGen || m.bar.sDone {
		return m, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.bar.cancel = cancel
	return m, startBarSearch(ctx, m.rootDir, m.bar.sTerm, msg.gen)
}

// onBarSearch takes a streamed batch (stale generations are dropped).
func (m Model) onBarSearch(msg barSearchMsg) (Model, tea.Cmd) {
	if !m.showPalette {
		m.barCancelSearch()
		return m, nil
	}
	if msg.gen != m.bar.sGen {
		return m, nil // cancelled when the term changed
	}
	if m.bar.sFresh {
		m.bar.hits, m.bar.sNotes, m.bar.sFresh = nil, 0, false
		m.paletteCursor = 0
	}
	first := len(m.bar.hits) == 0 && len(msg.hits) > 0
	m.bar.hits = append(m.bar.hits, msg.hits...)
	m.bar.sNotes += msg.notes
	if msg.done {
		m.bar.sDone, m.bar.sTrunc = true, msg.truncated
		if m.bar.cancel != nil {
			m.bar.cancel()
			m.bar.cancel = nil
		}
		var c tea.Cmd
		if first || len(m.bar.hits) == 0 {
			c = m.barQueuePreview()
		}
		return m, c
	}
	var c tea.Cmd
	if first {
		c = m.barQueuePreview()
	}
	return m, tea.Batch(waitBarSearch(msg.ch), c)
}

// ---- preview (§5) -----------------------------------------------------------

type barPreviewTickMsg struct{ gen int }

type barPreviewMsg struct {
	gen  int
	key  string
	note *domain.Note
}

// barEntryKey identifies a row for the preview.
func barEntryKey(e paletteEntry) string {
	return itoa(int(e.kind)) + "\x00" + e.id + "\x00" + itoa(e.line)
}

// barPreviewable: the row has a preview.
func barPreviewable(e paletteEntry) bool {
	return e.kind == palNote || e.kind == palFolder || e.kind == palHit
}

// barQueuePreview restarts the rest timer of the highlighted row's
// preview (§5 "Lazy": 100 ms in the TUI); nothing when none is shown.
func (m *Model) barQueuePreview() tea.Cmd {
	m.bar.pvGen++
	m.bar.scroll = 0
	p := m.barParse()
	if m.barGeometry(p).pvRows == 0 {
		return nil
	}
	gen := m.bar.pvGen
	return tea.Tick(barPreviewRest, func(time.Time) tea.Msg { return barPreviewTickMsg{gen: gen} })
}

// onBarPreviewTick loads the rested row's preview off the UI thread.
func (m Model) onBarPreviewTick(msg barPreviewTickMsg) (Model, tea.Cmd) {
	if !m.showPalette || msg.gen != m.bar.pvGen {
		return m, nil
	}
	return m, m.barPreviewCmd()
}

// barPreviewCmd reads the highlighted row's note and warms its rendering
// (the prose cache), so View only hits caches.
func (m Model) barPreviewCmd() tea.Cmd {
	res := m.paletteResults()
	if m.paletteCursor >= len(res) || !barPreviewable(res[m.paletteCursor]) {
		return nil
	}
	e := res[m.paletteCursor]
	gen, key := m.bar.pvGen, barEntryKey(e)
	g := m.barGeometry(m.barParse())
	m.prose = m.prose.snapshot() // the theme may change while it renders
	return func() tea.Msg {
		out := barPreviewMsg{gen: gen, key: key}
		switch e.kind {
		case palNote:
			n, _ := filesystem.ReadNote(e.id)
			if n != nil && !isCanvasPath(e.id) {
				m.renderNoteBody(n.Content, e.id, g.pvW-2)
			}
			out.note = n
		case palHit:
			barDocFor(e.id, nil)
		}
		return out
	}
}

func (m Model) onBarPreview(msg barPreviewMsg) (Model, tea.Cmd) {
	if !m.showPalette || msg.gen != m.bar.pvGen {
		return m, nil
	}
	m.bar.pvKey, m.bar.pvNote = msg.key, msg.note
	return m, nil
}

// ---- running rows -----------------------------------------------------------

// barOpenNote opens path (at a 1-based file line when > 0) here or in a
// split (how: "", "vsplit", "hsplit").
func (m Model) barOpenNote(path string, line int, how string) (tea.Model, tea.Cmd) {
	n, err := filesystem.ReadNote(path)
	if n == nil || err != nil {
		return m, nil
	}
	var cmd tea.Cmd
	if how != "" && m.ws != nil && m.ws.root != nil {
		if m.floatExp {
			m.closeOverlay()
		}
		cmd = m.openNoteIn(n, how)
	} else {
		cmd = m.navigateTo(filepath.Dir(path), 0)
		m.clearFilter()
		m.pendingSelect = path
		if m.floatExp {
			m.closeOverlay()
		}
		m.openNote(n)
	}
	if line > 0 {
		m.revealFileLine(path, line)
	}
	return m, tea.Batch(cmd, m.shapeCmd())
}

// revealFileLine puts the focused pane on a 1-based line of the file
// (frontmatter counted, as the search reports it).
func (m *Model) revealFileLine(path string, line int) {
	p := m.focusedPane()
	if p == nil || p.buf == nil || p.buf.path != path {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	head, _, _ := filesystem.ReadRaw(path)
	off := strings.Count(head, "\n")
	if head == "" {
		s := string(data)
		off = strings.Count(s[:len(s)-len(strings.TrimLeft(s, "\r\n"))], "\n")
	}
	bl := line - 1 - off
	if bl < 0 {
		bl = 0
	}
	pos := vim.Pos{Line: bl}
	p.buf.eng.SetCursor(pos)
	p.buf.eng.Top = max(0, bl-2)
	p.cur, p.top = p.buf.eng.Cursor(), p.buf.eng.Top
	if p.view == viewReader {
		p.anchor = bl + 1
	}
	m.statusMsg = "↪ L" + itoa(line)
}

// barOpenFolder opens the floating explorer at a folder (§2.1 Enter).
func (m Model) barOpenFolder(abs string) (tea.Model, tea.Cmd) {
	m.syncFocusOut()
	m.clearFilter()
	m.pane = PaneList
	m.openOverlay()
	cmd := m.navigateTo(abs, 0)
	if cmd == nil {
		cmd = m.loadItems
	}
	return m, cmd
}

// barApplyTheme makes a theme the current one for its mode.
func (m Model) barApplyTheme(name string) (tea.Model, tea.Cmd) {
	in, ok := theme.Find(name)
	if !ok {
		m.statusMsg = theme.MissingText(name)
		return m, nil
	}
	key, label := "light_theme", i18n.SetLightTheme
	if in.Dark {
		key, label = "dark_theme", i18n.SetDarkTheme
	}
	cmd, err := m.applyConfigChange(key, name)
	// said, because the other mode's theme changes nothing on the screen
	m.statusMsg = i18n.T(label) + ": " + in.Name
	if err != nil {
		m.statusMsg = err.Error()
	}
	return m, cmd
}
