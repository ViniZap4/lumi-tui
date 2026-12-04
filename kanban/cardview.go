package kanban

// What a card SHOWS (port of web lib/kanban/card-view.ts, DESIGN
// "Kanban"): the first line with its metadata tokens lifted out, and
// the tokens as chips (due, scheduled, start, reminder, recurrence,
// priority, tags, estimate, assignees). The tokens come from the
// canonical lumi-ops/1 scanners (ops.ParseTokens, ops.ParseDateTokens),
// so the board and card.setMeta never disagree on what a token is; the
// note text keeps the tokens.

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// Chip kinds.
const (
	ChipDue       = "due"
	ChipScheduled = "scheduled"
	ChipStart     = "start"
	ChipRemind    = "remind"
	ChipRecur     = "recur"
	ChipPriority  = "priority"
	ChipTag       = "tag"
	ChipEst       = "est"
	ChipAssignee  = "assignee"
)

// Chip tones.
const (
	ToneOverdue = "overdue"
	ToneSoon    = "soon"
	ToneDone    = "done"
)

// Chip is one metadata chip.
type Chip struct {
	Kind  string
	Label string // pt-BR display text, no icon
	Value string // the raw token value
	Tone  string // "", overdue, soon, done
	Title string // long description (detail card)
}

// CardView is the display model of a card.
type CardView struct {
	Title string   // first line without its tokens (markdown)
	Rest  []string // continuation lines (markdown, as written)
	Chips []Chip
}

// hidden fields leave the title (they show as chips or not at all).
var hidden = map[string]bool{"due": true, "time": true, "priority": true, "tag": true, "assignee": true,
	"est": true, "created": true, "done": true, "id": true, "cancelled": true}

var months = [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// DayDiff is the number of calendar days from today to date (both
// YYYY-MM-DD); 0 when either does not parse.
func DayDiff(today, date string) int {
	a, ok1 := parseDay(today)
	b, ok2 := parseDay(date)
	if !ok1 || !ok2 {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

// DueLabel is "hoje", "amanhã", "ontem" or "12 dez" (with the year when
// it differs from today's).
func DueLabel(today, date string) string {
	switch DayDiff(today, date) {
	case 0:
		if _, ok := parseDay(date); ok {
			return "hoje"
		}
	case 1:
		return "amanhã"
	case -1:
		return "ontem"
	}
	d, ok := parseDay(date)
	if !ok {
		return date
	}
	s := strconv.Itoa(d.Day()) + " " + months[d.Month()-1]
	if len(today) >= 4 && date[:4] != today[:4] {
		s += " " + date[:4]
	}
	return s
}

// DueTone is overdue when past and not done, soon within 2 days.
func DueTone(today, date string, done bool) string {
	if done {
		return ToneDone
	}
	switch d := DayDiff(today, date); {
	case d < 0:
		return ToneOverdue
	case d <= 2:
		return ToneSoon
	}
	return ""
}

// Initials are up to two initials of a user name (`ana.souza` → "AS").
func Initials(user string) string {
	parts := strings.FieldsFunc(user, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
	if len(parts) >= 2 {
		return strings.ToUpper(string([]rune(parts[0])[:1]) + string([]rune(parts[1])[:1]))
	}
	r := []rune(user)
	return strings.ToUpper(string(r[:min(2, len(r))]))
}

func pts(n float64) string {
	s := strconv.FormatFloat(n, 'f', -1, 64)
	s = strings.Replace(s, ".", ",", 1)
	if n == 1 {
		return s + " pt"
	}
	return s + " pts"
}

// RecurLabel is a recurrence rule in pt-BR ("toda semana", "a cada 2
// dias", "seg, sex"); the rule as written when it does not parse.
func RecurLabel(rule string) string {
	r, ok := ops.ParseRecurrence(rule)
	if !ok {
		return rule
	}
	wd := [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}
	var s string
	if len(r.Weekdays) > 0 {
		weekend := false
		for _, w := range r.Weekdays {
			if w == time.Sunday || w == time.Saturday {
				weekend = true
			}
		}
		if len(r.Weekdays) == 5 && !weekend {
			s = "dias úteis"
		} else {
			names := make([]string, len(r.Weekdays))
			for i, w := range r.Weekdays {
				names[i] = wd[w]
			}
			s = strings.Join(names, ", ")
		}
	} else {
		one := map[string]string{"day": "todo dia", "week": "toda semana", "month": "todo mês", "year": "todo ano"}
		many := map[string]string{"day": "dias", "week": "semanas", "month": "meses", "year": "anos"}
		if r.Every == 1 {
			s = one[r.Unit]
		} else {
			s = "a cada " + strconv.Itoa(r.Every) + " " + many[r.Unit]
		}
	}
	if r.WhenDone {
		s += ", ao concluir"
	}
	return s
}

type span struct{ start, end int }

// strip removes token ranges from a line, collapsing the blanks left.
func strip(line string, toks []span) string {
	var b strings.Builder
	i := 0
	for _, t := range toks {
		if t.end <= i {
			continue
		}
		b.WriteString(line[i:max(i, t.start)])
		i = t.end
	}
	b.WriteString(line[i:])
	return strings.Join(strings.Fields(b.String()), " ")
}

// View is the display model of a card's text (Card.Text: first line
// plus de-indented continuation lines). today is YYYY-MM-DD.
func View(text string, done bool, today string) CardView {
	first, rest, _ := strings.Cut(text, "\n")
	var toks []span
	var due, tm, prio string
	var tags, users []string
	var est *float64
	for _, t := range ops.ParseTokens(first) {
		if !hidden[t.Field] {
			continue
		}
		toks = append(toks, span{t.Start, t.End})
		switch t.Field {
		case "due":
			if due == "" {
				due = t.Value
			}
		case "time":
			tm = t.Value
		case "priority":
			prio = t.Value
		case "tag":
			tags = append(tags, t.Value)
		case "assignee":
			users = append(users, t.Value)
		case "est":
			if f, err := strconv.ParseFloat(t.Value, 64); err == nil {
				est = &f
			}
		}
	}
	// SPEC-DATES tokens (reminder, recurrence, ⏳/🛫, priority emoji…)
	// leave the title too.
	for _, d := range ops.ParseDateTokens(first) {
		overlap := false
		for _, t := range toks {
			if t.start < d.End && d.Start < t.end {
				overlap = true
				break
			}
		}
		if !overlap {
			toks = append(toks, span{d.Start, d.End})
		}
	}
	sort.Slice(toks, func(i, j int) bool { return toks[i].start < toks[j].start })
	dl := ops.DatesOf(first)
	if due == "" {
		due = dl.Due
	}
	if prio == "" {
		prio = dl.Priority
	}
	if tm == "" {
		tm = dl.Time
	}
	v := CardView{Title: strip(first, toks)}
	if rest != "" {
		v.Rest = strings.Split(rest, "\n")
	}
	if due != "" {
		label := DueLabel(today, due)
		if tm != "" {
			label += " · " + tm
		}
		v.Chips = append(v.Chips, Chip{Kind: ChipDue, Label: label, Value: due, Tone: DueTone(today, due, done),
			Title: strings.TrimSpace("Prazo: " + due + " " + tm)})
	}
	if dl.Scheduled != "" {
		v.Chips = append(v.Chips, Chip{Kind: ChipScheduled, Label: DueLabel(today, dl.Scheduled), Value: dl.Scheduled, Title: "Agendado: " + dl.Scheduled})
	}
	if dl.Start != "" {
		v.Chips = append(v.Chips, Chip{Kind: ChipStart, Label: DueLabel(today, dl.Start), Value: dl.Start, Title: "Início: " + dl.Start})
	}
	if r := dl.Remind; r != "" {
		at := "09:00"
		if len(r) >= 16 {
			at = r[11:16]
		}
		d := r[:min(10, len(r))]
		label := DueLabel(today, d) + " " + at
		if d == due {
			label = at
		}
		v.Chips = append(v.Chips, Chip{Kind: ChipRemind, Label: label, Value: r, Title: "Lembrete: " + r})
	}
	if dl.Recurrence != "" {
		v.Chips = append(v.Chips, Chip{Kind: ChipRecur, Label: RecurLabel(dl.Recurrence), Value: dl.Recurrence, Title: "Repete: " + dl.Recurrence})
	}
	if prio != "" {
		n := strings.TrimPrefix(prio, "p")
		v.Chips = append(v.Chips, Chip{Kind: ChipPriority, Label: "P" + n, Value: prio, Title: "Prioridade " + n})
	}
	for _, t := range tags {
		v.Chips = append(v.Chips, Chip{Kind: ChipTag, Label: t, Value: t, Title: "#" + t})
	}
	if est != nil {
		v.Chips = append(v.Chips, Chip{Kind: ChipEst, Label: pts(*est), Value: strconv.FormatFloat(*est, 'f', -1, 64), Title: "Estimativa: " + pts(*est)})
	}
	for _, u := range users {
		v.Chips = append(v.Chips, Chip{Kind: ChipAssignee, Label: Initials(u), Value: u, Title: "@" + u})
	}
	return v
}
