package i18n

import (
	"strconv"
	"time"
)

// Locale-aware dates (owner glossary: dates, relative times and plurals
// follow the chosen language). pt-BR keeps the lowercase month and
// weekday names it always used; English is title case.

var (
	monthsLong = map[Lang][12]string{
		PtBR: {"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"},
		En:   {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	}
	monthsShort = map[Lang][12]string{
		PtBR: {"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"},
		En:   {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	}
	weekdaysLong = map[Lang][7]string{
		PtBR: {"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"},
		En:   {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	}
	weekdaysShort = map[Lang][7]string{
		PtBR: {"dom", "seg", "ter", "qua", "qui", "sex", "sáb"},
		En:   {"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	}
)

// MonthLong is "dezembro" / "December".
func MonthLong(m time.Month) string { return monthsLong[Current()][m-1] }

// MonthShort is "dez" / "Dec".
func MonthShort(m time.Month) string { return monthsShort[Current()][m-1] }

// WeekdayLong is "quinta-feira" / "Thursday".
func WeekdayLong(d time.Weekday) string { return weekdaysLong[Current()][d] }

// WeekdayShort is "qui" / "Thu".
func WeekdayShort(d time.Weekday) string { return weekdaysShort[Current()][d] }

// DayMonth is "4 dez" / "Dec 4".
func DayMonth(t time.Time) string {
	if IsPT() {
		return strconv.Itoa(t.Day()) + " " + MonthShort(t.Month())
	}
	return MonthShort(t.Month()) + " " + strconv.Itoa(t.Day())
}

// DayMonthYear is "4 dez 2026" / "Dec 4, 2026".
func DayMonthYear(t time.Time) string {
	if IsPT() {
		return DayMonth(t) + " " + strconv.Itoa(t.Year())
	}
	return DayMonth(t) + ", " + strconv.Itoa(t.Year())
}

// LongDate is "quinta-feira, 4 de dezembro de 2026" /
// "Thursday, December 4, 2026".
func LongDate(t time.Time) string {
	if IsPT() {
		return WeekdayLong(t.Weekday()) + ", " + strconv.Itoa(t.Day()) + " de " + MonthLong(t.Month()) + " de " + strconv.Itoa(t.Year())
	}
	return WeekdayLong(t.Weekday()) + ", " + MonthLong(t.Month()) + " " + strconv.Itoa(t.Day()) + ", " + strconv.Itoa(t.Year())
}

// WeekdayDayMonth is "quinta-feira, 4 de dezembro" / "Thursday, December 4".
func WeekdayDayMonth(t time.Time) string {
	if IsPT() {
		return WeekdayLong(t.Weekday()) + ", " + strconv.Itoa(t.Day()) + " de " + MonthLong(t.Month())
	}
	return WeekdayLong(t.Weekday()) + ", " + MonthLong(t.Month()) + " " + strconv.Itoa(t.Day())
}

// MonthYear is "dezembro de 2026" / "December 2026".
func MonthYear(t time.Time) string {
	if IsPT() {
		return MonthLong(t.Month()) + " de " + strconv.Itoa(t.Year())
	}
	return MonthLong(t.Month()) + " " + strconv.Itoa(t.Year())
}

// NumericDayMonth is "04/12" / "12/04".
func NumericDayMonth(t time.Time) string {
	if IsPT() {
		return t.Format("02/01")
	}
	return t.Format("01/02")
}

// Relative is a relative time: "agora" / "just now", "há 5 min" /
// "5 min ago", "há 2 h" / "2 h ago", "ontem" / "yesterday", "há 3
// dias" / "3 days ago", else the short date ("2 dez" / "Dec 2").
func Relative(at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return T(RelNow)
	case d < time.Hour:
		return T(RelMinutesAgo, int(d.Minutes()))
	case d < 24*time.Hour && at.Day() == now.Day():
		return T(RelHoursAgo, int(d.Hours()))
	}
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Date()
	days := int(time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC).Sub(time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	switch {
	case days <= 1:
		return T(RelYesterday)
	case days < 7:
		return N(RelDaysAgo, days)
	}
	return DayMonth(at)
}

// Since is "há 2 min" / "2 min ago" for an elapsed duration (seconds
// up to a minute, minutes, hours up to two days, then days).
func Since(d time.Duration) string {
	return T(RelAgo, Duration(d))
}

// Duration is a short elapsed span: "40 s", "2 min", "5 h", "3 dias" / "3 days".
func Duration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return strconv.Itoa(int(d.Seconds())) + " s"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " min"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " h"
	}
	return N(DurDays, int(d.Hours()/24))
}

// DayLabel is "hoje", "amanhã", "ontem" (diff in days from today) or
// "" for any other day.
func DayLabel(diff int) string {
	switch diff {
	case 0:
		return T(DayToday)
	case 1:
		return T(DayTomorrow)
	case -1:
		return T(DayYesterday)
	}
	return ""
}

const (
	RelNow        Key = "rel.now"
	RelMinutesAgo Key = "rel.minutes_ago"
	RelHoursAgo   Key = "rel.hours_ago"
	RelYesterday  Key = "rel.yesterday"
	RelAgo        Key = "rel.ago"
	DayToday      Key = "day.today"
	DayTomorrow   Key = "day.tomorrow"
	DayYesterday  Key = "day.yesterday"
	RelDaysAgo    Key = "rel.days_ago"
	DurDays       Key = "dur.days"
)

func init() {
	def(map[Key][2]string{
		RelNow:        {"agora", "just now"},
		RelMinutesAgo: {"há %d min", "%d min ago"},
		RelHoursAgo:   {"há %d h", "%d h ago"},
		RelYesterday:  {"ontem", "yesterday"},
		RelAgo:        {"há %s", "%s ago"},
		DayToday:      {"hoje", "today"},
		DayTomorrow:   {"amanhã", "tomorrow"},
		DayYesterday:  {"ontem", "yesterday"},
	})
	defN(map[Key][2][2]string{
		RelDaysAgo: {{"há %d dia", "há %d dias"}, {"%d day ago", "%d days ago"}},
		DurDays:    {{"%d dia", "%d dias"}, {"%d day", "%d days"}},
	})
}
