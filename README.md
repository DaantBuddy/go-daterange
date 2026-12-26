# go-daterange

Turns the way people name a period into dates.

```go
now := time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC)

r, err := daterange.Parser{}.Parse("between 1 and 15 december", now)
fmt.Println(r) // 2026-12-01/2026-12-15
```

Most date parsers for Go look for a moment, such as "next Tuesday at 2". This one looks for a range of whole days, which is what reports, filters and search boxes need. It reads English and has no dependencies.

```sh
go get github.com/DaantBuddy/go-daterange
```

## What it reads

With 23 December 2026, a Wednesday, as today:

| Text | Range |
|---|---|
| `last month` | 1 to 30 November 2026 |
| `last 10 days` | 14 to 23 December 2026 |
| `past week` | 17 to 23 December 2026 (seven days) |
| `last week` | 14 to 20 December 2026 (a calendar week) |
| `Q3`, `H1 2025`, `last quarter of 2025` | those months |
| `march`, `march 2025`, `first week of december` | those days |
| `14 feb`, `March 15, 2025`, `2026-01-05`, `5/1/2026` | that day |
| `between june and september`, `jan-mar 2024`, `dec 20 - jan 5` | from the first to the last |
| `since april`, `after march`, `year to date` | up to today |
| `before 15 march 2025`, `all time` | everything up to then; there is no first day |
| `last financial year`, `FY 2025-26` | with your financial year (see below) |
| `same month last year`, `year on year` | the same period, that much earlier |
| `3 days ago`, `two weeks ago` | that day, or that calendar week |

Numbers can be words ("last twenty-five days"), and `Parse` corrects small spelling mistakes ("last quater").

It does not read times of day, holidays, weekends, seasons, or languages other than English. You can add names of your own with `Phrases`.

## Finding periods in a sentence

`Find` returns every period in a text, and where it is:

```go
matches, err := daterange.Parser{}.Find("How did November compare with the same month last year?", now)
// "November"                  2026-11-01/2026-11-30
// "the same month last year"  2025-11-01/2025-11-30
```

For the second one, `Back` is `year` and `Base` is November, the period it was counted back from.

It leaves out words that only might be a date: "he **may** have **sat** down", "a **6 months** warranty", "**2000** visitors". If you know more about the text, for example from a language model, say so with `IsDate`.

## Settings

The zero `Parser` is ready to use.

| Field | Meaning |
|---|---|
| `LookAhead` | How many months ahead "march" or "friday" may be. `0` always looks back, for reports. `12` always looks forward, for bookings |
| `ToDate` | "This month" ends today, not on the last day of the month |
| `FinancialYearStart` | First month of the financial year, such as `time.April` |
| `FinancialYearByStart` | "FY 2025" is the year that starts in 2025. Otherwise it is the one that ends in 2025 |
| `SundayWeeks` | Weeks start on Sunday, not Monday |
| `MonthFirst` | `1/2/2026` is 2 January, not 1 February |
| `Phrases` | Your own names, such as "peak season" |
| `IsDate` | What else you know about the words, for `Find` |

## Using a range

Both ends are part of a `Range`. Use `End` for a half-open comparison:

```go
db.Query("SELECT ... WHERE paid_at >= $1 AND paid_at < $2", r.From, r.End())
```

`From` is zero when there is no first day. Check `r.From.IsZero()` before you put it in a query.

Dates are in the location of the `now` you pass in, so pass a time in your user's time zone.

`r.Back(daterange.Year)` gives the same range a year earlier, and keeps whole months whole: February 2025 becomes all of February 2024.

## Choices worth knowing

- "Last 7 days" and "next 7 days" both include today.
- "Last 6 months" starts on the same day of the month six months ago.
- "In 6 months" and "within 6 months" look back unless `LookAhead` is more than 0.
- A day that doesn't exist ("31 February") or a period that ends before it starts gives `ErrImpossible`. It is never moved to a nearby date.

## Licence

[MIT](LICENSE)
