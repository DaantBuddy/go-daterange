package daterange

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// A Wednesday.
var now = time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC)

type cases []struct{ text, want string }

func (cs cases) check(t *testing.T, p Parser, now time.Time) {
	t.Helper()
	for _, c := range cs {
		r, err := p.Parse(c.text, now)
		got := r.String()
		switch {
		case errors.Is(err, ErrImpossible):
			got = "impossible"
		case errors.Is(err, ErrNoRange):
			got = "none"
		case r.Name != "":
			got = r.Name + " " + got
		}
		if got != c.want {
			t.Errorf("%q = %s, want %s", c.text, got, c.want)
		}
	}
}

func TestParse(t *testing.T) {
	cases{
		{"today", "today 2026-12-23/2026-12-23"},
		{"Yesterday.", "yesterday 2026-12-22/2026-12-22"},
		{"last night", "yesterday 2026-12-22/2026-12-22"},
		{"this week", "this_week 2026-12-21/2026-12-27"},
		{"last week", "last_week 2026-12-14/2026-12-20"},
		{"the past week", "last_7_days 2026-12-17/2026-12-23"},
		{"this month", "this_month 2026-12-01/2026-12-31"},
		{"previous month", "last_month 2026-11-01/2026-11-30"},
		{"next month", "next_month 2027-01-01/2027-01-31"},
		{"last quarter", "last_quarter 2026-07-01/2026-09-30"},
		{"last year", "last_year 2025-01-01/2025-12-31"},
		{"all time", "all_time ../2026-12-23"},
		{"year to date", "2026-01-01/2026-12-23"},
		{"mtd", "2026-12-01/2026-12-23"},
		{"this quarter so far", "2026-10-01/2026-12-23"},

		{"last 10 days", "2026-12-14/2026-12-23"},
		{"last twenty-five days", "2026-11-29/2026-12-23"},
		{"last ninety days", "last_90_days 2026-09-25/2026-12-23"},
		{"past 6 months", "last_6_months 2026-06-23/2026-12-23"},
		{"last half year", "last_6_months 2026-06-23/2026-12-23"},
		{"last few weeks", "2026-12-03/2026-12-23"},
		{"next 7 days", "next_7_days 2026-12-23/2026-12-29"},
		{"next 2 weeks", "2026-12-23/2027-01-05"},
		{"next fortnight", "2026-12-23/2027-01-05"},
		{"3 days ago", "2026-12-20/2026-12-20"},
		{"two weeks ago", "2026-12-07/2026-12-13"},
		{"2 months from now", "2027-02-01/2027-02-28"},
		{"last 0 days", "none"},
		{"last 5000 days", "none"},
		{"last 900 years", "none"},
		{"2024 years ago", "none"},

		{"march", "2026-03-01/2026-03-31"},
		{"march 2025", "2025-03-01/2025-03-31"},
		{"march of last year", "2025-03-01/2025-03-31"},
		{"last december", "2025-12-01/2025-12-31"},
		{"sept 2025", "2025-09-01/2025-09-30"},
		{"14 feb", "2026-02-14/2026-02-14"},
		{"the 15th of March 2025", "2025-03-15/2025-03-15"},
		{"March 15, 2025", "2025-03-15/2025-03-15"},
		{"december 25", "2025-12-25/2025-12-25"},
		{"february 29", "2024-02-29/2024-02-29"},
		{"2025", "2025-01-01/2025-12-31"},
		{"2026-01-05", "2026-01-05/2026-01-05"},
		{"2026/01/05", "2026-01-05/2026-01-05"},
		{"1/2/2026", "2026-02-01/2026-02-01"},
		{"q2", "2026-04-01/2026-06-30"},
		{"Q4 2025", "2025-10-01/2025-12-31"},
		{"the first quarter of 2025", "2025-01-01/2025-03-31"},
		{"last quarter of 2025", "2025-10-01/2025-12-31"},
		{"first half of last year", "2025-01-01/2025-06-30"},
		{"H2 2025", "2025-07-01/2025-12-31"},
		{"first week of december", "2026-12-01/2026-12-07"},
		{"last week of february 2024", "2024-02-23/2024-02-29"},
		{"second week of last month", "2026-11-08/2026-11-14"},

		{"monday", "2026-12-21/2026-12-21"},
		{"last monday", "2026-12-21/2026-12-21"},
		{"wednesday", "2026-12-23/2026-12-23"},
		{"last wednesday", "2026-12-16/2026-12-16"},
		{"next wed", "2026-12-30/2026-12-30"},

		{"between 1 and 15 december", "2026-12-01/2026-12-15"},
		{"1-15 december", "2026-12-01/2026-12-15"},
		{"december 1 to 15, 2025", "2025-12-01/2025-12-15"},
		{"between june and september", "2026-06-01/2026-09-30"},
		{"from jan to mar 2024", "2024-01-01/2024-03-31"},
		{"nov to jan 2026", "2025-11-01/2026-01-31"},
		{"dec 20 – jan 5", "2025-12-20/2026-01-05"},
		{"2024-2025", "2024-01-01/2025-12-31"},
		{"2026-01-05 to 2026-01-09", "2026-01-05/2026-01-09"},
		{"monday to friday", "2026-12-14/2026-12-18"},
		{"since april", "2026-04-01/2026-12-23"},
		{"april onwards", "2026-04-01/2026-12-23"},
		{"from april till now", "2026-04-01/2026-12-23"},
		{"since last year", "2025-01-01/2026-12-23"},
		{"after march", "2026-04-01/2026-12-23"},
		{"before 15 march 2025", "../2025-03-14"},
		{"up to now", "all_time ../2026-12-23"},
		{"till date", "all_time ../2026-12-23"},
		{"day before yesterday", "2026-12-21/2026-12-21"},
		{"the day after tomorrow", "2026-12-25/2026-12-25"},

		{"same month last year", "2025-12-01/2025-12-31"},
		{"this time last month", "2026-11-01/2026-11-30"},
		{"a year ago", "2025-01-01/2025-12-31"},

		{"yestarday", "yesterday 2026-12-22/2026-12-22"},
		{"last quater", "last_quarter 2026-07-01/2026-09-30"},
		{"septmeber 2025", "2025-09-01/2025-09-30"},

		{"31 february", "impossible"},
		{"february 30", "impossible"},
		{"2026-02-30", "impossible"},
		{"march 2026 to jan 2025", "impossible"},
		{"since january 2028", "impossible"},
		{"", "none"},
		{"christmas", "none"},
		{"last month please", "none"},
		{"5", "none"},
		{"a day", "none"},
	}.check(t, Parser{}, now)
}

func TestSettings(t *testing.T) {
	cases{
		{"friday", "2026-12-25/2026-12-25"},
		{"january", "2027-01-01/2027-01-31"},
		{"2 january", "2027-01-02/2027-01-02"},
		{"november", "2027-11-01/2027-11-30"},
		{"14 december", "2027-12-14/2027-12-14"},
		{"q1", "2027-01-01/2027-03-31"},
		{"in 30 days", "2026-12-23/2027-01-21"},
		{"monday to friday", "2026-12-28/2027-01-01"},
		{"last friday", "2026-12-18/2026-12-18"},
	}.check(t, Parser{LookAhead: 12}, now)
	cases{
		{"january", "2027-01-01/2027-01-31"},
		{"november", "2026-11-01/2026-11-30"},
		{"14 december", "2026-12-14/2026-12-14"},
	}.check(t, Parser{LookAhead: 3}, now)
	cases{
		{"this month", "this_month 2026-12-01/2026-12-23"},
		{"this year so far", "this_year 2026-01-01/2026-12-23"},
		{"mtd", "this_month 2026-12-01/2026-12-23"},
		{"last month", "last_month 2026-11-01/2026-11-30"},
		{"same month last year", "2025-12-01/2025-12-23"},
	}.check(t, Parser{ToDate: true}, now)
	cases{
		{"this week", "this_week 2026-12-20/2026-12-26"},
		{"1/2/2026", "2026-01-02/2026-01-02"},
		{"last financial year", "last_financial_year 2025-01-01/2025-12-31"},
	}.check(t, Parser{SundayWeeks: true, MonthFirst: true}, now)

	april := Parser{FinancialYearStart: time.April}
	cases{
		{"this financial year", "this_financial_year 2026-04-01/2027-03-31"},
		{"last fiscal year", "last_financial_year 2025-04-01/2026-03-31"},
		{"the FY 2025-26", "2025-04-01/2026-03-31"},
		{"in the financial year 2025-26", "2025-04-01/2026-03-31"},
		{"fy2025/26", "2025-04-01/2026-03-31"},
		{"FY25", "2024-04-01/2025-03-31"},
		{"financial year 2025", "2024-04-01/2025-03-31"},
		{"fy 2025-28", "impossible"},
	}.check(t, april, now)
	april.FinancialYearByStart = true
	cases{{"FY25", "2025-04-01/2026-03-31"}, {"FY 2025-26", "2025-04-01/2026-03-31"}}.check(t, april, now)

	own := Parser{Phrases: map[string]func(time.Time) Range{
		"peak season": func(today time.Time) Range {
			return Range{From: time.Date(today.Year(), 11, 1, 0, 0, 0, 0, today.Location()), To: today, Name: "peak"}
		},
	}}
	own.Phrases["since we opened"] = func(today time.Time) Range { return Range{To: today, Name: "always"} }
	own.Phrases["next"] = own.Phrases["since we opened"]
	cases{{"since we opened", "always ../2026-12-23"}, {"next month", "next_month 2027-01-01/2027-01-31"}}.check(t, own, now)
	cases{{"Peak season", "peak 2026-11-01/2026-12-23"}, {"since peak season", "2026-11-01/2026-12-23"}}.check(t, own, now)
}

func TestFind(t *testing.T) {
	for text, want := range map[string]string{
		"Compare November with the same month last year": "November 2026-11-01/2026-11-30; the same month last year 2025-11-01/2025-11-30 (year back)",
		"sales this week vs this time last year":         "this week 2026-12-21/2026-12-27; this time last year 2025-12-22/2025-12-28 (year back)",
		"growth year on year for Q3":                     "year on year 2025-07-01/2025-09-30 (year back); Q3 2026-07-01/2026-09-30",
		"It rained in March, 15 people came":             "March 2026-03-01/2026-03-31",
		"revenue in May. May I see it?":                  "May 2026-05-01/2026-05-31",
		"The March 15, 2025 report":                      "March 15, 2025 2025-03-15/2025-03-15",
		"orders from jan. 5 to jan. 9":                   "from jan. 5 to jan. 9 2026-01-05/2026-01-09",
		"not seen in 6 months":                           "6 months 2026-06-23/2026-12-23",
		"sales up to now compared to today":              "up to now ../2026-12-23; today 2026-12-23/2026-12-23",
		"run me through today's numbers":                 "today's 2026-12-23/2026-12-23",
		"open january through march 2025":                "january through march 2025 2025-01-01/2025-03-31",
		"2000 visitors in 2025":                          "2025 2025-01-01/2025-12-31",
		"café’s sales — last month’s":                    "last month’s 2026-11-01/2026-11-30",

		"a 6 months warranty":              "",
		"he may have sat on the sun bed":   "",
		"orders over 2000":                 "",
		"between 2000 and 15000 rupees":    "",
		"$2024 and 2,024 and 1.5 years":    "",
		"the day after the week we had":    "",
		"top 3 months":                     "",
		"compare march and may":            "march 2026-03-01/2026-03-31; may 2026-05-01/2026-05-31",
		"this months sales":                "this months 2026-12-01/2026-12-31",
		"over the months":                  "",
		"version 3.4 of the second module": "",
		"":                                 "",
	} {
		ms, err := Parser{}.Find(text, now)
		if err != nil {
			t.Errorf("%q: %v", text, err)
		}
		var got []string
		for _, m := range ms {
			if text[m.Start:m.End] != m.Text {
				t.Errorf("%q: %q isn't at %d to %d", text, m.Text, m.Start, m.End)
			}
			s := m.Text + " " + m.Range.String()
			if m.Back != "" {
				s += " (" + string(m.Back) + " back)"
			}
			got = append(got, s)
		}
		if strings.Join(got, "; ") != want {
			t.Errorf("%q\n got %s\nwant %s", text, strings.Join(got, "; "), want)
		}
	}
}

func TestBase(t *testing.T) {
	for text, want := range map[string]string{
		"same month last year":             "2026-12-01/2026-12-31",
		"november vs same month last year": "2026-11-01/2026-11-30",
		"same day last week":               "2026-12-23/2026-12-23",
	} {
		ms, err := Parser{}.Find(text, now)
		if err != nil || len(ms) == 0 || ms[len(ms)-1].Base.String() != want {
			t.Errorf("%q: %+v, %v, want base %s", text, ms, err, want)
		}
	}
}

func TestFindKeepsTheRestWhenOneIsImpossible(t *testing.T) {
	ms, err := Parser{}.Find("invoices from 31 February and last week", now)
	if !errors.Is(err, ErrImpossible) || len(ms) != 1 || ms[0].Name != "last_week" {
		t.Errorf("got %v, %v", ms, err)
	}
}

func TestIsDate(t *testing.T) {
	text := "how many came sat, and in novmber"
	p := Parser{IsDate: func(start, end int) bool { return text[start:end] == "sat" || text[start:end] == "novmber" }}
	ms, err := p.Find(text, now)
	if err != nil || len(ms) != 2 || ms[0].String() != "2026-12-19/2026-12-19" || ms[1].String() != "2026-11-01/2026-11-30" {
		t.Errorf("got %v, %v", ms, err)
	}
	if ms, _ := (Parser{}).Find(text, now); len(ms) != 0 {
		t.Errorf("without a hint got %v", ms)
	}
}

func TestRange(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skip(err)
	}
	// Still the 22nd in UTC.
	r, err := Parser{}.Parse("today", time.Date(2026, 12, 23, 1, 0, 0, 0, kolkata))
	if err != nil || !r.From.Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, kolkata)) || !r.End().Equal(time.Date(2026, 12, 24, 0, 0, 0, 0, kolkata)) {
		t.Errorf("today in Kolkata = %v, %v", r, err)
	}
	if !r.Contains(r.From) || !r.Contains(r.End().Add(-time.Second)) || r.Contains(r.End()) || r.Contains(r.From.Add(-time.Second)) {
		t.Error("Contains is off at the ends")
	}

	// Clocks change on 8 March 2026 in New York.
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	if r, _ := (Parser{}).Parse("march 2026", time.Date(2026, 3, 20, 0, 0, 0, 0, newYork)); r.Days() != 31 {
		t.Errorf("March has %d days", r.Days())
	}
	if all, _ := (Parser{}).Parse("all time", now); all.Days() != 0 || !all.Contains(time.Unix(0, 0)) || all.Back(Year) != all {
		t.Errorf("all time = %v", all)
	}
}

func TestBack(t *testing.T) {
	for _, c := range []struct {
		text string
		unit Unit
		want string
	}{
		{"march 2026", Month, "2026-02-01/2026-02-28"},
		{"february 2025", Year, "2024-02-01/2024-02-29"},
		{"2025-03-31", Month, "2025-02-28/2025-02-28"},
		{"last week", Year, "2025-12-15/2025-12-21"},
		{"q3 2026", Quarter, "2026-04-01/2026-06-30"},
		{"today", Day, "2026-12-22/2026-12-22"},
	} {
		r, err := Parser{}.Parse(c.text, now)
		if got := r.Back(c.unit).String(); err != nil || got != c.want {
			t.Errorf("%s, a %s back = %s, want %s", c.text, c.unit, got, c.want)
		}
	}
}

func TestNamed(t *testing.T) {
	names := []string{"today", "yesterday", "tomorrow", "all_time", "next_7_days", "last_7_days", "last_30_days", "last_90_days", "last_6_months", "last_12_months"}
	for _, which := range []string{"this_", "last_", "next_"} {
		for _, unit := range []string{"week", "month", "quarter", "year", "financial_year"} {
			names = append(names, which+unit)
		}
	}
	for _, name := range names {
		r, ok := Parser{}.Named(name, now)
		if !ok || r.Name != name || r.To.Before(r.From) {
			t.Errorf("%s = %v %v", name, r, ok)
		}
	}
	for _, name := range []string{"", "this", "this_", "last_day", "this_fortnight", "last_5_days", "that_week", "custom"} {
		if r, ok := (Parser{}).Named(name, now); ok {
			t.Errorf("%q = %v", name, r)
		}
	}
}

func TestEditDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"", "", 0}, {"abc", "", 3}, {"march", "march", 0}, {"marhc", "march", 1}, {"quater", "quarter", 1}, {"septmeber", "september", 1}, {"kitten", "sitting", 3}} {
		if got := editDistance(c.a, c.b); got != c.want {
			t.Errorf("%s and %s are %d apart, want %d", c.a, c.b, got, c.want)
		}
	}
}

// Whatever the text, nothing may panic, ranges must run forwards, and a match must be where it says.
func FuzzFind(f *testing.F) {
	for _, s := range []string{"last quarter", "between 1 and 15 december", "same month last year vs may", "fy 2025-26", "30 feb to 2 march", "twenty five days", "a couple of", "last year same", "İ 1/1/2020", "\xff\xfe", "2024/02/30-"} {
		f.Add(s, uint16(400), uint8(0))
	}
	f.Fuzz(func(t *testing.T, text string, day uint16, settings uint8) {
		now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(day))
		p := Parser{LookAhead: int(settings % 16), ToDate: settings&16 != 0, SundayWeeks: settings&32 != 0, FinancialYearStart: time.April}
		if settings&64 != 0 {
			p.IsDate = func(int, int) bool { return true }
		}
		ms, _ := p.Find(text, now)
		at := 0
		for _, m := range ms {
			if m.Start < at || m.End <= m.Start || text[m.Start:m.End] != m.Text || m.To.IsZero() || m.To.Before(m.From) {
				t.Errorf("%q on %s: %+v", text, now.Format(time.DateOnly), m)
			}
			at = m.End
		}
		if r, err := p.Parse(text, now); err == nil && (r.To.IsZero() || r.To.Before(r.From)) {
			t.Errorf("Parse %q on %s: %v", text, now.Format(time.DateOnly), r)
		}
	})
}

func BenchmarkFind(b *testing.B) {
	for range b.N {
		Parser{}.Find("compare revenue between 1 and 15 december with the same time last year for all branches", now)
	}
}
