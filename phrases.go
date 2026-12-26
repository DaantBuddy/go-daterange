package daterange

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
)

// patternParts are names for parts of a pattern. WHICHYEAR and PERIOD are two groups, the others one.
var patternParts = strings.NewReplacer(
	"DATE", `(3[01]|[12]\d|[1-9])`,
	"MONTH", `(`+strings.Join(monthNames, "|")+`|`+firstLetters(monthNames)+`|sept)`,
	"WEEKDAY", `(`+strings.Join(dayNames, "|")+`|`+firstLetters(dayNames)+`|tues|thur|thurs)`,
	"WHICHYEAR", `(?:(?: ,| of| in)? `+yearPattern+`| (?:(?:of|in) )?(this|last|past|next) year)`,
	"YEAR", yearPattern,
	"PERIOD", `(day|week|month|quarter|year|fortnight)(s?)`,
	"COUNT", `(\d{1,4}|a few|few|a couple of|a couple|couple of|a)`,
)

const yearPattern = `(19\d\d|20\d\d|2100)`

func firstLetters(names []string) string {
	var short []string
	for _, name := range names {
		short = append(short, name[:3])
	}
	return strings.Join(short, "|")
}

// atStart compiles a pattern that must match whole words, beginning at the first.
func atStart(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`^(?:` + patternParts.Replace(pattern) + `)(?: |$)`)
}

// phrase is a way to name a period. days gets the pattern's groups, and returns no span when the words turn out not
// to mean a date.
type phrase struct {
	pattern *regexp.Regexp
	days    func(r *reader, at int, m []string) span
}

// phrases are tried in order.
var phrases = []phrase{
	{atStart(`today|this (?:morning|evening|afternoon)`), always("today")},
	{atStart(`yesterday|last night`), always("yesterday")},
	{atStart(`tomorrow`), always("tomorrow")},
	{atStart(`(?:the )?day before yesterday`), func(r *reader, _ int, _ []string) span { return r.day(-2) }},
	{atStart(`(?:the )?day after tomorrow`), func(r *reader, _ int, _ []string) span { return r.day(2) }},
	{atStart(`all (?:- )?time|(?:up )?(?:to|until) (?:date|now)|(?:up to|until) today`), always("all_time")},
	{atStart(`(\d{4})[/.-](\d\d)[/.-](\d\d)`), func(_ *reader, _ int, m []string) span { return parsed(m[3], m[2], m[1]) }},
	{atStart(`(\d\d?)[/.-](\d\d?)[/.-](\d{4})`), func(r *reader, _ int, m []string) span {
		if r.MonthFirst {
			m[1], m[2] = m[2], m[1]
		}
		return parsed(m[1], m[2], m[3])
	}},
	{atStart(`(?:the )?DATE(?: of)? MONTHWHICHYEAR?`), func(r *reader, _ int, m []string) span { return r.date(m[1], m[2], r.year(m[3], m[4])) }},
	{atStart(`MONTH (?:the )?DATEWHICHYEAR?`), func(r *reader, _ int, m []string) span { return r.date(m[2], m[1], r.year(m[3], m[4])) }},
	{atStart(`(?:(last|next|this) )?MONTHWHICHYEAR?`), (*reader).month},
	{atStart(`YEAR`), (*reader).bareYear},
	{atStart(`q([1-4])WHICHYEAR?`), part(3)},
	{atStart(`(?:the )?(first|second|third|fourth) quarterWHICHYEAR?`), part(3)},
	{atStart(`(?:the )?(1|2|3|4|last) quarterWHICHYEAR`), part(3)},
	{atStart(`h([12])WHICHYEAR?`), part(6)},
	{atStart(`(?:the )?(1|2|first|second|last) halfWHICHYEAR`), part(6)},
	{atStart(`(?:the )?fy ?(\d\d|\d{4})(?: [/-] (\d\d|\d{4}))?`), (*reader).namedFinancialYear},
	{atStart(`(?:the )?financial year YEAR(?: [/-] (\d\d|\d{4}))?`), (*reader).namedFinancialYear},
	{atStart(`(?:(last|past|this|the|next) )?(?:financial year|fy)`), func(r *reader, _ int, m []string) span {
		switch {
		case saysBack(m[1]):
			return r.named("last_financial_year")
		case m[1] == "next":
			return r.named("next_financial_year")
		}
		return r.named("this_financial_year")
	}},
	{atStart(`(?:(last|next|this|coming|past) )?WEEKDAY( last)?`), (*reader).weekday},
	{atStart(`(?:the )?(1|2|3|4|first|second|third|fourth|last) week (?:of|in) (?:MONTHWHICHYEAR?|(last|this|next) month)`), (*reader).weekOfMonth},
	{atStart(`(week|month|quarter|year) to date`), func(r *reader, _ int, m []string) span { return r.toDate(Unit(m[1])) }},
	{atStart(`([wmqy])td`), func(r *reader, _ int, m []string) span {
		return r.toDate(map[string]Unit{"w": Week, "m": Month, "q": Quarter, "y": Year}[m[1]])
	}},
	{atStart(`COUNT PERIOD (?:(ago|back)|from (?:now|today))`), func(r *reader, _ int, m []string) span {
		n, unit := count(m[1]), m[2]
		if unit == "fortnight" {
			n, unit = 2*n, "week"
		}
		if n == 0 || n > maxCount {
			return span{}
		}
		if m[4] != "" {
			n = -n
		}
		return r.whole(Unit(unit), n)
	}},
	{atStart(`(this|the) PERIOD( so far| gone by)?`), (*reader).currentPeriod},
	{atStart(`(?:the )?(last|past|next|coming) half (?:a )?year`), func(r *reader, _ int, m []string) span { return r.rolling(!saysBack(m[1]), 6, "month") }},
	{atStart(`(?:the )?(last|past|next|coming|upcoming) (?:COUNT )?PERIOD`), (*reader).window},
	{atStart(`(?:COUNT )PERIOD`), (*reader).bareWindow},
}

func always(name string) func(*reader, int, []string) span {
	return func(r *reader, _ int, _ []string) span { return r.named(name) }
}

func parsed(day, month, year string) span {
	d, err := time.Parse("2/1/2006", day+"/"+month+"/"+year)
	if err != nil {
		return span{impossible: true}
	}
	return newSpan(d, d)
}

func saysBack(w string) bool { return w == "last" || w == "past" }

// count reads COUNT.
func count(w string) int {
	switch strings.TrimPrefix(w, "a ") {
	case "few":
		return 3
	case "couple", "couple of":
		return 2
	case "a":
		return 1
	}
	return numberOf(w)
}

// nth reads "first" to "fourth" and "1" to "4". It is 0 for "last".
func nth(w string) int {
	return max(numberOf(w), 1+slices.Index([]string{"first", "second", "third", "fourth"}, w))
}

// year reads the groups of WHICHYEAR: "2025", or the "last" of "last year". It is 0 when no year was named.
func (r *reader) year(year, which string) int {
	switch {
	case year != "":
		return numberOf(year)
	case which == "":
		return 0
	case saysBack(which):
		return r.today.Year() - 1
	case which == "next":
		return r.today.Year() + 1
	}
	return r.today.Year()
}

// yearOf picks the year of a month, or a day of one, named without a year. day is 0 for a whole month.
func (r *reader) yearOf(m time.Month, day int) int {
	y := r.today.Year()
	switch ahead := (int(m-r.today.Month()) + 12) % 12; {
	case ahead == 0 && day > r.today.Day() && r.LookAhead <= 0:
		return y - 1
	case ahead == 0 && day > 0 && day < r.today.Day() && r.LookAhead >= 12:
		return y + 1
	case ahead > 0 && ahead <= r.LookAhead:
		return r.whole(Month, ahead).from.Year()
	case m > r.today.Month():
		return y - 1
	}
	return y
}

func monthOf(w string) time.Month {
	return time.Month(1 + slices.IndexFunc(monthNames, func(name string) bool { return strings.HasPrefix(name, w) }))
}

// date reads "14 feb".
func (r *reader) date(day, month string, year int) span {
	m, n := monthOf(month), numberOf(day)
	d := time.Date(cmp.Or(year, r.yearOf(m, n)), m, n, 0, 0, 0, 0, time.UTC)
	if d.Month() != m && year == 0 && m == time.February && n == 29 { // the leap day of the last leap year
		for d = d.AddDate(0, 0, -1); d.Month() != m || d.Day() != n; {
			d = time.Date(d.Year()-1, m, n, 0, 0, 0, 0, time.UTC)
		}
	}
	if d.Month() != m {
		return span{impossible: true} // "31 february"
	}
	return newSpan(d, d)
}

// month reads "march", "last march" and "march 2025".
func (r *reader) month(at int, m []string) span {
	which, month, year := m[1], monthOf(m[2]), r.year(m[3], m[4])
	// "May", "mar" and "jan" are also words and names.
	inList := r.is(at-1, "and", "or", ",") && at > 1 && monthRE.MatchString(r.toks[at-2].text) // "march and may"
	if len(m[2]) == 3 && which == "" && year == 0 && !inList && !r.isDate(at) && !r.toks[at].capital && !r.is(at+1, "to", "until", "-", "onwards") {
		return span{}
	}
	first := time.Date(cmp.Or(year, r.yearOf(month, 0)), month, 1, 0, 0, 0, 0, time.UTC)
	current := r.whole(Month, 0).from
	switch {
	case year != 0:
	case which == "last" && !first.Before(current): // "last december", said in december
		first = first.AddDate(-1, 0, 0)
	case which == "next" && !first.After(current):
		first = first.AddDate(1, 0, 0)
	}
	return newSpan(first, first.AddDate(0, 1, -1))
}

// bareYear reads "2025". Without a word that goes with dates it is as likely to be an amount.
func (r *reader) bareYear(at int, m []string) span {
	atEnd := (at+1 == len(r.toks) || r.is(at+1, punctuation...)) && !r.is(at-1, "over", "under", "above", "below", "than", "least", "most", "top", "about")
	if !r.isDate(at) && !atEnd && !r.is(at+1, "to", "until", "-", "onwards", "vs", "versus") {
		return span{}
	}
	if r.is(at-1, "between") && (at+2 >= len(r.toks) || !bareYearRE.MatchString(r.toks[at+2].text)) {
		return span{} // "between 2000 and 15000"
	}
	return r.whole(Year, numberOf(m[1])-r.today.Year())
}

var bareYearRE = regexp.MustCompile(`^` + yearPattern + `$`)

// part reads a quarter (3 months) or half (6 months) of a year.
func part(months int) func(*reader, int, []string) span {
	return func(r *reader, _ int, m []string) span {
		n := cmp.Or(nth(m[1]), 12/months)
		year := r.year(m[2], m[3])
		first := time.Date(cmp.Or(year, r.today.Year()), time.Month(1+(n-1)*months), 1, 0, 0, 0, 0, time.UTC)
		if year == 0 { // the latest that has started, or one that starts soon enough
			limit := shiftMonths(r.today, max(r.LookAhead, 0))
			if next := first.AddDate(1, 0, 0); first.AddDate(0, months, 0).After(r.today) {
				if first.After(limit) {
					first = first.AddDate(-1, 0, 0)
				}
			} else if !next.After(limit) {
				first = next
			}
		}
		return newSpan(first, first.AddDate(0, months, -1))
	}
}

// namedFinancialYear reads "fy 2025", "fy25" and "financial year 2025-26".
func (r *reader) namedFinancialYear(_ int, m []string) span {
	year := numberOf(m[1])
	if year < 100 {
		year += 2000
	}
	if m[2] == "" {
		return r.financialYear(year, r.FinancialYearByStart)
	}
	if end := numberOf(m[2]); end%100 != (year+1)%100 {
		return span{impossible: true} // "fy 2025-28"
	}
	return r.financialYear(year, true)
}

func (r *reader) weekday(at int, m []string) span {
	which, name := m[1], m[2]
	if which != "" {
		at++
	} else if !strings.HasSuffix(name, "day") && !r.isDate(at) && !r.toks[at].capital {
		return span{} // "sat" and "sun" are also words
	}
	target := slices.IndexFunc(dayNames, func(d string) bool { return strings.HasPrefix(d, name) })
	ahead := (target - int(r.today.Weekday()) + 7) % 7
	last := saysBack(which) || m[3] != ""
	switch {
	case last && ahead == 0, ahead > 0 && (last || (which == "" && r.LookAhead <= 0)):
		ahead -= 7
	case ahead == 0 && (which == "next" || which == "coming"):
		ahead = 7
	}
	s := r.day(ahead)
	s.weekday = true
	return s
}

// weekOfMonth reads "first week of december" as its first seven days.
func (r *reader) weekOfMonth(at int, m []string) span {
	month := r.whole(Month, map[string]int{"last": -1, "next": 1}[m[5]])
	if m[2] != "" {
		for !r.is(at-1, "of", "in") {
			at++
		}
		month = r.month(at, []string{"", "", m[2], m[3], m[4]})
	}
	n := nth(m[1])
	if n == 0 {
		return newSpan(month.to.AddDate(0, 0, -6), month.to)
	}
	return newSpan(month.from.AddDate(0, 0, 7*n-7), month.from.AddDate(0, 0, 7*n-1))
}

// toDate is the current period up to today. With ToDate that is what "this month" is too, so it has the same name.
func (r *reader) toDate(unit Unit) span {
	if r.ToDate {
		return r.named("this_" + string(unit))
	}
	return newSpan(r.whole(unit, 0).from, r.today)
}

// currentPeriod reads "this month", "the year so far" and "the week gone by".
func (r *reader) currentPeriod(at int, m []string) span {
	switch {
	case m[3] != "" && m[1] == "the": // "over the months". "This months" only lacks its apostrophe
		return span{}
	case m[4] == " gone by":
		return r.named("last_" + m[2])
	case m[4] == " so far":
		if m[2] == "day" || m[2] == "fortnight" {
			return span{}
		}
		return r.toDate(Unit(m[2]))
	case m[1] == "the" && (!r.isDate(at+1) || r.is(at-1, "of", "over") || r.is(at+2, "after", "before", "of", "following")):
		return span{} // "the day of the week", "the week after"
	}
	return r.named("this_" + m[2]) // there is no "this_day" or "this_fortnight"
}

// window reads "last month", "last 10 days" and "next few weeks".
func (r *reader) window(_ int, m []string) span {
	which, n, unit, plural := m[1], count(m[2]), m[3], m[4] != ""
	ahead := !saysBack(which)
	switch {
	case n > maxCount || (n == 0 && m[2] != ""):
		return span{}
	case n > 0:
	case plural: // "the last days"
		n = map[string]int{"day": 7}[unit]
		n = cmp.Or(n, 3)
	case which == "past" || unit == "day" || unit == "fortnight":
		n = 1 // "the past week" is seven days, "last week" is a calendar week
	case ahead:
		return r.named("next_" + unit)
	default:
		return r.named("last_" + unit)
	}
	return r.rolling(ahead, n, unit)
}

const maxCount = 1000

// bareWindow reads "6 months" and "in 6 months". Without a word that goes with dates it is only a length of time.
func (r *reader) bareWindow(at int, m []string) span {
	n := count(m[1])
	cued := r.is(at-1, "in", "within", "over", "during", "for")
	if n == 0 || n > maxCount || (m[1] == "a" && (m[2] == "day" || !cued)) || (!cued && !r.isDate(at)) {
		return span{}
	}
	return r.rolling(r.LookAhead > 0 && r.is(at-1, "in", "within"), n, m[2])
}
