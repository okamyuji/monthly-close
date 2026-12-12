package score

import (
	"fmt"
	"time"
	_ "time/tzdata" // LoadLocation must work in images without zone files.
)

// Event is one row of the raw table.
type Event struct {
	ID       int
	Kind     string
	Customer int
	At       time.Time
	Amount   int
	Load     int
}

// Japan is the zone that decides days and months in the definitions.
var Japan = time.FixedZone("JST", japanOffset)

const japanOffset = 9 * 60 * 60

func jst(month time.Month, day, hour int) time.Time {
	return time.Date(2026, month, day, hour, 0, 0, 0, Japan)
}

// MonthlyEvents serve now, closed and ingest. November closes at load 1.
// Event 4 and event 6 move to November under Pacific time, event 6 also under UTC.
var MonthlyEvents = []Event{
	{1, "sale", 1, jst(11, 15, 12), 10000, 1},
	{2, "sale", 1, jst(11, 20, 12), 500, 1},
	{3, "refund", 1, jst(11, 25, 12), 300, 1},
	{4, "sale", 1, jst(12, 1, 10), 2000, 1},
	{6, "sale", 1, jst(12, 1, 8), 3000, 1},
	{1, "sale", 1, jst(11, 15, 12), 10000, 2},
	{5, "sale", 1, jst(11, 28, 12), 700, 2},
}

// ActiveEvents serve active90.
var ActiveEvents = []Event{
	{1, "sale", 1, jst(1, 10, 12), 1000, 1},
	{2, "sale", 2, jst(3, 1, 8), 1000, 1},
	{3, "sale", 1, jst(3, 5, 12), 1000, 1},
	{4, "refund", 2, jst(7, 1, 12), 1000, 1},
	{1, "sale", 1, jst(1, 10, 12), 1000, 2},
}

// activeDays returns the rows of active90 when days follow zone.
func activeDays(zone *time.Location, countRefunds bool) [][]any {
	var rows [][]any
	end := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	for day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); !day.After(end); day = day.AddDate(0, 0, 1) {
		customers := map[int]bool{}
		for _, e := range ActiveEvents {
			y, m, d := e.At.In(zone).Date()
			bought := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
			if (e.Kind == "sale" || countRefunds) && !bought.After(day) && day.Before(bought.AddDate(0, 0, 90)) {
				customers[e.Customer] = true
			}
		}
		rows = append(rows, []any{day, len(customers)})
	}
	return rows
}

func pacific() *time.Location {
	zone, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic(fmt.Sprintf("embedded zone data: %v", err))
	}
	return zone
}
