package daterange_test

import (
	"fmt"
	"time"

	"github.com/DaantBuddy/go-daterange"
)

var now = time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC)

func ExampleParser_Parse() {
	r, err := daterange.Parser{}.Parse("between 1 and 15 december", now)
	if err != nil {
		panic(err)
	}
	fmt.Println(r, r.Days())
	// Output: 2026-12-01/2026-12-15 15
}

func ExampleParser_Find() {
	matches, err := daterange.Parser{}.Find("How did November compare with the same month last year?", now)
	if err != nil {
		panic(err)
	}
	for _, m := range matches {
		fmt.Printf("%q %v\n", m.Text, m.Range)
	}
	// Output:
	// "November" 2026-11-01/2026-11-30
	// "the same month last year" 2025-11-01/2025-11-30
}

func ExampleParser_financialYear() {
	p := daterange.Parser{FinancialYearStart: time.April}
	r, _ := p.Parse("last financial year", now)
	fmt.Println(r)
	// Output: 2025-04-01/2026-03-31
}

func ExampleParser_phrases() {
	p := daterange.Parser{Phrases: map[string]func(time.Time) daterange.Range{
		"harvest": func(today time.Time) daterange.Range {
			return daterange.Range{
				From: time.Date(today.Year(), time.September, 1, 0, 0, 0, 0, today.Location()),
				To:   time.Date(today.Year(), time.October, 15, 0, 0, 0, 0, today.Location()),
			}
		},
	}}
	r, _ := p.Parse("since harvest", now)
	fmt.Println(r)
	// Output: 2026-09-01/2026-12-23
}

func ExampleRange_Back() {
	r, _ := daterange.Parser{}.Parse("february 2025", now)
	fmt.Println(r.Back(daterange.Year))
	// Output: 2024-02-01/2024-02-29
}
