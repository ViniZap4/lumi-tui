package main

// Project management on the command line (docs/SPEC-PROJECTS.md §6):
//
//	lumi project list [--book B] [--json]
//	lumi project status <livro>/<projeto> [--velocity N] [--json]
//	lumi project create …                       (registry sugar, SPEC-OPS)
//	lumi milestone create <livro>/<projeto> <nome> [--due D] [--goal G] [--description T]
//	lumi epic create <livro>/<projeto> <nome> [--milestone M] [--owner O] [--color C] [--start D] [--target D]
//	lumi issue create <livro>/<projeto> <título> [--est N] [--assignee A] [--due D] [--priority p1]
//	        [--label L …] [--epic E] [--milestone M] [--sprint S | --board B] [--lane L] [--index N]
//	        [--status S] [--no-card] [--template T] [--body T]
//	lumi issue set <livro>/<issue> <campo> <valor|nenhum>
//	lumi issue move <livro>/<issue> [<coluna>] [--board B] [--index N]
//	lumi issue move <livro>/<quadro> --card ID|JSON [<coluna>] [--board B] [--index N]
//	lumi card promote --all <livro>/<quadro> [--dry-run]
//	lumi issue list <livro>/<projeto> [--open | --closed] [--sprint S] [--assignee A] [--epic E] [--milestone M] [--label L]
//	lumi roadmap <livro>/<projeto> [--json]
//	lumi task status <livro>/<nota> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]
//	lumi task statuses [--book B] [--json]
//	lumi task toggle <livro>/<nota> (--match T | --line N) [--checked true|false]
//
// Everything is a registry op (milestone.create, epic.create,
// issue.create, issue.set, issue.list, project.status, project.list,
// roadmap.read, task.setStatus, card.setStatus): the server executor for
// bound books, the go/ops planners for local ones.

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"
)

const projectsUsage = `Projetos (docs/SPEC-PROJECTS.md):
  lumi project list [--book B] [--json]
  lumi project status <livro>/<projeto> [--velocity N] [--json]
  lumi project create --path P --key KEY [--name N] [--cadence 2w]
  lumi milestone create <livro>/<projeto> <nome> [--due D] [--goal G] [--description T]
  lumi epic create <livro>/<projeto> <nome> [--milestone M] [--owner O] [--color C] [--start D] [--target D]
  lumi issue create <livro>/<projeto> <título> [--est N] [--assignee A] [--due D] [--priority p1|p2|p3]
          [--label L …] [--epic E] [--milestone M] [--sprint S | --board B] [--lane L] [--index N]
          [--status S] [--no-card] [--template T] [--body T]
  lumi issue set <livro>/<issue> <campo> <valor|nenhum>
          campos: título, status, responsável, estimativa, prazo, início, alvo, prioridade,
                  rótulos, tags, épico, marco, sprint
  lumi issue move <livro>/<issue> [<coluna>] [--board backlog|<sprint>] [--index N]
  lumi issue move <livro>/<quadro> --card ID|JSON [<coluna>] [--board B] [--index N]
          move o cartão e põe o status da issue no nome da coluna (um desfazer)
  lumi card promote --all <livro>/<quadro> [--dry-run]
          converte os cartões sem nota em issues (um desfazer)
  lumi issue list <livro>/<projeto> [--open | --closed] [--sprint S] [--assignee A] [--epic E] [--milestone M] [--label L]
  lumi roadmap <livro>/<projeto> [--json]
  lumi task status <livro>/<nota> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]
  lumi task statuses [--book B] [--json]
  lumi task toggle <livro>/<nota> (--match T | --line N) [--checked true|false]
Datas aceitam hoje, amanhã, +3d, 25/12, 2026-12-25.
`

// ---- flags ------------------------------------------------------------------------

type cmdFlags struct {
	pos   []string
	vals  map[string][]string
	bools map[string]bool
	json  bool
}

func (f *cmdFlags) get(k string) string {
	if v := f.vals[k]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

// parseCmdFlags reads `--k v`, `--k=v` (valued) and `--k` (boolean)
// flags; anything else is positional.
func parseCmdFlags(args []string, valued, boolean []string) (*cmdFlags, *cliErr) {
	f := &cmdFlags{vals: map[string][]string{}, bools: map[string]bool{}}
	isIn := func(xs []string, x string) bool {
		for _, v := range xs {
			if v == x {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") || a == "--" {
			f.pos = append(f.pos, a)
			continue
		}
		name, val, has := strings.Cut(a[2:], "=")
		switch {
		case name == "json":
			f.json = true
		case isIn(boolean, name):
			f.bools[name] = true
		case isIn(valued, name):
			if !has {
				if i+1 >= len(args) {
					return f, usageErr("--%s precisa de um valor", name)
				}
				i++
				val = args[i]
			}
			f.vals[name] = append(f.vals[name], val)
		default:
			return f, usageErr("opção desconhecida --%s (lumi project --help)", name)
		}
	}
	return f, nil
}

// dateFlag turns a date word (hoje, +3d, 25/12) into YYYY-MM-DD.
func dateFlag(name, v string) (string, *cliErr) {
	if v == "" {
		return "", nil
	}
	d, ok := parseDateWord(v, datesNow())
	if !ok {
		return "", usageErr("--%s: data inválida %q (hoje, amanhã, +3d, 25/12, 2026-12-25)", name, v)
	}
	return d, nil
}

// projectTarget resolves `<livro>/<projeto>` to the book and the project
// folder inside it ("." for a project at the book root).
func projectTarget(ref, book string) (*opTarget, string, *cliErr) {
	t, cerr := resolveOpTarget(book, ref, false)
	if cerr != nil {
		return nil, "", cerr
	}
	p := strings.TrimSuffix(t.rel, ".md")
	if p == "" && book != "" && ref != "" {
		// --book names the book (a loose folder keeps no rel): the ref is
		// the project folder inside it
		rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(ref)))
		if filepath.IsAbs(ref) || rel == ".." || strings.HasPrefix(rel, "../") {
			return nil, "", usageErr("o caminho %q fica fora do livro", ref)
		}
		p = strings.TrimSuffix(rel, ".md")
	}
	if p == "project" {
		p = ""
	}
	p = strings.TrimSuffix(p, "/project")
	if p == "" {
		p = "."
	}
	return t, p, nil
}

// ---- dispatch -----------------------------------------------------------------------

func runProjectCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, projectsUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "status":
		return runProjectStatus(args[1:], stdout, stderr)
	case "list":
		return runProjectList(args[1:], stdout, stderr)
	}
	return runSugarCmd(append([]string{"project"}, args...), stdout, stderr)
}

func runProjectList(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	book := f.get("book")
	if book == "" && len(f.pos) == 1 {
		book = f.pos[0]
	}
	t, cerr := resolveOpTarget(book, "", false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	res, _, cerr := runOp("project.list", map[string]any{}, t)
	var out struct {
		Projects []map[string]any `json:"projects"`
	}
	_ = reJSON(res, &out)
	return emit(stdout, stderr, f.json, res, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if len(out.Projects) == 0 {
			fmt.Fprintf(w, "nenhum projeto em %s (lumi project create --path P --key KEY)\n", t.bookName())
			return
		}
		for _, p := range out.Projects {
			dir := strings.TrimSuffix(strings.TrimSuffix(fmt.Sprint(p["path"]), "project.md"), "/")
			fmt.Fprintf(w, "%-8s %-28s %-8s %s/%s\n", str(p["key"]), truncRunes(str(p["title"]), 28), str(p["status"]), t.bookName(), dir)
		}
	})
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func truncRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// ---- project status -------------------------------------------------------------------

type pmProgress struct {
	Path     string  `json:"path"`
	Title    string  `json:"title"`
	Status   string  `json:"status"`
	State    string  `json:"state"`
	Due      string  `json:"due"`
	Start    string  `json:"start"`
	Target   string  `json:"target"`
	Color    string  `json:"color"`
	Owner    string  `json:"owner"`
	Issues   int     `json:"issues"`
	Done     int     `json:"done"`
	Est      float64 `json:"est"`
	DoneEst  float64 `json:"done_est"`
	Percent  int     `json:"percent"`
	Tasks    int     `json:"tasks"`
	TasksOK  int     `json:"tasks_done"`
	Mstone   string  `json:"milestone"`
	Name     string  `json:"name"`
	End      string  `json:"end"`
	Goal     string  `json:"goal"`
	Current  bool    `json:"current"`
	TotalEst float64 `json:"total_est"`
}

type pmIssue struct {
	Path      string   `json:"path"`
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Done      bool     `json:"done"`
	Est       float64  `json:"est"`
	Assignee  string   `json:"assignee"`
	Due       string   `json:"due"`
	Priority  string   `json:"priority"`
	Labels    []string `json:"labels"`
	Epic      string   `json:"epic"`
	Milestone string   `json:"milestone"`
	Sprint    string   `json:"sprint"`
	Lane      string   `json:"lane"`
}

type pmStatus struct {
	Project      string       `json:"project"`
	Key          string       `json:"key"`
	Title        string       `json:"title"`
	Status       string       `json:"status"`
	BacklogCards int          `json:"backlog_cards"`
	Current      string       `json:"current"`
	Milestones   []pmProgress `json:"milestones"`
	Epics        []pmProgress `json:"epics"`
	Sprints      []pmProgress `json:"sprints"`
	Issues       struct {
		Total, Open, Closed int
	} `json:"issues"`
	Recent   []pmIssue `json:"recent_issues"`
	Velocity struct {
		Sprints []struct {
			Name    string  `json:"name"`
			DoneEst float64 `json:"done_est"`
		} `json:"sprints"`
		Average float64 `json:"average"`
	} `json:"velocity"`
	Health *struct {
		Sprint     string  `json:"sprint"`
		Days       int     `json:"days"`
		Elapsed    int     `json:"elapsed"`
		DaysLeft   int     `json:"days_left"`
		TotalEst   float64 `json:"total_est"`
		DoneEst    float64 `json:"done_est"`
		Expected   float64 `json:"expected_est"`
		ScopeAdded float64 `json:"scope_added"`
		State      string  `json:"state"`
	} `json:"health"`
	Overdue []any `json:"overdue"`
}

var healthPT = map[string]string{"on_track": "no prazo", "at_risk": "em risco", "behind": "atrasado"}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// bar is a 10-cell progress bar.
func bar(pct int) string {
	n := max(0, min(10, int(math.Round(float64(pct)/10))))
	return strings.Repeat("█", n) + strings.Repeat("░", 10-n)
}

func shortDate(d string) string {
	if len(d) == 10 {
		return d[8:10] + "/" + d[5:7]
	}
	return d
}

func base(p string) string {
	if p == "" {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(filepath.FromSlash(p)), ".md")
}

func runProjectStatus(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "velocity"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) != 1 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi project status <livro>/<projeto> [--velocity N]"), nil)
	}
	t, proj, cerr := projectTarget(f.pos[0], f.get("book"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"project": proj}
	if v := f.get("velocity"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return emit(stdout, stderr, f.json, nil, usageErr("--velocity é um número de sprints"), nil)
		}
		a["velocity"] = n
	}
	res, _, cerr := runOp("project.status", a, t)
	var st pmStatus
	_ = reJSON(res, &st)
	return emit(stdout, stderr, f.json, res, cerr, func(w io.Writer) { writeProjectStatus(w, &st) })
}

func writeProjectStatus(w io.Writer, st *pmStatus) {
	head := st.Title
	if st.Key != "" {
		head += " (" + st.Key + ")"
	}
	if st.Status != "" {
		head += " · " + st.Status
	}
	fmt.Fprintln(w, head)
	if h := st.Health; h != nil {
		fmt.Fprintf(w, "Sprint atual: %s · %d de %d dias, %d restantes · %s/%s pts (ideal %s) · %s\n",
			base(h.Sprint), h.Elapsed, h.Days, h.DaysLeft, num(h.DoneEst), num(h.TotalEst), num(h.Expected), healthPT[h.State])
		if h.ScopeAdded > 0 {
			fmt.Fprintf(w, "  escopo adicionado depois do início: %s pts\n", num(h.ScopeAdded))
		}
	} else {
		fmt.Fprintln(w, "Sem sprint ativo hoje")
	}
	if len(st.Milestones) > 0 {
		fmt.Fprintln(w, "\nMarcos")
		for _, m := range st.Milestones {
			state := ""
			if m.State != "aberto" {
				state = "  " + m.State
			}
			fmt.Fprintf(w, "  ◆ %-22s %5s  %s %3d%%  %d/%d issues%s\n", truncRunes(m.Title, 22), shortDate(m.Due), bar(m.Percent), m.Percent, m.Done, m.Issues, state)
		}
	}
	if len(st.Epics) > 0 {
		fmt.Fprintln(w, "\nÉpicos")
		for _, e := range st.Epics {
			to := ""
			if e.Mstone != "" {
				to = "  → " + base(e.Mstone)
			}
			fmt.Fprintf(w, "  ▬ %-22s %s %3d%%  %d/%d issues%s\n", truncRunes(e.Title, 22), bar(e.Percent), e.Percent, e.Done, e.Issues, to)
		}
	}
	fmt.Fprintf(w, "\nIssues: %d abertas, %d fechadas · backlog: %d cartões\n", st.Issues.Open, st.Issues.Closed, st.BacklogCards)
	if len(st.Velocity.Sprints) > 0 {
		var parts []string
		for _, s := range st.Velocity.Sprints {
			parts = append(parts, s.Name+" "+num(s.DoneEst))
		}
		fmt.Fprintf(w, "Velocidade: %s · média %s pts\n", strings.Join(parts, " · "), num(st.Velocity.Average))
	}
	if len(st.Overdue) > 0 {
		fmt.Fprintf(w, "Cartões atrasados: %d\n", len(st.Overdue))
	}
	if len(st.Recent) > 0 {
		fmt.Fprintln(w, "\nRecentes")
		for _, is := range st.Recent {
			fmt.Fprintln(w, "  "+issueLine(is))
		}
	}
}

func issueLine(is pmIssue) string {
	box := "[ ]"
	if is.Done {
		box = "[x]"
	}
	s := fmt.Sprintf("%s %-7s %s", box, is.Key, is.Title)
	var chips []string
	if is.Lane != "" {
		chips = append(chips, is.Lane)
	} else if is.Status != "" {
		chips = append(chips, is.Status)
	}
	if is.Assignee != "" {
		chips = append(chips, "@"+is.Assignee)
	}
	chips = append(chips, num(is.Est)+" pts")
	if is.Due != "" {
		chips = append(chips, "prazo "+shortDate(is.Due))
	}
	if is.Sprint != "" {
		chips = append(chips, base(is.Sprint))
	}
	return s + "  · " + strings.Join(chips, " · ")
}

// ---- roadmap --------------------------------------------------------------------------

type pmRoadmap struct {
	Title      string       `json:"title"`
	Key        string       `json:"key"`
	Today      string       `json:"today"`
	From       string       `json:"from"`
	To         string       `json:"to"`
	Sprints    []pmProgress `json:"sprints"`
	Milestones []pmProgress `json:"milestones"`
	Epics      []pmProgress `json:"epics"`
}

func runRoadmapCmd(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "width"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) != 1 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi roadmap <livro>/<projeto> [--width N]"), nil)
	}
	t, proj, cerr := projectTarget(f.pos[0], f.get("book"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	width := 56
	if v := f.get("width"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 20 && n <= 400 {
			width = n
		}
	}
	res, _, cerr := runOp("roadmap.read", map[string]any{"project": proj}, t)
	var rm pmRoadmap
	_ = reJSON(res, &rm)
	return emit(stdout, stderr, f.json, res, cerr, func(w io.Writer) { writeRoadmap(w, &rm, width) })
}

func parseDay(s string) (time.Time, bool) {
	d, err := time.Parse("2006-01-02", s)
	return d, err == nil
}

// writeRoadmap draws a text timeline: sprints as bands, milestones as
// diamonds, epics as bars from start to target, today as a line.
func writeRoadmap(w io.Writer, rm *pmRoadmap, width int) {
	title := rm.Title
	if rm.Key != "" {
		title += " (" + rm.Key + ")"
	}
	fmt.Fprintln(w, "Roadmap — "+title)
	from, ok1 := parseDay(rm.From)
	to, ok2 := parseDay(rm.To)
	if !ok1 || !ok2 {
		fmt.Fprintln(w, "sem datas: dê start/end aos sprints, due aos marcos, start/target aos épicos")
		return
	}
	if today, ok := parseDay(rm.Today); ok {
		if today.Before(from) {
			from = today
		}
		if today.After(to) {
			to = today
		}
	}
	days := int(to.Sub(from).Hours()/24) + 1
	col := func(d string) int {
		t, ok := parseDay(d)
		if !ok {
			return -1
		}
		c := int(float64(t.Sub(from).Hours()/24) * float64(width) / float64(days))
		return max(0, min(width-1, c))
	}
	const label = 22
	row := func(name string, cells []rune) {
		fmt.Fprintf(w, "%-*s │%s│\n", label, truncRunes(name, label), string(cells))
	}
	blank := func() []rune {
		r := []rune(strings.Repeat(" ", width))
		if c := col(rm.Today); c >= 0 {
			r[c] = '┊'
		}
		return r
	}
	// scale: month starts
	scale := []rune(strings.Repeat(" ", width))
	free := 0 // the first scale cell a label may use
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if d.Day() != 1 && d.Weekday() != time.Monday && !d.Equal(from) {
			continue
		}
		c := col(d.Format("2006-01-02"))
		lbl := []rune(d.Format("02/01"))
		if c < free || c+len(lbl) > width {
			continue
		}
		copy(scale[c:], lbl)
		free = c + len(lbl) + 1
	}
	fmt.Fprintf(w, "%-*s  %s\n", label, "", string(scale))
	fill := func(cells []rune, a, b string, ch rune) {
		ca, cb := col(a), col(b)
		if ca < 0 && cb < 0 {
			return
		}
		if ca < 0 {
			ca = cb
		}
		if cb < 0 {
			cb = ca
		}
		for c := ca; c <= cb; c++ {
			cells[c] = ch
		}
	}
	if len(rm.Sprints) > 0 {
		for _, s := range rm.Sprints {
			cells := blank()
			ch := '▒'
			if s.Current {
				ch = '█'
			} else if s.Status == "closed" {
				ch = '░'
			}
			fill(cells, s.Start, s.End, ch)
			row("⟳ "+s.Name, cells)
		}
	}
	for _, m := range rm.Milestones {
		cells := blank()
		if c := col(m.Due); c >= 0 {
			cells[c] = '◆'
		}
		row(fmt.Sprintf("◆ %s %d%%", m.Title, m.Percent), cells)
	}
	for _, e := range rm.Epics {
		cells := blank()
		fill(cells, e.Start, e.Target, '▬')
		row(fmt.Sprintf("▬ %s %d%%", e.Title, e.Percent), cells)
	}
	fmt.Fprintf(w, "%-*s  hoje %s ┊ · %s → %s\n", label, "", shortDate(rm.Today), rm.From, rm.To)
}

// ---- milestone / epic / issue -------------------------------------------------------------

func runMilestoneCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "create" {
		fmt.Fprint(stdout, projectsUsage)
		return 2
	}
	f, cerr := parseCmdFlags(args[1:], []string{"book", "due", "goal", "description"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 2 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi milestone create <livro>/<projeto> <nome> [--due D]"), nil)
	}
	t, proj, cerr := projectTarget(f.pos[0], f.get("book"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"project": proj, "name": strings.Join(f.pos[1:], " ")}
	due, cerr := dateFlag("due", f.get("due"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	setIf(a, "due", due)
	setIf(a, "goal", f.get("goal"))
	setIf(a, "description", f.get("description"))
	return createAndReport(stdout, stderr, f.json, "milestone.create", a, t, "marco criado")
}

func runEpicCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "create" {
		fmt.Fprint(stdout, projectsUsage)
		return 2
	}
	f, cerr := parseCmdFlags(args[1:], []string{"book", "milestone", "owner", "color", "start", "target", "description"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 2 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi epic create <livro>/<projeto> <nome> [--milestone M]"), nil)
	}
	t, proj, cerr := projectTarget(f.pos[0], f.get("book"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"project": proj, "name": strings.Join(f.pos[1:], " ")}
	for _, k := range []string{"start", "target"} {
		d, cerr := dateFlag(k, f.get(k))
		if cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		setIf(a, k, d)
	}
	for _, k := range []string{"milestone", "owner", "color", "description"} {
		setIf(a, k, f.get(k))
	}
	return createAndReport(stdout, stderr, f.json, "epic.create", a, t, "épico criado")
}

func setIf(a map[string]any, k, v string) {
	if v != "" {
		a[k] = v
	}
}

func createAndReport(stdout, stderr io.Writer, jsonOut bool, op string, a map[string]any, t *opTarget, verb string) int {
	res, resp, cerr := runOp(op, a, t)
	var out struct {
		Path  string         `json:"path"`
		Key   string         `json:"key"`
		Board string         `json:"board"`
		Card  map[string]any `json:"card"`
	}
	_ = reJSON(res, &out)
	data := map[string]any{"book": t.bookName(), "result": res}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	if t.root != "" && out.Path != "" {
		data["file"] = filepath.Join(t.root, filepath.FromSlash(out.Path))
	}
	return emit(stdout, stderr, jsonOut, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if out.Path == "" {
			return
		}
		what := verb
		if out.Key != "" {
			what += " " + out.Key
		}
		fmt.Fprintf(w, "%s: %s/%s\n", what, t.bookName(), out.Path)
		if out.Board != "" {
			fmt.Fprintf(w, "cartão em %s › %v\n", out.Board, out.Card["lane"])
		}
		if resp != nil && resp.ChangesetID != "" {
			fmt.Fprintf(w, "desfazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

func runIssueCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, projectsUsage)
		return 2
	}
	switch args[0] {
	case "create":
		return runIssueCreate(args[1:], stdout, stderr)
	case "set":
		return runIssueSet(args[1:], stdout, stderr)
	case "list", "ls":
		return runIssueList(args[1:], stdout, stderr)
	case "move", "mover":
		return runIssueMove(args[1:], stdout, stderr)
	}
	fmt.Fprint(stdout, projectsUsage)
	return 2
}

func runIssueCreate(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "est", "assignee", "due", "start", "target", "priority", "label", "epic",
		"milestone", "sprint", "board", "lane", "index", "status", "template", "body"}, []string{"no-card"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 2 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi issue create <livro>/<projeto> <título> [--est N] [--sprint S]"), nil)
	}
	t, proj, cerr := projectTarget(f.pos[0], f.get("book"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"project": proj, "title": strings.Join(f.pos[1:], " ")}
	if v := f.get("est"); v != "" {
		n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil || n < 0 {
			return emit(stdout, stderr, f.json, nil, usageErr("--est é um número (pontos)"), nil)
		}
		a["est"] = n
	}
	for _, k := range []string{"due", "start", "target"} {
		d, cerr := dateFlag(k, f.get(k))
		if cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		setIf(a, k, d)
	}
	for _, k := range []string{"assignee", "priority", "epic", "milestone", "sprint", "board", "lane", "status", "body"} {
		setIf(a, k, f.get(k))
	}
	if v := f.get("index"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return emit(stdout, stderr, f.json, nil, usageErr("--index é um número ≥ 0"), nil)
		}
		a["index"] = n
	}
	if ls := f.vals["label"]; len(ls) > 0 {
		var labels []any
		for _, l := range ls {
			for _, x := range strings.Split(l, ",") {
				if x = strings.TrimSpace(x); x != "" {
					labels = append(labels, x)
				}
			}
		}
		a["labels"] = labels
	}
	if tp := f.get("template"); tp != "" {
		a["template"] = withNoteExt(t.root, filepath.ToSlash(filepath.Clean(tp)))
	}
	if f.bools["no-card"] {
		a["card"] = false
	}
	return createAndReport(stdout, stderr, f.json, "issue.create", a, t, "issue criada")
}

var issueFieldsPT = map[string]string{
	"title": "title", "titulo": "title", "título": "title", "status": "status", "estado": "status",
	"assignee": "assignee", "responsavel": "assignee", "responsável": "assignee",
	"est": "est", "estimativa": "est", "pontos": "est", "due": "due", "prazo": "due",
	"start": "start", "inicio": "start", "início": "start", "target": "target", "alvo": "target",
	"priority": "priority", "prioridade": "priority", "labels": "labels", "rotulos": "labels", "rótulos": "labels",
	"tags": "tags", "epic": "epic", "epico": "epic", "épico": "epic", "milestone": "milestone", "marco": "milestone",
	"sprint": "sprint",
}

func runIssueSet(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 3 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi issue set <livro>/<issue> <campo> <valor|nenhum>"), nil)
	}
	field, ok := issueFieldsPT[strings.ToLower(norm.NFC.String(f.pos[1]))]
	if !ok {
		return emit(stdout, stderr, f.json, nil, usageErr("campo %q (título, status, responsável, estimativa, prazo, início, alvo, prioridade, rótulos, tags, épico, marco, sprint)", f.pos[1]), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), f.pos[0], true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	raw := strings.Join(f.pos[2:], " ")
	var value any = raw
	switch low := strings.ToLower(raw); {
	case low == "nenhum" || low == "none" || low == "null" || low == "-":
		value = nil
	case field == "est":
		n, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
		if err != nil {
			return emit(stdout, stderr, f.json, nil, usageErr("estimativa é um número"), nil)
		}
		value = n
	case field == "due" || field == "start" || field == "target":
		d, cerr := dateFlag(field, raw)
		if cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		value = d
	}
	a := map[string]any{"issue": t.rel, "field": field, "value": value}
	res, resp, cerr := runOp("issue.set", a, t)
	data := map[string]any{"book": t.bookName(), "result": res}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		fmt.Fprintf(w, "%s: %s = %v\n", base(t.rel), field, valueText(value))
		if m, ok := res.(map[string]any); ok && m["board"] != nil {
			fmt.Fprintf(w, "cartão em %v\n", m["board"])
		}
		if resp != nil && resp.ChangesetID != "" {
			fmt.Fprintf(w, "desfazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

func valueText(v any) string {
	if v == nil {
		return "(nenhum)"
	}
	return str(v)
}

func runIssueList(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "sprint", "assignee", "epic", "milestone", "label"}, []string{"open", "closed"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) != 1 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi issue list <livro>/<projeto> [--open | --closed] [--sprint S]"), nil)
	}
	t, proj, cerr := projectTarget(f.pos[0], f.get("book"))
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"project": proj}
	switch {
	case f.bools["open"] && f.bools["closed"]:
		return emit(stdout, stderr, f.json, nil, usageErr("--open ou --closed, não os dois"), nil)
	case f.bools["open"]:
		a["open"] = true
	case f.bools["closed"]:
		a["open"] = false
	}
	for _, k := range []string{"sprint", "assignee", "epic", "milestone", "label"} {
		setIf(a, k, f.get(k))
	}
	res, _, cerr := runOp("issue.list", a, t)
	var out struct {
		Issues []pmIssue `json:"issues"`
	}
	_ = reJSON(res, &out)
	return emit(stdout, stderr, f.json, res, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if len(out.Issues) == 0 {
			fmt.Fprintln(w, "nenhuma issue")
			return
		}
		fmt.Fprintf(w, "%-3s %-8s %-30s %-12s %-10s %5s %-10s %-10s %s\n", "", "KEY", "TÍTULO", "STATUS", "RESP.", "EST", "SPRINT", "ÉPICO", "PRAZO")
		for _, is := range out.Issues {
			box := "[ ]"
			if is.Done {
				box = "[x]"
			}
			status := is.Lane
			if status == "" {
				status = is.Status
			}
			fmt.Fprintf(w, "%-3s %-8s %-30s %-12s %-10s %5s %-10s %-10s %s\n", box, is.Key, truncRunes(is.Title, 30), truncRunes(status, 12),
				truncRunes(is.Assignee, 10), num(is.Est), truncRunes(base(is.Sprint), 10), truncRunes(base(is.Epic), 10), shortDate(is.Due))
		}
	})
}

// ---- task status -----------------------------------------------------------------------

// localTaskStatuses reads a local book's task_statuses from .lumi/book.yaml
// (nil = the defaults; SPEC-PROJECTS §2).
func localTaskStatuses(root string) []ops.TaskStatus {
	if root == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	if err != nil {
		return nil
	}
	var s struct {
		TaskStatuses []struct {
			Symbol string `yaml:"symbol"`
			Name   string `yaml:"name"`
			Type   string `yaml:"type"`
			Next   string `yaml:"next"`
			Icon   string `yaml:"icon"`
			Tone   string `yaml:"tone"`
		} `yaml:"task_statuses"`
	}
	if yaml.Unmarshal(b, &s) != nil || len(s.TaskStatuses) == 0 {
		return nil
	}
	out := make([]ops.TaskStatus, len(s.TaskStatuses))
	for i, x := range s.TaskStatuses {
		out[i] = ops.TaskStatus{Symbol: x.Symbol, Name: x.Name, Type: x.Type, Next: x.Next, Icon: x.Icon, Tone: x.Tone}
	}
	if ops.ValidateTaskStatuses(out) != "" {
		return nil // an invalid file reads as the defaults
	}
	return out
}

// bookTaskStatuses is the task status registry of a target's book
// (nil = the defaults): a bound book's book settings from the server
// (GET /api/vaults/:vault/settings, task_statuses), else the local
// book's .lumi/book.yaml. A failed fetch reads as the defaults: the
// server still applies its own registry to every op.
func bookTaskStatuses(t *opTarget) []ops.TaskStatus {
	if t == nil {
		return nil
	}
	if !t.remote() {
		return localTaskStatuses(t.root)
	}
	s, cerr := bookSession(t.book, "", nil)
	if cerr != nil {
		return nil
	}
	status, _, data, cerr := s.do(http.MethodGet, "/api/vaults/"+url.PathEscape(t.book.VaultID)+"/settings", nil)
	if cerr != nil || status != http.StatusOK {
		return nil
	}
	var v struct {
		TaskStatuses []ops.TaskStatus `json:"task_statuses"`
	}
	if json.Unmarshal(data, &v) != nil || len(v.TaskStatuses) == 0 || ops.ValidateTaskStatuses(v.TaskStatuses) != "" {
		return nil
	}
	return v.TaskStatuses
}

var statusTypeWords = map[string]string{
	"todo": ops.StatusTodo, "a fazer": ops.StatusTodo, "aberta": ops.StatusTodo, "aberto": ops.StatusTodo,
	"doing": ops.StatusInProgress, "in-progress": ops.StatusInProgress, "andamento": ops.StatusInProgress, "fazendo": ops.StatusInProgress,
	"done": ops.StatusDone, "feito": ops.StatusDone, "feita": ops.StatusDone, "concluído": ops.StatusDone, "concluida": ops.StatusDone,
	"cancelled": ops.StatusCancelled, "cancelado": ops.StatusCancelled, "cancelada": ops.StatusCancelled,
}

// statusSymbol reads a status word: one character, a registry name
// ("Em andamento"), a type word (feito, cancelado), or próximo (cycle).
func statusSymbol(word string, set *ops.StatusSet) (sym string, cycle bool, ok bool) {
	w := strings.TrimSpace(norm.NFC.String(word))
	low := strings.ToLower(w)
	switch low {
	case "próximo", "proximo", "next", "ciclo":
		return "", true, true
	case "espaço", "espaco", "space", "vazio":
		return " ", false, true
	}
	if utf8.RuneCountInString(w) == 1 {
		return w, false, true
	}
	if w == "" {
		return " ", false, true
	}
	for _, st := range set.List() {
		if strings.EqualFold(st.Name, w) {
			return st.Symbol, false, true
		}
	}
	if typ, ok := statusTypeWords[low]; ok {
		for _, st := range set.List() {
			if st.Type == typ {
				return st.Symbol, false, true
			}
		}
	}
	return "", false, false
}

func runTaskStatusCmd(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "match", "line", "modifier"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 2 && f.get("modifier") == "" {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi task status <livro>/<nota> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]"), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), f.pos[0], true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	set := ops.NewStatusSet(bookTaskStatuses(t))
	line := 0
	if v := f.get("line"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return emit(stdout, stderr, f.json, nil, usageErr("--line é um número de linha (1, 2, …)"), nil)
		}
		line = n
	}
	target, cerr := dateTarget(t, line, f.get("match"), "", false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{}
	if len(f.pos) >= 2 {
		sym, cycle, ok := statusSymbol(strings.Join(f.pos[1:], " "), set)
		if !ok {
			var names []string
			for _, st := range set.List() {
				names = append(names, "["+st.Symbol+"] "+st.Name)
			}
			return emit(stdout, stderr, f.json, nil, usageErr("status %q: um símbolo, um nome (%s) ou próximo", strings.Join(f.pos[1:], " "), strings.Join(names, ", ")), nil)
		}
		if cycle {
			a["cycle"] = true
		} else {
			a["symbol"] = sym
		}
	}
	if m := f.get("modifier"); m != "" {
		switch strings.ToLower(m) {
		case "nenhum", "none", "-", "":
			a["modifier"] = ""
		case "!", "?", "*":
			a["modifier"] = m
		case "importante":
			a["modifier"] = "!"
		case "duvida", "dúvida":
			a["modifier"] = "?"
		case "destaque":
			a["modifier"] = "*"
		default:
			return emit(stdout, stderr, f.json, nil, usageErr("--modifier é !, ?, * ou nenhum"), nil)
		}
	}
	op := "task.setStatus"
	if _, isCard := target["lane"]; isCard {
		op, a["card"] = "card.setStatus", target
	} else {
		a["task"] = target
	}
	res, resp, cerr := runOp(op, a, t)
	data := map[string]any{"book": t.bookName(), "note": t.rel, "result": res}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		var r struct {
			Checked bool `json:"checked"`
			Status  *struct {
				Symbol, Type, Modifier string
			} `json:"status"`
		}
		_ = reJSON(res, &r)
		mark := " "
		if r.Checked {
			mark = "x"
		}
		name := ""
		if r.Status != nil {
			mark = r.Status.Symbol + r.Status.Modifier
			name = " " + set.Of(r.Status.Symbol).Name
		} else if r.Checked {
			name = " " + set.Of("x").Name
		} else {
			name = " " + set.Of(" ").Name
		}
		fmt.Fprintf(w, "[%s]%s em %s/%s\n", mark, name, t.bookName(), t.rel)
		if resp != nil && resp.ChangesetID != "" {
			fmt.Fprintf(w, "desfazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

const taskToggleUsage = "uso: lumi task toggle <livro>/<nota> (--match TEXTO | --line N) [--checked true|false] [--book B] [--json]"

// isTaskToggle reports whether argv is `task toggle …` naming the task by
// --match or --line (the generic `--task <addr>` form stays the op sugar).
func isTaskToggle(argv []string) bool {
	if len(argv) < 2 || argv[0] != "task" || argv[1] != "toggle" || hasFlag(argv, "--args") || hasFlag(argv, "--task") {
		return false
	}
	for _, a := range argv[2:] {
		if a == "--match" || a == "--line" || strings.HasPrefix(a, "--match=") || strings.HasPrefix(a, "--line=") {
			return true
		}
	}
	return false
}

// runTaskToggleCmd is `lumi task toggle` with --match / --line, like task
// status, date set and task promote: task.toggle on markdown notes,
// card.toggle on boards.
func runTaskToggleCmd(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "match", "line", "checked"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) != 1 || (f.get("match") == "" && f.get("line") == "") {
		return emit(stdout, stderr, f.json, nil, usageErr(taskToggleUsage), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), f.pos[0], true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	line := 0
	if v := f.get("line"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return emit(stdout, stderr, f.json, nil, usageErr("--line é um número de linha (1, 2, …)"), nil)
		}
		line = n
	}
	target, cerr := dateTarget(t, line, f.get("match"), "", false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{}
	switch strings.ToLower(f.get("checked")) {
	case "":
	case "true", "sim", "1":
		a["checked"] = true
	case "false", "nao", "não", "0":
		a["checked"] = false
	default:
		return emit(stdout, stderr, f.json, nil, usageErr("--checked é true ou false"), nil)
	}
	op := "task.toggle"
	if _, isCard := target["lane"]; isCard {
		op, a["card"] = "card.toggle", target
	} else {
		a["task"] = target
	}
	res, resp, cerr := runOp(op, a, t)
	data := map[string]any{"book": t.bookName(), "note": t.rel, "result": res}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		var r struct {
			Checked bool            `json:"checked"`
			Status  *ops.StatusView `json:"status"`
			Next    any             `json:"next"`
		}
		_ = reJSON(res, &r)
		fmt.Fprintf(w, "%s em %s/%s\n", statusBox(r.Checked, r.Status), t.bookName(), t.rel)
		if r.Next != nil {
			fmt.Fprintln(w, "próxima ocorrência criada acima")
		}
		if resp != nil && resp.ChangesetID != "" {
			fmt.Fprintf(w, "desfazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

func runTaskStatusesCmd(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	var tgt *opTarget
	if t, cerr := resolveOpTarget(f.get("book"), "", false); cerr == nil {
		tgt = t
	} else if f.get("book") != "" {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	set := ops.NewStatusSet(bookTaskStatuses(tgt))
	list := set.List()
	data := map[string]any{"task_statuses": list, "modifiers": ops.TaskModifiers}
	return emit(stdout, stderr, f.json, data, nil, func(w io.Writer) {
		if cerr != nil {
			return
		}
		for _, st := range list {
			next := st.Next
			if next == " " {
				next = "espaço"
			}
			fmt.Fprintf(w, "[%s] %-14s %-12s → %s\n", st.Symbol, st.Name, st.Type, next)
		}
		var mods []string
		for _, m := range ops.TaskModifiers {
			mods = append(mods, m.Symbol+" "+strings.ToLower(m.Name))
		}
		sort.Strings(mods)
		fmt.Fprintf(w, "modificadores ([x!], [/?]…): %s\n", strings.Join(mods, ", "))
	})
}
