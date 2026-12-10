package main

// lumi-cli/1 (SPEC-OPS §13): `lumi op <name>`, the registry's sugar verbs
// (`lumi read`, `lumi card move`, …), `lumi changes` and `lumi undo`.
//
// Bound books run through the server executor (POST /api/vaults/:vault/ops,
// §10) with a fresh ULID idempotency key per call, so retries are safe.
// Local books plan in-process with the canonical go/ops planners and write
// with a lock plus an atomic rename (§10.7, inline frontmatter). Every
// verb takes --json and then prints exactly one JSON document on stdout
// (§13.2); people get text, and errors always go to stderr.

import (
	"encoding/json"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"

	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

// opStdin is where `-` values are read from (tests swap it).
var opStdin io.Reader = os.Stdin

// cliErr is a lumi-cli/1 error: a SPEC-OPS §6 code, or auth / offline /
// usage / internal for failures on this side.
type cliErr struct {
	Code      string         `json:"code"`
	MessagePT string         `json:"message_pt"`
	Details   map[string]any `json:"details,omitempty"`
	// msgEN is the English message when it came from the catalog;
	// MessagePT stays pt-BR for the JSON contract.
	msgEN string
}

func (e *cliErr) Error() string { return e.Code + ": " + e.Human() }

// Human is the message in the interface language. A pt-BR message
// without an English rendering (the server's message_pt, free text)
// falls back to the code's default message in English.
func (e *cliErr) Human() string {
	if i18n.IsPT() {
		return e.MessagePT
	}
	if e.msgEN != "" {
		return e.msgEN
	}
	if en := defaultMessageEN[e.Code]; en != "" {
		return en
	}
	return e.MessagePT
}

// exitFor maps an error code to the §13.1 exit code.
func exitFor(code string) int {
	switch code {
	case "":
		return 0
	case "invalid_args", "immutable_key", "wrong_kind", "unknown_op", "idempotency_mismatch", "usage":
		return 2
	case "auth":
		return 3
	case "not_found":
		return 4
	case "stale_address", "ambiguous", "conflict", "unparseable", "resync_required", "unsupported_model":
		return 5
	case "lineage_changed":
		return 6
	case "offline":
		return 7
	case "forbidden", "mirror_read_only", "sealed_client_only",
		// SPEC-AI §8: every AI 403 exits 8
		"agent_forbidden", "ai_policy_off", "ai_policy_read_only", "ai_consent_required",
		"ai_consent_denied", "confirmation_denied", "confirmation_needs_app", "not_a_terminal":
		return 8
	case "needs_confirmation", "confirmation_pending", "confirmation_expired":
		return 9
	case "rate_limited":
		return 10
	}
	return 1
}

// defaultMessagePT / defaultMessageEN are the default message of each
// error code (i18n/msg_cli_errcodes.go). message_pt in the JSON envelope
// is always the pt-BR one; people read Human().
var defaultMessagePT, defaultMessageEN = func() (pt, en map[string]string) {
	pt, en = map[string]string{}, map[string]string{}
	for code, k := range i18n.ErrCodeKeys {
		pt[code] = i18n.TIn(i18n.PtBR, k)
		en[code] = i18n.TIn(i18n.En, k)
	}
	return pt, en
}()

func newCliErr(code, msg string, details map[string]any) *cliErr {
	if msg == "" {
		msg = defaultMessagePT[code]
		if msg == "" {
			msg = defaultMessagePT["internal"]
			return &cliErr{Code: code, MessagePT: msg, Details: details, msgEN: defaultMessageEN["internal"]}
		}
		return &cliErr{Code: code, MessagePT: msg, Details: details, msgEN: defaultMessageEN[code]}
	}
	return &cliErr{Code: code, MessagePT: msg, Details: details}
}

// newCliErrK is newCliErr with a catalog message (args fill its verbs):
// message_pt in pt-BR, Human() in the interface language.
func newCliErrK(code string, k i18n.Key, details map[string]any, args ...any) *cliErr {
	return &cliErr{Code: code, MessagePT: i18n.TIn(i18n.PtBR, k, args...), Details: details, msgEN: i18n.TIn(i18n.En, k, args...)}
}

// usageErr is a usage error with free text (pt-BR).
func usageErr(format string, a ...any) *cliErr {
	return newCliErr("usage", fmt.Sprintf(format, a...), nil)
}

// usageErrK is a usage error with a catalog message.
func usageErrK(k i18n.Key, a ...any) *cliErr {
	return newCliErrK("usage", k, nil, a...)
}

// opResult is one op's outcome (§10.3).
type opResult struct {
	OK          bool     `json:"ok"`
	Op          string   `json:"op,omitempty"`
	Note        string   `json:"note,omitempty"`
	Notes       []string `json:"notes,omitempty"`
	Result      any      `json:"result,omitempty"`
	Error       *cliErr  `json:"error,omitempty"`
	CRDTEpoch   string   `json:"crdt_epoch,omitempty"`
	StateVector string   `json:"state_vector,omitempty"`
	Edits       any      `json:"edits,omitempty"`
	Inverse     any      `json:"inverse,omitempty"`
	Steps       any      `json:"steps,omitempty"`
	Meta        any      `json:"meta,omitempty"`
}

// opResponse is the executor response (§10.3), also produced locally.
type opResponse struct {
	ChangesetID string     `json:"changeset_id,omitempty"`
	DryRun      bool       `json:"dry_run,omitempty"`
	Local       bool       `json:"local,omitempty"`
	Results     []opResult `json:"results"`
}

// firstFailure is the error of the first failed result (207 → its exit).
func (r *opResponse) firstFailure() *cliErr {
	for _, x := range r.Results {
		if !x.OK {
			if x.Error == nil {
				return newCliErr("internal", "", nil)
			}
			return x.Error
		}
	}
	return nil
}

// emit writes the outcome and returns the exit code. In JSON mode stdout
// gets exactly one envelope; otherwise human prints data to stdout and
// errors to stderr.
func emit(stdout, stderr io.Writer, jsonOut bool, data any, cerr *cliErr, human func(io.Writer)) int {
	if jsonOut {
		env := map[string]any{"ok": cerr == nil}
		if data != nil {
			env["data"] = data
		}
		if cerr != nil {
			env["error"] = cerr
		}
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(env); err != nil {
			return 1
		}
		if cerr != nil {
			fmt.Fprintln(stderr, i18n.T(i18n.CliErrLine, cerr.Code, cerr.Human()))
		}
		return exitFor(errCode(cerr))
	}
	if human != nil {
		human(stdout)
	}
	if cerr != nil {
		fmt.Fprintln(stderr, i18n.T(i18n.CliErrLine, cerr.Code, cerr.Human()))
		if cerr.Details != nil {
			if _, ok := cerr.Details["fresh"]; ok {
				fmt.Fprintln(stderr, i18n.T(i18n.CliOpFreshRead))
			}
			if tok, ok := cerr.Details["confirm_token"].(string); ok {
				fmt.Fprintf(stderr, i18n.T(i18n.CliOpConfirmWith), tok)
			}
		}
	}
	return exitFor(errCode(cerr))
}

func errCode(e *cliErr) string {
	if e == nil {
		return ""
	}
	return e.Code
}

// ---- invocation -------------------------------------------------------

// opInvocation is one parsed `lumi op` / sugar call.
type opInvocation struct {
	op           *opsreg.Op
	args         map[string]any
	book         string
	note         string
	account      string
	confirm      string
	dryRun       bool
	jsonOut      bool
	includeEdits bool
	// more are further calls of the same op in the same request (one
	// changeset): `lumi card promote --all` sends one card.promote per card.
	more []map[string]any
	// linkStyle is ctx.link_style ("markdown" | "wiki"): --link-format,
	// else config.yaml link_format (default markdown).
	linkStyle string
	// auth overrides the credentials for bound books (lumi mcp: an lpk_
	// agent token and the Lumi-Agent-Run header); nil = the TUI session.
	auth *remoteAuth
	// waitConfirm, when set (lumi mcp), is called on 409
	// needs_confirmation for an agent token: it tells the user, waits for
	// a person's decision and returns nil once approved (execRemote then
	// re-sends the same request with the confirm token).
	waitConfirm func(s *opSession, ce *cliErr) *cliErr
}

// primaryArg is the argument a sugar verb's trailing words fill
// (`lumi append inbox comprar pão` → text, `lumi search foo` → query).
var primaryArg = map[string]string{
	"note.append": "text", "task.add": "text", "outline.add": "text", "card.add": "text",
	"lane.add": "title", "search": "query", "note.create": "path", "board.create": "path",
	"canvas.create": "path", "project.create": "path", "project.status": "project",
	"sprint.create": "project", "sprint.plan": "sprint", "sprint.close": "sprint",
	"template.insert":  "template",
	"milestone.create": "name", "epic.create": "name", "issue.create": "title", "roadmap.read": "project",
	"issue.list":   "project",
	"cycle.create": "title", "release.create": "title",
	"comment.add": "body",
}

// parseOpFlags parses the flags shared by `lumi op` and the sugar verbs.
// sugar=true lets trailing words fill the op's primary argument.
func parseOpFlags(reg *opsreg.Registry, o *opsreg.Op, argv []string, sugar bool) (*opInvocation, *cliErr) {
	inv := &opInvocation{op: o, args: map[string]any{}}
	var positional []string
	flagArgs := map[string]any{}
	var rawArgs string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			positional = append(positional, argv[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "--") || a == "-" {
			if strings.HasPrefix(a, "-") && a != "-" && len(a) > 1 && !isNumber(a) {
				return nil, usageErrK(i18n.CliErrUnknownOptQ, a)
			}
			positional = append(positional, a)
			continue
		}
		name, val, hasVal := strings.Cut(a[2:], "=")
		next := func() (string, *cliErr) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(argv) {
				return "", usageErrK(i18n.CliErrDashFlagNeedsValue, name)
			}
			i++
			return argv[i], nil
		}
		switch name {
		case "json":
			inv.jsonOut = true
		case "dry-run":
			inv.dryRun = true
		case "link-format":
			v, err := next()
			if err != nil {
				return nil, err
			}
			if v != config.LinkFormatMarkdown && v != config.LinkFormatWiki {
				return nil, usageErrK(i18n.CliErrLinkFormat)
			}
			inv.linkStyle = v
		case "edits":
			inv.includeEdits = true
		case "frontmatter":
			// lumi links convert <livro> --frontmatter: the one-shot
			// reference migration (SPEC-PROJECTS-V2 §3.4, part frontmatter)
			if o.Name != "links.convert" {
				return nil, usageErrK(i18n.QvCliRefsOnlyFlag)
			}
			flagArgs["part"] = "frontmatter"
		case "book", "account", "note", "args", "confirm":
			v, err := next()
			if err != nil {
				return nil, err
			}
			switch name {
			case "book":
				inv.book = v
			case "account":
				inv.account = v
			case "note":
				inv.note = v
			case "args":
				rawArgs = v
			case "confirm":
				inv.confirm = v
			}
		default:
			pname := strings.ReplaceAll(name, "-", "_")
			p, ok := reg.Property(o, pname)
			if !ok {
				return nil, usageErrK(i18n.CliOpNoSuchArg, o.Name, name, o.Name)
			}
			if isBoolSchema(p.Schema) && !hasVal && (i+1 >= len(argv) || (argv[i+1] != "true" && argv[i+1] != "false")) {
				flagArgs[pname] = true
				continue
			}
			v, err := next()
			if err != nil {
				return nil, err
			}
			x, cerr := flagValue(reg, o, p, v)
			if cerr != nil {
				return nil, cerr
			}
			flagArgs[pname] = x
		}
	}
	if rawArgs != "" {
		if rawArgs == "-" {
			b, err := io.ReadAll(opStdin)
			if err != nil {
				return nil, usageErrK(i18n.CliOpReadArgsStdin, err)
			}
			rawArgs = string(b)
		}
		dec := json.NewDecoder(strings.NewReader(rawArgs))
		dec.UseNumber()
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			return nil, newCliErrK("invalid_args", i18n.CliOpArgsNotObject, nil, err.Error())
		}
		for k, v := range m {
			inv.args[k] = v
		}
	}
	for k, v := range flagArgs {
		inv.args[k] = v
	}
	// links.convert <book>[/<note>] and note move <book>/<from> <to>: the
	// target is split from the book after resolution (linkOpTarget).
	switch o.Name {
	case "links.convert":
		if inv.note == "" && len(positional) == 1 {
			inv.note, positional = positional[0], nil
		}
		if _, ok := inv.args["scope"]; !ok {
			inv.args["scope"] = "book" // "note" once the target names a note
		}
		if inv.args["part"] == "frontmatter" && inv.dryRun {
			inv.args["dry_run"] = true // list every planned rewrite
		}
	case "comment.reply", "comment.edit", "comment.resolve", "comment.reopen", "comment.delete":
		// lumi comment reply <livro>/<nota> c1 texto… · resolve <livro>/<nota> c1
		if inv.note == "" && len(positional) > 0 {
			inv.note, positional = positional[0], positional[1:]
		}
		key := "id"
		if o.Name == "comment.reply" {
			key = "re"
		}
		if _, ok := inv.args[key]; !ok && len(positional) > 0 {
			inv.args[key], positional = strings.TrimPrefix(positional[0], "^"), positional[1:]
		}
		if o.Name == "comment.reply" || o.Name == "comment.edit" {
			if _, ok := inv.args["body"]; !ok && len(positional) > 0 {
				body := strings.Join(positional, " ")
				if body == "-" {
					b, err := io.ReadAll(opStdin)
					if err != nil {
						return nil, usageErrK(i18n.CliErrReadStdin, err)
					}
					body = strings.TrimSuffix(string(b), "\n")
				}
				inv.args["body"], positional = body, nil
			}
		}
	case "note.move":
		if inv.note == "" && len(positional) == 2 {
			inv.note, positional = positional[0], positional[1:]
		}
		if _, ok := inv.args["to"]; !ok && len(positional) == 1 {
			inv.args["to"], positional = positional[0], nil
		}
		if _, ok := inv.args["path"]; !ok && inv.note != "" {
			inv.args["path"] = inv.note // replaced by the resolved path
		}
	case "board.settings.set":
		// lumi board settings set <book>/<note> show-checkboxes true|false
		if inv.note == "" && len(positional) == 3 {
			inv.note, positional = positional[0], positional[1:]
		}
		if _, ok := inv.args["key"]; !ok && len(positional) == 2 {
			inv.args["key"], positional = positional[0], positional[1:]
		}
		if _, ok := inv.args["value"]; !ok && len(positional) == 1 {
			var v any = positional[0]
			if err := json.Unmarshal([]byte(positional[0]), &v); err != nil {
				v = positional[0]
			}
			inv.args["value"], positional = v, nil
		}
	}
	// positionals: the note (note-scope ops), then the primary argument
	if o.Scope == "note" && inv.note == "" && len(positional) > 0 {
		inv.note, positional = positional[0], positional[1:]
	}
	if len(positional) > 0 {
		prim := primaryArg[o.Name]
		switch {
		case prim != "" && sugar:
			if _, set := inv.args[prim]; set {
				return nil, usageErrK(i18n.CliOpGivenTwice, prim)
			}
			v := strings.Join(positional, " ")
			if v == "-" {
				b, err := io.ReadAll(opStdin)
				if err != nil {
					return nil, usageErrK(i18n.CliErrReadStdin, err)
				}
				v = strings.TrimSuffix(string(b), "\n")
			}
			inv.args[prim] = v
		case o.Scope != "note" && inv.book == "" && len(positional) == 1:
			inv.book = positional[0]
		default:
			return nil, usageErrK(i18n.CliOpLeftoverArgs, strings.Join(positional, " "))
		}
	}
	if o.Scope == "note" && inv.note == "" {
		return nil, usageErrK(i18n.CliOpNeedsNote, o.Name, o.Aliases.CLI)
	}
	if err := reg.Validate(o, inv.args); err != nil {
		return nil, newCliErr("invalid_args", err.Error(), map[string]any{"op": o.Name})
	}
	return inv, nil
}

func isNumber(s string) bool { _, err := strconv.ParseFloat(s, 64); return err == nil }

func isBoolSchema(s any) bool {
	m, ok := s.(map[string]any)
	return ok && m["type"] == "boolean"
}

// flagValue turns a flag's text into the argument value: strings stay
// strings; anything else is read as JSON, falling back to the text when
// the schema also takes a string (`--to-lane Feito`). `-` reads stdin.
// `--lines 3-9` is sugar for {"from":3,"to":9}.
func flagValue(reg *opsreg.Registry, o *opsreg.Op, p opsreg.Property, v string) (any, *cliErr) {
	if v == "-" {
		b, err := io.ReadAll(opStdin)
		if err != nil {
			return nil, usageErrK(i18n.CliErrReadStdin, err)
		}
		v = strings.TrimSuffix(string(b), "\n")
	}
	if opsreg.IsStringSchema(p.Schema) {
		return v, nil
	}
	if o.Name == "note.read" && p.Name == "lines" {
		if a, b, ok := strings.Cut(v, "-"); ok {
			from, e1 := strconv.Atoi(strings.TrimSpace(a))
			to, e2 := strconv.Atoi(strings.TrimSpace(b))
			if e1 == nil && e2 == nil {
				return map[string]any{"from": from, "to": to}, nil
			}
		}
	}
	dec := json.NewDecoder(strings.NewReader(v))
	dec.UseNumber()
	var x any
	if err := dec.Decode(&x); err == nil && !dec.More() {
		if reg.ValidateValue(p.Schema, x) == nil || reg.ValidateValue(p.Schema, v) != nil {
			return x, nil
		}
	}
	return v, nil
}

// ---- verbs ----------------------------------------------------------------

func opUsage() string { return i18n.T(i18n.CliUsageOp) }

// runOpCmd is `lumi op …`.
func runOpCmd(args []string, stdout, stderr io.Writer) int {
	reg := opsreg.Load()
	jsonOut := hasFlag(args, "--json")
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, opUsage())
		return 0
	}
	if args[0] == "--list" || args[0] == "list" {
		if jsonOut {
			return emit(stdout, stderr, true, reg.ListJSON(), nil, nil)
		}
		reg.WriteList(stdout)
		return 0
	}
	o, ok := reg.Op(args[0])
	if !ok {
		return emit(stdout, stderr, jsonOut, nil, newCliErrK("unknown_op", i18n.CliOpUnknown, nil, args[0]), nil)
	}
	if hasFlag(args[1:], "-h") || hasFlag(args[1:], "--help") {
		reg.WriteOpHelp(stdout, o)
		return 0
	}
	inv, cerr := parseOpFlags(reg, o, args[1:], true)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	return runInvocation(inv, stdout, stderr)
}

// runSugarCmd is `lumi <alias words> …` (registry aliases.cli).
func runSugarCmd(args []string, stdout, stderr io.Writer) int {
	reg := opsreg.Load()
	jsonOut := hasFlag(args, "--json")
	o, n := reg.ByCLI(args)
	if o == nil {
		var verbs []string
		for _, x := range reg.Sorted() {
			if strings.HasPrefix(x.Aliases.CLI+" ", args[0]+" ") {
				verbs = append(verbs, "lumi "+x.Aliases.CLI)
			}
		}
		sort.Strings(verbs)
		return emit(stdout, stderr, jsonOut, nil, usageErrK(i18n.CliOpIncompleteVerb, strings.Join(verbs, ", ")), nil)
	}
	rest := args[n:]
	if hasFlag(rest, "-h") || hasFlag(rest, "--help") {
		reg.WriteOpHelp(stdout, o)
		return 0
	}
	inv, cerr := parseOpFlags(reg, o, rest, true)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	return runInvocation(inv, stdout, stderr)
}

// runHelpOp is `lumi help op [<name>]`.
func runHelpOp(args []string, stdout, stderr io.Writer) int {
	reg := opsreg.Load()
	if len(args) == 0 {
		fmt.Fprint(stdout, opUsage())
		fmt.Fprintln(stdout)
		reg.WriteList(stdout)
		return 0
	}
	o, ok := reg.Op(args[0])
	if !ok {
		o, _ = reg.ByCLI(args)
	}
	if o == nil {
		fmt.Fprintln(stderr, i18n.T(i18n.CliErrLine, "unknown_op", i18n.T(i18n.CliOpUnknown, strings.Join(args, " "))))
		return 2
	}
	reg.WriteOpHelp(stdout, o)
	return 0
}

func hasFlag(args []string, f string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == f {
			return true
		}
	}
	return false
}

// runInvocation resolves the target and runs the op remotely or locally.
func runInvocation(inv *opInvocation, stdout, stderr io.Writer) int {
	tgt, cerr := resolveOpTarget(inv.book, inv.note, inv.op.Scope == "note" || inv.op.Name == "note.move")
	if cerr != nil {
		return emit(stdout, stderr, inv.jsonOut, nil, cerr, nil)
	}
	resp, cerr := executeInvocation(inv, tgt)
	var data any
	if resp != nil && (len(resp.Results) > 0 || resp.ChangesetID != "") {
		data = resp
	}
	return emit(stdout, stderr, inv.jsonOut, data, cerr, func(w io.Writer) {
		if resp != nil {
			printHuman(w, inv, resp)
		}
	})
}

// executeInvocation runs a parsed op on a resolved target: the server
// executor for bound books, the in-process planners for local ones. It is
// the one execution path of the CLI verbs and of lumi mcp. The error is
// the request's, else the first failed result's (§13.1).
func executeInvocation(inv *opInvocation, tgt *opTarget) (*opResponse, *cliErr) {
	if inv.linkStyle == "" {
		inv.linkStyle = config.Load().LinkFormat
	}
	if cerr := linkOpTarget(inv, tgt); cerr != nil {
		return nil, cerr
	}
	if cerr := resolveMultiPaths(inv, tgt); cerr != nil {
		return nil, cerr
	}
	var resp *opResponse
	var cerr *cliErr
	if tgt.remote() {
		resp, cerr = execRemote(inv, tgt)
	} else {
		resp, cerr = execLocal(inv, tgt)
	}
	if cerr == nil && resp != nil {
		cerr = resp.firstFailure()
	}
	return resp, cerr
}

// ---- human output ---------------------------------------------------------

func printHuman(w io.Writer, inv *opInvocation, resp *opResponse) {
	for _, r := range resp.Results {
		if !r.OK {
			continue
		}
		if inv.op.Name == "links.convert" && inv.args["part"] == "frontmatter" && printRefPaths(w, r.Result, resp.DryRun || inv.dryRun) {
			continue
		}
		switch {
		case resp.DryRun || inv.dryRun:
			fmt.Fprintf(w, i18n.T(i18n.CliOpDryRun), inv.op.Name, firstNonEmpty(r.Note, strings.Join(r.Notes, ", "), "livro"))
			printJSON(w, map[string]any{"edits": r.Edits, "inverse": r.Inverse, "steps": r.Steps, "result": r.Result, "meta": r.Meta})
			continue
		case inv.op.Name == "note.read":
			if m, ok := r.Result.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					fmt.Fprint(w, t)
					if t != "" && !strings.HasSuffix(t, "\n") {
						fmt.Fprintln(w)
					}
					continue
				}
			}
		case inv.op.Name == "board.read":
			if printBoard(w, r.Result) {
				continue
			}
		case inv.op.Name == "note.outline":
			if printOutline(w, r.Result) {
				continue
			}
		case inv.op.Name == "search":
			if printSearch(w, r.Result) {
				continue
			}
		case inv.op.Name == "comment.list":
			if printComments(w, r.Note, r.Result) {
				continue
			}
		case inv.op.Name == "links.convert" || inv.op.Name == "note.move":
			if printLinks(w, inv.op.Name, r.Result) {
				continue
			}
		case inv.op.Name == "template.list":
			if printTemplates(w, r.Result) {
				continue
			}
		case inv.op.Name == "note.create" || inv.op.Name == "task.promote" || inv.op.Name == "card.promote":
			if printCreated(w, inv.op.Name, r.Result) {
				continue
			}
		}
		if !inv.op.Read {
			where := firstNonEmpty(r.Note, strings.Join(r.Notes, ", "))
			line := "ok: " + inv.op.Name
			if where != "" {
				line += " em " + where
			}
			fmt.Fprintln(w, line)
		}
		if r.Result != nil {
			printJSON(w, r.Result)
		}
	}
	if resp.ChangesetID != "" {
		fmt.Fprintf(w, i18n.T(i18n.CliUndoHint), resp.ChangesetID)
	}
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func printJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func compactJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// statusBox is a task or card's checkbox as written: the status marker
// and modifier when the planner reports one (`[!]`, `[/]`, `[x!]`), else
// `[x]` / `[ ]` from checked. A card without a checkbox reads `[ ]`.
func statusBox(checked bool, st *ops.StatusView) string {
	if st != nil && st.Symbol != "" {
		return "[" + st.Symbol + st.Modifier + "]"
	}
	if checked {
		return "[x]"
	}
	return "[ ]"
}

// printBoard renders board.read as lanes with each card's address, ready
// to paste into --card.
func printBoard(w io.Writer, res any) bool {
	var v struct {
		Lanes []struct {
			Title    string `json:"title"`
			Complete bool   `json:"complete"`
			WIP      int    `json:"wip"`
			Cards    []struct {
				Addr    any             `json:"addr"`
				Text    string          `json:"text"`
				Checked bool            `json:"checked"`
				Status  *ops.StatusView `json:"status"`
			} `json:"cards"`
		} `json:"lanes"`
	}
	if b, err := json.Marshal(res); err != nil || json.Unmarshal(b, &v) != nil || v.Lanes == nil {
		return false
	}
	for i, l := range v.Lanes {
		if i > 0 {
			fmt.Fprintln(w)
		}
		extra := ""
		if l.Complete {
			extra += i18n.T(i18n.CliOpLaneComplete)
		}
		if l.WIP > 0 {
			extra += fmt.Sprintf(" · WIP %d", l.WIP)
		}
		fmt.Fprintf(w, "## %s (%d)%s\n", l.Title, len(l.Cards), extra)
		for _, c := range l.Cards {
			box := statusBox(c.Checked, c.Status)
			lines := strings.Split(c.Text, "\n")
			fmt.Fprintf(w, "  %s %s  %s\n", box, lines[0], compactJSON(c.Addr))
			for _, x := range lines[1:] {
				fmt.Fprintf(w, "      %s\n", x)
			}
		}
	}
	return true
}

// printSearch renders search hits as `path:line  text` (grep style); the
// server and the local search share the {hits, truncated?} shape.
func printSearch(w io.Writer, res any) bool {
	var v struct {
		Hits []struct {
			Path  string `json:"path"`
			Title string `json:"title"`
			Line  int    `json:"line"`
			Text  string `json:"text"`
		} `json:"hits"`
		Truncated bool `json:"truncated"`
	}
	if b, err := json.Marshal(res); err != nil || json.Unmarshal(b, &v) != nil || v.Hits == nil {
		return false
	}
	if len(v.Hits) == 0 {
		fmt.Fprintln(w, i18n.T(i18n.CliOpNothingFound))
	}
	for _, h := range v.Hits {
		loc := h.Path
		if h.Line > 0 {
			loc += ":" + strconv.Itoa(h.Line)
		}
		fmt.Fprintf(w, "%s  %s\n", loc, firstNonEmpty(h.Text, h.Title))
	}
	if v.Truncated {
		fmt.Fprintln(w, i18n.T(i18n.CliOpMoreResults))
	}
	return true
}

// printOutline renders note.outline: headings, tasks with addresses,
// links and callouts.
func printOutline(w io.Writer, res any) bool {
	var v struct {
		Headings []struct {
			Level int    `json:"level"`
			Text  string `json:"text"`
			Line  int    `json:"line"`
		} `json:"headings"`
		Tasks []struct {
			Addr    any             `json:"addr"`
			Text    string          `json:"text"`
			Checked bool            `json:"checked"`
			Status  *ops.StatusView `json:"status"`
			Line    int             `json:"line"`
			Depth   int             `json:"depth"`
		} `json:"tasks"`
		Links []struct {
			Target string `json:"target"`
			Kind   string `json:"kind"`
			Line   int    `json:"line"`
		} `json:"links"`
	}
	if b, err := json.Marshal(res); err != nil || json.Unmarshal(b, &v) != nil {
		return false
	}
	if len(v.Headings) > 0 {
		fmt.Fprintln(w, "Títulos:")
		for _, h := range v.Headings {
			fmt.Fprintf(w, "  %4d  %s%s %s\n", h.Line, strings.Repeat("  ", max(0, h.Level-1)), strings.Repeat("#", h.Level), h.Text)
		}
	}
	if len(v.Tasks) > 0 {
		fmt.Fprintln(w, "Tarefas:")
		for _, t := range v.Tasks {
			box := statusBox(t.Checked, t.Status)
			fmt.Fprintf(w, "  %4d  %s%s %s  %s\n", t.Line, strings.Repeat("  ", t.Depth), box, t.Text, compactJSON(t.Addr))
		}
	}
	if len(v.Links) > 0 {
		fmt.Fprintln(w, "Links:")
		for _, l := range v.Links {
			fmt.Fprintf(w, "  %4d  %s (%s)\n", l.Line, l.Target, l.Kind)
		}
	}
	return true
}

// linkOpTarget fills the note of links.convert / note.move from the
// resolved target: `lumi links convert B/nota` converts one note, `lumi
// links convert B` the whole book; `lumi note move B/de para` moves de.
func linkOpTarget(inv *opInvocation, t *opTarget) *cliErr {
	switch inv.op.Name {
	case "links.convert":
		if t.rel != "" {
			inv.args["scope"], inv.args["note"] = "note", t.rel
		} else if inv.args["scope"] == "note" {
			if _, ok := inv.args["note"]; !ok {
				return usageErrK(i18n.CliOpLinksWhichNote)
			}
		}
	case "note.move":
		if t.rel != "" {
			inv.args["path"] = t.rel
		} else if p, _ := inv.args["path"].(string); strings.TrimSpace(p) == "" {
			return usageErrK(i18n.CliOpNoteMoveUsage)
		}
		to, _ := inv.args["to"].(string)
		to = strings.TrimPrefix(strings.TrimSpace(to), "./")
		if to == "" || strings.HasPrefix(to, "/") || strings.HasPrefix(to, "../") || strings.Contains(to, "/../") {
			return usageErrK(i18n.CliOpDestOutside, to)
		}
		inv.args["to"] = to
	}
	return nil
}

// printLinks renders links.convert and note.move results.
func printLinks(w io.Writer, name string, res any) bool {
	var v struct {
		Converted    *int `json:"converted"`
		NotesChanged int  `json:"notes_changed"`
		Skipped      []struct {
			Note   string `json:"note"`
			Line   int    `json:"line"`
			Text   string `json:"text"`
			Reason string `json:"reason"`
		} `json:"skipped"`
		From      string `json:"from"`
		To        string `json:"to"`
		Rewritten []struct {
			Note  string `json:"note"`
			Count int    `json:"count"`
		} `json:"rewritten"`
	}
	if b, err := json.Marshal(res); err != nil || json.Unmarshal(b, &v) != nil {
		return false
	}
	if name == "note.move" {
		n := 0
		for _, r := range v.Rewritten {
			n += r.Count
		}
		fmt.Fprintf(w, i18n.T(i18n.CliOpMoved), v.From, v.To)
		fmt.Fprintln(w, i18n.T(i18n.CliOpInNotes, i18n.N(i18n.CliOpLinksUpdated, n), i18n.N(i18n.CliOpNotesN, len(v.Rewritten))))
		for _, r := range v.Rewritten {
			fmt.Fprintf(w, "  %s (%d)\n", r.Note, r.Count)
		}
		return true
	}
	if v.Converted == nil {
		return false
	}
	fmt.Fprintln(w, i18n.T(i18n.CliOpInNotes, i18n.N(i18n.CliOpLinksConverted, *v.Converted), i18n.N(i18n.CliOpNotesN, v.NotesChanged)))
	if len(v.Skipped) > 0 {
		fmt.Fprintf(w, i18n.T(i18n.CliOpSkippedManual), len(v.Skipped))
		reason := map[string]string{"missing": i18n.T(i18n.CliOpSkipMissing), "ambiguous": i18n.T(i18n.CliOpSkipAmbiguous), "unsupported": i18n.T(i18n.CliOpSkipUnsupported)}
		for _, s := range v.Skipped {
			fmt.Fprintf(w, "  %s:%d  %s  (%s)\n", s.Note, s.Line, s.Text, firstNonEmpty(reason[s.Reason], s.Reason))
		}
	}
	return true
}
