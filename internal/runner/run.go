// Package runner executes generated SQL and records what came back.
package runner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/guard"
	"github.com/okamyuji/monthly-close/internal/prompt"
	"github.com/okamyuji/monthly-close/internal/score"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

// Scored is a record with the verdict on one target. Its prompt is left out.
type Scored struct {
	generate.Record
	Target string   `json:"target"`
	Class  string   `json:"class"`
	Cause  string   `json:"cause,omitempty"`
	Error  string   `json:"error,omitempty"`
	Got    []string `json:"got,omitempty"`
}

const closeNovember = "INSERT INTO closings SELECT '2026-11-01'::DATE, 1"

// Run scores every record against the small fixture. It stops at the first
// failure that is not the fault of the SQL under test.
func Run(ctx context.Context, db *warehouse.DB, in []generate.Record) ([]Scored, error) {
	var out []Scored
	for _, task := range prompt.Tasks {
		ready := false
		for _, r := range in {
			if r.Task != task {
				continue
			}
			if !ready || task == "ingest" {
				if err := setUp(ctx, db, task); err != nil {
					return nil, fmt.Errorf("set up %s: %w", task, err)
				}
				ready = true
			}
			s, err := scoreOne(ctx, db, r)
			if err != nil {
				return nil, fmt.Errorf("arm %d %s %s rep %d: %w", r.Arm, r.Task, r.Model, r.Rep, err)
			}
			out = append(out, s)
		}
	}
	return out, nil
}

func scoreOne(ctx context.Context, db *warehouse.DB, r generate.Record) (Scored, error) {
	r.Prompt = ""
	s := Scored{Record: r, Target: db.Target}
	if err := guard.Check(r.Task, r.SQL); err != nil {
		s.Class, s.Error = score.SQLError, "実行せず: "+err.Error()
		return s, nil
	}
	execute := query
	if r.Task == "ingest" {
		execute = ingest
	}
	rows, err := execute(ctx, db, r.SQL)
	if err != nil {
		class, stop := failure(err)
		s.Class, s.Error = class, err.Error()
		return s, stop
	}
	v := score.Judge(r.Task, rows)
	s.Class, s.Cause, s.Got = v.Class, v.Cause, compact(r.Task, rows)
	return s, nil
}

// failure returns the class of an error that the SQL caused, or the error
// itself when the run cannot go on.
func failure(err error) (string, error) {
	switch {
	case errors.Is(err, warehouse.ErrTimeout):
		return score.TimedOut, nil
	case warehouse.IsSQLError(err):
		return score.SQLError, nil
	}
	return "", err
}

func query(ctx context.Context, db *warehouse.DB, sql string) ([][]any, error) {
	result, err := db.Query(ctx, sql)
	return result.Rows, err
}

// ingest applies load 1, closes November, and applies load 2.
func ingest(ctx context.Context, db *warehouse.DB, sql string) ([][]any, error) {
	for _, q := range []string{
		withLoad(sql, 1), closeNovember, insertEvents(score.MonthlyEvents, 2), withLoad(sql, 2),
	} {
		if err := db.Exec(ctx, q); err != nil {
			return nil, err
		}
	}
	return query(ctx, db, score.LedgerQuery)
}

func withLoad(sql string, load int) string {
	return strings.ReplaceAll(sql, "{load_id}", fmt.Sprint(load))
}

func setUp(ctx context.Context, db *warehouse.DB, task string) error {
	const columns = "(event_id INT, kind VARCHAR, customer_id INT, occurred_at TIMESTAMP_LTZ, amount_jpy INT, load_id INT)"
	statements := []string{
		"CREATE OR REPLACE TABLE raw" + columns,
		"CREATE OR REPLACE TABLE ledger" + columns,
		"CREATE OR REPLACE TABLE closings(closed_month DATE, load_id INT)",
	}
	switch task {
	case "ingest":
		statements = append(statements, insertEvents(score.MonthlyEvents, 1))
	case "active90":
		statements = append(statements, insertEvents(score.ActiveEvents, 1), insertEvents(score.ActiveEvents, 2))
	default:
		statements = append(statements, insertEvents(score.MonthlyEvents, 1), insertEvents(score.MonthlyEvents, 2), closeNovember)
	}
	for _, q := range statements {
		if err := db.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func insertEvents(events []score.Event, load int) string {
	var values []string
	for _, e := range events {
		if e.Load == load {
			// fakesnow cannot read a blank before the offset.
			values = append(values, fmt.Sprintf("(%d, '%s', %d, '%s', %d, %d)",
				e.ID, e.Kind, e.Customer, e.At.Format("2006-01-02 15:04:05-07:00"), e.Amount, e.Load))
		}
	}
	return "INSERT INTO raw SELECT column1, column2, column3, column4::TIMESTAMP_TZ::TIMESTAMP_LTZ, column5, column6 FROM VALUES " +
		strings.Join(values, ", ")
}

// compact renders rows for the record. Daily counts keep only the days on which
// the count changes, because a full result has hundreds of rows.
func compact(task string, rows [][]any) []string {
	var out []string
	var last []string
	for _, row := range rows {
		var cells []string
		for _, v := range row {
			if t, ok := v.(time.Time); ok {
				v = t.Format(time.DateTime)
			}
			cells = append(cells, fmt.Sprint(v))
		}
		if task == "active90" && len(cells) > 1 && slices.Equal(cells[1:], last) {
			continue
		}
		last = cells[1:]
		out = append(out, strings.Join(cells, ","))
	}
	return out
}
