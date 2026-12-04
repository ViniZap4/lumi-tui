package i18n

// Kanban card chips (kanban/cardview.go): due labels, recurrence,
// estimates and the chips' tooltips.

const (
	KbWeekdays       Key = "kb.weekdays"
	KbEveryDay       Key = "kb.every_day"
	KbEveryWeek      Key = "kb.every_week"
	KbEveryMonth     Key = "kb.every_month"
	KbEveryYear      Key = "kb.every_year"
	KbEveryNDays     Key = "kb.every_n_days"
	KbEveryNWeeks    Key = "kb.every_n_weeks"
	KbEveryNMonths   Key = "kb.every_n_months"
	KbEveryNYears    Key = "kb.every_n_years"
	KbWhenDone       Key = "kb.when_done"
	KbTitleDue       Key = "kb.title_due"
	KbTitleScheduled Key = "kb.title_scheduled"
	KbTitleStart     Key = "kb.title_start"
	KbTitleRemind    Key = "kb.title_remind"
	KbTitleRepeats   Key = "kb.title_repeats"
	KbTitlePriority  Key = "kb.title_priority"
	KbTitleEstimate  Key = "kb.title_estimate"
	KbPoints         Key = "kb.points"
	KbDecimalSep     Key = "kb.decimal_sep"
)

func init() {
	def(map[Key][2]string{
		KbWeekdays:       {"dias úteis", "weekdays"},
		KbEveryDay:       {"todo dia", "every day"},
		KbEveryWeek:      {"toda semana", "every week"},
		KbEveryMonth:     {"todo mês", "every month"},
		KbEveryYear:      {"todo ano", "every year"},
		KbEveryNDays:     {"a cada %d dias", "every %d days"},
		KbEveryNWeeks:    {"a cada %d semanas", "every %d weeks"},
		KbEveryNMonths:   {"a cada %d meses", "every %d months"},
		KbEveryNYears:    {"a cada %d anos", "every %d years"},
		KbWhenDone:       {", ao concluir", ", when done"},
		KbTitleDue:       {"Prazo: %s", "Due: %s"},
		KbTitleScheduled: {"Agendado: %s", "Scheduled: %s"},
		KbTitleStart:     {"Início: %s", "Starts: %s"},
		KbTitleRemind:    {"Lembrete: %s", "Reminder: %s"},
		KbTitleRepeats:   {"Repete: %s", "Repeats: %s"},
		KbTitlePriority:  {"Prioridade %s", "Priority %s"},
		KbTitleEstimate:  {"Estimativa: %s", "Estimate: %s"},
		KbDecimalSep:     {",", "."},
	})
	defN(map[Key][2][2]string{
		KbPoints: {{"%s pt", "%s pts"}, {"%s pt", "%s pts"}},
	})
}
