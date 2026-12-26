package daterange

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Dates are worked out in UTC, where every day has 24 hours, and moved to the caller's location at the end.

func utcDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func inLocation(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
}

// days is a first and a last day.
type days struct{ from, to time.Time }

// span is what a phrase stands for. ok is false when it stands for nothing.
type span struct {
	days
	name       string
	ok         bool
	weekday    bool // it was named as a day of the week
	impossible bool // it is a date that doesn't exist
}

// plausible leaves out years nobody means, such as the one 1,000 years ago.
func (s span) plausible() bool {
	return (s.from.IsZero() || s.from.Year() >= 1900) && s.to.Year() >= 1900 && s.to.Year() < 2200
}

func newSpan(from, to time.Time) span { return span{days: days{from, to}, ok: true} }

// shiftMonths moves t by whole months. The day stays the same, or becomes the month's last when that is earlier.
func shiftMonths(t time.Time, months int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, min(t.Day(), first.AddDate(0, 1, -1).Day())-1)
}

// inMonths returns how many months a unit has, or 0 if it is shorter than a month.
func inMonths(unit Unit) int {
	switch unit {
	case Month:
		return 1
	case Quarter:
		return 3
	case Year, FinancialYear:
		return 12
	}
	return 0
}

func (d days) back(unit Unit, wholeWeeks bool) days {
	months := inMonths(unit)
	if months == 0 || (months == 12 && wholeWeeks) {
		n := map[Unit]int{Day: 1, Week: 7}[unit]
		if months == 12 {
			n = 52 * 7
		}
		return days{d.from.AddDate(0, 0, -n), d.to.AddDate(0, 0, -n)}
	}
	to := shiftMonths(d.to, -months)
	if next := d.to.AddDate(0, 0, 1); d.from.Day() == 1 && next.Day() == 1 {
		to = shiftMonths(next, -months).AddDate(0, 0, -1) // all of February, however long it is
	}
	return days{shiftMonths(d.from, -months), to}
}

func (r *reader) day(offset int) span {
	d := r.today.AddDate(0, 0, offset)
	return newSpan(d, d)
}

// whole is the calendar unit that is offset away from the current one.
func (r *reader) whole(unit Unit, offset int) span {
	y, m, months := r.today.Year(), r.today.Month(), inMonths(unit)
	switch unit {
	case Day:
		return r.day(offset)
	case Week:
		into := (int(r.today.Weekday()) + 6) % 7
		if r.SundayWeeks {
			into = int(r.today.Weekday())
		}
		first := r.today.AddDate(0, 0, 7*offset-into)
		return newSpan(first, first.AddDate(0, 0, 6))
	case Month:
	case Quarter:
		m = (m-1)/3*3 + 1
	case Year:
		m = time.January
	case FinancialYear:
		start := max(r.FinancialYearStart, time.January)
		if m < start {
			y--
		}
		m = start
	default:
		return span{}
	}
	first := time.Date(y, m+time.Month(offset*months), 1, 0, 0, 0, 0, time.UTC)
	return newSpan(first, first.AddDate(0, months, -1))
}

// financialYear is the one people call by this year.
func (r *reader) financialYear(year int, byStart bool) span {
	if !byStart && r.FinancialYearStart > time.January {
		year--
	}
	return r.whole(FinancialYear, year-r.whole(FinancialYear, 0).from.Year())
}

// rolling is the last count units up to today, or the next ones from today when ahead. Today is part of both.
func (r *reader) rolling(ahead bool, count int, unit string) span {
	if unit == "fortnight" {
		count, unit = 2*count, "week"
	}
	months := count * inMonths(Unit(unit))
	n := count * map[string]int{"day": 1, "week": 7}[unit]
	s := newSpan(r.today, r.today)
	switch {
	case ahead && months > 0:
		s.to = shiftMonths(r.today, months)
	case ahead:
		s.to = r.today.AddDate(0, 0, n-1)
	case months > 0:
		s.from = shiftMonths(r.today, -months)
	default:
		s.from = r.today.AddDate(0, 0, 1-n)
	}
	name := "last_"
	if ahead {
		name = "next_"
	}
	if months > 0 {
		name += strconv.Itoa(months) + "_months"
	} else {
		name += strconv.Itoa(n) + "_days"
	}
	if slices.Contains(rollingNames, name) {
		s.name = name
	}
	return s
}

// rollingNames are the results of rolling that have a name.
var rollingNames = []string{"next_7_days", "last_7_days", "last_30_days", "last_90_days", "last_6_months", "last_12_months"}

func (r *reader) named(name string) span {
	which, rest, _ := strings.Cut(name, "_")
	unit := Unit(strings.ReplaceAll(rest, "_", " "))
	var s span
	switch {
	case name == "today":
		s = r.day(0)
	case name == "tomorrow":
		s = r.day(1)
	case name == "yesterday":
		s = r.day(-1)
	case name == "all_time":
		s = newSpan(time.Time{}, r.today)
	case slices.Contains(rollingNames, name):
		n, units, _ := strings.Cut(rest, "_")
		count, _ := strconv.Atoi(n)
		return r.rolling(which == "next", count, strings.TrimSuffix(units, "s"))
	case unit == Day: // "today" is its only name
	case which == "this":
		if s = r.whole(unit, 0); s.ok && r.ToDate {
			s.to = r.today
		}
	case which == "last":
		s = r.whole(unit, -1)
	case which == "next":
		s = r.whole(unit, 1)
	}
	s.name = name
	return s
}

// rangeOf is a span in the caller's location.
func (r *reader) rangeOf(s span) Range {
	if !s.ok {
		return Range{}
	}
	out := Range{To: inLocation(s.to, r.loc), Name: s.name}
	if !s.from.IsZero() {
		out.From = inLocation(s.from, r.loc)
	}
	return out
}
