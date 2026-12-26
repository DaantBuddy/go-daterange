// Package daterange turns the way people name a period into dates: "last quarter", "between 1 and 15 december",
// "since april", "same month last year", "last financial year".
//
// [Parser.Parse] reads text that is a period and nothing else, such as a search box. [Parser.Find] picks the periods
// out of a longer sentence.
//
// Every result is a [Range] of whole days. Times of day are not read.
package daterange

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrNoRange means the text is not a period, or holds words that are not part of one.
	ErrNoRange = errors.New("daterange: no date range")
	// ErrImpossible means a day that doesn't exist ("31 february") or a period that ends before it starts.
	ErrImpossible = errors.New("daterange: impossible date range")
)

// Range is a run of whole days.
type Range struct {
	// From and To are midnight at the start of the first and the last day. Both days are part of the range.
	// From is zero when there is no first day, as in "all time" and "before march".
	From, To time.Time
	// Name identifies a range people have a name for, such as "last_month" (see [Parser.Named]). Otherwise it is empty.
	Name string
}

// End is midnight after the last day, for half-open comparisons: from <= t && t < end.
func (r Range) End() time.Time { return r.To.AddDate(0, 0, 1) }

// Days is how many days the range has, or 0 when it has no first day.
func (r Range) Days() int {
	if r.From.IsZero() {
		return 0
	}
	return int(utcDay(r.To).Sub(utcDay(r.From)).Hours()/24) + 1
}

// Contains reports whether t falls on one of the range's days.
func (r Range) Contains(t time.Time) bool { return !t.Before(r.From) && t.Before(r.End()) }

// String writes the range as "2026-12-01/2026-12-15".
func (r Range) String() string {
	from := ".."
	if !r.From.IsZero() {
		from = r.From.Format(time.DateOnly)
	}
	return from + "/" + r.To.Format(time.DateOnly)
}

// Unit is a length of calendar time.
type Unit string

const (
	Day           Unit = "day"
	Week          Unit = "week"
	Month         Unit = "month"
	Quarter       Unit = "quarter"
	Year          Unit = "year"
	FinancialYear Unit = "financial year"
)

// Back is the same range one unit earlier. Whole months stay whole however long they are, and whole weeks stay whole
// weeks a year earlier.
func (r Range) Back(unit Unit) Range {
	if r.From.IsZero() {
		return r
	}
	loc := r.From.Location()
	d := days{utcDay(r.From), utcDay(r.To)}.back(unit, strings.HasSuffix(r.Name, "_week"))
	return Range{From: inLocation(d.from, loc), To: inLocation(d.to, loc)}
}

// Match is a range found in a text.
type Match struct {
	Range
	Text       string // the words it was read from
	Start, End int    // where Text is, in bytes
	// Back is set for "same month last year" and the like, which name a period by how far back it is. Range is then
	// already worked out, and Base is the period it was counted back from: the nearest other one in the text, or
	// else the current one.
	Back Unit
	Base Range
}

// Parser holds the settings. The zero value is ready to use, and a Parser is safe for concurrent use.
type Parser struct {
	// LookAhead is how many months ahead a month, day or weekday may be when the text doesn't say. With 0, "march"
	// is the latest march that has started and "friday" the latest friday, which suits reports. With 12 they are
	// always the next ones, which suits bookings.
	LookAhead int
	// ToDate ends "this week", "this month", "this quarter" and "this year" today, instead of on their last day.
	ToDate bool
	// SundayWeeks starts weeks on Sunday instead of Monday.
	SundayWeeks bool
	// MonthFirst reads 1/2/2026 as 2 January instead of 1 February.
	MonthFirst bool
	// FinancialYearStart is the first month of the financial year. Zero means January.
	FinancialYearStart time.Month
	// FinancialYearByStart names a financial year after the calendar year it starts in, so that with an April start
	// "FY 2025" begins in April 2025. Otherwise it is named after the year it ends in and begins in April 2024.
	// "FY 2025-26" always begins in 2025.
	FinancialYearByStart bool
	// Phrases adds names of your own, such as "peak season" or "since we opened". The function gets midnight at the
	// start of today and returns the range the name stands for. Where one of them and a built-in phrase both fit, the
	// longer wins.
	Phrases map[string]func(today time.Time) Range
	// IsDate tells Find what else you know about the words, for example from a language model: whether text[start:end]
	// is part of a date. Find then accepts words it would otherwise leave alone, such as "sat" or "may", and corrects
	// their spelling. A nil IsDate means nothing is known.
	IsDate func(start, end int) bool
}

// Parse reads text that names one period and nothing else, as of now. Small spelling mistakes are corrected. The
// result is in now's location.
func (p Parser) Parse(text string, now time.Time) (Range, error) {
	p.IsDate = func(int, int) bool { return true }
	r := p.newReader(text, now)
	at := 0
	for r.is(at, "in", "for", "during", "on", "within", "over") {
		at++
	}
	m, n := r.match(at)
	for r.is(at+n, punctuation...) {
		n++
	}
	switch {
	case r.impossible != "":
		return Range{}, fmt.Errorf("%w: %q", ErrImpossible, r.impossible)
	case (!m.ok && m.back == "") || at+n < len(r.toks):
		return Range{}, fmt.Errorf("%w in %q", ErrNoRange, text)
	}
	r.resolve([]*found{&m})
	return r.rangeOf(m.span), nil
}

// Find returns the periods text names, in order, as of now. Words that are not part of one are skipped, and words
// that only might be one, such as "may" or the "6 months" of "a 6 months warranty", are left out (see IsDate).
//
// The error is [ErrImpossible] if one of them can't be a date. The others are still returned.
func (p Parser) Find(text string, now time.Time) ([]Match, error) {
	r := p.newReader(text, now)
	var all []*found
	for i := 0; i < len(r.toks); {
		m, n := r.match(i)
		if m.ok || m.back != "" {
			m.first, m.last = i, i+n-1
			all = append(all, &m)
		}
		i += max(n, 1)
	}
	r.resolve(all)
	var matches []Match
	for _, m := range all {
		start, end := r.toks[m.first].start, r.toks[m.last].end
		matches = append(matches, Match{Range: r.rangeOf(m.span), Text: text[start:end], Start: start, End: end, Back: m.back, Base: r.rangeOf(m.base)})
	}
	if r.impossible != "" {
		return matches, fmt.Errorf("%w: %q", ErrImpossible, r.impossible)
	}
	return matches, nil
}

// Named returns a range by its name, or false if there is no such name:
//
//	today yesterday tomorrow all_time
//	this_week last_week next_week, and the same with month, quarter, year and financial_year
//	next_7_days last_7_days last_30_days last_90_days last_6_months last_12_months
func (p Parser) Named(name string, now time.Time) (Range, bool) {
	r := p.newReader("", now)
	s := r.named(name)
	return r.rangeOf(s), s.ok
}
