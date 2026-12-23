package ui

// The project note view (docs/SPEC-PROJECTS.md §4.0, SPEC-KEYMAP §4.4,
// projects v2): project.md in Reading shows the project's tabs instead of
// its prose, in the pane, like the calendar.
//
//	1–6 / ]v [v   Projeto · Backlog · Sprint · Roadmap · Issues · Relatórios
//	j k (7j 71j)  gg G ⌃d ⌃u   rows (counts start with 7–9: 1–6 are tabs)
//	h l           lane / column (Roadmap: move dates; Relatórios: chart)
//	⏎ o           open the row's note here / beside   / n N filter
//	x  e  a  dd   done (issue: the Complete lane, or back) · edit · add · archive
//	V  yy  gS     select · copy link · status (the workflow lanes)
//	u ⌃r .        undo · redo · repeat     :  commands (sprint close, issue new…)
//	Backlog / Sprint: H J K L move the card (issue.move); p P plan into the
//	active / next sprint (plan mode, Space P l: x picks cards)
//	Roadmap: h l shift dates, H L the end, J K rows, + - zoom, t today
//	Issues: a cell cursor, ⏎/e edit the cell (issue.set), s S sort, g r group
//	Relatórios: h l chart, t table
//
// Every write plans with the shared go/ops planners over the project folder
// (like the project boards, project_board.go); the files it touched are
// remembered so u / ⌃r restore them (refused when the note changed since).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

const (
	tabHome = iota
	tabBacklog
	tabSprint
	tabRoadmap
	tabIssues
	tabReports
	tabCount
)

var projTabIDs = []string{"home", "backlog", "sprint", "roadmap", "issues", "reports"}
var projTabLabels = []string{"Projeto", "Backlog", "Sprint", "Roadmap", "Issues", "Relatórios"}

// projTabKeys are the tab names on screen (projTabLabels stay the pt-BR
// names `:` accepts).
var projTabKeys = []i18n.Key{i18n.ProjTabProject, i18n.ProjTabBacklog, i18n.ProjTabSprint, i18n.ProjTabRoadmap, i18n.ProjTabIssues, i18n.ProjTabReports}

// projTabLabel is tab i's name in the UI language.
func projTabLabel(i int) string { return i18n.T(projTabKeys[i]) }

// issueCols are the Issues table's columns (field for issue.set; "" for
// the key, which is not editable).
var issueCols = []struct {
	field string
	label i18n.Key
}{
	{"", i18n.ProjColKey}, {"title", i18n.ProjColTitle}, {"status", i18n.ProjColStatus}, {"assignee", i18n.ProjColAssignee},
	{"est", i18n.ProjColEst}, {"due", i18n.ProjColDue}, {"priority", i18n.ProjColPriority}, {"sprint", i18n.ProjColSprint},
	{"epic", i18n.ProjColEpic}, {"milestone", i18n.ProjColMilestone}, {"labels", i18n.ProjColLabels},
}

// fileChange is one file a project write touched.
type fileChange struct {
	abs     string
	existed bool
	before  string
	after   string
}

// projLane / projCard are a board read (board.read).
type projLane struct {
	title    string
	complete bool
	cards    []projCard
}

type projCard struct {
	text    string
	addr    map[string]any
	checked bool
	status  string
}

// projRow is one row of the list tabs.
type projRow struct {
	kind  string // milestone | epic | sprint | issue
	path  string
	title string
	right string
	data  map[string]any
}

// projView is one project view (shared by Model copies).
type projView struct {
	proj   string // the project folder ("." at the book root)
	tab    int
	plan   bool
	cur    [tabCount]int
	col    int // board lane / issues column
	count  string
	prefix string
	filter string
	err    string

	status  map[string]any
	issues  []map[string]any
	roadmap map[string]any
	board   []projLane // the backlog's or the sprint's lanes
	boardAt string     // its book path

	sortCol  int
	sortDesc bool
	groupCol int // -1 none
	zoom     int // roadmap: 0 months, 1 weeks
	origin   time.Time
	chart    int
	table    bool

	picked  map[string]bool // plan mode: picked cards (lane/hash)
	visual  bool
	vAnchor int
	confirm bool // dd waiting for y / n

	hints paneHints // f / F: hint mode

	undo, redo [][]fileChange
	last       string // the verb `.` repeats
}

// --- opening -----------------------------------------------------------------

var reLumiProject = regexp.MustCompile(`(?m)^lumi:\s*["']?project["']?\s*$`)

// isProjectNote: abs is a project.md whose frontmatter says lumi: project.
func isProjectNote(abs string) bool {
	if filepath.Base(abs) != "project.md" {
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
	return reLumiProject.MatchString(fm)
}

// bookProjects is every project folder of the book (sorted).
func (m Model) bookProjects() []string {
	var out []string
	_ = filepath.WalkDir(m.rootDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != m.rootDir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "project.md" && isProjectNote(p) {
			if r, err := filepath.Rel(m.rootDir, filepath.Dir(p)); err == nil {
				out = append(out, filepath.ToSlash(r))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// currentProject is the project the focused note belongs to ("" none).
func (m Model) currentProject(all []string) string {
	if m.ws != nil && m.ws.focus != nil {
		if pv := m.ws.focus.proj; pv != nil {
			return pv.proj
		}
		rel := m.relOf(m.ws.focus.buf.path)
		best := ""
		for _, p := range all {
			if (p == "." || strings.HasPrefix(rel, p+"/")) && len(p) >= len(best) {
				best = p
			}
		}
		if best != "" {
			return best
		}
	}
	if len(all) == 1 {
		return all[0]
	}
	return ""
}

// withProject runs then on the current project, or asks which one (a
// quick picker) when the book has several.
func (m Model) withProject(then func(m Model, proj string) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	if !m.hasBook() {
		return m, m.showToast(i18n.T(i18n.ProjOpenBookFirst), ToastInfo, 3*time.Second)
	}
	all := m.bookProjects()
	if len(all) == 0 {
		return m, m.showToast(i18n.T(i18n.ProjNoProject), ToastInfo, 3*time.Second)
	}
	if p := m.currentProject(all); p != "" {
		return then(m, p)
	}
	pop := &popup{title: i18n.T(i18n.ProjWhichProject)}
	for i, p := range all {
		k := ""
		if i < 9 {
			k = strconv.Itoa(i + 1)
		}
		label := p
		if p == "." {
			label = i18n.T(i18n.ProjRootLabel, m.bookName())
		}
		pop.items = append(pop.items, popItem{key: k, label: label, value: p})
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) { return then(m, it.value) }
	m.openPopup(pop)
	return m, nil
}

// openProject is `Space P …`: the project note at view (split: beside).
func (m Model) openProject(view string, plan, split bool) (tea.Model, tea.Cmd) {
	return m.withProject(func(m Model, proj string) (tea.Model, tea.Cmd) {
		abs := m.absOf(path.Join(proj, "project.md"))
		note, err := filesystem.ReadNote(abs)
		if err != nil || note == nil {
			return m, m.showToast(i18n.T(i18n.ProjMdNotFound), ToastError, 3*time.Second)
		}
		if m.floatExp {
			m.closeOverlay()
		}
		if m.solo != nil {
			m.solo = nil
		}
		m.showPalette, m.showHelp = false, false
		if m.ws == nil {
			m.ws = &workspace{bufs: map[string]*noteBuffer{}}
		}
		var cmd tea.Cmd
		p := (*notePane)(nil)
		if m.viewMode == ViewFullNote && m.ws.focus != nil && !split && m.ws.focus.proj != nil && m.ws.focus.proj.proj == proj {
			p = m.ws.focus
		} else {
			m.syncFocusOut()
			how := "replace"
			if split && m.ws.root != nil {
				how = "vsplit"
			}
			cmd = m.openNoteIn(note, how)
			p = m.ws.focus
		}
		m.viewMode = ViewFullNote
		if p.proj == nil {
			p.proj = newProjView(proj)
		}
		p.cal = nil
		pv := p.proj
		for i, id := range projTabIDs {
			if id == view {
				pv.tab = i
			}
		}
		pv.plan = plan && pv.tab == tabBacklog
		m.loadProj(pv)
		return m, tea.Batch(cmd, m.shapeCmd())
	})
}

func newProjView(proj string) *projView {
	return &projView{proj: proj, groupCol: -1, sortCol: -1, zoom: 0, picked: map[string]bool{}}
}

// attachProject gives a pane showing a project note its view.
func (m *Model) attachProject(p *notePane) {
	if m.attachProjectV2(p) {
		return
	}
	if p == nil || p.proj != nil || p.projOff || p.view != viewReader || !isProjectNote(p.buf.path) {
		return
	}
	rel := m.relOf(filepath.Dir(p.buf.path))
	if rel == "" {
		rel = "."
	}
	p.proj = newProjView(rel)
	m.loadProj(p.proj)
}

// --- data ---------------------------------------------------------------------

// projRead plans a read op over the project folder.
func (m Model) projRead(proj, op string, args map[string]any) (map[string]any, error) {
	in, err := m.projectNotes(proj)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(args)
	ctx := ops.Ctx{Frontmatter: ops.FrontmatterInline, Today: opsToday(), LinkStyle: m.linkStyle()}
	out, oerr := ops.RunMulti(op, in, raw, ctx)
	if oerr != nil {
		return nil, fmt.Errorf("%s", oerr.Message)
	}
	res := map[string]any{}
	b, _ := json.Marshal(out.Result)
	_ = json.Unmarshal(b, &res)
	return res, nil
}

// readBoardLanes reads a board file's lanes (board.read).
func (m Model) readBoardLanes(rel string) []projLane {
	b, err := os.ReadFile(m.absOf(rel))
	if err != nil {
		return nil
	}
	out, oerr := ops.Run("board.read", string(b), nil, ops.Ctx{Kind: "board", Frontmatter: ops.FrontmatterInline, Today: opsToday()})
	if oerr != nil {
		return nil
	}
	var v struct {
		Lanes []struct {
			Title    string `json:"title"`
			Complete bool   `json:"complete"`
			Cards    []struct {
				Addr    map[string]any `json:"addr"`
				Text    string         `json:"text"`
				Checked bool           `json:"checked"`
				Status  *struct {
					Symbol, Modifier string
				} `json:"status"`
			} `json:"cards"`
		} `json:"lanes"`
	}
	raw, _ := json.Marshal(out.Result)
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var lanes []projLane
	for _, l := range v.Lanes {
		pl := projLane{title: l.Title, complete: l.Complete}
		for _, c := range l.Cards {
			pc := projCard{text: c.Text, addr: c.Addr, checked: c.Checked}
			if c.Status != nil {
				pc.status = c.Status.Symbol + c.Status.Modifier
			}
			pl.cards = append(pl.cards, pc)
		}
		lanes = append(lanes, pl)
	}
	return lanes
}

// loadProj (re)reads what the tabs show.
func (m Model) loadProj(pv *projView) {
	pv.err = ""
	st, err := m.projRead(pv.proj, "project.status", map[string]any{"project": pv.proj})
	if err != nil {
		pv.err = err.Error()
		return
	}
	pv.status = st
	if il, err := m.projRead(pv.proj, "issue.list", map[string]any{"project": pv.proj}); err == nil {
		pv.issues = nil
		for _, x := range anyList(il["issues"]) {
			if mm, ok := x.(map[string]any); ok {
				pv.issues = append(pv.issues, mm)
			}
		}
	}
	if rm, err := m.projRead(pv.proj, "roadmap.read", map[string]any{"project": pv.proj}); err == nil {
		pv.roadmap = rm
	}
	pv.board, pv.boardAt = nil, ""
	switch pv.tab {
	case tabBacklog:
		pv.boardAt = path.Join(pv.proj, "backlog.md")
	case tabSprint:
		pv.boardAt = m.projSprint(pv, "active")
	}
	if pv.boardAt != "" {
		pv.board = m.readBoardLanes(pv.boardAt)
	}
	pv.clamp()
}

// projSprint is the active sprint ("active"; else the latest open one) or
// the next one ("next") of the project ("" none).
func (m Model) projSprint(pv *projView, which string) string {
	if pv.status == nil {
		return ""
	}
	cur := str(pv.status["current"])
	today := opsToday()
	var open []map[string]any
	for _, x := range anyList(pv.status["sprints"]) {
		sp, _ := x.(map[string]any)
		if sp != nil && str(sp["status"]) != "closed" {
			open = append(open, sp)
		}
	}
	sort.SliceStable(open, func(i, j int) bool { return str(open[i]["start"]) < str(open[j]["start"]) })
	if which == "next" {
		for _, sp := range open {
			if p := str(sp["path"]); p != cur && str(sp["start"]) > today {
				return p
			}
		}
		return ""
	}
	if cur != "" {
		return cur
	}
	if len(open) > 0 {
		return str(open[len(open)-1]["path"])
	}
	return ""
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		var parts []string
		for _, e := range x {
			parts = append(parts, str(e))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(v)
}

func numOf(v any) float64 {
	f, _ := v.(float64)
	return f
}

// rows is the list of the current list tab (filtered, sorted, grouped).
func (pv *projView) rows() []projRow {
	var out []projRow
	switch pv.tab {
	case tabHome:
		if pv.status == nil {
			return nil
		}
		for _, x := range anyList(pv.status["milestones"]) {
			v, _ := x.(map[string]any)
			out = append(out, projRow{kind: "milestone", path: str(v["path"]), title: str(v["title"]), data: v,
				right: fmt.Sprintf("%3d%%  %s", int(numOf(v["percent"])), shortDay(str(v["due"])))})
		}
		for _, x := range anyList(pv.status["epics"]) {
			v, _ := x.(map[string]any)
			out = append(out, projRow{kind: "epic", path: str(v["path"]), title: str(v["title"]), data: v,
				right: fmt.Sprintf("%3d%%  %s", int(numOf(v["percent"])), str(v["state"]))})
		}
		for _, x := range anyList(pv.status["recent_issues"]) {
			v, _ := x.(map[string]any)
			out = append(out, issueRow(v))
		}
	case tabRoadmap:
		if pv.roadmap == nil {
			return nil
		}
		for _, k := range []string{"sprints", "milestones", "epics"} {
			for _, x := range anyList(pv.roadmap[k]) {
				v, _ := x.(map[string]any)
				title := str(v["title"])
				if title == "" {
					title = str(v["name"])
				}
				out = append(out, projRow{kind: strings.TrimSuffix(k, "s"), path: str(v["path"]), title: title, data: v})
			}
		}
	case tabIssues:
		for _, v := range pv.issues {
			out = append(out, issueRow(v))
		}
		if pv.sortCol >= 0 || pv.groupCol >= 0 {
			c, desc := pv.sortCol, pv.sortDesc
			sort.SliceStable(out, func(i, j int) bool {
				if g := pv.groupCol; g >= 0 {
					a, b := issueCell(out[i].data, g), issueCell(out[j].data, g)
					if a != b {
						return a < b
					}
				}
				if c < 0 {
					return false
				}
				a, b := issueCell(out[i].data, c), issueCell(out[j].data, c)
				if issueCols[c].field == "est" {
					fa, fb := numOf(out[i].data["est"]), numOf(out[j].data["est"])
					if desc {
						return fa > fb
					}
					return fa < fb
				}
				if desc {
					return a > b
				}
				return a < b
			})
		}
	}
	if pv.filter != "" {
		var f []projRow
		for _, r := range out {
			if startMatch(pv.filter, r.title, r.right, str(r.data["key"]), str(r.data["assignee"]), str(r.data["status"])) {
				f = append(f, r)
			}
		}
		out = f
	}
	return out
}

func issueRow(v map[string]any) projRow {
	right := str(v["status"])
	if a := str(v["assignee"]); a != "" {
		right += "  @" + strings.TrimPrefix(a, "@")
	}
	return projRow{kind: "issue", path: str(v["path"]), title: strings.TrimSpace(str(v["key"]) + " " + str(v["title"])), right: right, data: v}
}

// issueCell is the text of column c of an issue.
func issueCell(v map[string]any, c int) string {
	switch issueCols[c].field {
	case "":
		return str(v["key"])
	case "sprint":
		if s := str(v["sprint"]); s != "" {
			return strings.TrimSuffix(path.Base(s), ".md")
		}
		return ""
	case "epic", "milestone":
		if s := str(v[issueCols[c].field]); s != "" {
			return strings.TrimSuffix(path.Base(s), ".md")
		}
		return ""
	case "est":
		if numOf(v["est"]) == 0 {
			return ""
		}
	}
	return str(v[issueCols[c].field])
}

func shortDay(d string) string {
	if len(d) == 10 {
		if i18n.IsPT() {
			return d[8:10] + "/" + d[5:7]
		}
		return d[5:7] + "/" + d[8:10]
	}
	return d
}

// laneCards is the current lane's cards (filtered).
func (pv *projView) laneCards() []projCard {
	if pv.col >= len(pv.board) {
		return nil
	}
	cards := pv.board[pv.col].cards
	if pv.filter == "" {
		return cards
	}
	var out []projCard
	for _, c := range cards {
		if startMatch(pv.filter, c.text) {
			out = append(out, c)
		}
	}
	return out
}

func (pv *projView) boardTab() bool { return pv.tab == tabBacklog || pv.tab == tabSprint }

// rowCount is how many rows the cursor moves over.
func (pv *projView) rowCount() int {
	if pv.boardTab() {
		return len(pv.laneCards())
	}
	return len(pv.rows())
}

func (pv *projView) clamp() {
	if pv.boardTab() {
		pv.col = clamp(pv.col, 0, max(0, len(pv.board)-1))
	} else if pv.tab == tabIssues {
		pv.col = clamp(pv.col, 0, len(issueCols)-1)
	}
	pv.cur[pv.tab] = clamp(pv.cur[pv.tab], 0, max(0, pv.rowCount()-1))
}

// selection is the rows the verbs act on: the visual range, else the
// cursor row.
func (pv *projView) selection() []int {
	c := pv.cur[pv.tab]
	if !pv.visual {
		return []int{c}
	}
	a, b := min(pv.vAnchor, c), max(pv.vAnchor, c)
	var out []int
	for i := a; i <= b && i < pv.rowCount(); i++ {
		out = append(out, i)
	}
	return out
}

func cardKey(lane string, c projCard) string { return lane + "\x00" + str(c.addr["h"]) }

// --- writes and history ------------------------------------------------------------

// projWrite runs fn (project ops) recording the files it writes as one undo step.
func (m Model) projWrite(pv *projView, verb string, fn func(m *Model) error) (Model, tea.Cmd) {
	var rec []fileChange
	m.opRec = &rec
	err := fn(&m)
	m.opRec = nil
	if len(rec) > 0 {
		pv.undo = append(pv.undo, rec)
		pv.redo = nil
	}
	if verb != "" {
		pv.last = verb
	}
	m.loadProj(pv)
	if err != nil {
		return m, m.showToast(err.Error(), ToastError, 4*time.Second)
	}
	return m, nil
}

// recordWrite notes a file about to be written (undo). Call what it returns with
// the outcome: a write that failed is not a step.
func (m *Model) recordWrite(abs, next string) func(*error) {
	if m.opRec == nil {
		return func(*error) {}
	}
	b, rerr := os.ReadFile(abs)
	return func(err *error) {
		if *err == nil {
			*m.opRec = append(*m.opRec, fileChange{abs: abs, existed: rerr == nil, before: string(b), after: next})
		}
	}
}

// runNoteOp plans a single-note op on a book file and writes it.
func (m *Model) runNoteOp(rel, op, kind string, args map[string]any) error {
	abs := m.absOf(rel)
	if !pathIsInsideVault(m.rootDir, abs) {
		return fmt.Errorf(i18n.T(i18n.ProjPathOutside), rel)
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(args)
	ctx := ops.Ctx{Kind: kind, Frontmatter: ops.FrontmatterInline, Today: opsToday(), Seed: projectOpSeed(), Path: rel, LinkStyle: m.linkStyle()}
	out, oerr := ops.Run(op, string(b), raw, ctx)
	if oerr != nil {
		return fmt.Errorf("%s", oerr.Message)
	}
	next, aerr := ops.ApplyWire(string(b), out.Edits)
	if aerr != nil {
		return aerr
	}
	done := m.recordWrite(abs, next)
	err = opWrite(abs, []byte(next))
	if done(&err); err != nil {
		return err
	}
	m.reloadBuffer(abs)
	m.localEdit()
	return nil
}

// applyStep takes a step back, or does it again. It is refused when a note changed
// since (another edit, the sync). A note already as it should end is left alone:
// a try that stopped midway can be finished. A step may have written the same
// note more than once.
func (m *Model) applyStep(step []fileChange, redo bool) error {
	type state struct {
		there bool
		text  string
	}
	order := make([]int, len(step))
	for n := range step {
		if order[n] = n; !redo {
			order[n] = len(step) - 1 - n
		}
	}
	ends := func(c fileChange) (from, to state) {
		if redo {
			return state{c.existed, c.before}, state{true, c.after}
		}
		return state{true, c.after}, state{c.existed, c.before}
	}
	last := map[string]state{} // how each note should end
	for _, i := range order {
		_, last[step[i].abs] = ends(step[i])
	}
	var todo []int
	now := map[string]state{}
	for _, i := range order {
		c := step[i]
		if _, read := now[c.abs]; !read {
			b, err := os.ReadFile(c.abs)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			now[c.abs] = state{err == nil, string(b)}
		}
		from, to := ends(c)
		switch now[c.abs] {
		case last[c.abs], to:
		case from:
			todo = append(todo, i)
			now[c.abs] = to
		default:
			return errors.New(i18n.T(i18n.ProjNoteChanged, filepath.Base(c.abs)))
		}
	}
	for n, i := range todo {
		c, err := step[i], error(nil)
		switch {
		case redo:
			if err = os.MkdirAll(filepath.Dir(c.abs), 0o755); err == nil {
				err = opWrite(c.abs, []byte(c.after))
			}
		case c.existed:
			err = opWrite(c.abs, []byte(c.before))
		default:
			err = os.Remove(c.abs)
		}
		if err != nil {
			return err
		}
		if n == 0 { // told once, also when a later one fails
			defer m.localEdit()
		}
		m.reloadBuffer(c.abs)
	}
	return nil
}

// projHistory is u (undo) / ⌃r (redo).
func (m Model) projHistory(pv *projView, redo bool) (Model, tea.Cmd) {
	from, to := &pv.undo, &pv.redo
	if redo {
		from, to = &pv.redo, &pv.undo
	}
	if len(*from) == 0 {
		m.statusMsg = i18n.T(map[bool]i18n.Key{false: i18n.ProjNothingUndo, true: i18n.ProjNothingRedo}[redo])
		return m, nil
	}
	step := (*from)[len(*from)-1]
	if err := m.applyStep(step, redo); err != nil {
		return m, m.showToast(err.Error(), ToastError, 4*time.Second)
	}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, step)
	m.loadProj(pv)
	m.statusMsg = i18n.T(map[bool]i18n.Key{false: i18n.ProjUndone, true: i18n.ProjRedone}[redo])
	return m, nil
}

// --- keys -----------------------------------------------------------------------------

// updateProjPane routes a key to the focused pane's project view.
func (m Model) updateProjPane(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	pv := m.ws.focus.proj
	if m.notePrefix != "" && pv.prefix == "" {
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
	}
	if mm, cmd, ok := m.projKey(pv, key); ok {
		return mm, cmd
	}
	switch key {
	case "ctrl+w", "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l", "ctrl+c", "-":
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
	}
	if mm, cmd, ok := m.globalKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// projKey runs one project key; ok=false lets the host handle it.
func (m Model) projKey(pv *projView, key string) (Model, tea.Cmd, bool) {
	if pv.hints.on {
		mm, cmd := m.projHintKey(pv, key)
		return mm, cmd, true
	}
	if pv.confirm {
		pv.confirm = false
		if key == "y" || key == "enter" {
			mm, cmd := m.projDelete(pv)
			return mm, cmd, true
		}
		m.statusMsg = i18n.T(i18n.BoardCancelled)
		return m, nil, true
	}
	if pv.prefix != "" {
		pre := pv.prefix
		pv.prefix = ""
		switch pre + key {
		case "gg":
			pv.count = ""
			pv.cur[pv.tab] = 0
			return m, nil, true
		case "gr":
			if pv.tab == tabIssues {
				if pv.groupCol == pv.col {
					pv.groupCol = -1
					m.statusMsg = i18n.T(i18n.ProjUngrouped)
				} else {
					pv.groupCol = pv.col
					m.statusMsg = i18n.T(i18n.ProjGroupedBy, i18n.T(issueCols[pv.col].label))
				}
			}
			return m, nil, true
		case "gS":
			mm, cmd := m.projStatusPick(pv)
			return mm, cmd, true
		case "]v", "[v":
			d := 1
			if pre == "[" {
				d = -1
			}
			mm, cmd := m.projTab(pv, (pv.tab+d+tabCount)%tabCount)
			return mm, cmd, true
		case "dd":
			if len(pv.selection()) == 0 || pv.rowCount() == 0 {
				return m, nil, true
			}
			pv.confirm = true
			m.statusMsg = i18n.N(i18n.ProjArchiveConfirm, len(pv.selection()))
			return m, nil, true
		case "yy":
			mm, cmd := m.projYank(pv)
			return mm, cmd, true
		}
		if pre == "g" {
			m.notePrefix = "g"
			mm, cmd, ok := m.commonNoteKey(key)
			return mm, cmd, ok
		}
		return m, nil, true // an unknown second key drops the prefix
	}
	// counts: 1–6 are the tabs; a count starts with 7–9 (E12)
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		if pv.count != "" {
			if len(pv.count) < 4 {
				pv.count += key
			}
			return m, nil, true
		}
		switch {
		case key[0] >= '1' && key[0] <= '6':
			mm, cmd := m.projTab(pv, int(key[0]-'1'))
			return mm, cmd, true
		case key[0] >= '7':
			pv.count = key
			return m, nil, true
		}
		return m, nil, true
	}
	n := 1
	if pv.count != "" {
		n, _ = strconv.Atoi(pv.count)
		n = max(1, n)
	}
	pv.count = ""
	tab := pv.tab
	// per-tab rows first (they win over the plain rows)
	switch {
	case pv.boardTab():
		switch key {
		case "h", "left", "l", "right":
			d := n
			if key == "h" || key == "left" {
				d = -n
			}
			pv.col = clamp(pv.col+d, 0, max(0, len(pv.board)-1))
			pv.visual = false
			pv.clamp()
			return m, nil, true
		case "H", "L", "J", "K":
			mm, cmd := m.projMoveCard(pv, key, n)
			return mm, cmd, true
		case "p", "P":
			if tab == tabBacklog {
				mm, cmd := m.projPlan(pv, map[string]string{"p": "active", "P": "next"}[key])
				return mm, cmd, true
			}
		}
	case tab == tabRoadmap:
		switch key {
		case "h", "l", "H", "L":
			d := n
			if key == "h" || key == "H" {
				d = -n
			}
			edge := "both"
			if key == "H" || key == "L" {
				edge = "end"
			}
			mm, cmd := m.projShiftDates(pv, edge, d, key)
			return mm, cmd, true
		case "J", "K":
			key = strings.ToLower(key)
		case "+", "=", "-":
			if key == "-" {
				pv.zoom = 0
			} else {
				pv.zoom = 1
			}
			m.statusMsg = i18n.T(map[int]i18n.Key{0: i18n.ProjZoomMonths, 1: i18n.ProjZoomWeeks}[pv.zoom])
			return m, nil, true
		case "t":
			pv.origin = time.Time{}
			m.statusMsg = i18n.T(i18n.DayToday)
			return m, nil, true
		}
	case tab == tabIssues:
		switch key {
		case "h", "left", "l", "right":
			d := n
			if key == "h" || key == "left" {
				d = -n
			}
			pv.col = clamp(pv.col+d, 0, len(issueCols)-1)
			return m, nil, true
		case "enter", "e":
			mm, cmd := m.projEdit(pv)
			return mm, cmd, true
		case "s", "S":
			pv.sortCol, pv.sortDesc = pv.col, key == "S"
			m.statusMsg = i18n.T(i18n.ProjSortedBy, i18n.T(issueCols[pv.col].label))
			return m, nil, true
		}
	case tab == tabReports:
		switch key {
		case "h", "left":
			pv.chart = (pv.chart - 1 + len(projCharts)) % len(projCharts)
			return m, nil, true
		case "l", "right":
			pv.chart = (pv.chart + 1) % len(projCharts)
			return m, nil, true
		case "t":
			pv.table = !pv.table
			return m, nil, true
		}
	}
	rows := pv.rowCount()
	switch key {
	case "j", "down":
		pv.cur[tab] = clamp(pv.cur[tab]+n, 0, max(0, rows-1))
	case "k", "up":
		pv.cur[tab] = clamp(pv.cur[tab]-n, 0, max(0, rows-1))
	case "G":
		pv.cur[tab] = max(0, rows-1)
	case "ctrl+d", "ctrl+u":
		d := max(1, m.contentHeight()/2)
		if key == "ctrl+u" {
			d = -d
		}
		pv.cur[tab] = clamp(pv.cur[tab]+d, 0, max(0, rows-1))
	case "h", "left":
		if tab == tabHome {
			mm, cmd := m.projTab(pv, (tab-1+tabCount)%tabCount)
			return mm, cmd, true
		}
	case "l", "right":
		if tab == tabHome {
			mm, cmd := m.projTab(pv, tab+1)
			return mm, cmd, true
		}
	case "g", "]", "[", "d", "y":
		pv.prefix = key
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "projfilter", pv.filter
	case "n", "N":
		if rows > 0 {
			d := 1
			if key == "N" {
				d = -1
			}
			pv.cur[tab] = (pv.cur[tab] + d + rows) % rows
		}
	case "enter", "o":
		mm, cmd := m.projOpen(pv, key == "o")
		return mm, cmd, true
	case "x":
		mm, cmd := m.projToggle(pv)
		return mm, cmd, true
	case "e":
		mm, cmd := m.projEdit(pv)
		return mm, cmd, true
	case "a":
		mm, cmd := m.projAdd(pv)
		return mm, cmd, true
	case "V":
		pv.visual = !pv.visual
		pv.vAnchor = pv.cur[tab]
	case "u":
		mm, cmd := m.projHistory(pv, false)
		return mm, cmd, true
	case "ctrl+r":
		mm, cmd := m.projHistory(pv, true)
		return mm, cmd, true
	case ".":
		mm, cmd := m.projRepeat(pv)
		return mm, cmd, true
	case ":":
		m.showInput, m.inputMode, m.inputValue = true, "projcmd", ""
	case "esc":
		switch {
		case pv.visual:
			pv.visual = false
		case pv.filter != "":
			pv.filter = ""
		case pv.plan:
			pv.plan = false
			pv.picked = map[string]bool{}
		}
	case "q":
		m.ws.focus.proj, m.ws.focus.projOff = nil, true
		m.statusMsg = i18n.T(i18n.ProjViewIs, m.ws.focus.modeLabel())
	case "R", "r":
		m.loadProj(pv)
	case "f", "F":
		if len(pv.hintTargets()) == 0 {
			m.statusMsg = i18n.T(i18n.ProjNothingToOpen)
			return m, nil, true
		}
		pv.hints.start(key == "F")
	default:
		return m, nil, false
	}
	return m, nil, true
}

// projTab switches to tab i.
func (m Model) projTab(pv *projView, i int) (Model, tea.Cmd) {
	if i < 0 || i >= tabCount {
		return m, nil
	}
	if pv.tab != i {
		pv.visual = false
		if pv.boardTab() {
			pv.col = 0
		}
	}
	pv.tab = i
	if i != tabBacklog {
		pv.plan = false
	}
	if i == tabIssues {
		pv.col = clamp(pv.col, 0, len(issueCols)-1)
	}
	m.loadProj(pv)
	return m, nil
}

// curRow is the list tab's cursor row.
func (pv *projView) curRow() (projRow, bool) {
	rows := pv.rows()
	if c := pv.cur[pv.tab]; c < len(rows) {
		return rows[c], true
	}
	return projRow{}, false
}

func (pv *projView) curCard() (projCard, bool) {
	cards := pv.laneCards()
	if c := pv.cur[pv.tab]; c < len(cards) {
		return cards[c], true
	}
	return projCard{}, false
}

// cardTarget is the note a card links to (its issue), book-relative.
func (m Model) cardTarget(boardRel string, c projCard) string {
	for _, l := range findLinks(c.text) {
		if l.external {
			continue
		}
		if n := m.resolveLink(m.absOf(boardRel), l.target); n != nil {
			return m.relOf(n.Path)
		}
	}
	return ""
}

// projOpen opens the row's note (⏎ here, o beside).
func (m Model) projOpen(pv *projView, split bool) (Model, tea.Cmd) {
	rel := ""
	if pv.boardTab() {
		if c, ok := pv.curCard(); ok {
			rel = m.cardTarget(pv.boardAt, c)
		}
	} else if r, ok := pv.curRow(); ok {
		rel = r.path
	}
	if rel == "" {
		m.statusMsg = i18n.T(i18n.ProjNothingToOpen)
		return m, nil
	}
	note, err := filesystem.ReadNote(m.absOf(rel))
	if err != nil || note == nil {
		return m, m.showToast(i18n.T(i18n.ProjNoteNotFound, rel), ToastError, 3*time.Second)
	}
	m.syncFocusOut()
	if split {
		cmd := m.splitWith(note, "vsplit")
		m.ws.focus.proj, m.ws.focus.cal = nil, nil
		return m, tea.Batch(cmd, m.shapeCmd())
	}
	return m, tea.Batch(m.openNoteIn(note, "replace"), m.shapeCmd())
}

// workflow is the lanes an issue moves through (its board's, else the
// backlog's).
func (m Model) workflow(pv *projView, board string) []string {
	if board == "" {
		board = path.Join(pv.proj, "backlog.md")
	}
	var out []string
	for _, l := range m.readBoardLanes(board) {
		out = append(out, l.title)
	}
	return out
}

// projToggle is x: an issue goes to the Complete lane (or back to the
// first); a picked card in plan mode.
func (m Model) projToggle(pv *projView) (Model, tea.Cmd) {
	if pv.plan && pv.tab == tabBacklog {
		cards := pv.laneCards()
		for _, i := range pv.selection() {
			if i < len(cards) {
				k := cardKey(pv.board[pv.col].title, cards[i])
				pv.picked[k] = !pv.picked[k]
			}
		}
		pv.visual = false
		m.statusMsg = i18n.N(i18n.ProjPicked, countTrue(pv.picked))
		return m, nil
	}
	if pv.boardTab() {
		if len(pv.board) < 2 {
			return m, nil
		}
		last := len(pv.board) - 1
		to := last
		if pv.col == last {
			to = 0
		}
		cards := pv.laneCards()
		from := pv.col
		var addrs []map[string]any
		for _, i := range pv.selection() {
			if i < len(cards) {
				addrs = append(addrs, cards[i].addr)
			}
		}
		pv.visual = false
		return m.projWrite(pv, "x", func(m *Model) error {
			for _, a := range addrs {
				if _, err := m.runProjectOp(pv.proj, "issue.move", map[string]any{
					"card": a, "from": pv.boardAt, "to_lane": map[string]any{"title": pv.board[to].title, "i": to}, "to_index": 0}); err != nil {
					return err
				}
			}
			_ = from
			return nil
		})
	}
	rows := pv.rows()
	var targets []projRow
	for _, i := range pv.selection() {
		if i < len(rows) && rows[i].kind == "issue" {
			targets = append(targets, rows[i])
		}
	}
	pv.visual = false
	if len(targets) == 0 {
		m.statusMsg = i18n.T(i18n.ProjXDoneIssues)
		return m, nil
	}
	return m.projWrite(pv, "x", func(m *Model) error {
		for _, r := range targets {
			wf := m.workflow(pv, str(r.data["board"]))
			to := "Concluída"
			done, _ := r.data["done"].(bool)
			switch {
			case len(wf) > 0 && done:
				to = wf[0]
			case len(wf) > 0:
				to = wf[len(wf)-1]
			case done:
				to = "aberta"
			}
			if _, err := m.runProjectOp(pv.proj, "issue.set", map[string]any{"issue": r.path, "field": "status", "value": to}); err != nil {
				return err
			}
		}
		return nil
	})
}

func countTrue(m map[string]bool) int {
	n := 0
	for _, v := range m {
		if v {
			n++
		}
	}
	return n
}

// projMoveCard is H J K L on a project board (issue.move).
func (m Model) projMoveCard(pv *projView, key string, n int) (Model, tea.Cmd) {
	c, ok := pv.curCard()
	if !ok || pv.filter != "" {
		if pv.filter != "" {
			m.statusMsg = i18n.T(i18n.ProjClearFilterToMove)
		}
		return m, nil
	}
	tc, ti := pv.col, pv.cur[pv.tab]
	switch key {
	case "H":
		tc, ti = max(0, pv.col-n), 0
	case "L":
		tc, ti = min(len(pv.board)-1, pv.col+n), 0
	case "J":
		ti = min(len(pv.board[pv.col].cards)-1, ti+n)
	case "K":
		ti = max(0, ti-n)
	}
	if tc == pv.col && ti == pv.cur[pv.tab] {
		return m, nil
	}
	if tc != pv.col {
		ti = min(ti, len(pv.board[tc].cards))
	}
	mm, cmd := m.projWrite(pv, key, func(m *Model) error {
		_, err := m.runProjectOp(pv.proj, "issue.move", map[string]any{
			"card": c.addr, "from": pv.boardAt, "to_lane": map[string]any{"title": pv.board[tc].title, "i": tc}, "to_index": ti})
		return err
	})
	pv.col, pv.cur[pv.tab] = tc, ti
	pv.clamp()
	return mm, cmd
}

// projPlan is p / P on the Backlog: the picked cards (else the selection)
// go to the active / next sprint (sprint.plan).
func (m Model) projPlan(pv *projView, which string) (Model, tea.Cmd) {
	sp := m.projSprint(pv, which)
	if sp == "" {
		return m, m.showToast(i18n.T(map[string]i18n.Key{"active": i18n.ProjNoActiveSprintCreate, "next": i18n.ProjNoNextSprintCreate}[which]), ToastInfo, 3*time.Second)
	}
	var cards []any
	for _, l := range pv.board {
		for _, c := range l.cards {
			if pv.picked[cardKey(l.title, c)] {
				cards = append(cards, c.addr)
			}
		}
	}
	if len(cards) == 0 {
		lc := pv.laneCards()
		for _, i := range pv.selection() {
			if i < len(lc) {
				cards = append(cards, lc[i].addr)
			}
		}
	}
	if len(cards) == 0 {
		return m, nil
	}
	pv.picked, pv.visual = map[string]bool{}, false
	mm, cmd := m.projWrite(pv, "", func(m *Model) error {
		_, err := m.runProjectOp(pv.proj, "sprint.plan", map[string]any{"sprint": sp, "backlog": pv.boardAt, "cards": cards})
		return err
	})
	if cmd == nil {
		mm.statusMsg = i18n.N(i18n.ProjCardsInto, len(cards), len(cards), strings.TrimSuffix(path.Base(sp), ".md"))
	}
	return mm, cmd
}

// projShiftDates is the Roadmap's h l (both edges) / H L (the end): a day,
// a week in the weeks zoom.
func (m Model) projShiftDates(pv *projView, edge string, n int, verb string) (Model, tea.Cmd) {
	r, ok := pv.curRow()
	if !ok {
		return m, nil
	}
	days := n
	if pv.zoom == 1 {
		days = 7 * n
	}
	var startK, endK string
	switch r.kind {
	case "sprint":
		startK, endK = "start", "end"
	case "epic":
		startK, endK = "start", "target"
	case "milestone":
		endK = "due"
	}
	set := map[string]any{}
	shift := func(k string) {
		if k == "" {
			return
		}
		if d, ok := parseDayLocal(str(r.data[k])); ok {
			set[k] = dayStr(d.AddDate(0, 0, days))
		}
	}
	if edge == "both" {
		shift(startK)
	}
	shift(endK)
	if len(set) == 0 {
		m.statusMsg = i18n.T(i18n.ProjNoDates)
		return m, nil
	}
	mm, cmd := m.projWrite(pv, verb, func(m *Model) error {
		return m.runNoteOp(r.path, "note.meta.set", "markdown", map[string]any{"set": set})
	})
	return mm, cmd
}

// projEdit is e (Issues: ⏎ too): a prompt for the cell / title.
func (m Model) projEdit(pv *projView) (Model, tea.Cmd) {
	if pv.boardTab() {
		c, ok := pv.curCard()
		if !ok {
			return m, nil
		}
		if rel := m.cardTarget(pv.boardAt, c); rel != "" {
			m.showInput, m.inputMode, m.inputValue = true, "projedit:"+rel+"\x00title", issueTitleOf(m, rel)
			return m, nil
		}
		m.statusMsg = i18n.T(i18n.ProjCardNoIssue)
		return m, nil
	}
	r, ok := pv.curRow()
	if !ok || r.kind != "issue" {
		m.statusMsg = i18n.T(i18n.ProjEditInNote)
		return m, nil
	}
	field, val := "title", str(r.data["title"])
	if pv.tab == tabIssues {
		field = issueCols[pv.col].field
		if field == "" {
			return m.projOpen(pv, false)
		}
		val = issueCell(r.data, pv.col)
	}
	m.showInput, m.inputMode, m.inputValue = true, "projedit:"+r.path+"\x00"+field, val
	return m, nil
}

func issueTitleOf(m Model, rel string) string {
	if n, err := filesystem.ReadNote(m.absOf(rel)); err == nil && n != nil {
		return n.Title
	}
	return ""
}

// projAdd is a: an issue (Projeto, Backlog, Sprint, Issues; on a board in
// the cursor's lane), a milestone (Roadmap).
func (m Model) projAdd(pv *projView) (Model, tea.Cmd) {
	switch pv.tab {
	case tabRoadmap:
		m.showInput, m.inputMode, m.inputValue = true, "projnew:milestone", ""
	case tabReports:
		return m, nil
	default:
		m.showInput, m.inputMode, m.inputValue = true, "projnew:issue", ""
	}
	return m, nil
}

// projDelete is dd (after y): board cards are archived (card.archive),
// issues get the status Arquivada (it closes them).
func (m Model) projDelete(pv *projView) (Model, tea.Cmd) {
	sel := pv.selection()
	pv.visual = false
	if pv.boardTab() {
		cards := pv.laneCards()
		var addrs []map[string]any
		for _, i := range sel {
			if i < len(cards) {
				addrs = append(addrs, cards[i].addr)
			}
		}
		// later cards first: the earlier addresses stay valid
		return m.projWrite(pv, "", func(m *Model) error {
			for i := len(addrs) - 1; i >= 0; i-- {
				if err := m.runNoteOp(pv.boardAt, "card.archive", "board", map[string]any{"card": addrs[i]}); err != nil {
					return err
				}
			}
			return nil
		})
	}
	rows := pv.rows()
	return m.projWrite(pv, "", func(m *Model) error {
		for _, i := range sel {
			if i < len(rows) && rows[i].kind == "issue" {
				if _, err := m.runProjectOp(pv.proj, "issue.set", map[string]any{"issue": rows[i].path, "field": "status", "value": "Arquivada"}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// projYank is yy: a link to the row's note.
func (m Model) projYank(pv *projView) (Model, tea.Cmd) {
	rel := ""
	if pv.boardTab() {
		if c, ok := pv.curCard(); ok {
			rel = m.cardTarget(pv.boardAt, c)
		}
	} else if r, ok := pv.curRow(); ok {
		rel = r.path
	}
	if rel == "" {
		return m, nil
	}
	link := "[[" + strings.TrimSuffix(path.Base(rel), ".md") + "]]"
	if m.linkStyle() != "wiki" {
		link = "[" + strings.TrimSuffix(path.Base(rel), ".md") + "](<" + rel + ">)"
	}
	if err := projClipboard(link); err != nil {
		return m, m.showToast(i18n.T(i18n.ProjCopyErr, err.Error()), ToastError, 3*time.Second)
	}
	m.statusMsg = i18n.T(i18n.ProjLinkCopied, link)
	return m, nil
}

// projClipboard writes the system clipboard (tests replace it).
var projClipboard = func(s string) error { return newTermClipboard().Write(s) }

// projRepeat is `.`: the last verb again on the cursor row.
func (m Model) projRepeat(pv *projView) (Model, tea.Cmd) {
	switch pv.last {
	case "":
		m.statusMsg = i18n.T(i18n.ProjNothingRepeat)
		return m, nil
	case "x":
		return m.projToggle(pv)
	case "H", "L", "J", "K":
		if pv.boardTab() {
			return m.projMoveCard(pv, pv.last, 1)
		}
		n := 1
		if pv.last == "H" {
			n = -1
		}
		return m.projShiftDates(pv, "end", n, pv.last)
	case "h", "l":
		n := 1
		if pv.last == "h" {
			n = -1
		}
		return m.projShiftDates(pv, "both", n, pv.last)
	}
	return m, nil
}

// projStatusPick is g S: the workflow lanes for an issue (issue.set
// status; the card follows).
func (m Model) projStatusPick(pv *projView) (Model, tea.Cmd) {
	rel, board := "", ""
	if pv.boardTab() {
		if c, ok := pv.curCard(); ok {
			rel, board = m.cardTarget(pv.boardAt, c), pv.boardAt
		}
	} else if r, ok := pv.curRow(); ok && r.kind == "issue" {
		rel, board = r.path, str(r.data["board"])
	}
	if rel == "" {
		m.statusMsg = i18n.T(i18n.ProjGSPickIssue)
		return m, nil
	}
	wf := m.workflow(pv, board)
	if len(wf) == 0 {
		m.statusMsg = i18n.T(i18n.ProjNoLanes)
		return m, nil
	}
	pop := &popup{title: i18n.T(i18n.ProjStatusTitle, strings.TrimSuffix(path.Base(rel), ".md"))}
	for i, s := range wf {
		k := ""
		if i < 9 {
			k = strconv.Itoa(i + 1)
		}
		pop.items = append(pop.items, popItem{key: k, label: s, value: s})
	}
	pop.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		p := m.focusedProj()
		if p == nil {
			return m, nil
		}
		return m.projWrite(p, "", func(m *Model) error {
			_, err := m.runProjectOp(p.proj, "issue.set", map[string]any{"issue": rel, "field": "status", "value": it.value})
			return err
		})
	}
	m.openPopup(pop)
	return m, nil
}

// focusedProj is the project view taking keys (nil none).
func (m Model) focusedProj() *projView {
	if m.viewMode == ViewFullNote && m.ws != nil && m.ws.focus != nil {
		return m.ws.focus.proj
	}
	return nil
}

// --- prompts -----------------------------------------------------------------------

// parseIssueValue turns a typed cell into issue.set's value.
func parseIssueValue(field, v string) (any, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "-" || strings.EqualFold(v, "nenhum") {
		if field == "title" || field == "status" {
			return nil, fmt.Errorf(i18n.T(i18n.ProjFieldEmpty), field)
		}
		return nil, nil
	}
	switch field {
	case "est":
		f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil {
			return nil, errors.New(i18n.T(i18n.ProjEstNumber))
		}
		return f, nil
	case "labels":
		var out []any
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "#")); p != "" {
				out = append(out, p)
			}
		}
		return out, nil
	case "due", "start", "target":
		d, ok := dateWord(v, startNow())
		if !ok {
			return nil, fmt.Errorf(i18n.T(i18n.ProjBadDate), v)
		}
		return d, nil
	case "priority":
		return strings.ToLower(v), nil
	}
	return v, nil
}

var (
	reRelDayWord = regexp.MustCompile(`^([+-])(\d{1,3})d$`)
	reDayMonth   = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})(?:/(\d{4}))?$`)
)

// dateWord reads hoje, amanhã, ontem, +Nd/-Nd, DD/MM[/AAAA], AAAA-MM-DD.
func dateWord(s string, now time.Time) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	today := dayOf(now)
	switch s {
	case "hoje", "today":
		return dayStr(today), true
	case "amanhã", "amanha", "tomorrow":
		return dayStr(today.AddDate(0, 0, 1)), true
	case "ontem", "yesterday":
		return dayStr(today.AddDate(0, 0, -1)), true
	}
	if m := reRelDayWord.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[2])
		if m[1] == "-" {
			n = -n
		}
		return dayStr(today.AddDate(0, 0, n)), true
	}
	if m := reDayMonth.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y := today.Year()
		if m[3] != "" {
			y, _ = strconv.Atoi(m[3])
		}
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.Local)
		if t.Day() != d || int(t.Month()) != mo {
			return "", false
		}
		return dayStr(t), true
	}
	if t, ok := parseDayLocal(s); ok {
		return dayStr(t), true
	}
	return "", false
}

// projSubmit handles the project view's prompts.
func (m Model) projSubmit(mode, value string) (tea.Model, tea.Cmd) {
	pv := m.focusedProj()
	switch {
	case mode == "projfilter":
		if pv != nil {
			pv.filter = strings.TrimSpace(value)
			pv.cur[pv.tab] = 0
			pv.clamp()
		}
		return m, nil
	case strings.HasPrefix(mode, "projedit:"):
		if pv == nil {
			return m, nil
		}
		rel, field, _ := strings.Cut(strings.TrimPrefix(mode, "projedit:"), "\x00")
		v, err := parseIssueValue(field, value)
		if err != nil {
			return m, m.showToast(err.Error(), ToastError, 3*time.Second)
		}
		return m.projWrite(pv, "", func(m *Model) error {
			_, err := m.runProjectOp(pv.proj, "issue.set", map[string]any{"issue": rel, "field": field, "value": v})
			return err
		})
	case mode == "projnew:issue", mode == "projnew:milestone":
		if pv == nil {
			return m, nil
		}
		return m.projCreate(pv, strings.TrimPrefix(mode, "projnew:"), value)
	case mode == "projcmd":
		if pv == nil {
			return m, nil
		}
		return m.projCommand(pv, value)
	}
	return m, nil
}

// projCreate runs issue.create / milestone.create / epic.create /
// sprint.create in pv's project.
func (m Model) projCreate(pv *projView, kind, value string) (Model, tea.Cmd) {
	title := strings.Join(strings.Fields(value), " ")
	if title == "" && kind != "sprint" {
		return m, nil
	}
	args := map[string]any{"project": pv.proj}
	op := kind + ".create"
	switch kind {
	case "issue":
		args["title"] = title
		if pv.boardTab() && pv.boardAt != "" && pv.col < len(pv.board) {
			args["board"], args["lane"] = pv.boardAt, pv.board[pv.col].title
			args["index"] = min(pv.cur[pv.tab]+1, len(pv.board[pv.col].cards))
		}
	case "sprint":
		if title != "" {
			args["name"] = title
		}
	default:
		args["name"] = title
	}
	var res map[string]any
	mm, cmd := m.projWrite(pv, "", func(m *Model) error {
		r, err := m.runProjectOp(pv.proj, op, args)
		res = r
		return err
	})
	if cmd == nil {
		label := i18n.T(map[string]i18n.Key{"issue": i18n.ProjIssueCreated, "milestone": i18n.ProjMilestoneCreated, "epic": i18n.ProjEpicCreated, "sprint": i18n.ProjSprintCreated}[kind])
		if k := str(res["key"]); k != "" {
			label += ": " + k
		}
		mm.statusMsg = label
	}
	return mm, cmd
}

// projCommand runs the view's `:` line (E11): sprint close | sprint new
// [nome] | issue new <título> | plan | roadmap months|weeks | a tab name;
// anything else goes to lumi's command line.
func (m Model) projCommand(pv *projView, line string) (tea.Model, tea.Cmd) {
	f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), ":"))
	if len(f) == 0 {
		return m, nil
	}
	cmd := strings.ToLower(f[0])
	rest := strings.Join(f[1:], " ")
	sub := ""
	if len(f) > 1 {
		sub = strings.ToLower(f[1])
	}
	switch {
	case cmd == "sprint" && (sub == "close" || sub == "fechar"):
		sp := m.projSprint(pv, "active")
		if sp == "" {
			return m, m.showToast(i18n.T(i18n.ProjNoActiveSprint), ToastInfo, 2*time.Second)
		}
		return m.projWrite(pv, "", func(m *Model) error {
			_, err := m.runProjectOp(pv.proj, "sprint.close", map[string]any{"sprint": sp, "carry": "backlog"})
			return err
		})
	case cmd == "sprint" && (sub == "new" || sub == "novo"):
		return m.projCreate(pv, "sprint", strings.Join(f[2:], " "))
	case (cmd == "issue" || cmd == "milestone" || cmd == "marco" || cmd == "epic" || cmd == "epico" || cmd == "épico") && len(f) > 2 && (sub == "new" || sub == "nova" || sub == "novo"):
		kind := map[string]string{"issue": "issue", "milestone": "milestone", "marco": "milestone", "epic": "epic", "epico": "epic", "épico": "epic"}[cmd]
		return m.projCreate(pv, kind, strings.Join(f[2:], " "))
	case cmd == "plan" || cmd == "planejar":
		mm, c := m.projTab(pv, tabBacklog)
		pv.plan = true
		return mm, c
	case cmd == "roadmap":
		mm, c := m.projTab(pv, tabRoadmap)
		switch sub {
		case "weeks", "semanas":
			pv.zoom = 1
		case "months", "meses":
			pv.zoom = 0
		}
		return mm, c
	}
	for i, id := range projTabIDs {
		if cmd == id || strings.EqualFold(cmd, projTabLabels[i]) || strings.EqualFold(cmd, i18n.TIn(i18n.En, projTabKeys[i])) || (id == "home" && cmd == "projeto") || (id == "reports" && (cmd == "relatorios" || cmd == "relatórios")) {
			return m.projTab(pv, i)
		}
	}
	_ = rest
	if id := exAliasCommand(cmd); id != "" {
		return m.runCommand(id)
	}
	m.statusMsg = i18n.T(i18n.ProjUnknownCommand, cmd)
	return m, nil
}

// --- render -------------------------------------------------------------------------

var projCharts = []i18n.Key{i18n.ProjChartVelocity, i18n.ProjChartCurrentSprint, i18n.ProjChartIssuesByStatus, i18n.ProjChartMilestones}

// projLegend is the legend line of a tab (SPEC-KEYMAP §4.4: the current
// tab's keys first).
func projLegend(tab int, plan bool) []LegendItem {
	var first []LegendItem
	switch tab {
	case tabBacklog, tabSprint:
		first = []LegendItem{{"h l", i18n.LgSwimlane}, {"j k", i18n.LgCard}, {"H L J K", i18n.LgMove}, {"x", i18n.LgDone}, {"a", i18n.LgNewIssue}}
		if tab == tabBacklog {
			first = append(first, LegendItem{"p P", i18n.LgPlan})
			if plan {
				first[3] = LegendItem{"x", i18n.LgChoose}
			}
		}
	case tabRoadmap:
		first = []LegendItem{{"j k", i18n.LgRow}, {"h l", i18n.LgMoveDates}, {"H L", i18n.LgMoveEnd}, {"+ -", i18n.LgZoom}, {"t", i18n.LgToday}, {"a", i18n.LgNewMilestone}}
	case tabIssues:
		first = []LegendItem{{"h l", i18n.LgColumn}, {"⏎ e", i18n.LgEditCell}, {"s S", i18n.LgSort}, {"gr", i18n.LgGroup}, {"x", i18n.LgDone}, {"a", i18n.LgNewIssue}}
	case tabReports:
		first = []LegendItem{{"h l", i18n.LgChart}, {"t", i18n.LgTable}}
	default:
		first = []LegendItem{{"j k", i18n.LgMove}, {"⏎ o", i18n.LgOpen}, {"x", i18n.LgDone}, {"a", i18n.LgNewIssue}}
	}
	rest := []LegendItem{{"1–6", i18n.LgTabs}, {"]v [v", i18n.LgTab}, {"⏎ o", i18n.LgOpen}, {"gS", i18n.LgStatus}, {"dd", i18n.LgArchive},
		{"u ⌃r .", i18n.LgUndoRedoRepeat}, {":", i18n.LgCommands}, {"/", i18n.LgFilter}, {"V", i18n.LgSelect},
		{"yy", i18n.LgCopyLink}, {"f F", i18n.LgHints}, {"q", i18n.LgNote}, {"?", i18n.LgKeys}}
	return append(first, rest...)
}

// renderProj paints pv in w×h.
func (m Model) renderProj(pv *projView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var tabs []string
	for i := range projTabLabels {
		lab := " " + itoa(i+1) + " " + projTabLabel(i) + " "
		if i == pv.tab {
			lab = lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true).Render(lab)
		} else {
			lab = dim.Render(lab)
		}
		tabs = append(tabs, lab)
	}
	head := strings.Join(tabs, "")
	extra := ""
	if pv.plan {
		extra = " · " + i18n.T(i18n.ProjPlanning)
	}
	if pv.filter != "" {
		extra += " · / " + pv.filter
	}
	if pv.visual {
		extra += " · VISUAL"
	}
	if extra != "" {
		head += dim.Render(extra)
	}
	lines := []string{truncateToVisualWidth(head, w)}
	if pv.err != "" {
		return append(lines, lipgloss.NewStyle().Foreground(t.Warning).Render(" "+truncate(pv.err, w-2)))
	}
	body := max(1, h-1)
	switch pv.tab {
	case tabHome:
		lines = append(lines, m.renderProjHome(pv, w, body)...)
	case tabBacklog, tabSprint:
		lines = append(lines, m.renderProjBoard(pv, w, body)...)
	case tabRoadmap:
		lines = append(lines, m.renderProjRoadmap(pv, w, body)...)
	case tabIssues:
		lines = append(lines, m.renderProjIssues(pv, w, body)...)
	case tabReports:
		lines = append(lines, m.renderProjReports(pv, w, body)...)
	}
	return fitBlock(lines, w, h)
}

// selRow paints a row with the cursor / visual selection.
func (pv *projView) rowStyle(i int) (lipgloss.Style, bool) {
	t := theme.Current
	c := pv.cur[pv.tab]
	on := i == c
	if pv.visual {
		a, b := min(pv.vAnchor, c), max(pv.vAnchor, c)
		if i >= a && i <= b {
			return selStyle().Bold(on), true
		}
	}
	if on {
		return lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true), true
	}
	return lipgloss.NewStyle(), false
}

// scrollTo keeps line cur of lines in h rows.
func scrollTo(lines []string, cur, h int) []string {
	if len(lines) <= h {
		return lines
	}
	top := clamp(cur-h/2, 0, len(lines)-h)
	return lines[top : top+h]
}

func pctBar(pct, w int) string {
	pct = clamp(pct, 0, 100)
	n := pct * w / 100
	return strings.Repeat("█", n) + strings.Repeat("░", w-n)
}

func (m Model) renderProjHome(pv *projView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	acc := lipgloss.NewStyle().Foreground(t.Accent)
	st := pv.status
	var out []string
	title := strings.TrimSpace(str(st["key"]) + " · " + str(st["title"]))
	out = append(out, lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render(" "+strings.Trim(title, " ·")))
	is, _ := st["issues"].(map[string]any)
	line := i18n.T(i18n.ProjIssuesOpenDone, int(numOf(is["open"])), int(numOf(is["closed"])))
	if n := numOf(st["backlog_cards"]); n > 0 {
		line += fmt.Sprintf(" · backlog %d", int(n))
	}
	out = append(out, dim.Render(line))
	if hl, ok := st["health"].(map[string]any); ok {
		sp := strings.TrimSuffix(path.Base(str(hl["sprint"])), ".md")
		state := i18n.T(map[string]i18n.Key{"on_track": i18n.ProjHealthOnTrack, "at_risk": i18n.ProjHealthAtRisk, "behind": i18n.ProjHealthBehind}[str(hl["state"])])
		out = append(out, acc.Render(i18n.T(i18n.ProjSprintHealth, sp, state,
			str(hl["done_est"]), str(hl["total_est"]), int(numOf(hl["days_left"])))))
	}
	out = append(out, "")
	rows := pv.rows()
	cursorLine := 0
	sect := ""
	for i, r := range rows {
		if r.kind != sect {
			sect = r.kind
			out = append(out, acc.Render(" "+i18n.T(map[string]i18n.Key{"milestone": i18n.ProjChartMilestones, "epic": i18n.ProjSectEpics, "issue": i18n.ProjSectRecentIssues}[sect])))
		}
		left := " " + r.title
		if r.kind != "issue" {
			left = " " + pctBar(int(numOf(r.data["percent"])), 10) + " " + r.title
		}
		s, on := pv.rowStyle(i)
		if on && i == pv.cur[pv.tab] {
			cursorLine = len(out)
		}
		if tag := pv.hintTag(-1, i); tag != "" {
			out = append(out, " "+tag+rowLine(strings.TrimPrefix(left, " "), r.right, w-1-lipgloss.Width(tag), s, false))
			continue
		}
		out = append(out, rowLine(left, r.right, w, s, on))
	}
	if len(rows) == 0 {
		out = append(out, dim.Render(i18n.T(i18n.ProjHomeEmpty)))
	}
	return scrollTo(out, cursorLine, h)
}

// rowLine is "left … right" w wide in style s (plain when !on).
func rowLine(left, right string, w int, s lipgloss.Style, on bool) string {
	t := theme.Current
	left = truncate(left, max(4, w-lipgloss.Width(right)-2))
	pad := max(1, w-lipgloss.Width(left)-lipgloss.Width(right)-1)
	if on {
		return s.Render(padRight(left+strings.Repeat(" ", pad)+right, w))
	}
	return lipgloss.NewStyle().Foreground(t.Text).Render(left) + strings.Repeat(" ", pad) + lipgloss.NewStyle().Foreground(t.TextDim).Render(right)
}

func (m Model) renderProjBoard(pv *projView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	if pv.boardAt == "" || len(pv.board) == 0 {
		msg := i18n.T(i18n.ProjNoBacklog)
		if pv.tab == tabSprint {
			msg = i18n.T(i18n.ProjNoOpenSprint)
		}
		return []string{dim.Render(msg)}
	}
	out := []string{dim.Render(" " + strings.TrimSuffix(pv.boardAt, ".md"))}
	n := len(pv.board)
	colW := max(12, (w-n+1)/n)
	visible := max(1, (w+1)/(colW+1))
	first := 0
	if pv.col >= visible {
		first = pv.col - visible + 1
	}
	cols := [][]string{}
	for li := first; li < n && li < first+visible; li++ {
		l := pv.board[li]
		hs := lipgloss.NewStyle().Foreground(t.TextDim).Bold(true)
		if li == pv.col {
			hs = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
		}
		col := []string{hs.Render(truncate(fmt.Sprintf(" %s %d", l.title, len(l.cards)), colW))}
		cards := l.cards
		if li == pv.col {
			cards = pv.laneCards()
		}
		for ci, c := range cards {
			mark, _, _ := cardMark(statusSymOf(c), statusModOf(c), c.checked)
			if pv.picked[cardKey(l.title, c)] {
				mark = "◆"
			}
			txt := " " + mark + " " + cardTitle(c.text)
			if tag := pv.hintTag(li, ci); tag != "" {
				tw := lipgloss.Width(tag)
				col = append(col, " "+tag+padRight(truncate(mark+" "+cardTitle(c.text), max(1, colW-1-tw)), max(1, colW-1-tw)))
				continue
			}
			s, on := lipgloss.NewStyle(), false
			if li == pv.col {
				s, on = pv.rowStyle(ci)
			}
			if on {
				col = append(col, s.Render(padRight(truncate(txt, colW), colW)))
			} else {
				col = append(col, truncate(txt, colW))
			}
		}
		cols = append(cols, col)
	}
	rows := 0
	for _, c := range cols {
		rows = max(rows, len(c))
	}
	cursor := pv.cur[pv.tab] + 1
	var grid []string
	for r := 0; r < rows; r++ {
		var parts []string
		for _, c := range cols {
			cell := ""
			if r < len(c) {
				cell = c[r]
			}
			parts = append(parts, padVisual(cell, colW))
		}
		grid = append(grid, strings.Join(parts, dim.Render("│")))
	}
	return append(out, scrollTo(grid, cursor, max(1, h-1))...)
}

func statusSymOf(c projCard) string {
	if c.status == "" {
		return ""
	}
	return c.status[:1]
}

func statusModOf(c projCard) string {
	if len(c.status) > 1 {
		return c.status[1:]
	}
	return ""
}

var reCardLink = regexp.MustCompile(`\[\[([^\]|#]*)(?:#[^\]|]*)?(?:\|([^\]]+))?\]\]|\[([^\]]*)\]\([^)]*\)`)
var reCardTokens = regexp.MustCompile(`\s\^[A-Za-z0-9-]+\s*$`)

// cardTitle is a card's first line without the checkbox, links as their
// text and the block id.
func cardTitle(text string) string {
	l := strings.SplitN(text, "\n", 2)[0]
	l = reCardTokens.ReplaceAllString(l, "")
	l = reCardLink.ReplaceAllStringFunc(l, func(s string) string {
		mm := reCardLink.FindStringSubmatch(s)
		switch {
		case mm[2] != "":
			return mm[2]
		case mm[1] != "":
			return mm[1]
		}
		return mm[3]
	})
	return strings.TrimSpace(l)
}

func (m Model) renderProjRoadmap(pv *projView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	rows := pv.rows()
	if len(rows) == 0 {
		return []string{dim.Render(i18n.T(i18n.ProjRoadmapEmpty))}
	}
	labelW := min(28, w/3)
	tw := max(10, w-labelW-1)
	unit := 7 // months zoom: a cell is a week
	if pv.zoom == 1 {
		unit = 1 // weeks zoom: a cell is a day
	}
	today := dayOf(startNow())
	origin := pv.origin
	if origin.IsZero() {
		origin = today.AddDate(0, 0, -unit*tw/4)
	}
	cellOf := func(d string) (int, bool) {
		x, ok := parseDayLocal(d)
		if !ok {
			return 0, false
		}
		return int(x.Sub(origin).Hours()/24) / unit, true
	}
	// the scale: month starts
	scale := []rune(strings.Repeat(" ", tw))
	for c := 0; c < tw; c++ {
		d := origin.AddDate(0, 0, c*unit)
		prev := origin.AddDate(0, 0, (c-1)*unit)
		if c == 0 || d.Month() != prev.Month() {
			lab := []rune(i18n.MonthShort(d.Month()))
			for k := 0; k < len(lab) && c+k < tw; k++ {
				scale[c+k] = lab[k]
			}
		}
	}
	tc, _ := cellOf(dayStr(today))
	out := []string{padRight(dim.Render(" "+i18n.T(map[int]i18n.Key{0: i18n.ProjScaleMonths, 1: i18n.ProjScaleWeeks}[pv.zoom])), labelW) + " " + dim.Render(string(scale))}
	cursorLine := 0
	for i, r := range rows {
		var a, b string
		switch r.kind {
		case "sprint":
			a, b = str(r.data["start"]), str(r.data["end"])
		case "epic":
			a, b = str(r.data["start"]), str(r.data["target"])
		case "milestone":
			a, b = str(r.data["due"]), str(r.data["due"])
		}
		bar := []rune(strings.Repeat(" ", tw))
		if tc >= 0 && tc < tw {
			bar[tc] = '┊'
		}
		ca, okA := cellOf(a)
		cb, okB := cellOf(b)
		if !okA {
			ca, okA = cb, okB
		}
		if !okB {
			cb = ca
		}
		if okA {
			for c := max(0, ca); c <= cb && c < tw; c++ {
				bar[c] = '━'
			}
			if r.kind == "milestone" && ca >= 0 && ca < tw {
				bar[ca] = '◆'
			}
		}
		glyph := map[string]string{"sprint": "▸", "epic": "▬", "milestone": "◆"}[r.kind]
		label := truncate(" "+glyph+" "+r.title, labelW)
		s, on := pv.rowStyle(i)
		if on && i == pv.cur[pv.tab] {
			cursorLine = len(out)
		}
		if tag := pv.hintTag(-1, i); tag != "" {
			tw := lipgloss.Width(tag)
			label = " " + tag + padRight(truncate(glyph+" "+r.title, max(1, labelW-1-tw)), max(1, labelW-1-tw))
			on = false
		}
		if on {
			label = s.Render(padRight(label, labelW))
		} else {
			label = padRight(label, labelW)
		}
		bs := lipgloss.NewStyle().Foreground(map[string]lipgloss.Color{"sprint": t.Info, "epic": t.Secondary, "milestone": t.Warning}[r.kind])
		out = append(out, label+" "+bs.Render(string(bar)))
	}
	return scrollTo(out, cursorLine, h)
}

func (m Model) renderProjIssues(pv *projView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	rows := pv.rows()
	widths := []int{9, 26, 12, 10, 4, 6, 4, 10, 12, 12, 14}
	// fit: shrink the title, then drop columns from the right
	total := 0
	for _, x := range widths {
		total += x + 1
	}
	if total > w {
		widths[1] = max(12, widths[1]-(total-w))
	}
	var hdr []string
	used := 0
	ncols := 0
	for c, col := range issueCols {
		if used+widths[c]+1 > w {
			break
		}
		lab := padRight(truncate(i18n.T(col.label), widths[c]), widths[c])
		switch {
		case c == pv.col:
			lab = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Underline(true).Render(lab)
		case c == pv.groupCol:
			lab = lipgloss.NewStyle().Foreground(t.Secondary).Render(lab)
		default:
			lab = dim.Render(lab)
		}
		hdr = append(hdr, lab)
		used += widths[c] + 1
		ncols++
	}
	out := []string{" " + strings.Join(hdr, " ")}
	if len(rows) == 0 {
		return append(out, dim.Render(i18n.T(i18n.ProjNoIssues)))
	}
	cursorLine := 0
	group := "\x00"
	for i, r := range rows {
		if pv.groupCol >= 0 {
			if g := issueCell(r.data, pv.groupCol); g != group {
				group = g
				if g == "" {
					g = i18n.T(i18n.ProjGroupEmpty)
				}
				out = append(out, lipgloss.NewStyle().Foreground(t.Secondary).Render(" "+i18n.T(issueCols[pv.groupCol].label)+": "+g))
			}
		}
		s, on := pv.rowStyle(i)
		var cells []string
		for c := 0; c < ncols; c++ {
			txt := padRight(truncate(issueCell(r.data, c), widths[c]), widths[c])
			if on && i == pv.cur[pv.tab] && c == pv.col {
				txt = lipgloss.NewStyle().Reverse(true).Render(txt)
			} else if done, _ := r.data["done"].(bool); done && !on {
				txt = dim.Render(txt)
			}
			cells = append(cells, txt)
		}
		line := " " + strings.Join(cells, " ")
		if tag := pv.hintTag(-1, i); tag != "" {
			if i == pv.cur[pv.tab] {
				cursorLine = len(out)
			}
			line, on = " "+tag+strings.Join(cells, " "), false
		}
		if on {
			if i == pv.cur[pv.tab] {
				cursorLine = len(out)
			}
			line = s.Render(padVisual(line, w))
		}
		out = append(out, line)
	}
	return scrollTo(out, cursorLine, h)
}

func (m Model) renderProjReports(pv *projView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	acc := lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	var tabs []string
	for i, c := range projCharts {
		if i == pv.chart {
			tabs = append(tabs, acc.Render(i18n.T(c)))
		} else {
			tabs = append(tabs, dim.Render(i18n.T(c)))
		}
	}
	out := []string{" " + strings.Join(tabs, dim.Render(" · ")) + dim.Render(i18n.T(i18n.ProjReportsKeys)), ""}
	type bar struct {
		label string
		v     float64
		note  string
	}
	var bars []bar
	st := pv.status
	switch pv.chart {
	case 0:
		vel, _ := st["velocity"].(map[string]any)
		for _, x := range anyList(vel["sprints"]) {
			s, _ := x.(map[string]any)
			bars = append(bars, bar{label: str(s["name"]), v: numOf(s["done_est"])})
		}
		out = append(out, dim.Render(i18n.T(i18n.ProjVelocityAvg, str(vel["average"]))))
	case 1:
		hl, _ := st["health"].(map[string]any)
		if hl == nil {
			return append(out, dim.Render(i18n.T(i18n.ProjNoSprintRunning)))
		}
		bars = []bar{{i18n.T(i18n.ProjBarDone), numOf(hl["done_est"]), ""}, {i18n.T(i18n.ProjBarExpected), numOf(hl["expected_est"]), ""},
			{i18n.T(i18n.ProjBarTotal), numOf(hl["total_est"]), ""}, {i18n.T(i18n.ProjBarAdded), numOf(hl["scope_added"]), ""}}
		out = append(out, dim.Render(i18n.T(i18n.ProjSprintDayOf, strings.TrimSuffix(path.Base(str(hl["sprint"])), ".md"),
			int(numOf(hl["elapsed"])), int(numOf(hl["days"])))))
	case 2:
		counts := map[string]int{}
		var order []string
		for _, is := range pv.issues {
			s := str(is["status"])
			if s == "" {
				s = i18n.T(i18n.ProjNoStatus)
			}
			if counts[s] == 0 {
				order = append(order, s)
			}
			counts[s]++
		}
		for _, s := range order {
			bars = append(bars, bar{label: s, v: float64(counts[s])})
		}
	case 3:
		for _, x := range anyList(st["milestones"]) {
			v, _ := x.(map[string]any)
			bars = append(bars, bar{label: str(v["title"]), v: numOf(v["percent"]), note: "%"})
		}
	}
	if len(bars) == 0 {
		return append(out, dim.Render(i18n.T(i18n.ProjNoData)))
	}
	labelW := 18
	top := 0.0
	for _, b := range bars {
		top = math64Max(top, b.v)
	}
	bw := max(4, w-labelW-12)
	for _, b := range bars {
		val := strconv.FormatFloat(b.v, 'f', -1, 64) + b.note
		if pv.table {
			out = append(out, " "+padRight(truncate(b.label, labelW), labelW)+" "+val)
			continue
		}
		n := 0
		if top > 0 {
			n = int(b.v / top * float64(bw))
		}
		out = append(out, " "+padRight(truncate(b.label, labelW), labelW)+" "+
			lipgloss.NewStyle().Foreground(t.Info).Render(strings.Repeat("█", n))+" "+dim.Render(val))
	}
	return scrollTo(out, 0, h)
}

func math64Max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
