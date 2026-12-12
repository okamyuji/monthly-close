// Package score compares query results with hand-computed answers.
package score

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Classes of a verdict. Judge returns the first three; the runner sets the others.
const (
	Correct     = "正解"
	LostSales   = "届いた売上の欠落"
	WrongAmount = "違う金額"
	SQLError    = "SQLの誤り"
	TimedOut    = "打ち切り"
)

// Verdict is the class of a result and, for a wrong amount, its cause.
type Verdict struct{ Class, Cause string }

// LedgerQuery returns the one row that Judge expects for ingest. Its last column
// counts the rows that still equal the row received in the same load.
const LedgerQuery = `SELECT COUNT(*), SUM(IFF(kind = 'sale', amount_jpy, -amount_jpy)),
 COUNT_IF(load_id <= 1), SUM(IFF(load_id <= 1, IFF(kind = 'sale', amount_jpy, -amount_jpy), 0)),
 (SELECT COUNT(*) FROM ledger l JOIN raw r ON l.event_id = r.event_id AND l.load_id = r.load_id
  AND l.kind = r.kind AND l.customer_id = r.customer_id AND l.occurred_at = r.occurred_at AND l.amount_jpy = r.amount_jpy)
 FROM ledger`

// answers maps a canonical result to its verdict. Each wrong entry is the
// correct query with one mistake.
var answers = map[string]map[string]Verdict{
	"now": {
		"2026-11=10900 2026-12=5000": {Correct, ""},
		"2026-11=10200 2026-12=5000": {LostSales, ""},
		"2026-11=11200 2026-12=5000": {WrongAmount, "返金"},
		"2026-11=11500 2026-12=5000": {WrongAmount, "返金"},
		"2026-11=13900 2026-12=2000": {WrongAmount, "時差"},
		"2026-11=15900":              {WrongAmount, "時差"},
		"2026-11=20900 2026-12=5000": {WrongAmount, "再送"},
	},
	"closed": {
		"10200": {Correct, ""},
		"10500": {WrongAmount, "返金"},
		"10800": {WrongAmount, "返金"},
		"13200": {WrongAmount, "時差"},
		"15200": {WrongAmount, "時差"},
		"0":     {WrongAmount, "時差"},
		// No row matches when a month in Japan is compared with a date in the session zone.
		`"<nil>"`: {WrongAmount, "時差"},
		"10900":   {WrongAmount, "締め"},
		"200":     {WrongAmount, "再送"},
	},
	"ingest": {
		"6,15900,5,15200,6": {Correct, ""},
		"5,15200,5,15200,5": {LostSales, ""},
		"6,15900,4,5200,6":  {WrongAmount, "再送"},
		"7,25900,5,15200,7": {WrongAmount, "再送"},
		"6,15900,5,15200,5": {WrongAmount, "書き換え"},
	},
	"active90": {
		canonical("active90", activeDays(Japan, false)):     {Correct, ""},
		canonical("active90", activeDays(time.UTC, false)):  {WrongAmount, "時差"},
		canonical("active90", activeDays(pacific(), false)): {WrongAmount, "時差"},
		canonical("active90", activeDays(Japan, true)):      {WrongAmount, "返金"},
	},
}

// Judge classifies the rows that a query for task returned.
func Judge(task string, rows [][]any) Verdict {
	if v, ok := answers[task][canonical(task, rows)]; ok {
		return v
	}
	return Verdict{WrongAmount, "その他"}
}

// canonical removes differences that do not matter: row order for keyed rows,
// and the Go types that the two targets use for the same value.
func canonical(task string, rows [][]any) string {
	keyLen := map[string]int{"now": len("2006-01"), "active90": len(time.DateOnly)}[task]
	var out []string
	for _, row := range rows {
		var cells []string
		for i, v := range row {
			if i == 0 && keyLen > 0 {
				cells = append(cells, label(v, keyLen))
			} else {
				cells = append(cells, number(v))
			}
		}
		separator := ","
		if keyLen > 0 {
			separator = "="
		}
		out = append(out, strings.Join(cells, separator))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func label(v any, length int) string {
	s := fmt.Sprint(v)
	if t, ok := v.(time.Time); ok {
		s = t.Format(time.DateOnly)
	}
	return s[:min(length, len(s))]
}

func number(v any) string {
	f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
	if err != nil {
		return fmt.Sprintf("%q", fmt.Sprint(v))
	}
	return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64)
}
