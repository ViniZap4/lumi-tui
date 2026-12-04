package main

// Templates, folder rules and task → note on the command line
// (docs/SPEC-TEMPLATES.md §6):
//
//	lumi note create <caminho> [--template M] [--kind note|board|canvas] [--rules=false] [--book B]
//	lumi template list [--book B] [--folder F] [--json]
//	lumi template insert <livro>/<nota> <modelo> [--at '{"line":N}' | --at '{"cursor":U}'] [--json]
//	lumi task promote <livro>/<nota> (--line N | --match TEXTO) [--title T] [--folder F] [--template M] [--json]
//
// note create, template list and template insert are the registry verbs
// (aliases.cli); task promote finds the task by line or text first, like
// `lumi date set`, and promotes a card (card.promote) when the note is a
// board. Bound books run on the server executor (the server's rules);
// local books plan in-process with <livro>/.lumi/book.yaml.

import (
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"strconv"
	"strings"

	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

const taskPromoteUsage = "uso: lumi task promote <livro>/<nota> (--line N | --match TEXTO) [--title T] [--folder F] [--template M] [--json]"

// isTaskPromote reports whether argv is `task promote …`.
func isTaskPromote(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "task" && argv[1] == "promote" && !hasFlag(argv, "--args") && !hasFlag(argv, "--task")
}

func runTaskPromoteCmd(args []string, stdout, stderr io.Writer) int {
	jsonOut := hasFlag(args, "--json")
	if hasFlag(args, "-h") || hasFlag(args, "--help") {
		fmt.Fprintln(stdout, taskPromoteUsage)
		return 0
	}
	var pos []string
	var line int
	var match string
	extra := map[string]any{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		switch a {
		case "--json":
		case "--line", "--match", "--title", "--folder", "--template":
			v, ok := val()
			if !ok {
				return emit(stdout, stderr, jsonOut, nil, usageErrK(i18n.CliErrFlagNeedsValuePT, a), nil)
			}
			switch a {
			case "--line":
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 {
					return emit(stdout, stderr, jsonOut, nil, usageErrK(i18n.CliErrLineNumber), nil)
				}
				line = n
			case "--match":
				match = v
			default:
				extra[a[2:]] = v
			}
		default:
			if strings.HasPrefix(a, "--") {
				return emit(stdout, stderr, jsonOut, nil, usageErrK(i18n.CliErrUnknownOptS, a), nil)
			}
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 || (line == 0 && match == "") {
		return emit(stdout, stderr, jsonOut, nil, usageErr(taskPromoteUsage), nil)
	}
	t, cerr := resolveOpTarget("", pos[0], true)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	addr, cerr := dateTarget(t, line, match, "", false)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	name := "task.promote"
	args2 := map[string]any{"note": t.rel, "task": addr}
	if _, isCard := addr["lane"]; isCard {
		name = "card.promote"
		args2 = map[string]any{"board": t.rel, "card": addr}
	}
	for k, v := range extra {
		args2[k] = v
	}
	reg := opsreg.Load()
	o, _ := reg.Op(name)
	inv := &opInvocation{op: o, args: args2, jsonOut: jsonOut}
	if err := reg.Validate(o, inv.args); err != nil {
		return emit(stdout, stderr, jsonOut, nil, newCliErr("invalid_args", err.Error(), nil), nil)
	}
	t.noteID = "" // multi-note ops name the note by path in their args
	resp, cerr := executeInvocation(inv, t)
	var data any
	if resp != nil && len(resp.Results) > 0 {
		data = resp
	}
	return emit(stdout, stderr, jsonOut, data, cerr, func(w io.Writer) {
		if resp != nil {
			printHuman(w, inv, resp)
		}
	})
}

// printTemplates renders template.list: one template per line.
func printTemplates(w io.Writer, res any) bool {
	var r struct {
		Folder    string `json:"folder"`
		Templates []struct {
			Name    string `json:"name"`
			Kind    string `json:"kind"`
			Preview string `json:"preview"`
		} `json:"templates"`
		Truncated bool `json:"truncated"`
	}
	if reJSON(res, &r) != nil {
		return false
	}
	if len(r.Templates) == 0 {
		fmt.Fprintf(w, i18n.T(i18n.CliTplNone), r.Folder)
		return true
	}
	fmt.Fprintf(w, i18n.T(i18n.CliTplIn), r.Folder)
	for _, x := range r.Templates {
		kind := ""
		switch x.Kind {
		case "board":
			kind = i18n.T(i18n.CliTplKindBoard)
		case "canvas":
			kind = "  [canvas]"
		}
		first, _, _ := strings.Cut(strings.TrimSpace(x.Preview), "\n")
		if first != "" {
			first = "  — " + first
		}
		fmt.Fprintf(w, "  %s%s%s\n", x.Name, kind, first)
	}
	if r.Truncated {
		fmt.Fprintln(w, i18n.T(i18n.CliTplCut))
	}
	return true
}

// printCreated renders the creates that come from templates and rules.
func printCreated(w io.Writer, name string, res any) bool {
	var r struct {
		Path     string  `json:"path"`
		Note     string  `json:"note"`
		Template string  `json:"template"`
		Rule     *string `json:"rule"`
		Link     string  `json:"link"`
	}
	if reJSON(res, &r) != nil {
		return false
	}
	p := firstNonEmpty(r.Path, r.Note)
	if p == "" {
		return false
	}
	fmt.Fprintf(w, i18n.T(i18n.CliTplCreated), p)
	if r.Template != "" {
		fmt.Fprintf(w, i18n.T(i18n.CliTplTemplate), r.Template)
	}
	if r.Rule != nil {
		folder := *r.Rule
		if folder == "" {
			folder = "(raiz)"
		}
		fmt.Fprintf(w, i18n.T(i18n.CliTplFolderRule), folder)
	}
	if r.Link != "" && name != "note.create" {
		fmt.Fprintf(w, i18n.T(i18n.CliTplItemLinks), r.Link)
	}
	return true
}
