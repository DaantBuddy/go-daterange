package daterange

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// token is a word, a number or a punctuation mark.
type token struct {
	text       string // lower case, with numbers as digits and synonyms replaced: "1st" and "one" are both "1"
	start, end int    // where it is in the original text
	isDate     bool   // the caller says it is part of a date
	capital    bool   // written with a capital that doesn't start a sentence
}

// tokenRE splits text. Amounts such as "$2,000", "1.5" and "5%" come out whole, so that no part of them is taken for
// a day or a year.
var tokenRE = regexp.MustCompile(`\d{4}[/.-]\d\d[/.-]\d\d|\d\d?[/.-]\d\d?[/.-]\d{4}|\p{Sc}\s?\d[\d.,]*|\d+[.,]\d[\d.,]*|\d+%|\d+(?:st|nd|rd|th)?|\pL[\pL\d]*(?:['’]\pL+)*|[-–—/]|[.,;:!?()|]`)

var punctuation = []string{".", ",", ";", ":", "!", "?", "(", ")", "|"}

var (
	monthNames = []string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"}
	dayNames   = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

	smallNumbers = []string{"", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
	tens         = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}

	// synonyms are replaced first, so that the phrases need only one way of saying each thing.
	synonyms = map[string]string{
		"previous": "last", "lst": "last", "current": "this", "yr": "year", "yrs": "years", "mth": "month", "mths": "months", "wk": "week", "wks": "weeks", "qtr": "quarter",
		"till": "until", "til": "until", "through": "to", "thru": "to", "todays": "today", "–": "-", "—": "-", "onward": "onwards", "fiscal": "financial", "tonight": "today",
	}

	// worthCorrecting are the words long enough to recover from a spelling mistake.
	worthCorrecting = slices.Concat(monthNames, dayNames, []string{"yesterday", "tomorrow", "today", "quarter", "month", "week", "year", "last", "coming", "financial"}, smallNumbers[11:], tens[2:])

	ordinalRE = regexp.MustCompile(`^(\d{1,4})(?:st|nd|rd|th)?$`)
)

// numberOf reads "15", "fifteen" and "fifty". It is 0 for anything else.
func numberOf(w string) int {
	if w == "" {
		return 0
	}
	if n, err := strconv.Atoi(w); err == nil {
		return max(n, 0)
	}
	if n := slices.Index(smallNumbers, w); n > 0 {
		return n
	}
	return 10 * max(slices.Index(tens, w), 0)
}

func (r *reader) tokenize(text string) {
	newSentence := true
	for _, at := range tokenRE.FindAllStringIndex(text, -1) {
		raw := text[at[0]:at[1]]
		if raw == "." && !endsSentence(text[at[1]:]) {
			continue // "Jan. 5"
		}
		t := token{start: at[0], end: at[1], isDate: r.IsDate != nil && r.IsDate(at[0], at[1])}
		first, _ := utf8.DecodeRuneInString(raw)
		t.capital = unicode.IsUpper(first) && !newSentence
		newSentence = slices.Contains([]string{".", "!", "?"}, raw)
		w := strings.ReplaceAll(strings.ToLower(raw), "’", "'")
		w = strings.TrimSuffix(w, "'s")
		if m := ordinalRE.FindStringSubmatch(w); m != nil {
			w = m[1]
		} else if t.isDate && numberOf(w) == 0 {
			w = correct(w)
		}
		if n := numberOf(w); n > 0 {
			if n < 10 && r.joinTens(n, t) {
				continue
			}
			w = strconv.Itoa(n)
		}
		t.text = cmp.Or(synonyms[w], w)
		r.toks = append(r.toks, t)
	}
	for i := range r.toks {
		r.starts = append(r.starts, len(r.text))
		r.text += r.toks[i].text + " "
	}
}

func endsSentence(rest string) bool {
	trimmed := strings.TrimLeftFunc(rest, unicode.IsSpace)
	next, _ := utf8.DecodeRuneInString(trimmed)
	return trimmed == "" || (len(trimmed) < len(rest) && unicode.IsUpper(next))
}

// joinTens makes one number of "twenty five" and "twenty-five".
func (r *reader) joinTens(n int, t token) bool {
	last := len(r.toks) - 1
	if last > 0 && r.toks[last].text == "-" {
		last--
	}
	if last < 0 || !r.toks[last].spelled(r.original) {
		return false
	}
	r.toks = r.toks[:last+1]
	r.toks[last].text = strconv.Itoa(numberOf(r.toks[last].text) + n)
	r.toks[last].end = t.end
	return true
}

// spelled reports whether the token is "twenty", "thirty", ... written as a word.
func (t token) spelled(text string) bool {
	return slices.Contains(tens[2:], strings.ToLower(text[t.start:t.end]))
}

// correct returns the calendar word that w is a small spelling mistake of, or w itself.
func correct(w string) string {
	if len(w) < 4 || slices.Contains(worthCorrecting, w) || synonyms[w] != "" {
		return w
	}
	for _, c := range worthCorrecting {
		limit := 1
		if len(c) >= 7 {
			limit = 2
		}
		if len(c) > 3 && w[0] == c[0] && w != c+"s" && w+"s" != c && editDistance(w, c) <= limit {
			return c
		}
	}
	return w
}

// editDistance is how many letters must be added, removed, changed or swapped with the next to turn a into b.
func editDistance(a, b string) int {
	before, prev, row := make([]int, len(b)+1), make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		before, prev, row = prev, row, before
		row[0] = i + 1
		for j := range len(b) {
			change := prev[j]
			if a[i] != b[j] {
				change++
			}
			row[j+1] = min(change, prev[j+1]+1, row[j]+1)
			if i > 0 && j > 0 && a[i] == b[j-1] && a[i-1] == b[j] {
				row[j+1] = min(row[j+1], before[j-1]+1)
			}
		}
	}
	return row[len(b)]
}
