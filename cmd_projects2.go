package main

// Projects v2 on the command line (docs/SPEC-PROJECTS-V2.md §8). The v1
// verbs keep running on model 1 books; on a model 2 book the same words
// mean the v2 ops:
//
//	lumi issue create <livro>[/<projeto>] <linha de captura> [--project P …] [--type T] [--parent K]
//	        [--status S] [--priority p1] [--est N] [--assignee A] [--start D] [--due D] [--cycle C]
//	        [--release R] [--label L …] [--before K | --after K] [--body T] [--template T]
//	lumi issue set <livro>/<chave> <campo> <valor|+v|-v|nenhum>
//	lumi issue move <livro>/<chave> [<status>] [--before K | --after K]
//	lumi issue list|tree <livro>[/<projeto>] [<filtro>] [--tree] [--project P] [--limit N] [--json]
//	lumi issue rerank|relink <livro>   ·   lumi issue remap <livro> status|type <de> <para>
//	lumi project list|status|create <livro>[/<projeto>] [--all]
//	lumi roadmap <livro>[/<projeto>] [--json]
//	lumi cycle create|plan|close|set · lumi release create|set
//	lumi project migrate <livro> [--project P] [--map "A=b"] [--no-promote-cards] [--finish] [--dry-run] [--revert]
//
// Local books plan in-process with the go/ops reference planners (the
// text is the whole file, under the book's flock); bound books send the
// same op to the server's /ops executor, which answers unsupported_model
// (409) for ops the book's model cannot take.

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/bookyaml"
	"github.com/vinizap/lumi/tui-client/i18n"
	"golang.org/x/text/unicode/norm"
)

// unionIssueFlags is every valued flag of the v1 and v2 issue verbs, so the
// pre-scan that finds the book can parse either dialect.
var unionIssueFlags = []string{"book", "est", "assignee", "due", "start", "target", "priority", "label", "epic",
	"milestone", "sprint", "board", "lane", "index", "status", "template", "body", "card", "project", "type",
	"parent", "before", "after", "cycle", "release", "limit", "velocity", "width", "owner", "color", "title", "map",
	"prefix", "end", "goal", "capacity", "carry", "folder", "default"}

// v2Book finds the first positional of a verb's arguments, resolves its
// book and reports whether it is on projects.model 2. A scan or target
// failure answers false: the v1 handler then reports the error itself.
func v2Book(args []string) (*opTarget, bool) {
	f, cerr := parseCmdFlags(args, unionIssueFlags, []string{"open", "closed", "no-card", "tree", "all", "dry-run", "finish", "revert", "no-promote-cards", "remove", "relocate", "keep-structure", "yes", "clear", "orphan"})
	if cerr != nil || (len(f.pos) == 0 && f.get("book") == "") {
		return nil, false
	}
	ref := ""
	if len(f.pos) > 0 {
		ref = f.pos[0]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil || t == nil {
		return nil, false
	}
	return t, bookProjectsModel(t) == 2
}

// ---- field words ------------------------------------------------------------------

// issueFields2 maps the pt-BR and English field words to issue.set fields.
var issueFields2 = map[string]string{
	"title": "title", "titulo": "title", "título": "title", "type": "type", "tipo": "type",
	"status": "status", "estado": "status", "priority": "priority", "prioridade": "priority",
	"est": "est", "estimativa": "est", "pontos": "est", "assignee": "assignee", "responsavel": "assignee", "responsável": "assignee",
	"start": "start", "inicio": "start", "início": "start", "due": "due", "prazo": "due",
	"labels": "labels", "rotulos": "labels", "rótulos": "labels", "cycle": "cycle", "ciclo": "cycle",
	"release": "release", "parent": "parent", "pai": "parent", "projects": "projects", "projetos": "projects",
	"project": "projects", "projeto": "projects", "key": "key", "chave": "key",
}

func isNone(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "nenhum", "none", "null", "-":
		return true
	}
	return false
}

func splitList(s string) []any {
	var out []any
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// fieldValue2 turns the words after the field into an issue.set value.
func fieldValue2(field, raw string) (any, *cliErr) {
	if isNone(raw) {
		return nil, nil
	}
	switch field {
	case "est":
		n, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
		if err != nil {
			return nil, usageErrK(i18n.CliIssueEstimateNumber)
		}
		return n, nil
	case "due", "start":
		d, cerr := dateFlag(field, raw)
		if cerr != nil {
			return nil, cerr
		}
		return d, nil
	case "projects", "labels":
		if strings.HasPrefix(raw, "+") {
			return map[string]any{"add": splitList(raw[1:])}, nil
		}
		if strings.HasPrefix(raw, "-") {
			return map[string]any{"remove": splitList(raw[1:])}, nil
		}
		return splitList(raw), nil
	}
	return raw, nil
}

// ---- reporting helpers ----------------------------------------------------------

func changesetData(t *opTarget, res any, resp *opResponse) map[string]any {
	data := map[string]any{"book": t.bookName(), "result": res}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	return data
}

func undoHint(w io.Writer, resp *opResponse) {
	if resp != nil && resp.ChangesetID != "" {
		fmt.Fprintf(w, i18n.T(i18n.CliUndoHint), resp.ChangesetID)
	}
}

// linkName is the display name of a wikilink target or note path:
// "Projetos/Web.md" → "Web".
func linkName(p string) string {
	p = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(p), "]]"), ".md")
	p = strings.TrimPrefix(p, "[[")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return p
}

func padRunes(s string, n int) string {
	if k := utf8.RuneCountInString(s); k < n {
		return s + strings.Repeat(" ", n-k)
	}
	return s
}

// ---- issue create / set / move ----------------------------------------------------

func runIssueCreate2(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "project", "type", "parent", "status", "priority", "est", "assignee", "start", "due",
		"cycle", "release", "label", "before", "after", "body", "template"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 2 && !(f.get("book") != "" && len(f.pos) >= 1) {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2IssueCreateUsage), nil)
	}
	ref, words := "", f.pos
	if f.get("book") == "" {
		ref, words = f.pos[0], f.pos[1:]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	var types []ops.IssueType
	var labelReg []ops.IssueLabel
	if !t.remote() {
		st := localProjectsSettings(t.root)
		types, labelReg = st.Types, st.Labels
	}
	cap := ops.ParseCaptureLabels(strings.Join(words, " "), types, labelReg)
	a := map[string]any{"title": cap.Title}
	var warns []string
	warns = append(warns, cap.Warnings...)
	projects := []any{}
	if p := t.ref(); p != "" {
		projects = append(projects, p)
	}
	for _, p := range f.vals["project"] {
		projects = append(projects, splitList(p)...)
	}
	for _, p := range cap.Projects {
		projects = append(projects, p)
	}
	if len(projects) > 0 {
		a["projects"] = projects
	}
	setIf(a, "type", firstNonEmpty(f.get("type"), cap.Type))
	setIf(a, "parent", firstNonEmpty(f.get("parent"), cap.Parent))
	setIf(a, "assignee", firstNonEmpty(f.get("assignee"), cap.Assignee))
	setIf(a, "priority", firstNonEmpty(f.get("priority"), cap.Priority))
	for _, k := range []string{"status", "cycle", "release", "before", "after", "body"} {
		setIf(a, k, f.get(k))
	}
	switch {
	case f.get("est") != "":
		n, err := strconv.ParseFloat(strings.ReplaceAll(f.get("est"), ",", "."), 64)
		if err != nil || n < 0 {
			return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliIssueEstNumber), nil)
		}
		a["est"] = n
	case cap.Est != nil:
		a["est"] = *cap.Est
	}
	for _, k := range []string{"start", "due"} {
		d, cerr := dateFlag(k, f.get(k))
		if cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		setIf(a, k, d)
	}
	labels := []any{}
	for _, l := range cap.Labels {
		labels = append(labels, l)
	}
	for _, l := range f.vals["label"] {
		labels = append(labels, splitList(l)...)
	}
	if len(labels) > 0 {
		a["labels"] = labels
	}
	if tp := f.get("template"); tp != "" {
		a["template"] = withNoteExt(t.root, filepath.ToSlash(filepath.Clean(tp)))
	}
	if cap.Title == "" {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2IssueCreateUsage), nil)
	}
	res, resp, cerr := runOp("issue.create", a, t)
	var out struct {
		Path string `json:"path"`
		Key  string `json:"key"`
	}
	_ = reJSON(res, &out)
	data := changesetData(t, res, resp)
	data["capture_warnings"] = warns
	if t.root != "" && out.Path != "" {
		data["file"] = filepath.Join(t.root, filepath.FromSlash(out.Path))
	}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if !f.json {
			for _, x := range warns {
				fmt.Fprintf(stderr, i18n.T(i18n.CliP2CaptureWarn), x)
			}
		}
		if cerr != nil {
			return
		}
		fmt.Fprintf(w, "%s %s: %s/%s\n", i18n.T(i18n.CliP2IssueCreated), out.Key, t.bookName(), out.Path)
		undoHint(w, resp)
	})
}

func runIssueSet2(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 3 {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2IssueSetUsage), nil)
	}
	field, ok := issueFields2[strings.ToLower(norm.NFC.String(f.pos[1]))]
	if !ok {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2BadField, f.pos[1]), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), f.pos[0], false)
	if cerr != nil || t.ref() == "" {
		if cerr == nil {
			cerr = usageErrK(i18n.CliP2IssueSetUsage)
		}
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	raw := strings.Join(f.pos[2:], " ")
	value, cerr := fieldValue2(field, raw)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	res, resp, cerr := runOp("issue.set", map[string]any{"issue": t.ref(), "field": field, "value": value}, t)
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		fmt.Fprintf(w, i18n.T(i18n.CliP2Set), t.ref(), field, firstNonEmpty(raw, "—"))
		undoHint(w, resp)
	})
}

func valueTextAny(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return num(x)
	}
	return compactJSON(v)
}

func runIssueMove2(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "before", "after", "status"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 1 {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2IssueMoveUsage), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), f.pos[0], false)
	if cerr != nil || t.ref() == "" {
		if cerr == nil {
			cerr = usageErrK(i18n.CliP2IssueMoveUsage)
		}
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"issue": t.ref()}
	status := f.get("status")
	if len(f.pos) > 1 {
		status = strings.Join(f.pos[1:], " ")
	}
	setIf(a, "status", status)
	setIf(a, "before", f.get("before"))
	setIf(a, "after", f.get("after"))
	if a["status"] == nil && a["before"] == nil && a["after"] == nil {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2IssueMoveUsage), nil)
	}
	res, resp, cerr := runOp("issue.move", a, t)
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		var out struct {
			Status string `json:"status"`
			Rank   string `json:"rank"`
		}
		_ = reJSON(res, &out)
		fmt.Fprintf(w, i18n.T(i18n.CliP2Moved), t.ref(), firstNonEmpty(out.Status, status, "rank "+out.Rank))
		undoHint(w, resp)
	})
}

// ---- issue list / tree ------------------------------------------------------------

type issueRow2 struct {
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
	Stale      bool     `json:"stale"`
	BrokenPar  bool     `json:"broken_parent"`
	DupKey     bool     `json:"duplicate_key"`
	Incomplete bool     `json:"incomplete"`
	Rollup     *struct {
		Leaves  int     `json:"leaves"`
		Done    int     `json:"done"`
		Est     float64 `json:"est"`
		DoneEst float64 `json:"done_est"`
		Percent float64 `json:"percent"`
	} `json:"rollup"`
}

func (r issueRow2) flags() string {
	var fl []string
	for k, on := range map[string]bool{"broken": r.Broken, "stale": r.Stale, "broken_parent": r.BrokenPar, "duplicate_key": r.DupKey, "incomplete": r.Incomplete} {
		if on {
			fl = append(fl, k)
		}
	}
	sort.Strings(fl)
	if len(fl) == 0 {
		return ""
	}
	return " [" + strings.Join(fl, ",") + "]"
}

// writeIssueRows is the text list: one line per issue; the tree indents by
// depth and puts filter-excluded ancestors (ghosts) in parentheses.
func writeIssueRows(w io.Writer, rows []issueRow2, tree bool) {
	for _, r := range rows {
		title := truncRunes(r.Title, 48)
		key := r.Key
		if key == "" {
			key = "—"
		}
		if tree {
			title = strings.Repeat("  ", r.Depth) + title
		}
		if r.Ghost {
			title = "(" + title + ")"
		}
		var tail []string
		if len(r.Projects) > 0 {
			ps := make([]string, len(r.Projects))
			for i, p := range r.Projects {
				ps[i] = "+" + linkName(p)
			}
			tail = append(tail, strings.Join(ps, " "))
		}
		if r.Assignee != "" {
			tail = append(tail, "@"+r.Assignee)
		}
		if r.Est != nil {
			tail = append(tail, "~"+num(*r.Est))
		}
		if r.Due != "" {
			tail = append(tail, fmt.Sprintf(i18n.T(i18n.CliProjDue), shortDate(r.Due)))
		}
		if r.Rollup != nil {
			tail = append(tail, fmt.Sprintf("%d/%d %d%%", r.Rollup.Done, r.Rollup.Leaves, int(r.Rollup.Percent)))
		}
		fmt.Fprintf(w, "%s %s %s %-3s %s  %s%s\n", padRunes(key, 10), padRunes(r.Type, 8), padRunes(r.Status, 10), r.Priority,
			padRunes(title, 50), strings.Join(tail, "  "), r.flags())
	}
}

func runIssueList2(args []string, stdout, stderr io.Writer, forceTree bool) int {
	f, cerr := parseCmdFlags(args, []string{"book", "project", "limit"}, []string{"tree"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref, words := "", f.pos
	if f.get("book") == "" && len(f.pos) > 0 {
		ref, words = f.pos[0], f.pos[1:]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	tree := forceTree || f.bools["tree"]
	max := 0
	if v := f.get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliErrIndexNumber), nil)
		}
		max = n
	}
	proj := firstNonEmpty(f.get("project"), t.ref())
	var rows []issueRow2
	all := []any{}
	total, cursor := 0, ""
	var resp *opResponse
	for {
		a := map[string]any{"limit": 1000}
		setIf(a, "project", proj)
		setIf(a, "query", strings.Join(words, " "))
		if tree {
			a["tree"] = true
		}
		setIf(a, "cursor", cursor)
		var res any
		res, resp, cerr = runOp("issue.list", a, t)
		if cerr != nil {
			break
		}
		var page struct {
			Rows  []issueRow2 `json:"rows"`
			Total int         `json:"total"`
			Next  string      `json:"next"`
		}
		_ = reJSON(res, &page)
		var raw struct {
			Rows []any `json:"rows"`
		}
		_ = reJSON(res, &raw)
		all = append(all, raw.Rows...)
		rows, total = append(rows, page.Rows...), page.Total
		if page.Next == "" || (max > 0 && len(rows) >= max) {
			break
		}
		cursor = page.Next
	}
	if max > 0 && len(rows) > max {
		rows, all = rows[:max], all[:max]
	}
	data := map[string]any{"book": t.bookName(), "rows": all, "total": total}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if len(rows) == 0 {
			fmt.Fprintf(w, i18n.T(i18n.CliP2NoIssues), t.bookName())
			return
		}
		writeIssueRows(w, rows, tree)
		fmt.Fprintf(w, i18n.T(i18n.CliP2ListTotal), len(rows), total)
		if tree {
			for _, r := range rows {
				if r.Ghost {
					fmt.Fprint(w, i18n.T(i18n.CliP2ListGhost))
					break
				}
			}
		}
		_ = resp
	})
}

// ---- rerank / relink / remap ---------------------------------------------------------

// runMaintenance follows `next` until the op is done (SPEC-PROJECTS-V2
// §7): every request is one changeset.
func runMaintenance2(op string, base map[string]any, t *opTarget, jsonOut bool, stdout, stderr io.Writer) int {
	rewritten, calls := 0, 0
	var ids []string
	after := ""
	var cerr *cliErr
	for {
		a := map[string]any{}
		for k, v := range base {
			a[k] = v
		}
		setIf(a, "after", after)
		res, resp, e := runOp(op, a, t)
		if e != nil {
			cerr = e
			break
		}
		calls++
		var r struct {
			Rewritten int    `json:"rewritten"`
			Next      string `json:"next"`
		}
		_ = reJSON(res, &r)
		rewritten += r.Rewritten
		if resp != nil && resp.ChangesetID != "" {
			ids = append(ids, resp.ChangesetID)
		}
		if r.Next == "" || r.Next == after {
			break
		}
		after = r.Next
	}
	data := map[string]any{"book": t.bookName(), "op": op, "rewritten": rewritten, "requests": calls, "changesets": ids}
	return emit(stdout, stderr, jsonOut, data, cerr, func(w io.Writer) {
		if cerr == nil {
			fmt.Fprintf(w, i18n.T(i18n.CliP2Maintenance), op, rewritten, calls)
			for _, id := range ids {
				fmt.Fprintf(w, i18n.T(i18n.CliUndoHint), id)
			}
		}
	})
}

func runIssueMaint2(verb string, args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref, rest := "", f.pos
	if f.get("book") == "" && len(f.pos) > 0 {
		ref, rest = f.pos[0], f.pos[1:]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	base := map[string]any{}
	if verb == "remap" {
		if len(rest) != 3 || (rest[0] != "status" && rest[0] != "type") {
			return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2RemapUsage), nil)
		}
		base["field"], base["from"], base["to"] = rest[0], rest[1], rest[2]
	}
	return runMaintenance2("issue."+verb, base, t, f.json, stdout, stderr)
}

// runIssueCmd2 dispatches the issue verbs of a model 2 book.
func runIssueCmd2(args []string, stdout, stderr io.Writer) (int, bool) {
	switch args[0] {
	case "create":
		return runIssueCreate2(args[1:], stdout, stderr), true
	case "set":
		return runIssueSet2(args[1:], stdout, stderr), true
	case "move", "mover":
		return runIssueMove2(args[1:], stdout, stderr), true
	case "list", "ls":
		return runIssueList2(args[1:], stdout, stderr, false), true
	case "tree":
		return runIssueList2(args[1:], stdout, stderr, true), true
	case "rerank", "relink", "remap":
		return runIssueMaint2(args[0], args[1:], stdout, stderr), true
	case "adopt", "adotar":
		return runIssueAdopt(args[1:], stdout, stderr), true
	case "release", "liberar":
		return runIssueRelease(args[1:], stdout, stderr), true
	case "relocate", "realocar":
		return runIssueRelocate(args[1:], stdout, stderr), true
	case "tag":
		return runIssueTag(args[1:], stdout, stderr), true
	}
	return 0, false
}

// ---- projects ---------------------------------------------------------------------

func runProjectList2(t *opTarget, jsonOut bool, stdout, stderr io.Writer) int {
	res, _, cerr := runOp("project.list", map[string]any{}, t)
	var out struct {
		Projects []struct {
			Path     string `json:"path"`
			Title    string `json:"title"`
			Status   string `json:"status"`
			Owner    string `json:"owner"`
			Overview bool   `json:"overview"`
			Issues   struct {
				Total int `json:"total"`
				Open  int `json:"open"`
			} `json:"issues"`
		} `json:"projects"`
	}
	_ = reJSON(res, &out)
	return emit(stdout, stderr, jsonOut, map[string]any{"book": t.bookName(), "result": res}, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if len(out.Projects) == 0 {
			fmt.Fprintf(w, i18n.T(i18n.CliP2NoProjects), t.bookName(), t.bookName())
			return
		}
		for _, p := range out.Projects {
			title := p.Title
			if p.Overview {
				title = i18n.T(i18n.CliP2Overview)
			}
			fmt.Fprintf(w, "%s %s %s %s\n", padRunes(truncRunes(title, 28), 28), padRunes(p.Status, 9),
				padRunes(fmt.Sprintf("%d/%d", p.Issues.Open, p.Issues.Total), 9), p.Path)
		}
	})
}

func runProjectCreate2(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "owner", "color", "start", "target", "title"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref, words := "", f.pos
	if f.get("book") == "" && len(f.pos) > 0 {
		ref, words = f.pos[0], f.pos[1:]
	}
	title := firstNonEmpty(f.get("title"), strings.Join(words, " "))
	if title == "" {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2ProjectCreateUse), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"title": title}
	setIf(a, "owner", f.get("owner"))
	setIf(a, "color", f.get("color"))
	for _, k := range []string{"start", "target"} {
		d, cerr := dateFlag(k, f.get(k))
		if cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		setIf(a, k, d)
	}
	return createAndReport(stdout, stderr, f.json, "project.create", a, t, i18n.T(i18n.CliP2ProjectCreated))
}

type status2 struct {
	Project string `json:"project"`
	Title   string `json:"title"`
	Issues  struct {
		Total, Open, Backlog, Active, Done float64
	} `json:"issues"`
	ByType map[string]int `json:"by_type"`
	Cycle  *struct {
		Title   string  `json:"title"`
		Start   string  `json:"start"`
		End     string  `json:"end"`
		Issues  float64 `json:"issues"`
		Done    float64 `json:"done"`
		Est     float64 `json:"est"`
		DoneEst float64 `json:"done_est"`
		Percent float64 `json:"percent"`
	} `json:"cycle"`
	Release *struct {
		Title   string  `json:"title"`
		Due     string  `json:"due"`
		Issues  float64 `json:"issues"`
		Done    float64 `json:"done"`
		Percent float64 `json:"percent"`
	} `json:"release"`
	Health   string `json:"health"`
	Velocity struct {
		Cycles  []any   `json:"cycles"`
		Average float64 `json:"average"`
	} `json:"velocity"`
	Rerank   bool      `json:"rerank_suggested"`
	All      bool      `json:"all"`
	Projects []status2 `json:"projects"`
}

func writeStatus2(w io.Writer, st *status2, name, book string, indent bool) {
	head := firstNonEmpty(st.Title, name)
	if st.All && st.Title == "" {
		head = i18n.T(i18n.CliP2Overview)
	}
	fmt.Fprintf(w, "%s\n", head)
	fmt.Fprintf(w, i18n.T(i18n.CliP2StatusIssues), num(st.Issues.Total), num(st.Issues.Open), num(st.Issues.Backlog), num(st.Issues.Active), num(st.Issues.Done))
	if len(st.ByType) > 0 {
		var parts []string
		for _, k := range sortedKeys(st.ByType) {
			parts = append(parts, fmt.Sprintf("%s %d", k, st.ByType[k]))
		}
		fmt.Fprintf(w, i18n.T(i18n.CliP2StatusTypes), strings.Join(parts, ", "))
	}
	if c := st.Cycle; c != nil {
		fmt.Fprintf(w, i18n.T(i18n.CliP2StatusCycle), c.Title, shortDate(c.Start), shortDate(c.End), num(c.Done), num(c.Issues), num(c.DoneEst), num(c.Est), num(c.Percent), healthLabel(st.Health))
	}
	if r := st.Release; r != nil {
		fmt.Fprintf(w, i18n.T(i18n.CliP2StatusRelease), r.Title, shortDate(r.Due), num(r.Done), num(r.Issues), num(r.Percent))
	}
	if n := len(st.Velocity.Cycles); n > 0 {
		fmt.Fprintf(w, i18n.T(i18n.CliP2StatusVelocity), num(st.Velocity.Average), n)
	}
	if st.Rerank {
		fmt.Fprintf(w, i18n.T(i18n.CliP2StatusRerank), book)
	}
}

func runProjectStatus2(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "velocity", "project"}, []string{"all"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref := ""
	if len(f.pos) > 0 {
		ref = f.pos[0] // with --book it names the project
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	proj := firstNonEmpty(f.get("project"), t.ref())
	if f.bools["all"] || proj == "" {
		proj = "all"
	}
	a := map[string]any{"project": proj}
	if v := f.get("velocity"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 26 {
			return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliErrIndexNumber), nil)
		}
		a["velocity"] = n
	}
	res, _, cerr := runOp("project.status", a, t)
	var st status2
	_ = reJSON(res, &st)
	return emit(stdout, stderr, f.json, map[string]any{"book": t.bookName(), "result": res}, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		writeStatus2(w, &st, proj, t.bookName(), false)
		for _, p := range st.Projects {
			fmt.Fprintln(w)
			writeStatus2(w, &p, p.Project, t.bookName(), true)
		}
	})
}

// ---- roadmap ----------------------------------------------------------------------

type roadmap2 struct {
	Today string `json:"today"`
	Span  *struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"span"`
	Releases []struct {
		Title   string  `json:"title"`
		Due     string  `json:"due"`
		Status  string  `json:"status"`
		Issues  int     `json:"issues"`
		Done    int     `json:"done"`
		Percent float64 `json:"percent"`
	} `json:"releases"`
	Cycles []struct {
		Title  string `json:"title"`
		Start  string `json:"start"`
		End    string `json:"end"`
		Status string `json:"status"`
	} `json:"cycles"`
	Issues []struct {
		Key      string `json:"key"`
		Title    string `json:"title"`
		Category string `json:"category"`
		Start    string `json:"start"`
		Due      string `json:"due"`
	} `json:"issues"`
}

// timeline is one bar of width cells over [lo, hi]; "" dates leave a point.
func timeline(lo, hi time.Time, width int, start, end, today string, fill, point rune) string {
	cells := []rune(strings.Repeat("·", width))
	span := hi.Sub(lo).Hours()
	pos := func(s string) int {
		d, ok := parseDay(s)
		if !ok || span <= 0 {
			return -1
		}
		p := int(d.Sub(lo).Hours() / span * float64(width-1))
		return max(0, min(width-1, p))
	}
	a, b := pos(start), pos(end)
	switch {
	case a >= 0 && b >= 0:
		for i := a; i <= b; i++ {
			cells[i] = fill
		}
	case b >= 0:
		cells[b] = point
	case a >= 0:
		cells[a] = point
	}
	if p := pos(today); p >= 0 && cells[p] == '·' {
		cells[p] = '│'
	}
	return string(cells)
}

func writeRoadmap2(w io.Writer, rm *roadmap2, name string, width int) {
	if rm.Span == nil {
		fmt.Fprint(w, i18n.T(i18n.CliP2RoadmapEmpty))
		return
	}
	lo, ok1 := parseDay(rm.Span.Start)
	hi, ok2 := parseDay(rm.Span.End)
	if !ok1 || !ok2 {
		fmt.Fprint(w, i18n.T(i18n.CliP2RoadmapEmpty))
		return
	}
	fmt.Fprintf(w, i18n.T(i18n.CliP2RoadmapTitle), name, rm.Span.Start, rm.Span.End, rm.Today)
	label := func(s string) string { return padRunes(truncRunes(s, 22), 22) }
	if len(rm.Releases) > 0 {
		fmt.Fprint(w, i18n.T(i18n.CliP2RoadmapReleases))
		for _, r := range rm.Releases {
			fmt.Fprintf(w, "  %s %s %s %d/%d\n", label(r.Title), timeline(lo, hi, width, "", r.Due, rm.Today, '◆', '◆'), shortDate(r.Due), r.Done, r.Issues)
		}
	}
	if len(rm.Cycles) > 0 {
		fmt.Fprint(w, i18n.T(i18n.CliP2RoadmapCycles))
		for _, c := range rm.Cycles {
			fmt.Fprintf(w, "  %s %s %s\n", label(c.Title), timeline(lo, hi, width, c.Start, c.End, rm.Today, '▬', '▬'), c.Status)
		}
	}
	if len(rm.Issues) > 0 {
		fmt.Fprint(w, i18n.T(i18n.CliP2RoadmapIssues))
		for _, is := range rm.Issues {
			fill := '▒'
			if is.Category == ops.CatDone {
				fill = '█'
			}
			fmt.Fprintf(w, "  %s %s %s\n", label(is.Key+" "+is.Title), timeline(lo, hi, width, is.Start, is.Due, rm.Today, fill, '●'), is.Category)
		}
	}
}

func runRoadmap2(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "width", "project"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref, words := "", f.pos
	if f.get("book") == "" && len(f.pos) > 0 {
		ref, words = f.pos[0], f.pos[1:]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	width := 48
	if v := f.get("width"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 16 && n <= 400 {
			width = n
		}
	}
	a := map[string]any{"project": firstNonEmpty(f.get("project"), t.ref(), "all")}
	setIf(a, "query", strings.Join(words, " "))
	res, _, cerr := runOp("roadmap.read", a, t)
	var rm roadmap2
	_ = reJSON(res, &rm)
	name := firstNonEmpty(f.get("project"), t.ref(), filepath.Base(t.bookName()))
	return emit(stdout, stderr, f.json, map[string]any{"book": t.bookName(), "result": res}, cerr, func(w io.Writer) {
		if cerr == nil {
			writeRoadmap2(w, &rm, name, width)
		}
	})
}

// ---- cycle / release --------------------------------------------------------------

// runCycleCmd is `lumi cycle|release <verb> <livro> …` (create, plan,
// close, set), the friendly face of cycle.* and release.* (§7).
func runCycleCmd(noun string, args []string, stdout, stderr io.Writer) int {
	if noun == "ciclo" {
		noun = "cycle"
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(stdout, i18n.T(i18n.CliP2CycleUsage))
		return map[bool]int{true: 2, false: 0}[len(args) == 0]
	}
	verb := args[0]
	f, cerr := parseCmdFlags(args[1:], []string{"book", "start", "end", "goal", "capacity", "status", "due", "carry"}, []string{"remove"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref, words := "", f.pos
	if f.get("book") == "" && len(f.pos) > 0 {
		ref, words = f.pos[0], f.pos[1:]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	usage := func() int { return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2CycleUsage), nil) }
	a := map[string]any{}
	op := noun + "." + verb
	switch verb {
	case "create":
		if len(words) == 0 {
			return usage()
		}
		a["title"] = strings.Join(words, " ")
		for _, k := range []string{"start", "end", "due"} {
			d, cerr := dateFlag(k, f.get(k))
			if cerr != nil {
				return emit(stdout, stderr, f.json, nil, cerr, nil)
			}
			if (noun == "cycle") != (k == "due") {
				setIf(a, k, d)
			}
		}
		setIf(a, "goal", f.get("goal"))
		setIf(a, "status", f.get("status"))
		if v := f.get("capacity"); v != "" && noun == "cycle" {
			n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
			if err != nil || n < 0 {
				return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliIssueEstNumber), nil)
			}
			a["capacity"] = n
		}
		return createAndReport(stdout, stderr, f.json, op, a, t, i18n.T(i18n.CliP2Created))
	case "set":
		if len(words) < 3 {
			return usage()
		}
		a[noun], a["field"] = words[0], words[1]
		var value any = strings.Join(words[2:], " ")
		if isNone(value.(string)) {
			value = nil
		} else if k := words[1]; k == "start" || k == "end" || k == "due" {
			d, cerr := dateFlag(k, value.(string))
			if cerr != nil {
				return emit(stdout, stderr, f.json, nil, cerr, nil)
			}
			value = d
		}
		a["value"] = value
	case "plan":
		if noun != "cycle" || len(words) < 2 {
			return usage()
		}
		keys := []any{}
		for _, k := range words[1:] {
			keys = append(keys, splitList(k)...)
		}
		a["cycle"], a["issues"] = words[0], keys
		if f.bools["remove"] {
			a["mode"] = "remove"
		}
	case "close":
		if noun != "cycle" || len(words) != 1 {
			return usage()
		}
		a["cycle"] = words[0]
		setIf(a, "carry", f.get("carry"))
	default:
		return usage()
	}
	res, resp, cerr := runOp(op, a, t)
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr == nil {
			fmt.Fprintf(w, "%s: %s\n", op, i18n.T(i18n.CliP2CyclePlanned))
			undoHint(w, resp)
		}
	})
}

// ---- project migrate --------------------------------------------------------------

type migrateEntry struct {
	Edits      []string         `json:"edits"`
	Creates    []string         `json:"creates"`
	Merges     []any            `json:"merges"`
	Conflicts  []map[string]any `json:"conflicts"`
	Needs      []map[string]any `json:"needs_mapping"`
	Promoted   []any            `json:"promoted_cards"`
	Unlinked   []any            `json:"unlinked_cards"`
	Moves      []any            `json:"moves"`
	Next       string           `json:"next"`
	Projects   []migrateEntry   `json:"projects"`
	Prefix     string           `json:"prefix"`
	Seq        int              `json:"seq"`
	DryRun     bool             `json:"dry_run"`
	Model      int              `json:"model"`
	Project    string           `json:"project"`
	ProjectDir string           `json:"-"`
}

func writeMigrate(w io.Writer, name string, e *migrateEntry, dry bool) {
	if dry {
		fmt.Fprintf(w, "%s: %s\n", name, i18n.T(i18n.CliP2MigrateDry))
	}
	fmt.Fprintf(w, i18n.T(i18n.CliP2MigrateDone), name, len(e.Edits), len(e.Creates), len(e.Promoted))
	for _, n := range e.Needs {
		fmt.Fprintf(w, i18n.T(i18n.CliP2MigrateNeeds), str(n["path"]), str(n["value"]))
	}
	for _, c := range e.Conflicts {
		fmt.Fprintf(w, i18n.T(i18n.CliP2MigrateConflict), str(c["message"])+" ("+str(c["path"])+")")
	}
}

// localV1Projects lists the v1 project notes of a local book (a `lumi:
// project` note outside the v2 projects folder).
func localV1Projects(root string) []string {
	in, err := loadBookNotes(root)
	if err != nil {
		return nil
	}
	skipConflictCopies(&in, "")
	folder := "Projetos"
	if f := localProjectsSettings(root).Cfg.Folders; f != nil && f.Projects != "" {
		folder = strings.Trim(f.Projects, "/")
	}
	var out []string
	for p, n := range in.Notes {
		if k, _ := ops.ReadFrontmatter(n.Text)["lumi"].(string); k == "project" && !strings.HasPrefix(p, folder+"/") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func runProjectMigrate(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "project", "map", "prefix"}, []string{"dry-run", "finish", "revert", "no-promote-cards"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref := ""
	if f.get("book") == "" && len(f.pos) > 0 {
		ref = f.pos[0]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if f.bools["revert"] {
		return runMigrateRevert(t, f.json, stdout, stderr)
	}
	base := map[string]any{}
	if ms := f.vals["map"]; len(ms) > 0 {
		m := map[string]any{}
		for _, kv := range ms {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
				return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2MigrateBadMap, kv), nil)
			}
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		base["map"] = m
	}
	if f.bools["no-promote-cards"] {
		base["promote_cards"] = false
	}
	if f.bools["finish"] {
		base["finish"] = true
		setIf(base, "project", f.get("project"))
		res, resp, cerr := runOp("project.migrate", base, t)
		var e migrateEntry
		_ = reJSON(res, &e)
		return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
			if cerr == nil {
				fmt.Fprintf(w, i18n.T(i18n.CliP2MigrateFinished), len(e.Moves))
				undoHint(w, resp)
				fmt.Fprint(w, i18n.T(i18n.CliP2MigrateWindow))
			}
		})
	}
	if f.bools["dry-run"] {
		base["dry_run"] = true
		setIf(base, "project", f.get("project"))
		res, _, cerr := runOp("project.migrate", base, t)
		var e migrateEntry
		_ = reJSON(res, &e)
		return emit(stdout, stderr, f.json, map[string]any{"book": t.bookName(), "result": res}, cerr, func(w io.Writer) {
			if cerr != nil {
				return
			}
			if f.get("project") != "" {
				writeMigrate(w, f.get("project"), &e, true)
				return
			}
			if len(e.Projects) == 0 {
				fmt.Fprintf(w, i18n.T(i18n.CliP2MigrateNoProject), t.bookName())
			}
			for i := range e.Projects {
				writeMigrate(w, "#"+strconv.Itoa(i+1), &e.Projects[i], true)
			}
			for _, n := range e.Needs {
				fmt.Fprintf(w, i18n.T(i18n.CliP2MigrateNeeds), str(n["path"]), str(n["value"]))
			}
			fmt.Fprint(w, i18n.T(i18n.CliP2MigrateWindow))
		})
	}
	var projects []string
	switch {
	case f.get("project") != "":
		projects = []string{f.get("project")}
	case !t.remote():
		for _, p := range localV1Projects(t.root) {
			projects = append(projects, strings.TrimSuffix(filepath.ToSlash(filepath.Dir(p)), "/"))
		}
	default:
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2MigrateBoundAll), nil)
	}
	if len(projects) == 0 {
		return emit(stdout, stderr, f.json, nil, newCliErrK("not_found", i18n.CliP2MigrateNoProject, nil, t.bookName()), nil)
	}
	// real run: the key prefix first (phase 1 mints keys with it), then one
	// project per call, following `next`
	if !t.remote() && t.root != "" {
		if cerr := canSetLocalModel(t.root, 2); cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		if cerr := ensureLocalPrefix(t, f.get("prefix")); cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
	}
	var results []any
	var ids []string
	for _, p := range projects {
		after := ""
		for {
			a := map[string]any{"project": p}
			for k, v := range base {
				a[k] = v
			}
			setIf(a, "after", after)
			res, resp, cerr := runOp("project.migrate", a, t)
			if cerr != nil {
				return emit(stdout, stderr, f.json, map[string]any{"book": t.bookName(), "results": results, "changesets": ids}, cerr, nil)
			}
			results = append(results, res)
			if resp != nil && resp.ChangesetID != "" {
				ids = append(ids, resp.ChangesetID)
			}
			var e migrateEntry
			_ = reJSON(res, &e)
			if !f.json {
				writeMigrate(stdout, p, &e, false)
			}
			if e.Next == "" || e.Next == after {
				break
			}
			after = e.Next
		}
	}
	return emit(stdout, stderr, f.json, map[string]any{"book": t.bookName(), "results": results, "changesets": ids}, nil, func(w io.Writer) {
		for _, id := range ids {
			fmt.Fprintf(w, i18n.T(i18n.CliUndoHint), id)
		}
		fmt.Fprint(w, i18n.T(i18n.CliP2MigrateWindow))
	})
}

// runMigrateRevert sets projects.model back to 1 and reverts the book's
// migration changesets, newest first (§9). Notes edited since are
// reported and left as they are.
func runMigrateRevert(t *opTarget, jsonOut bool, stdout, stderr io.Writer) int {
	if t.remote() {
		return emit(stdout, stderr, jsonOut, nil, usageErrK(i18n.CliP2RevertBound), nil)
	}
	if t.root == "" {
		return emit(stdout, stderr, jsonOut, nil, usageErrK(i18n.CliLocalNoFolder), nil)
	}
	if err := setLocalProjectsModel(t.root, 1); err != nil {
		return emit(stdout, stderr, jsonOut, nil, newCliErr("internal", bookyaml.Message(err), nil), nil)
	}
	var mine []*localChangeset
	for _, cs := range listChangesets() {
		if filepath.Clean(cs.Root) != filepath.Clean(t.root) {
			continue
		}
		for _, o := range cs.Ops {
			if o == "project.migrate" {
				mine = append(mine, cs)
				break
			}
		}
	}
	sort.SliceStable(mine, func(i, j int) bool { return mine[i].CreatedAt.After(mine[j].CreatedAt) })
	var stale []*cliErr
	reverted := 0
	for _, cs := range mine {
		if _, e := revertLocal(cs); e != nil {
			stale = append(stale, e)
			continue
		}
		reverted++
	}
	var first *cliErr
	if len(stale) > 0 {
		first = stale[0]
	}
	data := map[string]any{"book": t.bookName(), "reverted": reverted, "stale": len(stale)}
	return emit(stdout, stderr, jsonOut, data, first, func(w io.Writer) {
		if len(mine) == 0 {
			fmt.Fprint(w, i18n.T(i18n.CliP2RevertNothing))
			return
		}
		fmt.Fprintf(w, i18n.T(i18n.CliP2RevertDone), reverted)
		for _, e := range stale {
			fmt.Fprintf(w, i18n.T(i18n.CliP2RevertStale), e.Human())
		}
	})
}

var reIssuePrefix = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,9}$`)

// ensureLocalPrefix stores issues.prefix before the first real conversion:
// the --prefix flag, else the dry run's default (the single v1 key, else
// ISS), so the keys phase 1 mints and the keys issue.create mints agree.
// An existing setting is kept unless the flag overrides it.
func ensureLocalPrefix(t *opTarget, flag string) *cliErr {
	cur := localProjectsSettings(t.root).Cfg.Prefix
	prefix := flag
	switch {
	case flag != "" && !reIssuePrefix.MatchString(flag):
		return usageErrK(i18n.CliP2MigrateBadPrefix, flag)
	case flag == "" && cur != "":
		return nil
	case flag == "":
		res, _, cerr := runOp("project.migrate", map[string]any{"dry_run": true}, t)
		if cerr != nil {
			return cerr
		}
		var e migrateEntry
		_ = reJSON(res, &e)
		prefix = e.Prefix
	}
	if prefix == "" || prefix == cur {
		return nil
	}
	if err := bookyaml.SetScalar(t.root, "issues", "prefix", bookWait, func(any) any { return prefix }); err != nil {
		return newCliErr("internal", bookyaml.Message(err), nil)
	}
	return nil
}
