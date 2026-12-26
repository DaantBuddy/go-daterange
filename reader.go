package daterange

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// reader reads one text.
type reader struct {
	Parser
	original   string
	today      time.Time // in UTC
	loc        *time.Location
	toks       []token
	text       string // the tokens' texts with a space after each
	starts     []int  // where each token starts in text
	custom     []customPhrase
	impossible string // the first phrase that can't be a date
}

type customPhrase struct {
	text string
	days func(today time.Time) Range
}

func (p Parser) newReader(text string, now time.Time) *reader {
	r := &reader{Parser: p, original: text, today: utcDay(now), loc: now.Location()}
	r.tokenize(text)
	for _, name := range slices.Sorted(maps.Keys(p.Phrases)) {
		words := &reader{original: name}
		words.tokenize(name)
		r.custom = append(r.custom, customPhrase{words.text, p.Phrases[name]})
	}
	slices.SortStableFunc(r.custom, func(a, b customPhrase) int { return cmp.Compare(len(b.text), len(a.text)) })
	return r
}

func (r *reader) is(i int, words ...string) bool {
	return i >= 0 && i < len(r.toks) && slices.Contains(words, r.toks[i].text)
}

// isDate reports whether token i is known to be a date word, or follows a word that mostly comes before one.
func (r *reader) isDate(i int) bool {
	return r.toks[i].isDate || r.is(i-1, "in", "during", "since", "from", "before", "after", "between", "until", "of", "on", "for", "by", "year")
}

// at returns the groups of re at token i, and how many tokens it took.
func (r *reader) at(re *regexp.Regexp, i int) (groups []string, n int) {
	if i < len(r.toks) {
		if groups = re.FindStringSubmatch(r.text[r.starts[i]:]); groups != nil {
			n = len(strings.Fields(groups[0]))
		}
	}
	return groups, n
}

// found is a period and the tokens it was read from.
type found struct {
	span
	first, last int
	back, unit  Unit // see Match.Back; unit is the length it names, if any
	base        span // see Match.Base
}

var (
	sameTimeRE = atStart(`(?:the )?(?:same (?:time|period|date|point|weekday|day|week|month|quarter)|this (?:time|period|date|point)) (?:(?:of|in|the) )?(?:last|past|prior) (week|month|quarter|year)`)
	lastYearRE = atStart(`(?:the )?(?:last|past|prior) (week|month|quarter|year) same (?:time|period|date|point|weekday|day|week|month|quarter)`)
	agoRE      = atStart(`(?:(?:a|1) (week|month|quarter|year) (?:ago|back|earlier|before))`)
	onYearRE   = atStart(`(week|month|quarter|year) (?:- )?(?:on|over)(?: -)? (week|month|quarter|year)|(yoy)`)
	sameUnitRE = regexp.MustCompile(`same (day|week|month|quarter)`)
)

// match reads the period at token i, and returns how many tokens it took.
func (r *reader) match(i int) (f found, n int) {
	for _, re := range []*regexp.Regexp{sameTimeRE, lastYearRE, agoRE} {
		if m, n := r.at(re, i); n > 0 {
			f.back = Unit(m[1])
			if u := sameUnitRE.FindStringSubmatch(m[0]); u != nil {
				f.unit = Unit(u[1])
			}
			return f, n
		}
	}
	if m, n := r.at(onYearRE, i); n > 0 && m[1] == m[2] { // "year on year"
		return found{back: cmp.Or(Unit(m[1]), Year)}, n
	}
	f.span, n = r.read(i)
	return f, n
}

// resolve works out the ranges named by how far back they are.
func (r *reader) resolve(all []*found) {
	for i, f := range all {
		if f.back == "" {
			continue
		}
		base := r.named("this_" + string(cmp.Or(f.unit, f.back)))
		if f.unit == Day {
			base = r.named("today")
		}
		usable := func(o *found) bool { return o.back == "" && !o.from.IsZero() }
		if j := slices.IndexFunc(all[i:], usable); j >= 0 {
			base = all[i+j].span
		}
		for _, o := range all[:i] { // one said before counts for more
			if usable(o) {
				base = o.span
			}
		}
		f.base = base
		f.span = span{days: base.back(f.back, strings.HasSuffix(base.name, "_week")), ok: true}
	}
}

// fail remembers that n tokens from i on can't be a date.
func (r *reader) fail(i, n int) {
	if r.impossible == "" {
		r.impossible = r.original[r.toks[i].start:r.toks[i+n-1].end]
	}
}

// one reads the single phrase at token i. n is more than 0 without a span when the phrase is impossible.
func (r *reader) one(i int) (s span, n int) {
	if i >= len(r.toks) {
		return span{}, 0
	}
	own, ownN := r.own(i)
	for _, p := range phrases {
		m, n := r.at(p.pattern, i)
		if n == 0 || n <= ownN {
			continue
		}
		if s := p.days(r, i, m); s.ok && s.plausible() {
			return s, n
		} else if s.impossible {
			r.fail(i, n)
			return span{}, n
		}
	}
	return own, ownN
}

// own reads one of the caller's own phrases at token i.
func (r *reader) own(i int) (s span, n int) {
	for _, c := range r.custom {
		if c.text == "" || !strings.HasPrefix(r.text[r.starts[i]:], c.text) {
			continue
		}
		d := c.days(inLocation(r.today, r.loc))
		s = newSpan(utcDay(d.From), utcDay(d.To))
		if d.From.IsZero() {
			s.from = time.Time{}
		}
		s.name = d.Name
		return s, len(strings.Fields(c.text))
	}
	return span{}, 0
}

var (
	firstRE = atStart(`(?:the )?DATE (?:and|to|until|-)`)
	lastRE  = atStart(`(?:the )?DATE(?:(?: ,)? YEAR)?`)
	monthRE = regexp.MustCompile(patternParts.Replace(`\bMONTH\b`))
	// yearRE finds "2025", and the "year" of "march last year" but not of "last year" alone.
	yearRE = regexp.MustCompile(patternParts.Replace(`\bYEAR\b|\w \w+ year\b`))
)

// read reads a phrase, or a range made of one or two: "since april", "before march", "between june and september",
// "1 to 15 december".
func (r *reader) read(i int) (s span, n int) {
	if s, n := r.own(i); n > 0 && r.is(i, "before", "after", "since", "from", "between") { // "since we opened"
		return s, n
	}
	if r.is(i, "before", "after") {
		s, n := r.one(i + 1)
		if !s.ok || s.from.IsZero() {
			return span{}, 0
		}
		if r.is(i, "before") {
			return newSpan(time.Time{}, s.from.AddDate(0, 0, -1)), n + 1
		} else if s.to.Before(r.today) {
			return newSpan(s.to.AddDate(0, 0, 1), r.today), n + 1
		}
		return span{}, 0 // "after today" has no end
	}

	at := i
	between, since := r.is(i, "between"), r.is(i, "since")
	if between || since || r.is(i, "from") {
		at++
	}
	until := func(from, to time.Time, end int) (span, int) {
		if to.Before(from) { // "march 2026 to jan 2025"
			r.fail(i, end-i)
			return span{}, end - i
		}
		return newSpan(from, to), end - i
	}

	if m, used := r.at(firstRE, at); used > 0 { // "between 1 and 15 december": the first day borrows the month
		if b, n := r.one(at + used); b.ok && n > 1 && b.from.Equal(b.to) && !b.weekday {
			if a := onDate(b.from, m[1]); a.Month() == b.from.Month() && !a.After(b.from) {
				return until(a, b.from, at+used+n)
			}
		}
	}
	a, n := r.one(at)
	if !a.ok {
		if n > 0 {
			n += at - i
		}
		return a, n
	}
	first := strings.Join(strings.Fields(r.text[r.starts[at]:])[:n], " ")
	hasYear := yearRE.MatchString(first)
	at += n

	joined := r.is(at, "to", "until", "-") || (between && r.is(at, "and"))
	switch {
	case joined && r.is(at+1, "now", "today", "date"): // "april till now" is "since april"
		since, at = true, at+2
	case r.is(at, "onwards"):
		since, at = true, at+1
	case joined:
		if s, n := r.secondDay(a, first, hasYear, at+1); n > 0 {
			return s, at + 1 + n - i
		}
		b, n := r.one(at + 1)
		if !b.ok {
			break
		}
		second := strings.Join(strings.Fields(r.text[r.starts[at+1]:])[:n], " ")
		if !hasYear && !a.weekday && yearRE.MatchString(second) {
			a.from = shiftMonths(a.from, 12*(b.to.Year()-a.from.Year())) // "jan to march 2024"
		}
		if b.to.Before(a.from) && !hasYear {
			switch {
			case a.weekday && b.weekday && r.LookAhead > 0: // "monday to friday"
				b.to = b.to.AddDate(0, 0, 7)
			case a.weekday && b.weekday:
				a.from = a.from.AddDate(0, 0, -7)
			case !a.weekday:
				a.from = shiftMonths(a.from, -12) // "oct to jan" crosses the new year
			}
		}
		return until(a.from, b.to, at+1+n)
	}
	if between {
		return span{}, 0 // "between 2000 and 15000"
	}
	if since {
		if a.from.After(r.today) && !hasYear {
			a.from = shiftMonths(a.from, -12)
		}
		return until(a.from, r.today, at)
	}
	return a, at - i
}

// secondDay reads the "15" of "december 1 to 15" and "december 1 to 15, 2025", which borrows the month.
func (r *reader) secondDay(a span, first string, hasYear bool, at int) (s span, n int) {
	m, n := r.at(lastRE, at)
	if n == 0 || !a.from.Equal(a.to) || !monthRE.MatchString(first) || (at+1 < len(r.toks) && monthRE.MatchString(r.toks[at+1].text)) {
		return span{}, 0
	}
	from := a.from
	if m[2] != "" {
		if hasYear {
			return span{}, 0
		}
		from = shiftMonths(from, 12*(numberOf(m[2])-from.Year()))
	}
	to := onDate(from, m[1])
	if !to.After(from) || to.Month() != from.Month() {
		return span{}, 0
	}
	return newSpan(from, to), n
}

// onDate is another day of t's month. It falls in the next month when t's has no such day.
func onDate(t time.Time, date string) time.Time {
	return time.Date(t.Year(), t.Month(), numberOf(date), 0, 0, 0, 0, time.UTC)
}
