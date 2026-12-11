package main

// Projects v2 layout verbs (docs/SPEC-PROJECTS-V2.md §3.6, §7.1):
//
//	lumi issue adopt <livro> <nota> [--project P] [--type T] [--relocate] [--yes]
//	lumi issue release <livro> <issue> [--keep-structure] [--orphan] [--yes]
//	lumi issue relocate <livro> [--dry-run] [--yes]
//	lumi issue tag <livro> <issue> +a -b …
//	lumi project rules <livro> <projeto> [--folder P] [--template T] [--default k=v …] [--clear]
//
// Local books plan with the go/ops reference planners (one changeset per
// request, `lumi undo`); bound books send the same ops to the executor.
// `<livro>/<nota>` works wherever `<livro> <nota>` does.

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// bookWords resolves the book of a verb and returns the words after it.
func bookWords(f *cmdFlags) (*opTarget, []string, *cliErr) {
	if len(f.pos) == 0 && f.get("book") == "" {
		return nil, nil, usageErrK(i18n.CliP2AdoptUsage)
	}
	if b := f.get("book"); b != "" {
		t, cerr := resolveOpTarget(b, "", false)
		return t, f.pos, cerr
	}
	if st, err := books.Open(); err == nil && st.Registry.Find(f.pos[0]) != nil {
		t, cerr := resolveOpTarget(f.pos[0], "", false)
		return t, f.pos[1:], cerr
	}
	t, cerr := resolveOpTarget("", f.pos[0], false)
	if cerr != nil {
		return nil, nil, cerr
	}
	if t.raw != "" {
		return t, append([]string{t.raw}, f.pos[1:]...), nil
	}
	return t, f.pos[1:], nil
}

// ---- adopt / release ------------------------------------------------------------------

func runIssueAdopt(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "project", "type", "status", "priority"}, []string{"relocate", "yes"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	t, words, cerr := bookWords(f)
	if cerr == nil && len(words) == 0 {
		cerr = usageErrK(i18n.CliP2AdoptUsage)
	}
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{"note": strings.Join(words, " ")}
	for _, k := range []string{"project", "type", "status", "priority"} {
		setIf(a, k, f.get(k))
	}
	if f.bools["relocate"] {
		a["relocate"] = true
	}
	// the preview: nothing is written until the person agrees
	pre, _, cerr := runOpMode("issue.adopt", a, t, true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	var p struct {
		Path     string         `json:"path"`
		Key      string         `json:"key"`
		Replaced map[string]any `json:"replaced"`
		Warnings []string       `json:"rule_warnings"`
		Moved    bool           `json:"moved"`
	}
	_ = reJSON(pre, &p)
	if !f.bools["yes"] && !f.json {
		fmt.Fprintf(stdout, i18n.T(i18n.CliP2AdoptPreview), words[0], firstNonEmpty(p.Key, "?"), firstNonEmpty(f.get("project"), "—"))
		keys := make([]string, 0, len(p.Replaced))
		for k := range p.Replaced {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(stdout, i18n.T(i18n.CliP2AdoptReplaced), k, p.Replaced[k])
		}
		for _, w := range p.Warnings {
			fmt.Fprintf(stdout, i18n.T(i18n.CliP2AdoptWarn), w)
		}
		if !askYesNo(stdout, i18n.T(i18n.CliP2AdoptAsk), false) {
			fmt.Fprint(stdout, i18n.T(i18n.CliP2Cancelled))
			return 1
		}
	} else if !f.bools["yes"] {
		// --json without --yes: the preview only, nothing is written
		return emit(stdout, stderr, true, map[string]any{"book": t.bookName(), "dry_run": true, "result": pre}, nil, nil)
	}
	res, resp, cerr := runOp("issue.adopt", a, t)
	_ = reJSON(res, &p)
	data := changesetData(t, res, resp)
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		fmt.Fprintf(w, i18n.T(i18n.CliP2AdoptDone), p.Key, t.bookName(), p.Path)
		undoHint(w, resp)
	})
}

func runIssueRelease(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, []string{"keep-structure", "orphan", "yes"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	t, words, cerr := bookWords(f)
	if cerr == nil && len(words) == 0 {
		cerr = usageErrK(i18n.CliP2ReleaseUsage)
	}
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	issue := strings.Join(words, " ")
	if !f.bools["yes"] {
		if f.json {
			return emit(stdout, stderr, true, nil, usageErrK(i18n.CliP2ReleaseUsage), nil)
		}
		if !askYesNo(stdout, fmt.Sprintf(i18n.T(i18n.CliP2ReleaseAsk), issue), false) {
			fmt.Fprint(stdout, i18n.T(i18n.CliP2Cancelled))
			return 1
		}
	}
	a := map[string]any{"issue": issue}
	if f.bools["keep-structure"] {
		a["strip"] = false
	}
	if f.bools["orphan"] {
		a["orphan"] = true
	}
	res, resp, cerr := runOp("issue.release", a, t)
	var r struct {
		Path     string `json:"path"`
		Released bool   `json:"released"`
		Key      string `json:"key"`
	}
	_ = reJSON(res, &r)
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if !r.Released {
			fmt.Fprintf(w, i18n.T(i18n.CliP2ReleaseNoop), issue)
			return
		}
		fmt.Fprintf(w, i18n.T(i18n.CliP2ReleaseDone), r.Path, r.Key)
		undoHint(w, resp)
	})
}

// ---- relocate -----------------------------------------------------------------------------

type relocateResult struct {
	Moves []struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Source string `json:"source"`
	} `json:"moves"`
	Skipped   int `json:"skipped"`
	Conflicts []struct {
		Path string `json:"path"`
		To   string `json:"to"`
	} `json:"conflicts"`
	Rewritten int    `json:"rewritten"`
	Next      string `json:"next"`
}

// relocateAll follows `next` until the book is done. The request never
// carries `limit` (optional since 1.10.0): the default, 500, bounds the batch.
func relocateAll(t *opTarget, dry bool) (*relocateResult, []string, int, *cliErr) {
	total := &relocateResult{}
	var ids []string
	calls, after := 0, ""
	for {
		a := map[string]any{"dry_run": dry}
		setIf(a, "after", after)
		res, resp, cerr := runOp("issue.relocate", a, t)
		if cerr != nil {
			return total, ids, calls, cerr
		}
		calls++
		var r relocateResult
		_ = reJSON(res, &r)
		total.Moves = append(total.Moves, r.Moves...)
		total.Conflicts = append(total.Conflicts, r.Conflicts...)
		total.Skipped += r.Skipped
		total.Rewritten += r.Rewritten
		if resp != nil && resp.ChangesetID != "" {
			ids = append(ids, resp.ChangesetID)
		}
		if r.Next == "" || r.Next == after {
			return total, ids, calls, nil
		}
		after = r.Next
	}
}

func writeRelocateSummary(w io.Writer, r *relocateResult, listAll bool) {
	months := map[string]int{}
	for _, m := range r.Moves {
		dir := m.To
		if i := strings.LastIndex(dir, "/"); i >= 0 {
			dir = dir[:i]
		}
		months[dir]++
		if listAll {
			fmt.Fprintf(w, i18n.T(i18n.CliP2RelocateMove), m.From, m.To)
		}
	}
	keys := make([]string, 0, len(months))
	for k := range months {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, i18n.T(i18n.CliP2RelocateMonth), k, months[k])
	}
	for _, c := range r.Conflicts {
		fmt.Fprintf(w, i18n.T(i18n.CliP2RelocateConf), c.Path, c.To)
	}
	fmt.Fprintf(w, i18n.T(i18n.CliP2RelocateSummary), len(r.Moves), r.Rewritten, r.Skipped)
}

func runIssueRelocate(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, []string{"yes", "dry-run"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	t, _, cerr := bookWords(f)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	dry := f.bools["dry-run"]
	plan, _, _, cerr := relocateAll(t, true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if dry || len(plan.Moves) == 0 {
		data := map[string]any{"book": t.bookName(), "dry_run": true, "plan": plan}
		return emit(stdout, stderr, f.json, data, nil, func(w io.Writer) {
			if len(plan.Moves) == 0 && len(plan.Conflicts) == 0 {
				fmt.Fprint(w, i18n.T(i18n.CliP2RelocateNothing))
				return
			}
			writeRelocateSummary(w, plan, true)
		})
	}
	if !f.bools["yes"] {
		if f.json {
			return emit(stdout, stderr, true, map[string]any{"book": t.bookName(), "dry_run": true, "plan": plan}, nil, nil)
		}
		writeRelocateSummary(stdout, plan, false)
		if !askYesNo(stdout, fmt.Sprintf(i18n.T(i18n.CliP2RelocateAsk), len(plan.Moves)), false) {
			fmt.Fprint(stdout, i18n.T(i18n.CliP2Cancelled))
			return 1
		}
	}
	done, ids, calls, cerr := relocateAll(t, false)
	data := map[string]any{"book": t.bookName(), "moved": len(done.Moves), "rewritten": done.Rewritten, "requests": calls, "changesets": ids, "conflicts": done.Conflicts}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		fmt.Fprintf(w, i18n.T(i18n.CliP2RelocateDone), len(done.Moves), done.Rewritten, calls)
		for _, c := range done.Conflicts {
			fmt.Fprintf(w, i18n.T(i18n.CliP2RelocateConf), c.Path, c.To)
		}
		for _, id := range ids {
			fmt.Fprintf(w, i18n.T(i18n.CliUndoHint), id)
		}
	})
}

// ---- tags -------------------------------------------------------------------------------------

func runIssueTag(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	t, words, cerr := bookWords(f)
	if cerr == nil && len(words) < 2 {
		cerr = usageErrK(i18n.CliP2TagUsage)
	}
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	issue := words[0]
	var add, remove []any
	for _, w := range words[1:] {
		neg := strings.HasPrefix(w, "-")
		tag := strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(w, "+"), "-"), "#")
		if tag == "" {
			return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2TagUsage), nil)
		}
		if neg {
			remove = append(remove, tag)
		} else {
			add = append(add, tag)
		}
	}
	delta := map[string]any{}
	if len(add) > 0 {
		delta["add"] = add
	}
	if len(remove) > 0 {
		delta["remove"] = remove
	}
	res, resp, cerr := runOp("issue.set", map[string]any{"issue": issue, "field": "labels", "value": delta}, t)
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		fmt.Fprintf(w, i18n.T(i18n.CliP2TagDone), issue, strings.Join(words[1:], " "))
		undoHint(w, resp)
	})
}

// ---- project rules ----------------------------------------------------------------------

func runProjectRules(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "folder", "template", "default"}, []string{"clear"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	t, words, cerr := bookWords(f)
	if cerr == nil && len(words) == 0 {
		cerr = usageErrK(i18n.CliP2RulesUsage)
	}
	if cerr == nil && !f.bools["clear"] && f.get("folder") == "" && f.get("template") == "" && len(f.vals["default"]) == 0 {
		cerr = usageErrK(i18n.CliP2RulesUsage)
	}
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	project := strings.Join(words, " ")
	var value any
	if !f.bools["clear"] {
		rules := map[string]any{}
		setIf(rules, "folder", f.get("folder"))
		setIf(rules, "template", f.get("template"))
		defs := map[string]any{}
		for _, d := range f.vals["default"] {
			k, v, ok := strings.Cut(d, "=")
			k = strings.TrimSpace(k)
			if !ok || k == "" {
				return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliP2RulesBadDefault, d), nil)
			}
			defs[k] = ruleDefault(k, strings.TrimSpace(v))
		}
		if len(defs) > 0 {
			rules["defaults"] = defs
		}
		value = rules
	}
	res, resp, cerr := runOp("project.set", map[string]any{"project": project, "field": "rules", "value": value}, t)
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		if f.bools["clear"] {
			fmt.Fprintf(w, i18n.T(i18n.CliP2RulesCleared), project)
		} else {
			fmt.Fprintf(w, i18n.T(i18n.CliP2RulesDone), project)
		}
		undoHint(w, resp)
	})
}

// ruleDefault types a --default value: labels are a list, est a number.
func ruleDefault(k, v string) any {
	switch k {
	case "labels":
		return splitList(v)
	case "est":
		if n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil {
			return n
		}
	}
	return v
}
