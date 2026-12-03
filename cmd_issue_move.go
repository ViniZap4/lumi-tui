package main

// Projects v2 (docs/SPEC-PROJECTS.md §3.1, registry 1.6.0):
//
//	lumi issue move <livro>/<issue> [<coluna>] [--board B] [--index N]
//	lumi issue move <livro>/<quadro> --card ID|JSON [<coluna>] [--board B] [--index N]
//	lumi card promote --all <livro>/<quadro> [--dry-run]
//
// issue.move moves the issue's card and sets its status to the
// destination lane in one changeset; `card promote --all` converts every
// card of a board that links no note into an issue with one card.promote
// per card in one request (one changeset).

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

func runIssueMove(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "board", "index", "card", "lane"}, nil)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if len(f.pos) < 1 {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi issue move <livro>/<issue> [<coluna>] [--board B] [--index N]"), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), f.pos[0], true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	a := map[string]any{}
	if c := f.get("card"); c != "" {
		addr, cerr := cardAddrFlag(c)
		if cerr != nil {
			return emit(stdout, stderr, f.json, nil, cerr, nil)
		}
		a["card"], a["from"] = addr, t.rel
	} else {
		a["issue"] = t.rel
	}
	lane := f.get("lane")
	if len(f.pos) > 1 {
		lane = strings.Join(f.pos[1:], " ")
	}
	setIf(a, "to_lane", lane)
	setIf(a, "board", f.get("board"))
	if v := f.get("index"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return emit(stdout, stderr, f.json, nil, usageErr("--index é um número ≥ 0"), nil)
		}
		a["to_index"] = n
	}
	res, resp, cerr := runOp("issue.move", a, t)
	var out struct {
		Board  string         `json:"board"`
		From   string         `json:"from"`
		Issue  string         `json:"issue"`
		Status string         `json:"status"`
		Card   map[string]any `json:"card"`
	}
	_ = reJSON(res, &out)
	data := map[string]any{"book": t.bookName(), "result": res}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		where := out.Board
		if out.Card != nil {
			where += " › " + str(out.Card["lane"])
		}
		if out.From != "" {
			where = out.From + " → " + where
		}
		fmt.Fprintf(w, "cartão em %s\n", where)
		if out.Issue != "" {
			fmt.Fprintf(w, "%s: status = %s\n", base(out.Issue), out.Status)
		}
		if resp != nil && resp.ChangesetID != "" {
			fmt.Fprintf(w, "desfazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

// cardAddrFlag reads --card: a ^id (with or without the caret) or the
// JSON address board.read prints.
func cardAddrFlag(v string) (any, *cliErr) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return nil, usageErr("--card: JSON inválido: %v", err)
		}
		return m, nil
	}
	id := strings.TrimPrefix(v, "^")
	if !reCardID.MatchString(id) {
		return nil, usageErr("--card: um ^id ou o endereço JSON de lumi card list")
	}
	return map[string]any{"id": id}, nil
}

var reCardID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// ---- card promote --all ------------------------------------------------------------

func isCardPromoteAll(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "card" && argv[1] == "promote" && hasFlag(argv[2:], "--all")
}

func runCardPromoteAll(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, []string{"book", "board"}, []string{"all", "dry-run"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref := f.get("board")
	if ref == "" && len(f.pos) > 0 {
		ref = f.pos[0]
	}
	if ref == "" {
		return emit(stdout, stderr, f.json, nil, usageErr("uso: lumi card promote --all <livro>/<quadro> [--dry-run]"), nil)
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, true)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	res, _, cerr := runOp("board.read", map[string]any{}, t)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	var bv struct {
		Lanes []struct {
			Title string `json:"title"`
			Cards []struct {
				Addr map[string]any `json:"addr"`
				Text string         `json:"text"`
			} `json:"cards"`
		} `json:"lanes"`
	}
	_ = reJSON(res, &bv)
	var calls []map[string]any
	var titles []string
	for _, l := range bv.Lanes {
		for _, c := range l.Cards {
			if !promotable(c.Text) {
				continue
			}
			calls = append(calls, map[string]any{"board": t.rel, "card": c.Addr})
			first, _, _ := strings.Cut(c.Text, "\n")
			titles = append(titles, l.Title+" › "+strings.TrimSpace(first))
		}
	}
	data := map[string]any{"book": t.bookName(), "board": t.rel, "count": len(calls), "cards": titles}
	if len(calls) == 0 || f.bools["dry-run"] {
		return emit(stdout, stderr, f.json, data, nil, func(w io.Writer) {
			if len(calls) == 0 {
				fmt.Fprintln(w, "nenhum cartão para converter (todos já apontam para notas)")
				return
			}
			fmt.Fprintf(w, "%d cartões viram issues:\n", len(calls))
			for _, s := range titles {
				fmt.Fprintf(w, "  %s\n", s)
			}
		})
	}
	reg := opsreg.Load()
	o, _ := reg.Op("card.promote")
	for _, c := range calls {
		if err := reg.Validate(o, c); err != nil {
			return emit(stdout, stderr, f.json, nil, newCliErr("invalid_args", err.Error(), nil), nil)
		}
	}
	inv := &opInvocation{op: o, args: calls[0], more: calls[1:]}
	resp, cerr := executeInvocation(inv, t)
	var notes []string
	if resp != nil {
		for _, r := range resp.Results {
			var out struct {
				Note string `json:"note"`
			}
			_ = reJSON(r.Result, &out)
			if out.Note != "" {
				notes = append(notes, out.Note)
			}
		}
		if resp.ChangesetID != "" {
			data["changeset_id"] = resp.ChangesetID
		}
	}
	data["notes"] = notes
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) {
		if cerr != nil {
			return
		}
		fmt.Fprintf(w, "%d cartões convertidos em issues:\n", len(notes))
		for _, n := range notes {
			fmt.Fprintf(w, "  %s\n", n)
		}
		if resp != nil && resp.ChangesetID != "" {
			fmt.Fprintf(w, "desfazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

// promotable: a card whose first line has a title and links no note
// (wikilinks and internal markdown links already point at one).
func promotable(text string) bool {
	first, _, _ := strings.Cut(text, "\n")
	if strings.TrimSpace(first) == "" {
		return false
	}
	for _, l := range ops.ScanLinks(first, 0) {
		if l.Wiki {
			return false
		}
		d := strings.TrimSpace(strings.Trim(l.Dest, "<>"))
		if d != "" && !strings.Contains(d, "://") && !strings.HasPrefix(d, "mailto:") && !strings.HasPrefix(d, "#") {
			return false
		}
	}
	return true
}
