package ui

// The projects v2 screen (docs/SPEC-PROJECTS-V2.md §6,
// SPEC-NAVEGACAO-PROJETOS §1–§5): a `lumi: project` note on a
// projects.model 2 book opens as one bar of six views over one cursor,
// one filter and one grouping: 1 Quadro (the default), 2 Lista, 3 Árvore,
// 4 Ciclo, 5 Roadmap, 6 Relatórios (`v` opens the view picker, `]v` /
// `[v` step them; Ciclo and Relatórios are p2_cycle.go and p2_reports.go).
//
//	j k gg G ⌃d ⌃u   cursor        h l      Quadro: column / Árvore: fold, unfold
//	⏎ o              open the issue note here / beside     / n N filter
//	H L J K          status back/next · rank down/up (issue.move)
//	x m t p > < c r  done · status · type · projects · parent · cycle · release
//	a A              quick capture (the capture line of §6.1) / a child
//	s b c m o n a    lenses · s g groups · z o c a folds · V select · dd cancel
//	f F u ⌃r R       hints · undo/redo · reports drawer
//
// Reads and writes go through Services.ProjectOp (the executor on a bound
// book, the planners on a local one: the same ops the `lumi issue` verbs
// run), always off the UI thread; the focused card never leaves its
// column's visible window (scrollTop keeps it in view on every render).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/ViniZap4/lumi-spec/go/projnav"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kindstyle"
	"github.com/vinizap/lumi/tui-client/notestate"
)

// The issue displays (Lista, Quadro, Árvore share the issue rows), and
// the tabs: the issue displays, Roadmap, Ciclo and Relatórios.
const (
	p2List = iota
	p2Board
	p2Tree
	p2DisplayCount
)

const (
	p2TabIssues = iota
	p2TabRoadmap
	p2TabCycle
	p2TabReports
)

var p2DisplayIDs = []string{"list", "board", "tree"}

// Groupings of the list (`s g` cycles them).
const (
	p2ByStatus = iota
	p2Flat
	p2ByProject
	p2ByType
	p2ByCycle
	p2ByParent
	p2GroupCount
)

// p2Row is one issue.list row.
type p2Row struct {
	Path       string   `json:"path"`
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Type       string   `json:"type"`
	Status     string   `json:"status"`
	Category   string   `json:"category"`
	Priority   string   `json:"priority"`
	Projects   []string `json:"projects"`
	Parent     string   `json:"parent"`
	Rank       string   `json:"rank"`
	Cycle      string   `json:"cycle"`
	Release    string   `json:"release"`
	Assignee   string   `json:"assignee"`
	Est        *float64 `json:"est"`
	Due        string   `json:"due"`
	ClosedAt   string   `json:"closed_at"`
	Depth      int      `json:"depth"`
	Ghost      bool     `json:"ghost"`
	Broken     bool     `json:"broken"`
	Incomplete bool     `json:"incomplete"`
	Rollup     *struct {
		Leaves  int     `json:"leaves"`
		Done    int     `json:"done"`
		Percent float64 `json:"percent"`
	} `json:"rollup"`
}

// ref is how an op names the issue: its key, else its path.
func (r p2Row) ref() string {
	if r.Key != "" {
		return r.Key
	}
	return strings.TrimSuffix(r.Path, ".md")
}

// p2View is one project screen (shared by Model copies).
type p2View struct {
	root, bookID string
	projPath     string // the project note, book-relative
	title        string
	overview     bool

	tab     int
	display int
	query   string // the user's filter (`/`)
	lens    string // open (default) | backlog | cycle | mine | none | all
	group   int

	rows     []p2Row // flat rows, then the tree rows
	tree     []p2Row
	shape    string // what the issue rows were read as: "flat" | "tree" ("" none yet)
	total    int
	roadmap  map[string]any
	statuses []ops.IssueStatus
	types    []ops.IssueType
	loaded   bool
	err      string
	gen      int

	focus  string // the focused issue's path: one cursor for the three displays
	shared string // the person's cursor issue (§2): set only when they move it
	rcur   int    // roadmap row
	// roadEnter: the next Roadmap read lands on the shared cursor (§2)
	// instead of keeping the bar the cursor was on
	roadEnter bool
	colTop    map[int]int
	folded    map[string]bool
	gfold     map[string]bool // Lista: the folded groups (groupKey), §7
	visual    bool
	vAnchor   string
	confirm   bool
	zoom      int // roadmap: 0 months, 1 weeks

	prefix, count string
	gkeys         []string // the `g`-digits sequence so far (projnav.GotoKeys)
	refused       int      // keys refused by the focused zone (§3.1)
	swallow       string   // the panel refused this prefix: its next key goes with it
	hints         paneHints
	undo, redo    []string
	last          string // the verb `.` does not repeat here; the last write's name
	pending       []string
	projects      []p2Project // the book's projects (picker), loaded with the rows

	// Quadro vivo (SPEC-QUADRO-VIVO): the book's flow policy, the empty
	// stage the board cursor is on ("" = a card), each column's last stop,
	// the per-issue details read from the files (progress, trail,
	// comments), a move waiting for the inline confirm, a counted H/L.
	policy      string
	slot        string
	colMem      map[string]string
	details     map[string]*p2Detail
	confirmMove *p2Pending
	repeat      repeatMove
	panel       p2Panel
	nk          notestate.Key // this device's key of the book's notes (drafts, read markers)

	// Typed properties (SPEC-PROPRIEDADES): the book's `properties:`
	// schema, its members and its note paths (the note picker). They load
	// with the first read and again only when marked stale (a settings
	// feed event for the schema and members, a mirror pull for the notes),
	// never on every reload after a write.
	propSchema map[string]any
	members    []string
	notes      []string
	propsStale bool
	notesStale bool

	// Ciclo and Relatórios (SPEC-NAVEGACAO-PROJETOS §6, p2_cycle.go,
	// p2_reports.go): the cycle.summary rows in ruler order, the viewed
	// cycle's path ("" the default), its cycle.report, project.status and
	// every issue's row (Relatórios), Ciclo's column (0 Backlog, 1 the
	// cycle), the report chart and its table, the read generations of
	// the summary-only and report-only reads, a cycle move waiting for
	// the summary, and the count before a `]` / `[` chord.
	cycles     []p2Cycle
	cycLoaded  bool
	cycErr     string
	cycle      string
	report     *p2Report
	pstatus    map[string]any
	repRows    []p2Row
	ccol       int
	chart      int
	table      bool
	cgen, rgen int
	cycPending *p2CycAct
	pcount     int
}

// p2Project is one entry of project.list.
type p2Project struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Filter   string `json:"filter"`
	Overview bool   `json:"overview"`
}

func newP2View(root, bookID, projPath string) *p2View {
	return &p2View{root: root, bookID: bookID, projPath: projPath, lens: "open", colTop: map[int]int{},
		roadEnter: true, folded: map[string]bool{}, gfold: map[string]bool{}, statuses: ops.DefaultIssueStatuses(), types: ops.DefaultIssueTypes(),
		propsStale: true, notesStale: true}
}

// --- history ---------------------------------------------------------------------

// The pane history entry of a project (SPEC-NAVEGACAO-PROJETOS §5): its id
// is `project2:<path>` without the view, so a view, lens, filter or cursor
// change updates the entry instead of pushing one; extra holds the
// projnav.Entry the restore re-applies (never the panel).

var p2GroupIDs = []string{"category", "none", "project", "type", "cycle", "parent"}

// histEntry is the screen's state as a projnav history entry.
func (v *p2View) histEntry() projnav.Entry {
	e := projnav.Entry{Kind: "project", Target: v.projPath, View: v.viewID(), Filter: v.query, Cursor: v.shared}
	if v.overview {
		e.Kind = "overview"
	}
	if v.lens != "open" {
		e.Lens = v.lens // the defaults stay out of the entry
	}
	if v.group != p2ByStatus {
		e.Group = p2GroupIDs[clamp(v.group, 0, p2GroupCount-1)]
	}
	if v.tab == p2TabCycle {
		e.Cycle = v.cycle // its path, never its name
	}
	return e
}

func (v *p2View) histExtra() string {
	b, _ := json.Marshal(v.histEntry())
	return string(b)
}

// restore applies a history entry's extra: view, lens, filter, grouping
// and the cursor issue; the panel stays closed (it is never restored).
func (v *p2View) restore(extra string) {
	var e projnav.Entry
	if json.Unmarshal([]byte(extra), &e) != nil {
		return
	}
	if id, ok := projnav.Parse(string(e.View), ""); ok {
		v.tab, v.display = p2TabOf(id, v.display)
	}
	v.lens, v.query, v.group = firstNonEmptyStr(e.Lens, "open"), e.Filter, p2ByStatus
	for i, g := range p2GroupIDs {
		if g == e.Group {
			v.group = i
		}
	}
	if e.Cursor != "" {
		v.focus, v.shared = e.Cursor, e.Cursor
	}
	// a cycle path that no longer exists restores the default cycle
	// (viewedPath, on the next read)
	v.cycle = e.Cycle
	v.roadEnter = true
	v.panel.open, v.panel.focus, v.panel.zoom = false, false, false
}

// --- views ---------------------------------------------------------------------

// viewID is the view the screen shows (projnav ids).
func (v *p2View) viewID() projnav.View {
	switch v.tab {
	case p2TabRoadmap:
		return projnav.ViewRoadmap
	case p2TabCycle:
		return projnav.ViewCycle
	case p2TabReports:
		return projnav.ViewReports
	}
	return []projnav.View{projnav.ViewList, projnav.ViewBoard, projnav.ViewTree}[clamp(v.display, 0, p2DisplayCount-1)]
}

// p2TabOf is the tab and issue display of a view; the views without an
// issue display keep display (the last one, for the way back).
func p2TabOf(id projnav.View, display int) (tab, disp int) {
	switch id {
	case projnav.ViewList:
		return p2TabIssues, p2List
	case projnav.ViewBoard:
		return p2TabIssues, p2Board
	case projnav.ViewTree:
		return p2TabIssues, p2Tree
	case projnav.ViewRoadmap:
		return p2TabRoadmap, display
	case projnav.ViewCycle:
		return p2TabCycle, display
	case projnav.ViewReports:
		return p2TabReports, display
	}
	return p2TabIssues, display
}

// issueTab: the view has an issue cursor and the panel (Quadro, Lista,
// Árvore and Ciclo, §4).
func (v *p2View) issueTab() bool { return v.tab == p2TabIssues || v.tab == p2TabCycle }

// p2ViewLabel is a view's bar label in the UI language.
func p2ViewLabel(id projnav.View) string {
	return i18n.T(map[projnav.View]i18n.Key{
		projnav.ViewBoard: i18n.PnavViewBoard, projnav.ViewList: i18n.PnavViewList, projnav.ViewTree: i18n.PnavViewTree,
		projnav.ViewCycle: i18n.PnavViewCycle, projnav.ViewRoadmap: i18n.PnavViewRoadmap, projnav.ViewReports: i18n.PnavViewReports,
	}[id])
}

// --- queries ---------------------------------------------------------------------

var reHasStatus = regexp.MustCompile(`(^|\s)status:`)

// lensQuery is the filter a quick lens stands for (SPEC-PROJECTS-V2 §6.1).
func lensQuery(lens string) string {
	switch lens {
	case "backlog":
		return "status:backlog"
	case "cycle":
		return "cycle:current"
	case "mine":
		return "assignee:me"
	case "none":
		return "project:none"
	case "all":
		return "status:all"
	}
	return ""
}

// effQuery is what issue.list gets: the lens, then the user's filter (a
// status: term of the user's wins over the lens).
func (v *p2View) effQuery() string {
	q := strings.TrimSpace(v.query)
	if l := lensQuery(v.lens); l != "" && !(reHasStatus.MatchString(" "+q) && strings.HasPrefix(l, "status:")) {
		if q == "" {
			return l
		}
		return l + " " + q
	}
	return q
}

// --- model detection and opening ----------------------------------------------------

var reLumiProjectFM = regexp.MustCompile(`(?m)^lumi:\s*["']?project["']?\s*$`)

// isP2ProjectNote: abs is a `lumi: project` note (any file name).
func isP2ProjectNote(abs string) bool {
	if !strings.HasSuffix(strings.ToLower(abs), ".md") {
		return false
	}
	b, err := os.ReadFile(abs)
	if err != nil || !strings.HasPrefix(string(b), "---") {
		return false
	}
	fm := string(b)
	if i := strings.Index(fm[3:], "\n---"); i >= 0 {
		fm = fm[:i+3]
	}
	return reLumiProjectFM.MatchString(fm)
}

// projectsModel is the book's projects.model (1 without the service).
func (m Model) projectsModel() int {
	if Services.ProjectsInfo == nil || !m.hasBook() {
		return 1
	}
	model, _, _ := Services.ProjectsInfo(m.activeBookID, m.rootDir)
	return model
}

// attachProjectV2 gives a pane showing a `lumi: project` note of a model 2
// book its screen; true when it did (the v1 view then stays off).
func (m *Model) attachProjectV2(p *notePane) bool {
	if p == nil || p.p2 != nil || p.projOff || p.view != viewReader || p.buf == nil || !isP2ProjectNote(p.buf.path) || m.projectsModel() != 2 {
		return false
	}
	v := newP2View(m.rootDir, m.activeBookID, m.relOf(p.buf.path))
	v.title = strings.TrimSuffix(filepath.Base(p.buf.path), ".md")
	if n := p.buf.note; n != nil && n.Title != "" {
		v.title = n.Title
	}
	v.overview = noteScopeAll(p.buf.path)
	v.nk, v.panel.grid = m.noteKey(""), m.cfg != nil && m.cfg.PanelProps
	// the remembered view of this project on this device, else Quadro
	// (Lista for the overview)
	id := projnav.Default(v.overview)
	if d, ok := projnav.Parse(m.projectDisplay(v), ""); ok {
		id = d
	}
	v.tab, v.display = p2TabOf(id, p2Board)
	if f := noteFilterKey(p.buf.path); f != "" {
		v.query = f
	}
	p.p2, p.cal, p.proj = v, nil, nil
	return true
}

func (v *p2View) displayKey() string { return v.bookID + "/" + v.projPath }

var reScopeAll = regexp.MustCompile(`(?m)^scope:\s*["']?all["']?\s*$`)
var reFilterKey = regexp.MustCompile(`(?m)^filter:\s*(.+?)\s*$`)

func frontmatterOf(abs string) string {
	b, err := os.ReadFile(abs)
	if err != nil || !strings.HasPrefix(string(b), "---") {
		return ""
	}
	fm := string(b)
	if i := strings.Index(fm[3:], "\n---"); i >= 0 {
		fm = fm[:i+3]
	}
	return fm
}

func noteScopeAll(abs string) bool { return reScopeAll.MatchString(frontmatterOf(abs)) }

// noteFilterKey is the project note's saved default filter.
func noteFilterKey(abs string) string {
	if m := reFilterKey.FindStringSubmatch(frontmatterOf(abs)); m != nil {
		return strings.Trim(m[1], `"'`)
	}
	return ""
}

// --- loading -------------------------------------------------------------------------

// p2LoadedMsg carries a read back to the UI thread.
type p2LoadedMsg struct {
	v        *p2View
	gen      int
	rows     []p2Row
	total    int
	roadmap  map[string]any
	statuses []ops.IssueStatus
	types    []ops.IssueType
	projects []p2Project
	policy   string
	details  map[string]*p2Detail
	err      error
	// typed properties (p2_props.go): read only when the view asked
	// (propsRead / notesRead); a nil value is one that could not be read
	propsRead  bool
	notesRead  bool
	propSchema map[string]any
	members    []string
	notes      []string
	// kind: "" the screen's read; "cycles" the summary only, "report"
	// the viewed cycle's report only (p2_cycle.go), each with its own
	// generation
	kind string
	cyc  p2CycData
}

// p2DoneMsg is a write's answer.
type p2DoneMsg struct {
	v         *p2View
	changeset string
	focus     string // the issue to focus after the reload ("" keep)
	err       error
	note      string     // a status line to show
	undo      bool       // the write was an undo or redo
	sent      *sentDraft // a comment send: its draft goes only when it lands
	cycle     string     // a created cycle: viewed once the screen reloads
}

func toP2Rows(res any) (rows []p2Row, total int, next string) {
	var page struct {
		Rows  []p2Row `json:"rows"`
		Total int     `json:"total"`
		Next  string  `json:"next"`
	}
	b, _ := json.Marshal(res)
	_ = json.Unmarshal(b, &page)
	return page.Rows, page.Total, page.Next
}

// loadP2 reads the screen's data off the UI thread.
func (m *Model) loadP2(v *p2View) tea.Cmd {
	if v == nil {
		return nil
	}
	v.gen++
	gen, bookID, root := v.gen, v.bookID, v.root
	op := Services.ProjectOp
	info := Services.ProjectsInfo
	if op == nil {
		v.err = i18n.T(i18n.P2Unavailable)
		return nil
	}
	tab, display, proj, query := v.tab, v.display, v.projPath, v.effQuery()
	withProps, withNotes := v.propsStale, v.notesStale
	cycProject, wanted, do := v.cycProject(), v.cycle, v.opFn()
	return func() tea.Msg {
		out := p2LoadedMsg{v: v, gen: gen}
		args := func(a map[string]any) map[string]any {
			if proj != "" {
				a["project"] = strings.TrimSuffix(proj, ".md")
			}
			if query != "" {
				a["query"] = query
			}
			return a
		}
		if info != nil {
			_, out.statuses, out.types = info(bookID, root)
		}
		if fp := Services.FlowPolicy; fp != nil {
			out.policy = fp(bookID, root)
		}
		if res, _, err := op(bookID, root, "project.list", map[string]any{}); err == nil {
			var l struct {
				Projects []p2Project `json:"projects"`
			}
			b, _ := json.Marshal(res)
			_ = json.Unmarshal(b, &l)
			out.projects = l.Projects
		}
		if tab == p2TabCycle || tab == p2TabReports {
			// the ruler's points, the viewed cycle (SPEC-NAVEGACAO-PROJETOS §6.1.1)
			out.cyc = readCycles(do, cycProject, wanted, tab == p2TabReports)
			if tab == p2TabReports {
				return out // Relatórios ignores the filter: no issue.list of it
			}
		}
		if tab == p2TabRoadmap {
			res, _, err := op(bookID, root, "roadmap.read", args(map[string]any{}))
			if err != nil {
				out.err = err
				return out
			}
			b, _ := json.Marshal(res)
			_ = json.Unmarshal(b, &out.roadmap)
			return out
		}
		cursor := ""
		for page := 0; page < 8; page++ {
			a := args(map[string]any{"limit": 1000})
			if display == p2Tree && tab == p2TabIssues {
				a["tree"] = true
			}
			if cursor != "" {
				a["cursor"] = cursor
			}
			res, _, err := op(bookID, root, "issue.list", a)
			if err != nil {
				out.err = err
				return out
			}
			rows, total, next := toP2Rows(res)
			out.rows, out.total = append(out.rows, rows...), total
			if next == "" {
				break
			}
			cursor = next
		}
		out.details = readP2Details(root, out.rows, out.statuses)
		if pi := PropsInfo; pi != nil && withProps {
			out.propSchema, out.members = pi(bookID, root)
			out.propsRead = true
		}
		if withNotes {
			out.notes, out.notesRead = bookNotePaths(root), true
		}
		return out
	}
}

// applyPropSources keeps what a read brought of the property sources: a
// source the read did not ask for, or could not read (nil), keeps its
// previous value, so a transient failure never empties the editors.
func (v *p2View) applyPropSources(msg p2LoadedMsg) {
	if msg.propsRead {
		v.propsStale = false
		if msg.propSchema != nil {
			v.propSchema = msg.propSchema
		}
		if msg.members != nil {
			v.members = msg.members
		}
	}
	if msg.notesRead {
		v.notesStale = false
		if msg.notes != nil {
			v.notes = msg.notes
		}
	}
}

// onP2Loaded applies a read (stale answers are dropped).
func (m Model) onP2Loaded(msg p2LoadedMsg) (tea.Model, tea.Cmd) {
	v := msg.v
	if v != nil && msg.kind != "" {
		return m.onP2Partial(msg)
	}
	if v == nil || msg.gen != v.gen {
		return m, nil
	}
	v.loaded = true
	if msg.err != nil {
		v.err = msg.err.Error()
		return m, nil
	}
	v.err = ""
	if len(msg.statuses) > 0 {
		v.statuses = msg.statuses
	}
	if len(msg.types) > 0 {
		v.types = msg.types
	}
	if msg.projects != nil {
		v.projects = msg.projects
	}
	v.policy = msg.policy
	if msg.details != nil {
		v.details = msg.details
	}
	v.applyPropSources(msg)
	if v.tab == p2TabCycle || v.tab == p2TabReports {
		v.applyCyc(msg.cyc)
		if v.tab == p2TabReports {
			return m, nil
		}
	}
	if v.tab == p2TabRoadmap {
		prev := v.roadPath()
		v.roadmap = msg.roadmap
		v.syncRoad(prev)
		return m, nil
	}
	if v.display == p2Tree && v.tab == p2TabIssues {
		v.tree, v.rows, v.shape = msg.rows, nil, "tree"
	} else {
		v.rows, v.tree, v.shape = msg.rows, nil, "flat"
	}
	v.total = msg.total
	v.fixFocus()
	if rp := v.repeat; rp.n > 0 {
		// a counted H / L continues while each step resolves to one target
		v.repeat = repeatMove{}
		return m.p2FlowKey(v, rp.key, rp.n)
	}
	return m, nil
}

// onP2Done is a write's answer: remember the changeset for undo, reload.
func (m Model) onP2Done(msg p2DoneMsg) (tea.Model, tea.Cmd) {
	v := msg.v
	if v == nil {
		return m, nil
	}
	m.draftSent(msg.sent, msg.err)
	if n, ok := msg.err.(*p2Note); ok {
		// a write that succeeded with something to say (a follow rule)
		msg.err, msg.note = nil, n.text
	}
	if msg.err != nil {
		v.repeat = repeatMove{}
		return m, m.showToast(msg.err.Error(), ToastError, 4*1e9)
	}
	if msg.changeset != "" {
		switch {
		case msg.undo:
			// the answer of an undo is the redo id (and the other way round)
		default:
			v.undo, v.redo = append(v.undo, msg.changeset), nil
		}
	}
	if msg.focus != "" {
		v.focus, v.shared = msg.focus, msg.focus
	}
	if msg.cycle != "" {
		v.cycle = msg.cycle
	}
	if msg.note != "" {
		m.statusMsg = msg.note
	}
	return m, m.loadP2(v)
}

// --- the displayed rows ------------------------------------------------------------------

// shown are the rows the current display lists (tree rows in the tree).
func (v *p2View) shown() []p2Row {
	if v.display == p2Tree && v.tab != p2TabCycle {
		return v.tree
	}
	return v.rows
}

func (v *p2View) statusIndex(id string) int {
	for i, s := range v.statuses {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// p2Line is one line of the list / tree: a header (row -1) or a row.
type p2Line struct {
	header string
	row    int // index into shown(), -1 for a header
	shared bool
	gkey   string // a Lista header: its group's key (groupKey)
	folded bool   // a Lista header whose group is folded
}

// groupKey is a Lista group's fold key and, while it is folded, the
// cursor stop of its header (a header is never an issue path: it starts
// with NUL).
func (v *p2View) groupKey(name string) string {
	return "\x00" + p2GroupIDs[clamp(v.group, 0, p2GroupCount-1)] + ":" + name
}

// isGroupStop: the cursor is on a folded Lista header, not an issue.
func isGroupStop(focus string) bool { return strings.HasPrefix(focus, "\x00") }

// p2Col is one board column.
type p2Col struct {
	id, name string
	rows     []int
	stages   []p2Stage // the step's stacked stages (SPEC-QUADRO-VIVO §2.1)
}

// p2Layout is the display's arrangement of the shown rows.
type p2Layout struct {
	order []int    // selectable rows in display order (list, tree)
	stops []string // the cursor stops in display order: issue paths and folded Lista headers
	lines []p2Line // list, tree
	cols  []p2Col  // board
}

// visibleInTree: a row is hidden under a folded ancestor.
func (v *p2View) treeVisible() []int {
	rows := v.tree
	var out []int
	hideDepth := -1
	for i, r := range rows {
		if hideDepth >= 0 && r.Depth > hideDepth {
			continue
		}
		hideDepth = -1
		out = append(out, i)
		if v.folded[r.Path] {
			hideDepth = r.Depth
		}
	}
	return out
}

func (v *p2View) layout() p2Layout {
	var l p2Layout
	rows := v.shown()
	switch v.display {
	case p2Tree:
		for _, i := range v.treeVisible() {
			l.lines = append(l.lines, p2Line{row: i})
			if !rows[i].Ghost {
				l.order = append(l.order, i)
			}
		}
	case p2Board:
		l.cols = v.boardCols(rows)
		for _, c := range l.cols {
			l.order = append(l.order, c.rows...)
		}
	default:
		type grp struct {
			name string
			rows []int
		}
		var groups []grp
		add := func(name string, i int) {
			for g := range groups {
				if groups[g].name == name {
					groups[g].rows = append(groups[g].rows, i)
					return
				}
			}
			groups = append(groups, grp{name: name, rows: []int{i}})
		}
		switch v.group {
		case p2Flat:
			for i := range rows {
				add("", i)
			}
		case p2ByStatus:
			for _, s := range v.statuses {
				for i, r := range rows {
					if r.Status == s.ID {
						add(s.Name, i)
					}
				}
			}
			for i, r := range rows {
				if v.statusIndex(r.Status) < 0 {
					add(i18n.T(i18n.P2Others), i)
				}
			}
		case p2ByProject:
			for i, r := range rows {
				if len(r.Projects) == 0 {
					add(i18n.T(i18n.P2NoProject), i)
				}
				for _, p := range r.Projects {
					add(linkLabel(p), i)
				}
			}
		case p2ByType:
			for i, r := range rows {
				add(r.Type, i)
			}
		case p2ByCycle:
			for i, r := range rows {
				c := linkLabel(r.Cycle)
				if c == "" {
					c = i18n.T(i18n.P2NoCycle)
				}
				add(c, i)
			}
		case p2ByParent:
			for i, r := range rows {
				p := linkLabel(r.Parent)
				if p == "" {
					p = i18n.T(i18n.P2NoParent)
				}
				add(p, i)
			}
		}
		// §7: a folded group shows only its header (a cursor stop); while
		// the filter has text every group with hits stays open (LUMI-166)
		filtering := strings.TrimSpace(v.query) != ""
		for _, g := range groups {
			if g.name != "" {
				key := v.groupKey(g.name)
				folded := v.gfold[key] && !filtering
				l.lines = append(l.lines, p2Line{header: fmt.Sprintf("%s (%d)", g.name, len(g.rows)), row: -1, gkey: key, folded: folded})
				if folded {
					l.stops = append(l.stops, key)
					continue
				}
			}
			for _, i := range g.rows {
				l.lines = append(l.lines, p2Line{row: i, shared: v.group == p2ByProject && len(rows[i].Projects) > 1})
				if v.group != p2ByProject || !containsInt(l.order, i) {
					l.order = append(l.order, i)
					l.stops = append(l.stops, rows[i].Path)
				}
			}
		}
		return l
	}
	for _, i := range l.order {
		l.stops = append(l.stops, rows[i].Path)
	}
	return l
}

func containsInt(xs []int, x int) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// linkLabel is the readable name of a path ("Projetos/Web.md" → "Web").
func linkLabel(p string) string {
	p = strings.TrimSuffix(filepath.ToSlash(p), ".md")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return p
}

// rowOf is the index of the focused issue in shown() (-1 none).
func (v *p2View) rowOf() int {
	for i, r := range v.shown() {
		if r.Path == v.focus && !r.Ghost {
			return i
		}
	}
	return -1
}

// fixFocus keeps the focus on a selectable row (the first one when the
// focused issue is gone).
func (v *p2View) fixFocus() {
	if v.tab == p2TabCycle {
		v.cycFix()
		return
	}
	if v.slot != "" && v.display == p2Board {
		l := v.layout()
		if c, _ := v.boardPos(l); c >= 0 {
			return
		}
		v.slot = ""
	}
	l := v.layout()
	visible := l.stops
	if isGroupStop(v.focus) && slicesContains(visible, v.focus) {
		return // a folded Lista header keeps the cursor
	}
	// §2, the shared cursor: the person's cursor issue where this display
	// shows it (it never changes on a view switch or a reload), else the
	// cursor shown so far, else the display's first item
	if v.shared != "" && slicesContains(visible, v.shared) {
		v.focus = v.shared
		return
	}
	if v.rowOf() >= 0 && (v.display != p2Board || v.onBoard()) {
		return
	}
	issueView := []projnav.View{projnav.ViewList, projnav.ViewBoard, projnav.ViewTree}[clamp(v.display, 0, p2DisplayCount-1)]
	v.focus = projnav.CursorIn(issueView, v.shared, visible, nil)
}

func slicesContains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// cur is the focused row.
func (v *p2View) cur() (p2Row, bool) {
	if v.tab == p2TabReports || v.tab == p2TabRoadmap {
		return p2Row{}, false // no issue cursor there (the shared one stays)
	}
	if v.tab == p2TabCycle {
		if c, k := v.colOf(v.focus); c >= 0 {
			return v.rows[v.cycleCol(c)[k]], true
		}
		return p2Row{}, false
	}
	if v.display == p2Board && v.slot != "" && v.tab == p2TabIssues {
		return p2Row{}, false // an empty stage
	}
	if i := v.rowOf(); i >= 0 {
		return v.shown()[i], true
	}
	return p2Row{}, false
}

// selection is the rows an action applies to: the visual range or the focus.
func (v *p2View) selection() []p2Row {
	if v.tab == p2TabCycle {
		return v.cycSelection()
	}
	rows := v.shown()
	l := v.layout()
	if v.visual {
		a, b := -1, -1
		for k, i := range l.order {
			if rows[i].Path == v.vAnchor {
				a = k
			}
			if rows[i].Path == v.focus {
				b = k
			}
		}
		if a >= 0 && b >= 0 {
			if a > b {
				a, b = b, a
			}
			var out []p2Row
			for _, i := range l.order[a : b+1] {
				out = append(out, rows[i])
			}
			return out
		}
	}
	if r, ok := v.cur(); ok {
		return []p2Row{r}
	}
	return nil
}

// moveBy moves the focus n places (j / k): through the order in the list
// and the tree, inside the focused column on the board.
func (v *p2View) moveBy(n int) {
	if v.display == p2Board {
		v.boardMove(n)
		return
	}
	l := v.layout()
	if len(l.stops) == 0 {
		return
	}
	at := -1
	for k, s := range l.stops {
		if s == v.focus {
			at = k
		}
	}
	k := clamp(at+n, 0, len(l.stops)-1)
	if at < 0 {
		k = 0
	}
	v.focus = l.stops[k]
}

// focusEnd is gg / G.
func (v *p2View) focusEnd(last bool) {
	if v.display == p2Board {
		v.boardEnd(last)
		return
	}
	stops := v.layout().stops
	if len(stops) == 0 {
		return
	}
	if last {
		v.focus = stops[len(stops)-1]
	} else {
		v.focus = stops[0]
	}
}

// moveCol is h / l on the board: the neighbouring column's card at the
// same height (clamped), skipping empty columns.
func (v *p2View) moveCol(d int) {
	if len(v.statuses) > 0 {
		v.boardCol(d)
		return
	}
	l := v.layout()
	rows := v.shown()
	ci, ri := -1, 0
	for c, col := range l.cols {
		for k, i := range col.rows {
			if rows[i].Path == v.focus {
				ci, ri = c, k
			}
		}
	}
	if ci < 0 {
		return
	}
	for c := ci + d; c >= 0 && c < len(l.cols); c += d {
		if n := len(l.cols[c].rows); n > 0 {
			v.focus = rows[l.cols[c].rows[min(ri, n-1)]].Path
			return
		}
	}
}

// focusColumn is the board column holding the focus (-1 none).
func (v *p2View) focusColumn(l p2Layout) (col, idx int) {
	if c, k := v.boardPos(l); c >= 0 {
		return c, k
	}
	rows := v.shown()
	for c, cl := range l.cols {
		for k, i := range cl.rows {
			if rows[i].Path == v.focus {
				return c, k
			}
		}
	}
	return -1, 0
}

// scrollTop is the top of a window of vis items that keeps item idx in
// view, moving as little as possible from top: the focused card never
// leaves its column's visible part.
func scrollTop(top, idx, vis, n int) int {
	if vis < 1 {
		vis = 1
	}
	if idx < top {
		top = idx
	}
	if idx >= top+vis {
		top = idx - vis + 1
	}
	return clamp(top, 0, max(0, n-vis))
}

// reJSONInto converts a plain value into v through JSON.
func reJSONInto(src any, v any) bool {
	b, err := json.Marshal(src)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, v) == nil
}

// typeStyle is the kind style of an issue type id in the view's registry
// (SPEC-CORES-TIPOS §5: icon and tone, unregistered types dashed/muted).
func (v *p2View) typeStyle(t string) kindstyle.Style {
	reg := make([]kindstyle.IssueType, len(v.types))
	for i, x := range v.types {
		reg[i] = kindstyle.IssueType(x)
	}
	if len(reg) == 0 {
		reg = nil
	}
	return kindstyle.IssueStyle(t, reg)
}

// loadNewP2 starts the first read of every project screen that has none
// (a pane that just attached one).
func (m *Model) loadNewP2() tea.Cmd {
	if m.ws == nil || m.viewMode != ViewFullNote {
		return nil
	}
	var cmds []tea.Cmd
	for _, p := range m.ws.leaves() {
		if p.p2 != nil && p.p2.gen == 0 {
			cmds = append(cmds, m.loadP2(p.p2))
		}
	}
	return tea.Batch(cmds...)
}

// staleP2Props marks the project screens' property sources stale after a
// feed event (settings: the schema and members; mirror: the note paths)
// and reloads them; the next read fetches only what is stale.
func (m *Model) staleP2Props(settings, notes bool) tea.Cmd {
	if m.ws == nil || (!settings && !notes) {
		return nil
	}
	var cmds []tea.Cmd
	for _, p := range m.ws.leaves() {
		if p.p2 == nil {
			continue
		}
		p.p2.propsStale = p.p2.propsStale || settings
		p.p2.notesStale = p.p2.notesStale || notes
		if p.p2.gen > 0 {
			cmds = append(cmds, m.loadP2(p.p2))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) projectDisplay(v *p2View) string {
	if m.cfg == nil {
		return ""
	}
	return m.cfg.ProjectDisplayFor(v.displayKey())
}
