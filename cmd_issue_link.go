package main

// External links on issues (docs/SPEC-PROJECTS.md §3.4, registry 1.12.0,
// LUMI-345):
//
//	lumi issue link add <livro>/<chave> <url> [--title T] [--json]
//	lumi issue link remove <livro>/<chave> <url> [--json]
//
// Both are single-note ops on the issue's note (issue.link.add /
// issue.link.remove) through the executor (bound books) or the local
// planner. The URL is validated here first with the shared
// CanonicalLinkURL so a refused link never leaves the device; the CLI
// never fetches it. A refusal prints its reason and exits 2.

import (
	"fmt"
	"io"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/i18n"
)

func runIssueLink(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "title"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) != 3 || (f.pos[0] != "add" && f.pos[0] != "remove" && f.pos[0] != "rm") {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliIssueLinkUsage), nil)
	}
	verb, ref, url := f.pos[0], f.pos[1], f.pos[2]
	_, hasTitle := f.vals["title"]
	if verb != "add" && hasTitle {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliIssueLinkUsage), nil)
	}
	if verb == "add" {
		if _, reason := ops.CanonicalLinkURL(url); reason != "" {
			return emit(stdout, stderr, f.json, nil, linkRefusal(reason), nil)
		}
	}
	t, cerr := issueNoteTarget(f.get("book"), ref)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	op, a := "issue.link.remove", map[string]any{"url": url}
	if verb == "add" {
		op = "issue.link.add"
		if hasTitle {
			a["title"] = f.get("title")
		}
	}
	res, resp, cerr := runOp(op, a, t)
	cerr = linkReasonErr(cerr)
	var out struct {
		Link struct {
			URL   string `json:"url"`
			Label string `json:"label"`
		} `json:"link"`
		Outcome string `json:"outcome"`
		Removed int    `json:"removed"`
		Count   int    `json:"count"`
	}
	_ = reJSON(res, &out)
	name := strings.TrimSuffix(base(t.rel), ".md")
	return emit(stdout, stderr, f.json, changesetData(t, res, resp), cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		switch {
		case verb != "add" && out.Removed == 0:
			fmt.Fprintf(w, i18n.T(i18n.CliIssueLinkNone), name)
		case verb != "add":
			fmt.Fprintf(w, i18n.T(i18n.CliIssueLinkRemoved), name, out.Count)
		case out.Outcome == "unchanged":
			fmt.Fprintf(w, i18n.T(i18n.CliIssueLinkSame), name, out.Link.URL)
		case out.Outcome == "retitled":
			fmt.Fprintf(w, i18n.T(i18n.CliIssueLinkRetitle), name, out.Link.Label)
		default:
			fmt.Fprintf(w, i18n.T(i18n.CliIssueLinkAdded), name, out.Link.URL)
		}
		undoHint(w, resp)
	})
}

// linkRefusal is the invalid_args error of a refusal reason (§3.4).
func linkRefusal(reason string) *cliErr {
	k, ok := i18n.LinkReasonKeys[reason]
	if !ok {
		k = i18n.LinkErrMalformed
	}
	return newCliErrK("invalid_args", k, map[string]any{"reason": reason})
}

// linkReasonErr swaps a planner or executor refusal for its message,
// keeping the code and details (the JSON contract).
func linkReasonErr(e *cliErr) *cliErr {
	if e == nil || e.Code != "invalid_args" || e.Details == nil {
		return e
	}
	reason, _ := e.Details["reason"].(string)
	k, ok := i18n.LinkReasonKeys[reason]
	if !ok {
		return e
	}
	return newCliErrK(e.Code, k, e.Details)
}

// issueNoteTarget resolves `<book>/<KEY>` (or a note path) to the issue's
// note: a path that names a note is used as is; otherwise, on a projects
// model 2 book, the key is looked up with issue.list.
func issueNoteTarget(bookRef, ref string) (*opTarget, *cliErr) {
	t, cerr := resolveOpTarget(bookRef, ref, false)
	if cerr != nil {
		return nil, cerr
	}
	key := t.ref()
	if key == "" {
		return nil, usageErrK(i18n.CliIssueLinkUsage)
	}
	if strings.Contains(key, "/") || strings.HasSuffix(key, ".md") || bookProjectsModel(t) != 2 {
		return resolveOpTarget(bookRef, ref, true)
	}
	cursor := ""
	for {
		a := map[string]any{"project": "all", "limit": 1000}
		setIf(a, "cursor", cursor)
		res, _, cerr := runOp("issue.list", a, t)
		if cerr != nil {
			return nil, cerr
		}
		var page struct {
			Rows []issueRow2 `json:"rows"`
			Next string      `json:"next"`
		}
		_ = reJSON(res, &page)
		for _, r := range page.Rows {
			if r.Path != "" && strings.EqualFold(r.Key, key) {
				t.rel, t.raw = r.Path, ""
				if t.remote() {
					t.noteID = boundNoteID(*t.book, t.rel)
				}
				return t, nil
			}
		}
		if page.Next == "" {
			break
		}
		cursor = page.Next
	}
	return nil, newCliErrK("not_found", i18n.CliIssueLinkNoKey, nil, quote(key), t.bookName())
}
