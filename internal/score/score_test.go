package score

import (
	"testing"
	"time"
)

func month(values ...any) [][]any {
	var rows [][]any
	for i := 0; i < len(values); i += 2 {
		rows = append(rows, []any{values[i], values[i+1]})
	}
	return rows
}

func one(values ...any) [][]any { return [][]any{values} }

// days returns one row per day from 2026-01-01 to 2026-10-31.
func days(count func(d string) int) [][]any {
	var rows [][]any
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); d.Before(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		rows = append(rows, []any{d, float64(count(d.Format(time.DateOnly)))})
	}
	return rows
}

func between(d, from, to string) bool { return d >= from && d <= to }

func correctDays(d string) int {
	switch {
	case between(d, "2026-03-01", "2026-05-29"):
		return 2
	case between(d, "2026-01-10", "2026-06-02"):
		return 1
	}
	return 0
}

func TestJudge(t *testing.T) {
	ok := Verdict{Class: Correct}
	lost := Verdict{Class: LostSales}
	wrong := func(cause string) Verdict { return Verdict{Class: WrongAmount, Cause: cause} }
	for _, c := range []struct {
		name, task string
		rows       [][]any
		want       Verdict
	}{
		{"correct", "now", month("2026-11", 10900, "2026-12", 5000), ok},
		{"order does not matter", "now", month("2026-12", 5000, "2026-11", 10900), ok},
		{"late sale lost", "now", month("2026-11", 10200, "2026-12", 5000), lost},
		{"refund ignored", "now", month("2026-11", 11200, "2026-12", 5000), wrong("返金")},
		{"refund added", "now", month("2026-11", 11500, "2026-12", 5000), wrong("返金")},
		{"UTC months", "now", month("2026-11", 13900, "2026-12", 2000), wrong("時差")},
		{"Pacific months", "now", month("2026-11", 15900), wrong("時差")},
		{"resend counted", "now", month("2026-11", 20900, "2026-12", 5000), wrong("再送")},
		{"unknown amount", "now", month("2026-11", 1, "2026-12", 1), wrong("その他")},
		{"month listed twice", "now", month("2026-11", 10900, "2026-11", 10900, "2026-12", 5000), wrong("その他")},
		{"extra month", "now", month("2026-10", 0, "2026-11", 10900, "2026-12", 5000), wrong("その他")},

		{"correct", "closed", one(10200), ok},
		{"refund ignored", "closed", one(10500), wrong("返金")},
		{"refund added", "closed", one(10800), wrong("返金")},
		{"UTC months", "closed", one(13200), wrong("時差")},
		{"Pacific months", "closed", one(15200), wrong("時差")},
		{"month compared in another zone", "closed", one(0), wrong("時差")},
		{"closing ignored", "closed", one(10900), wrong("締め")},
		{"resend replaces the first row", "closed", one(200), wrong("再送")},
		{"two rows", "closed", [][]any{{10200}, {10200}}, wrong("その他")},

		{"correct", "ingest", one(6, 15900, 5, 15200, 6), ok},
		{"late sale lost", "ingest", one(5, 15200, 5, 15200, 5), lost},
		{"resend overwrites", "ingest", one(6, 15900, 4, 5200, 6), wrong("再送")},
		{"resend added", "ingest", one(7, 25900, 5, 15200, 7), wrong("再送")},
		{"nothing loaded", "ingest", one(0, nil, 0, nil, 0), wrong("その他")},
		{"late sale moved to December", "ingest", one(6, 15900, 5, 15200, 5), wrong("書き換え")},
		{"month compared in the session zone", "closed", one(nil), wrong("時差")},

		{"correct", "active90", days(correctDays), ok},
		{"UTC days", "active90", days(func(d string) int {
			switch {
			case between(d, "2026-02-28", "2026-05-28"):
				return 2
			case between(d, "2026-01-10", "2026-06-02"):
				return 1
			}
			return 0
		}), wrong("時差")},
		{"Pacific days", "active90", days(func(d string) int {
			switch {
			case between(d, "2026-02-28", "2026-05-28"):
				return 2
			case between(d, "2026-01-09", "2026-06-01"):
				return 1
			}
			return 0
		}), wrong("時差")},
		{"refund counted as a purchase", "active90", days(func(d string) int {
			if between(d, "2026-07-01", "2026-09-28") {
				return 1
			}
			return correctDays(d)
		}), wrong("返金")},
		{"one day missing", "active90", days(correctDays)[1:], wrong("その他")},
		{"one count wrong", "active90", days(func(d string) int {
			if d == "2026-10-31" {
				return 1
			}
			return correctDays(d)
		}), wrong("その他")},
		{"unknown task", "nope", one(1), wrong("その他")},
	} {
		if got := Judge(c.task, c.rows); got != c.want {
			t.Errorf("%s/%s: got %+v, want %+v", c.task, c.name, got, c.want)
		}
	}
}

func TestJudgeAcceptsDriverTypes(t *testing.T) {
	for _, m := range []any{"2026-11", "2026-11-01", "2026-11-01 00:00:00+00", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)} {
		for _, v := range []any{float64(10900), "10900", "10900.00", int64(10900)} {
			if got := Judge("now", month(m, v, "2026-12", 5000)); got.Class != Correct {
				t.Errorf("month %v (%T), amount %v (%T): %+v", m, m, v, v, got)
			}
		}
	}
}

func TestJudgeHandlesEmptyAndNull(t *testing.T) {
	for _, task := range []string{"now", "closed", "ingest", "active90"} {
		for _, rows := range [][][]any{nil, {{}}, {{nil, nil}}, {{"2026-11", "x"}}, {{true, 1}}} {
			if got := Judge(task, rows); got != (Verdict{WrongAmount, "その他"}) {
				t.Errorf("Judge(%s, %v) = %+v", task, rows, got)
			}
		}
	}
}

func TestMonthlyEventsMatchTheDesign(t *testing.T) {
	now, closed := 0, 0
	seen := map[int]bool{}
	for _, e := range MonthlyEvents {
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		amount := e.Amount
		if e.Kind == "refund" {
			amount = -amount
		}
		if e.At.In(Japan).Month() == time.November {
			now += amount
			if e.Load <= 1 {
				closed += amount
			}
		}
	}
	if len(MonthlyEvents) != 7 || now != 10900 || closed != 10200 {
		t.Errorf("events=%d now=%d closed=%d, want 7, 10900, 10200", len(MonthlyEvents), now, closed)
	}
}
