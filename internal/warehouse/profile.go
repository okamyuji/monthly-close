package warehouse

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// profilePath is a file inside the fakesnow container.
const profilePath = "/tmp/last.json"

// Stats describes the work behind one finished query.
type Stats struct {
	MaxJoinRows  float64
	BytesScanned float64
}

// Stats returns the work of the query. The local target keeps only the last
// SELECT, so call it right after Query. It cannot measure an INSERT or MERGE:
// fakesnow follows them with a SELECT of its own.
func (db *DB) Stats(ctx context.Context, queryID string) (Stats, error) {
	if db.Target == Local {
		result, err := db.Query(ctx, "SELECT content FROM read_text('"+profilePath+"')")
		if err != nil {
			return Stats{}, err
		}
		rows, err := maxJoinRows(fmt.Sprint(result.Rows[0][0]))
		return Stats{MaxJoinRows: rows}, err
	}
	var s Stats
	err := db.numbers(ctx, `SELECT
		COALESCE(MAX(IFF(operator_type ILIKE '%join%', operator_statistics:output_rows::FLOAT, 0)), 0),
		COALESCE(SUM(operator_statistics:io:bytes_scanned::FLOAT), 0)
		FROM TABLE(GET_QUERY_OPERATOR_STATS('`+queryID+`'))`, &s.MaxJoinRows, &s.BytesScanned)
	return s, err
}

// EstimatedBytes returns how much Snowflake plans to read. The local target has no estimate.
func (db *DB) EstimatedBytes(ctx context.Context, query string) (float64, error) {
	if db.Target == Local {
		return 0, nil
	}
	result, err := db.Query(ctx, "EXPLAIN USING JSON "+query)
	if err != nil {
		return 0, err
	}
	return assignedBytes(fmt.Sprint(result.Rows[0][0]))
}

func assignedBytes(plan string) (float64, error) {
	var p struct {
		GlobalStats struct{ BytesAssigned float64 }
	}
	if err := json.Unmarshal([]byte(plan), &p); err != nil {
		return 0, fmt.Errorf("plan: %w", err)
	}
	return p.GlobalStats.BytesAssigned, nil
}

// numbers reads the single row of query into targets.
func (db *DB) numbers(ctx context.Context, query string, targets ...any) error {
	result, err := db.Query(ctx, query)
	if err != nil {
		return err
	}
	for i, target := range targets {
		if _, err := fmt.Sscan(fmt.Sprint(result.Rows[0][i]), target); err != nil {
			return err
		}
	}
	return nil
}

type operator struct {
	Type     string     `json:"type"`
	Rows     float64    `json:"intermediate_rows"`
	Children []operator `json:"children"`
}

func maxJoinRows(profile string) (float64, error) {
	var root struct {
		Operator []operator `json:"operator"`
	}
	if err := json.Unmarshal([]byte(profile), &root); err != nil {
		return 0, fmt.Errorf("profile: %w", err)
	}
	return operator{Children: root.Operator}.maxJoin(), nil
}

func (o operator) maxJoin() float64 {
	var most float64
	if strings.Contains(o.Type, "JOIN") {
		most = o.Rows
	}
	for _, c := range o.Children {
		most = max(most, c.maxJoin())
	}
	return most
}
