package main

// Quadro vivo on the CLI (docs/SPEC-QUADRO-VIVO.md §14): `lumi comment …`
// is the registry's comment.* ops (sugar verbs, positional note / id /
// body, the author from the session or the local name), `lumi issue flow
// <livro>` prints the book's flow (steps, stacked stages, transitions,
// returns, policy) and `lumi links convert <livro> --frontmatter` prints
// the reference rewrite of SPEC-PROJECTS-V2 §3.4.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// printComments renders comment.list: threads, replies indented, resolved
// threads marked.
func printComments(w io.Writer, note string, res any) bool {
	var v struct {
		Threads []struct {
			Root     map[string]any   `json:"root"`
			Replies  []map[string]any `json:"replies"`
			Resolved bool             `json:"resolved"`
		} `json:"threads"`
		Open int `json:"open"`
	}
	if b, err := json.Marshal(res); err != nil || json.Unmarshal(b, &v) != nil {
		return false
	}
	if len(v.Threads) == 0 {
		fmt.Fprintln(w, i18n.T(i18n.QvCliNoComments, firstNonEmpty(note, "nota")))
		return true
	}
	line := func(c map[string]any, ind string, resolved bool) {
		if c == nil {
			return
		}
		s := func(k string) string { x, _ := c[k].(string); return x }
		head := ind + "^" + s("id") + " @" + s("author")
		if a, _ := c["agent"].(bool); a {
			head += " (" + i18n.T(i18n.QvAgent) + ")"
		}
		head += " · " + s("at")
		if e, _ := c["edited"].(bool); e {
			head += " · " + i18n.T(i18n.QvCliCommentEdited)
		}
		if resolved {
			head += "  [" + i18n.T(i18n.QvCliResolved) + "]"
		}
		fmt.Fprintln(w, head)
		for _, l := range strings.Split(s("body"), "\n") {
			fmt.Fprintln(w, ind+"  "+l)
		}
	}
	for _, t := range v.Threads {
		if t.Root != nil {
			line(t.Root, "", t.Resolved)
		} else {
			fmt.Fprintln(w, i18n.T(i18n.QvRootMissing))
		}
		for _, r := range t.Replies {
			line(r, "  "+i18n.T(i18n.QvCliCommentReply)+" ", false)
		}
	}
	fmt.Fprintln(w, i18n.N(i18n.QvCliOpenThreads, v.Open, v.Open))
	return true
}

// printRefPaths renders links.convert part frontmatter: the rewrites
// (listed on a dry run), the skipped values and the totals.
func printRefPaths(w io.Writer, res any, dry bool) bool {
	var v struct {
		Converted    int `json:"converted"`
		NotesChanged int `json:"notes_changed"`
		Changes      []struct {
			Note string `json:"note"`
			Key  string `json:"key"`
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"changes"`
		Skipped []struct {
			Note   string `json:"note"`
			Key    string `json:"key"`
			Text   string `json:"text"`
			Reason string `json:"reason"`
		} `json:"skipped"`
	}
	if b, err := json.Marshal(res); err != nil || json.Unmarshal(b, &v) != nil {
		return false
	}
	for _, c := range v.Changes {
		fmt.Fprintln(w, i18n.T(i18n.QvCliRefsChange, c.Note, c.Key, c.From, c.To))
	}
	reason := map[string]string{"missing": i18n.T(i18n.CliOpSkipMissing), "ambiguous": i18n.T(i18n.CliOpSkipAmbiguous), "unsupported": i18n.T(i18n.CliOpSkipUnsupported)}
	for _, s := range v.Skipped {
		fmt.Fprintln(w, i18n.T(i18n.QvCliRefsSkipped, s.Note, s.Key, firstNonEmpty(reason[s.Reason], s.Reason), s.Text))
	}
	n := v.Converted
	if n == 0 && len(v.Changes) > 0 {
		n = len(v.Changes)
	}
	switch {
	case n == 0:
		fmt.Fprintln(w, i18n.T(i18n.QvCliRefsNone))
	default:
		fmt.Fprintln(w, i18n.T(i18n.QvCliRefsDone, n, v.NotesChanged))
	}
	if dry {
		fmt.Fprintln(w, i18n.T(i18n.QvCliRefsDry))
	}
	return true
}

// flowView is `lumi issue flow --json`.
type flowView struct {
	Policy   string                     `json:"policy"`
	Explicit bool                       `json:"explicit"`
	Steps    [][]flowStage              `json:"steps"`
	Arrows   []ops.FlowArrow            `json:"arrows"`
	Targets  map[string]ops.FlowTargets `json:"transitions"`
	Canceled []string                   `json:"canceled"`
}

type flowStage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// runIssueFlow is `lumi issue flow <livro> [--json]`.
func runIssueFlow(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref := f.get("book")
	if len(f.pos) > 0 {
		ref = f.pos[0]
	}
	if ref == "" && len(f.pos) == 0 {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.QvCliFlowUsage), nil)
	}
	t, cerr := resolveOpTarget(ref, "", false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	var st *projectsSettings
	if t.remote() {
		st = remoteProjectsSettings(t)
	} else {
		s := localProjectsSettings(t.root)
		st = &s
	}
	if st == nil || st.Cfg.Model != 2 {
		return emit(stdout, stderr, f.json, nil, newCliErrK("unsupported_model", i18n.QvCliFlowNeedsV2, nil), nil)
	}
	list := st.Statuses
	if len(list) == 0 {
		list = ops.DefaultIssueStatuses()
	}
	name := map[string]string{}
	for _, s := range list {
		name[s.ID] = s.Name
	}
	v := flowView{Policy: firstNonEmpty(st.FlowPolicy, ops.FlowFree), Arrows: ops.FlowArrows(list), Canceled: []string{}}
	v.Targets, v.Explicit = ops.FlowTransitions(list)
	for _, step := range ops.FlowColumns(list) {
		var ss []flowStage
		for _, id := range step {
			ss = append(ss, flowStage{id, name[id]})
		}
		v.Steps = append(v.Steps, ss)
	}
	for _, s := range list {
		if s.Category == "canceled" {
			v.Canceled = append(v.Canceled, s.ID)
		}
	}
	return emit(stdout, stderr, f.json, v, nil, func(w io.Writer) { printFlow(w, v, name) })
}

// printFlow draws the flow as text: one line per step (stacked stages
// joined by " / "), the forward targets, then the branch and return
// arrows and the policy (SPEC-QUADRO-VIVO §3, TUI line).
func printFlow(w io.Writer, v flowView, name map[string]string) {
	n := func(id string) string { return firstNonEmpty(name[id], id) }
	for i, step := range v.Steps {
		var parts []string
		for _, s := range step {
			parts = append(parts, s.Name)
		}
		fmt.Fprintf(w, "%-8s %s\n", i18n.T(i18n.QvCliFlowStep, i), strings.Join(parts, " / "))
		if !v.Explicit {
			continue
		}
		for _, s := range step {
			if fw := v.Targets[s.ID].Forward; len(fw) > 0 {
				var ts []string
				for _, x := range fw {
					ts = append(ts, n(x))
				}
				fmt.Fprintf(w, "         %s → %s\n", s.Name, strings.Join(ts, ", "))
			}
		}
	}
	if !v.Explicit {
		fmt.Fprintln(w, i18n.T(i18n.QvCliFlowImplicit))
	}
	for _, a := range v.Arrows {
		switch a.Kind {
		case "branch":
			fmt.Fprintln(w, i18n.T(i18n.QvCliFlowBranch, n(a.From), n(a.To)))
		case "return":
			g := "↺"
			fmt.Fprintln(w, i18n.T(i18n.QvReturnArrow, g, n(a.From), n(a.To)))
		}
	}
	if len(v.Canceled) > 0 {
		var cs []string
		for _, id := range v.Canceled {
			cs = append(cs, n(id))
		}
		fmt.Fprintln(w, i18n.T(i18n.QvCliFlowCanceled, strings.Join(cs, ", ")))
	}
	fmt.Fprintln(w, i18n.T(i18n.QvCliFlowPolicy, v.Policy))
}
