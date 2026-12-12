package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/score"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

// Finished is the outcome of a statement that ended within the limit.
const Finished = "完走"

// Scaled is a record with its cost on one target. Except for the estimate, the
// measurements are zero unless the statement finished. MaxJoinRows is nil when
// it was not measured.
type Scaled struct {
	generate.Record
	Target         string   `json:"target"`
	Outcome        string   `json:"outcome"`
	Error          string   `json:"error,omitempty"`
	Rows           int      `json:"rows"`
	Seconds        float64  `json:"seconds"`
	MaxJoinRows    *float64 `json:"max_join_rows"`
	BytesScanned   float64  `json:"bytes_scanned"`
	EstimatedBytes float64  `json:"estimated_bytes"`
}

// Pick returns the correct records, at most limit for each arm, task and model.
func Pick(scored []Scored, limit int) []generate.Record {
	type group struct {
		arm         int
		task, model string
	}
	taken := map[group]int{}
	var out []generate.Record
	for _, s := range slices.SortedStableFunc(slices.Values(scored), func(a, b Scored) int {
		return cmp.Or(cmp.Compare(a.Arm, b.Arm), cmp.Compare(a.Task, b.Task), cmp.Compare(a.Model, b.Model), cmp.Compare(a.Rep, b.Rep))
	}) {
		g := group{s.Arm, s.Task, s.Model}
		if s.Class == score.Correct && taken[g] < limit {
			taken[g]++
			out = append(out, s.Record)
		}
	}
	return out
}

// Scale runs every record against rows generated events. On an error it
// returns what it measured so far.
func Scale(ctx context.Context, db *warehouse.DB, rows int, in []generate.Record) ([]Scaled, error) {
	if err := setUpScale(ctx, db, rows); err != nil {
		return nil, fmt.Errorf("set up: %w", err)
	}
	var out []Scaled
	for _, r := range in {
		s, err := scaleOne(ctx, db, rows, r)
		if err != nil {
			return out, fmt.Errorf("arm %d %s %s rep %d: %w", r.Arm, r.Task, r.Model, r.Rep, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func scaleOne(ctx context.Context, db *warehouse.DB, rows int, r generate.Record) (Scaled, error) {
	r.Prompt = ""
	s := Scaled{Record: r, Target: db.Target, Rows: rows, Outcome: Finished}
	if r.Task == "ingest" {
		if err := db.Exec(ctx, "CREATE OR REPLACE TABLE ledger CLONE first_load"); err != nil {
			return s, err
		}
	}
	err := measure(ctx, db, withLoad(r.SQL, 2), &s)
	if err != nil {
		class, stop := failure(err)
		s.Outcome, s.Error = class, err.Error()
		return s, stop
	}
	return s, nil
}

func measure(ctx context.Context, db *warehouse.DB, sql string, s *Scaled) error {
	var err error
	if s.EstimatedBytes, err = db.EstimatedBytes(ctx, sql); err != nil {
		return err
	}
	result, err := db.Query(ctx, sql)
	if err != nil {
		return err
	}
	s.Seconds = result.Elapsed.Seconds()
	if db.Target == warehouse.Local && s.Task == "ingest" {
		return nil
	}
	stats, err := db.Stats(ctx, result.QueryID)
	s.MaxJoinRows, s.BytesScanned = &stats.MaxJoinRows, stats.BytesScanned
	return err
}

func setUpScale(ctx context.Context, db *warehouse.DB, rows int) error {
	result, err := db.Query(ctx, "SHOW WAREHOUSES LIKE 'MONTHLY_CLOSE_WH'")
	if err := errors.Join(err, checkWarehouse(result.Rows)); err != nil {
		return err
	}
	if err := db.SetTimeout(ctx, 10*time.Minute); err != nil {
		return err
	}
	for _, q := range []string{
		eventsTable(rows),
		"CREATE OR REPLACE TABLE first_load AS SELECT * FROM raw WHERE load_id = 1",
		"CREATE OR REPLACE TABLE ledger AS SELECT * FROM first_load",
		"CREATE OR REPLACE TABLE closings(closed_month DATE, load_id INT)",
		closeNovember,
	} {
		if err := db.Exec(ctx, q); err != nil {
			return err
		}
	}
	return db.SetTimeout(ctx, warehouse.Limit)
}

// checkWarehouse keeps measurements comparable: an adaptive warehouse changes its size by itself.
func checkWarehouse(rows [][]any) error {
	if len(rows) != 1 || fmt.Sprint(rows[0][2:4]) != "[STANDARD X-Small]" {
		return fmt.Errorf("want one STANDARD X-Small warehouse, got %v", rows)
	}
	return nil
}

// eventsTable spreads the events over January 1 to December 10, 2026 in Japan.
// Every hundredth row arrives in load 2, and a tenth of those repeat a row of load 1.
func eventsTable(rows int) string {
	return fmt.Sprintf(`CREATE OR REPLACE TABLE raw AS
WITH seq AS (SELECT SEQ8()::BIGINT AS i FROM TABLE(GENERATOR(ROWCOUNT => %d))),
events AS (SELECT IFF(MOD(i, 1000) = 0, i + 1, i) AS e, IFF(MOD(i, 100) = 0, 2, 1) AS load_id FROM seq)
SELECT e::INT AS event_id, IFF(MOD(e, 50) = 7, 'refund', 'sale')::VARCHAR AS kind,
  (1 + MOD(e * 7919, %d))::INT AS customer_id,
  DATEADD(second, MOD(FLOOR(e * 344 * 86400 / %d), 344 * 86400)::INT, '2026-01-01 00:00:00+09:00'::TIMESTAMP_TZ)::TIMESTAMP_LTZ AS occurred_at,
  (100 + MOD(e * 17, 19900))::INT AS amount_jpy, load_id::INT AS load_id
FROM events`, rows, rows/100, rows)
}
