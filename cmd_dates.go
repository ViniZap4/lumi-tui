package main

// Dates on the command line (docs/SPEC-DATES.md §7):
//
//	lumi agenda [--days N] [--from D] [--book B] [--done] [--undated] [--json] [--watch]
//	lumi remind list [--days N] [--book B] [--json]
//	lumi daily [data] [--book B] [--template T] [--json]
//	lumi date set <livro>/<nota> <campo> <valor|nenhum> [--line N | --match TEXTO | --node ID | --note] [--json]
//	lumi calendar token create --book B [--book B2 …] [--name N] [--json]
//	lumi calendar token list [--book B | --server URL] [--json]
//	lumi calendar token revoke <id> [--book B | --server URL]
//
// Everything goes through the registry ops (agenda.read, daily.open,
// date.set): the server executor for bound books, the go/ops planners for
// local ones, which read the daily setting from <livro>/.lumi/book.yaml.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

// datesNow is the clock of the dates commands (tests pin it).
var datesNow = time.Now

// ---- local book settings ----------------------------------------------------

// localBookSettings is <book>/.lumi/book.yaml (the shape of the server's
// GET /api/vaults/:vault/settings).
type localBookSettings struct {
	Timezone string `yaml:"timezone,omitempty"`
	Daily    *struct {
		Folder   string `yaml:"folder"`
		Format   string `yaml:"format,omitempty"`
		Template string `yaml:"template,omitempty"`
	} `yaml:"daily,omitempty"`
}

// localDaily reads the daily setting of a local book (nil = defaults).
func localDaily(root string) *ops.DailyConfig {
	if root == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	if err != nil {
		return nil
	}
	var s localBookSettings
	if yaml.Unmarshal(b, &s) != nil || s.Daily == nil {
		return nil
	}
	return &ops.DailyConfig{Folder: s.Daily.Folder, Format: s.Daily.Format, Template: s.Daily.Template}
}

// ---- running ops ------------------------------------------------------------

// runOp executes one registry op against a target and returns its result.
func runOp(name string, args map[string]any, tgt *opTarget) (any, *opResponse, *cliErr) {
	o, ok := opsreg.Load().Op(name)
	if !ok {
		return nil, nil, newCliErr("unknown_op", name, nil)
	}
	inv := &opInvocation{op: o, args: args}
	if err := opsreg.Load().Validate(o, args); err != nil {
		return nil, nil, newCliErr("invalid_args", err.Error(), map[string]any{"op": name})
	}
	resp, cerr := executeInvocation(inv, tgt)
	if cerr != nil {
		return nil, resp, cerr
	}
	if resp == nil || len(resp.Results) == 0 {
		return nil, resp, newCliErr("internal", "resposta vazia", nil)
	}
	return resp.Results[0].Result, resp, nil
}

func reJSON(in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// ---- date words ---------------------------------------------------------------

var (
	reRelDays = regexp.MustCompile(`^([+-])(\d{1,3})d$`)
	reDM      = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})(?:/(\d{4}))?$`)
)

// parseDateWord reads hoje, amanhã, ontem, +Nd/-Nd, DD/MM[/AAAA] or
// AAAA-MM-DD relative to today.
func parseDateWord(s string, today time.Time) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	day := func(t time.Time) (string, bool) { return t.Format("2006-01-02"), true }
	switch s {
	case "hoje", "today":
		return day(today)
	case "amanhã", "amanha", "tomorrow":
		return day(today.AddDate(0, 0, 1))
	case "ontem", "yesterday":
		return day(today.AddDate(0, 0, -1))
	}
	if m := reRelDays.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[2])
		if m[1] == "-" {
			n = -n
		}
		return day(today.AddDate(0, 0, n))
	}
	if m := reDM.FindStringSubmatch(s); m != nil {
		y := today.Year()
		if m[3] != "" {
			y, _ = strconv.Atoi(m[3])
		}
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		v := fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
		return v, ops.ValidDate(v)
	}
	if ops.ValidDate(s) {
		return s, true
	}
	return "", false
}

// ---- agenda ------------------------------------------------------------------------

type agendaItem struct {
	Book   string `json:"book"`
	BookID string `json:"book_id"`
	NoteID string `json:"note_id,omitempty"`
	// LinkedNote: the note a task or card stands for (a promoted item,
	// SPEC-DATES §3.2; its own agenda item is folded into this one).
	// Declared here, not read from ops.AgendaItem, so the CLI builds
	// against any lumi-spec: items always pass through JSON.
	LinkedNote   string `json:"linked_note,omitempty"`
	LinkedNoteID string `json:"linked_note_id,omitempty"`
	ops.AgendaItem
}

type agendaFlags struct {
	days    int
	from    string
	books   []string
	done    bool
	undated bool
	json    bool
	watch   bool
	account string
}

func parseAgendaFlags(args []string, allowWatch bool) (*agendaFlags, []string, *cliErr) {
	f := &agendaFlags{days: 7}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, has := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !strings.HasPrefix(a, "--") {
			rest = append(rest, a)
			continue
		}
		next := func() (string, *cliErr) {
			if has {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", usageErr("--%s precisa de um valor", name)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "json":
			f.json = true
		case "done":
			f.done = true
		case "undated":
			f.undated = true
		case "watch":
			if !allowWatch {
				return nil, nil, usageErr("opção desconhecida --watch")
			}
			f.watch = true
		case "days", "from", "book", "account":
			v, err := next()
			if err != nil {
				return nil, nil, err
			}
			switch name {
			case "days":
				n, perr := strconv.Atoi(v)
				if perr != nil || n < 1 || n > 366 {
					return nil, nil, usageErr("--days vai de 1 a 366")
				}
				f.days = n
			case "from":
				f.from = v
			case "book":
				f.books = append(f.books, v)
			case "account":
				f.account = v
			}
		default:
			return nil, nil, usageErr("opção desconhecida --%s", name)
		}
	}
	return f, rest, nil
}

// agendaTargets: the named books, else every book usable here (local with
// a folder, or bound with a complete binding).
func agendaTargets(names []string) ([]*opTarget, *cliErr) {
	if len(names) > 0 {
		var out []*opTarget
		for _, n := range names {
			t, cerr := resolveOpTarget(n, "", false)
			if cerr != nil {
				return nil, cerr
			}
			out = append(out, t)
		}
		return out, nil
	}
	st, err := books.Open()
	if err != nil {
		return nil, newCliErr("internal", "books.yaml: "+err.Error(), nil)
	}
	var out []*opTarget
	for i := range st.Registry.Books {
		b := st.Registry.Books[i]
		if b.IncompleteBinding() || (!b.IsBound() && b.AbsPath() == "") {
			continue
		}
		bb := b
		out = append(out, &opTarget{book: &bb, root: bb.AbsPath()})
	}
	if len(out) == 0 {
		return nil, newCliErr("not_found", "nenhum livro neste terminal (lumi books list)", nil)
	}
	return out, nil
}

// collectAgenda runs agenda.read on each target and merges the items in
// the planner's order (date, time, book, note, position).
func collectAgenda(tgts []*opTarget, args map[string]any, stderr io.Writer) ([]agendaItem, *cliErr) {
	var all []agendaItem
	var firstErr *cliErr
	ok := 0
	for _, t := range tgts {
		res, _, cerr := runOp("agenda.read", args, t)
		if cerr != nil {
			fmt.Fprintf(stderr, "aviso: %s: %s\n", t.bookName(), cerr.MessagePT)
			if firstErr == nil {
				firstErr = cerr
			}
			continue
		}
		ok++
		var out struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := reJSON(res, &out); err != nil {
			continue
		}
		for _, raw := range out.Items {
			var it agendaItem
			if json.Unmarshal(raw, &it) != nil {
				continue
			}
			it.Book, it.BookID = t.bookName(), ""
			if t.book != nil {
				it.BookID = t.book.ID
			}
			all = append(all, it)
		}
	}
	if ok == 0 && firstErr != nil {
		return nil, firstErr
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if (a.Date == "") != (b.Date == "") {
			return a.Date != ""
		}
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Time != b.Time {
			return a.Time < b.Time
		}
		if a.Book != b.Book {
			return a.Book < b.Book
		}
		if a.Note != b.Note {
			return a.Note < b.Note
		}
		return a.Order < b.Order
	})
	return all, nil
}

// agendaSection files an item under the agenda's pt-BR sections
// (SPEC-DATES §7). Atrasadas is the planner's overdue flag only (undone,
// due before today). An item filed before today that is not overdue is a
// span still running (start or date ≤ today ≤ end or due: a sprint, a
// trip) under "Em andamento", else a past item (done, with --done, or a
// past date without a due) under "Anteriores".
func agendaSection(it agendaItem, today string) string {
	switch {
	case it.Date == "":
		return "Sem data"
	case it.Overdue:
		return "Atrasadas"
	case it.Date < today:
		if end := agendaSpanEnd(it); end != "" && end[:10] >= today {
			return "Em andamento"
		}
		return "Anteriores"
	case it.Date == today:
		return "Hoje"
	}
	t, _ := time.Parse("2006-01-02", today)
	if it.Date == t.AddDate(0, 0, 1).Format("2006-01-02") {
		return "Amanhã"
	}
	if it.Date <= t.AddDate(0, 0, 7).Format("2006-01-02") {
		return "Próximos 7 dias"
	}
	return "Mais tarde"
}

// agendaSpanEnd is the end of an item's span (end, else due), or "".
func agendaSpanEnd(it agendaItem) string {
	if it.End != "" {
		return it.End
	}
	return it.Due
}

var sectionOrder = []string{"Anteriores", "Atrasadas", "Hoje", "Em andamento", "Amanhã", "Próximos 7 dias", "Mais tarde", "Sem data"}

func writeAgenda(w io.Writer, items []agendaItem, today string) {
	if len(items) == 0 {
		fmt.Fprintln(w, "Nada na agenda.")
		return
	}
	groups := map[string][]agendaItem{}
	for _, it := range items {
		s := agendaSection(it, today)
		groups[s] = append(groups[s], it)
	}
	first := true
	for _, s := range sectionOrder {
		g := groups[s]
		if len(g) == 0 {
			continue
		}
		if !first {
			fmt.Fprintln(w)
		}
		first = false
		fmt.Fprintf(w, "%s\n", s)
		for _, it := range g {
			fmt.Fprintln(w, "  "+agendaLine(it, s))
		}
	}
}

func agendaLine(it agendaItem, section string) string {
	box := "[ ]"
	switch {
	case it.Status != nil:
		box = "[" + it.Status.Symbol + it.Status.Modifier + "]"
	case it.Done:
		box = "[x]"
	case it.Kind == "note" || it.Kind == "daily":
		box = " · "
	}
	var b strings.Builder
	b.WriteString(box + " ")
	switch {
	case section == "Em andamento":
		b.WriteString(it.Date[5:10] + "→" + agendaSpanEnd(it)[5:10] + " ")
	case section != "Hoje" && section != "Amanhã" && it.Date != "":
		b.WriteString(it.Date[5:] + " ")
	}
	if it.Time != "" {
		b.WriteString(it.Time + " ")
	}
	b.WriteString(it.Title)
	var chips []string
	if it.Status != nil && it.Status.Type == ops.StatusInProgress {
		chips = append(chips, "em andamento")
	}
	if it.Priority != "" {
		chips = append(chips, it.Priority)
	}
	if it.Recurrence != "" {
		chips = append(chips, "🔁 "+it.Recurrence)
	}
	if it.Remind != "" {
		chips = append(chips, "🔔 "+it.Remind)
	}
	for _, t := range it.Tags {
		chips = append(chips, "#"+t)
	}
	if len(chips) > 0 {
		b.WriteString("  " + strings.Join(chips, " "))
	}
	src := it.Book + " › " + strings.TrimSuffix(it.Note, ".md")
	if it.Lane != "" {
		src += " › " + it.Lane
	}
	b.WriteString("  — " + src)
	if it.LinkedNote != "" {
		b.WriteString("  ↗ " + strings.TrimSuffix(it.LinkedNote, ".md"))
	}
	return b.String()
}

func runAgendaCmd(args []string, stdout, stderr io.Writer) int {
	if hasFlag(args, "-h") || hasFlag(args, "--help") {
		fmt.Fprint(stdout, datesUsage)
		return 0
	}
	f, rest, cerr := parseAgendaFlags(args, true)
	jsonOut := hasFlag(args, "--json")
	if cerr == nil && len(rest) > 0 {
		cerr = usageErr("argumentos sobrando: %s", strings.Join(rest, " "))
	}
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	tgts, cerr := agendaTargets(f.books)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	if f.watch {
		return watchReminders(tgts, f, stdout, stderr)
	}
	now := datesNow()
	today := now.Format("2006-01-02")
	from := today
	if f.from != "" {
		v, ok := parseDateWord(f.from, now)
		if !ok {
			return emit(stdout, stderr, f.json, nil, usageErr("--from: data inválida %q", f.from), nil)
		}
		from = v
	}
	ft, _ := time.Parse("2006-01-02", from)
	to := ft.AddDate(0, 0, f.days-1).Format("2006-01-02")
	q := map[string]any{"from": from, "to": to}
	if f.done {
		q["done"] = true
	}
	if f.undated {
		q["undated"] = true
	}
	items, cerr := collectAgenda(tgts, q, stderr)
	data := map[string]any{"from": from, "to": to, "today": today, "items": items}
	if items == nil {
		data["items"] = []agendaItem{}
	}
	return emit(stdout, stderr, f.json, data, cerr, func(w io.Writer) { writeAgenda(w, items, today) })
}

// ---- reminders ------------------------------------------------------------------

// remindAt is an item's reminder as a local time (date-only → 09:00).
func remindAt(it agendaItem, loc *time.Location) (time.Time, bool) {
	if it.Remind == "" {
		return time.Time{}, false
	}
	s := it.Remind
	if len(s) == 10 {
		s += " 09:00"
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	return t, err == nil
}

// dueReminders: undone items whose reminder falls in (after, upTo].
func dueReminders(items []agendaItem, after, upTo time.Time) []agendaItem {
	var out []agendaItem
	for _, it := range items {
		if it.Done {
			continue
		}
		if t, ok := remindAt(it, upTo.Location()); ok && t.After(after) && !t.After(upTo) {
			out = append(out, it)
		}
	}
	return out
}

func runRemindCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "list" {
		fmt.Fprint(stderr, datesUsage)
		return 2
	}
	f, rest, cerr := parseAgendaFlags(args[1:], false)
	jsonOut := hasFlag(args, "--json")
	if cerr == nil && len(rest) > 0 {
		cerr = usageErr("argumentos sobrando: %s", strings.Join(rest, " "))
	}
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	tgts, cerr := agendaTargets(f.books)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	now := datesNow()
	from := now.Format("2006-01-02")
	to := now.AddDate(0, 0, f.days).Format("2006-01-02")
	items, cerr := collectAgenda(tgts, map[string]any{"from": from, "to": to, "overdue": false}, stderr)
	var rs []agendaItem
	for _, it := range items {
		if t, ok := remindAt(it, now.Location()); ok && !it.Done && !t.Before(now.Truncate(time.Minute)) {
			rs = append(rs, it)
		}
	}
	sort.SliceStable(rs, func(i, j int) bool {
		a, _ := remindAt(rs[i], now.Location())
		b, _ := remindAt(rs[j], now.Location())
		return a.Before(b)
	})
	if rs == nil {
		rs = []agendaItem{}
	}
	return emit(stdout, stderr, f.json, map[string]any{"reminders": rs}, cerr, func(w io.Writer) {
		if len(rs) == 0 {
			fmt.Fprintln(w, "Nenhum lembrete.")
			return
		}
		for _, it := range rs {
			t, _ := remindAt(it, now.Location())
			fmt.Fprintf(w, "🔔 %s  %s  — %s › %s\n", t.Format("02/01 15:04"), it.Title, it.Book, strings.TrimSuffix(it.Note, ".md"))
		}
	})
}

// watchReminders polls the agenda every 30 s and prints each reminder
// once when it comes due (lumi agenda --watch). Ctrl-C ends it.
func watchReminders(tgts []*opTarget, f *agendaFlags, stdout, stderr io.Writer) int {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	if !f.json {
		fmt.Fprintln(stderr, "lumi: vigiando lembretes (Ctrl-C para sair)…")
	}
	last := datesNow().Add(-time.Minute)
	seen := map[string]bool{}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		now := datesNow()
		day := now.Format("2006-01-02")
		items, _ := collectAgenda(tgts, map[string]any{"from": now.AddDate(0, 0, -1).Format("2006-01-02"), "to": day, "overdue": false}, io.Discard)
		for _, it := range dueReminders(items, last, now) {
			key := it.BookID + "|" + it.Note + "|" + it.Title + "|" + it.Remind
			if seen[key] {
				continue
			}
			seen[key] = true
			if f.json {
				printCompact(stdout, map[string]any{"reminder": it})
			} else {
				t, _ := remindAt(it, now.Location())
				fmt.Fprintf(stdout, "\a🔔 %s  %s  — %s › %s\n", t.Format("15:04"), it.Title, it.Book, strings.TrimSuffix(it.Note, ".md"))
			}
		}
		last = now
		select {
		case <-stop:
			return 0
		case <-tick.C:
		}
	}
}

func printCompact(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// ---- daily ------------------------------------------------------------------------

func runDailyCmd(args []string, stdout, stderr io.Writer) int {
	if hasFlag(args, "-h") || hasFlag(args, "--help") {
		fmt.Fprint(stdout, datesUsage)
		return 0
	}
	jsonOut := hasFlag(args, "--json")
	var book, template, dateWord string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--json":
		case a == "--book" || a == "--template":
			if i+1 >= len(args) {
				return emit(stdout, stderr, jsonOut, nil, usageErr("%s precisa de um valor", a), nil)
			}
			i++
			if a == "--book" {
				book = args[i]
			} else {
				template = args[i]
			}
		case strings.HasPrefix(a, "--"):
			return emit(stdout, stderr, jsonOut, nil, usageErr("opção desconhecida %s", a), nil)
		case dateWord == "":
			dateWord = a
		default:
			return emit(stdout, stderr, jsonOut, nil, usageErr("argumentos sobrando: %s", a), nil)
		}
	}
	now := datesNow()
	date := now.Format("2006-01-02")
	if dateWord != "" {
		v, ok := parseDateWord(dateWord, now)
		if !ok {
			return emit(stdout, stderr, jsonOut, nil, usageErr("data inválida %q (hoje, amanhã, ontem, +3d, 25/12, 2026-12-25)", dateWord), nil)
		}
		date = v
	}
	t, cerr := resolveOpTarget(book, "", false)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	a := map[string]any{"date": date}
	if template != "" {
		a["template"] = template
	}
	res, resp, cerr := runOp("daily.open", a, t)
	var out struct {
		Path    string `json:"path"`
		Date    string `json:"date"`
		Created bool   `json:"created"`
	}
	_ = reJSON(res, &out)
	data := map[string]any{"book": t.bookName(), "path": out.Path, "date": out.Date, "created": out.Created}
	if resp != nil && resp.ChangesetID != "" {
		data["changeset_id"] = resp.ChangesetID
	}
	// The file on this device: a local book's always; a bound book's only
	// once the sync has brought it here (the note lives on the server,
	// named by its book path and, when this device knows it, its id).
	if t.root != "" && out.Path != "" {
		f := filepath.Join(t.root, filepath.FromSlash(out.Path))
		if _, err := os.Stat(f); err == nil || !t.remote() {
			data["file"] = f
		}
	}
	if t.remote() && out.Path != "" {
		if id := boundNoteID(*t.book, out.Path); id != "" {
			data["note_id"] = id
		}
	}
	return emit(stdout, stderr, jsonOut, data, cerr, func(w io.Writer) {
		if out.Path == "" {
			return
		}
		verb := "nota do dia"
		if out.Created {
			verb = "nota do dia criada"
		}
		fmt.Fprintf(w, "%s: %s/%s\n", verb, t.bookName(), out.Path)
		if f, ok := data["file"].(string); ok {
			fmt.Fprintln(w, f)
		} else if t.remote() {
			line := "no servidor (abrir: lumi open " + quote(t.bookName()+"/"+strings.TrimSuffix(out.Path, ".md")) + ")"
			if id, ok := data["note_id"].(string); ok {
				line += " · id " + id
			}
			fmt.Fprintln(w, line)
		}
	})
}

// ---- date set ------------------------------------------------------------------------

var dateFieldsPT = map[string]string{
	"due": "due", "prazo": "due", "vence": "due", "scheduled": "scheduled", "agendado": "scheduled",
	"start": "start", "inicio": "start", "início": "start", "end": "end", "fim": "end", "date": "date", "data": "date",
	"time": "time", "hora": "time", "remind": "remind", "lembrete": "remind", "recurrence": "recurrence", "repetir": "recurrence",
}

func runDateCmd(args []string, stdout, stderr io.Writer) int {
	jsonOut := hasFlag(args, "--json")
	if len(args) == 0 || args[0] != "set" || hasFlag(args, "-h") || hasFlag(args, "--help") {
		fmt.Fprint(stdout, datesUsage)
		if len(args) == 0 || args[0] != "set" {
			return 2
		}
		return 0
	}
	var pos []string
	var line int
	var match, node string
	noteTarget := false
	for i := 1; i < len(args); i++ {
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
		case "--note":
			noteTarget = true
		case "--line", "--match", "--node":
			v, ok := val()
			if !ok {
				return emit(stdout, stderr, jsonOut, nil, usageErr("%s precisa de um valor", a), nil)
			}
			switch a {
			case "--line":
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 {
					return emit(stdout, stderr, jsonOut, nil, usageErr("--line é um número de linha (1, 2, …)"), nil)
				}
				line = n
			case "--match":
				match = v
			case "--node":
				node = v
			}
		default:
			if strings.HasPrefix(a, "--") {
				return emit(stdout, stderr, jsonOut, nil, usageErr("opção desconhecida %s", a), nil)
			}
			pos = append(pos, a)
		}
	}
	if len(pos) < 3 {
		return emit(stdout, stderr, jsonOut, nil, usageErr("uso: lumi date set <livro>/<nota> <campo> <valor|nenhum> [--line N | --match TEXTO | --node ID | --note]"), nil)
	}
	field, ok := dateFieldsPT[strings.ToLower(pos[1])]
	if !ok {
		return emit(stdout, stderr, jsonOut, nil, usageErr("campo %q: due, scheduled, start, end, date, time, remind ou recurrence", pos[1]), nil)
	}
	raw := strings.Join(pos[2:], " ")
	var value any
	now := datesNow()
	switch low := strings.ToLower(raw); {
	case low == "nenhum" || low == "none" || low == "-" || low == "null":
		value = nil
	case field == "recurrence" || field == "time":
		value = raw
	case field == "remind":
		d, rest, _ := strings.Cut(raw, " ")
		v, ok := parseDateWord(d, now)
		if !ok {
			return emit(stdout, stderr, jsonOut, nil, usageErr("lembrete: data inválida %q", d), nil)
		}
		value = strings.TrimSpace(v + " " + rest)
	default:
		v, ok := parseDateWord(raw, now)
		if !ok {
			return emit(stdout, stderr, jsonOut, nil, usageErr("data inválida %q (hoje, amanhã, +3d, 25/12, 2026-12-25)", raw), nil)
		}
		value = v
	}
	t, cerr := resolveOpTarget("", pos[0], true)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	target, cerr := dateTarget(t, line, match, node, noteTarget)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	o, _ := opsreg.Load().Op("date.set")
	inv := &opInvocation{op: o, args: map[string]any{"target": target, "field": field, "value": value}, jsonOut: jsonOut}
	if err := opsreg.Load().Validate(o, inv.args); err != nil {
		return emit(stdout, stderr, jsonOut, nil, newCliErr("invalid_args", err.Error(), nil), nil)
	}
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

// dateTarget resolves the item a `lumi date set` names: the note itself,
// a canvas node, or a task (markdown) / card (board) by line or text.
func dateTarget(t *opTarget, line int, match, node string, note bool) (map[string]any, *cliErr) {
	switch {
	case note:
		return map[string]any{"note": true}, nil
	case node != "":
		return map[string]any{"node": node}, nil
	case line == 0 && match == "":
		return nil, usageErr("diga qual item: --line N, --match TEXTO, --node ID (canvas) ou --note")
	}
	res, _, cerr := runOp("note.read", map[string]any{}, t)
	if cerr != nil {
		return nil, cerr
	}
	var nr struct {
		Kind string `json:"kind"`
	}
	_ = reJSON(res, &nr)
	low := strings.ToLower(match)
	if nr.Kind == "board" {
		if line > 0 {
			return nil, usageErr("em quadros use --match TEXTO")
		}
		res, _, cerr := runOp("board.read", map[string]any{}, t)
		if cerr != nil {
			return nil, cerr
		}
		var b struct {
			Lanes []struct {
				Cards []struct {
					Addr map[string]any `json:"addr"`
					Text string         `json:"text"`
				} `json:"cards"`
			} `json:"lanes"`
		}
		_ = reJSON(res, &b)
		var hits []map[string]any
		for _, l := range b.Lanes {
			for _, c := range l.Cards {
				if strings.Contains(strings.ToLower(c.Text), low) {
					hits = append(hits, c.Addr)
				}
			}
		}
		return pickOne(hits, match)
	}
	if nr.Kind == "canvas" {
		return nil, usageErr("em canvas use --node ID (lumi op canvas.read)")
	}
	res, _, cerr = runOp("note.outline", map[string]any{}, t)
	if cerr != nil {
		return nil, cerr
	}
	var ol struct {
		Tasks []struct {
			Addr map[string]any `json:"addr"`
			Text string         `json:"text"`
			Line int            `json:"line"`
		} `json:"tasks"`
	}
	_ = reJSON(res, &ol)
	var hits []map[string]any
	for _, tk := range ol.Tasks {
		if (line > 0 && tk.Line == line) || (line == 0 && strings.Contains(strings.ToLower(tk.Text), low)) {
			hits = append(hits, tk.Addr)
		}
	}
	what := match
	if line > 0 {
		what = "linha " + strconv.Itoa(line)
	}
	return pickOne(hits, what)
}

func pickOne(hits []map[string]any, what string) (map[string]any, *cliErr) {
	switch len(hits) {
	case 0:
		return nil, newCliErr("stale_address", "nenhuma tarefa ou cartão em "+quote(what), nil)
	case 1:
		a := hits[0]
		if id, _ := a["id"].(string); id == "" {
			delete(a, "id")
		}
		return a, nil
	}
	return nil, newCliErr("ambiguous", fmt.Sprintf("%d itens correspondem a %s; seja mais específico", len(hits), quote(what)), nil)
}

// ---- calendar tokens ---------------------------------------------------------------

type calendarView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Books      []string   `json:"books"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

func runCalendarCmd(args []string, stdout, stderr io.Writer) int {
	jsonOut := hasFlag(args, "--json")
	if len(args) < 2 || args[0] != "token" {
		fmt.Fprint(stderr, datesUsage)
		return 2
	}
	verb := args[1]
	o := &aiOpts{}
	var name string
	var bookRefs, rest []string
	for i := 2; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--json":
		case "--book", "--name", "--server", "--account":
			if i+1 >= len(args) {
				return emit(stdout, stderr, jsonOut, nil, usageErr("%s precisa de um valor", a), nil)
			}
			i++
			switch a {
			case "--book":
				bookRefs = append(bookRefs, args[i])
			case "--name":
				name = args[i]
			case "--server":
				o.server = args[i]
			case "--account":
				o.account = args[i]
			}
		default:
			if strings.HasPrefix(a, "--") {
				return emit(stdout, stderr, jsonOut, nil, usageErr("opção desconhecida %s", a), nil)
			}
			rest = append(rest, a)
		}
	}
	var bs []*books.Book
	for _, r := range bookRefs {
		b, cerr := aiBook(r)
		if cerr != nil {
			if cerr.Code == "usage" {
				cerr = usageErr("o livro %s é local: o calendário ICS é servido pelo servidor do livro", quote(r))
			}
			return emit(stdout, stderr, jsonOut, nil, cerr, nil)
		}
		bs = append(bs, b)
	}
	s, cerr := aiSessionFor(o, bs)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	names := bookNames()
	switch verb {
	case "create":
		if len(bs) == 0 {
			return emit(stdout, stderr, jsonOut, nil, usageErr("diga os livros: --book B [--book B2]"), nil)
		}
		ids := make([]string, len(bs))
		for i, b := range bs {
			ids[i] = b.VaultID
		}
		var out struct {
			Token    string       `json:"token"`
			Path     string       `json:"path"`
			Calendar calendarView `json:"calendar"`
		}
		if cerr := aiCall(s, http.MethodPost, "/api/calendars", map[string]any{"name": name, "books": ids}, &out); cerr != nil {
			return emit(stdout, stderr, jsonOut, nil, cerr, nil)
		}
		feed := strings.TrimRight(s.server, "/") + out.Path
		data := map[string]any{"url": feed, "webcal": webcalURL(feed), "calendar": out.Calendar}
		return emit(stdout, stderr, jsonOut, data, nil, func(w io.Writer) {
			fmt.Fprintf(w, "calendário %q criado (%s)\n", out.Calendar.Name, out.Calendar.Prefix+"…")
			fmt.Fprintln(w, "assine esta URL no Calendário da Apple, Google ou Outlook (ela não aparece de novo):")
			fmt.Fprintln(w, "  "+feed)
			fmt.Fprintln(w, "  "+webcalURL(feed))
		})
	case "list":
		var out struct {
			Calendars []calendarView `json:"calendars"`
		}
		if cerr := aiCall(s, http.MethodGet, "/api/calendars", nil, &out); cerr != nil {
			return emit(stdout, stderr, jsonOut, nil, cerr, nil)
		}
		return emit(stdout, stderr, jsonOut, map[string]any{"calendars": out.Calendars}, nil, func(w io.Writer) {
			if len(out.Calendars) == 0 {
				fmt.Fprintln(w, "Nenhum calendário.")
				return
			}
			for _, c := range out.Calendars {
				state := "ativo"
				if c.RevokedAt != nil {
					state = "revogado"
				}
				var bn []string
				for _, id := range c.Books {
					bn = append(bn, nameOrID(names, id))
				}
				fmt.Fprintf(w, "%s  %s  %s…  %s  [%s]\n", c.ID, c.Name, c.Prefix, state, strings.Join(bn, ", "))
			}
		})
	case "revoke":
		if len(rest) != 1 {
			return emit(stdout, stderr, jsonOut, nil, usageErr("uso: lumi calendar token revoke <id>"), nil)
		}
		if cerr := aiCall(s, http.MethodDelete, "/api/calendars/"+rest[0], nil, nil); cerr != nil {
			return emit(stdout, stderr, jsonOut, nil, cerr, nil)
		}
		return emit(stdout, stderr, jsonOut, map[string]any{"revoked": rest[0]}, nil, func(w io.Writer) {
			fmt.Fprintln(w, "calendário revogado: a URL parou de funcionar")
		})
	}
	return emit(stdout, stderr, jsonOut, nil, usageErr("lumi calendar token create|list|revoke"), nil)
}

func webcalURL(u string) string {
	if i := strings.Index(u, "://"); i > 0 {
		return "webcal" + u[i:]
	}
	return u
}

const datesUsage = `Datas, agenda e lembretes:
  lumi agenda [--days N] [--from D] [--book B] [--done] [--undated] [--json] [--watch]
  lumi remind list [--days N] [--book B] [--json]
  lumi daily [data] [--book B] [--template T] [--json]
  lumi date set <livro>/<nota> <campo> <valor|nenhum> [--line N | --match TEXTO | --node ID | --note] [--json]
      campos: due, scheduled, start, end, date, time, remind, recurrence
      datas: hoje, amanhã, ontem, +3d, 25/12, 2026-12-25
  lumi calendar token create --book B [--book B2] [--name N] [--json]
  lumi calendar token list [--server URL] [--json]
  lumi calendar token revoke <id> [--server URL]
`
