package warehouse

import (
	"context"
	"os"
	"testing"
)

func TestMaxJoinRowsFromProfile(t *testing.T) {
	b, err := os.ReadFile("testdata/profile.json")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := maxJoinRows(string(b)); err != nil || got != 84610787 {
		t.Errorf("maxJoinRows = %v, %v, want 84610787", got, err)
	}
}

func TestMaxJoinRowsWithoutJoin(t *testing.T) {
	if got, err := maxJoinRows(`{"operator": [{"type": "TABLE_SCAN", "intermediate_rows": 5}]}`); err != nil || got != 0 {
		t.Errorf("maxJoinRows = %v, %v, want 0", got, err)
	}
	if _, err := maxJoinRows("{"); err == nil {
		t.Error("a broken profile was accepted")
	}
}

func TestStatsCountTheRowsOfAJoin(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	const numbers = "(SELECT SEQ4() AS n FROM TABLE(GENERATOR(ROWCOUNT => 200)))"
	for _, q := range []string{"CREATE TABLE a AS SELECT * FROM " + numbers, "CREATE TABLE b AS SELECT * FROM " + numbers} {
		if err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.Query(ctx, "SELECT COUNT(a.n + b.n) FROM a JOIN b ON a.n <> b.n")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := db.Stats(ctx, got.QueryID)
	if err != nil || stats.MaxJoinRows != 200*199 {
		t.Errorf("Stats = %+v, %v, want 39800 joined rows", stats, err)
	}
	inserted, err := db.Query(ctx, "INSERT INTO a SELECT a.n FROM a JOIN b ON a.n <> b.n")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := db.Stats(ctx, inserted.QueryID); target() == Snowflake && (err != nil || s.MaxJoinRows != 200*199) {
		t.Errorf("Stats of an INSERT = %+v, %v, want 39800 joined rows", s, err)
	}
	if target() == Snowflake && stats.BytesScanned <= 0 {
		t.Errorf("bytes scanned = %v", stats.BytesScanned)
	}
}

func TestEstimatedBytes(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	if err := db.Exec(ctx, "CREATE TABLE a AS SELECT SEQ4() AS n FROM TABLE(GENERATOR(ROWCOUNT => 1000))"); err != nil {
		t.Fatal(err)
	}
	got, err := db.EstimatedBytes(ctx, "SELECT SUM(n) FROM a")
	if err != nil || (got > 0) != (target() == Snowflake) {
		t.Errorf("EstimatedBytes = %v, %v", got, err)
	}
}

func TestAssignedBytes(t *testing.T) {
	if got, err := assignedBytes(`{"GlobalStats": {"partitionsTotal": 1, "bytesAssigned": 1024}}`); err != nil || got != 1024 {
		t.Errorf("assignedBytes = %v, %v, want 1024", got, err)
	}
	if _, err := assignedBytes("not JSON"); err == nil {
		t.Error("a broken plan was accepted")
	}
}

func TestNumbers(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	var a, b float64
	if err := db.numbers(ctx, "SELECT 1.5, 20", &a, &b); err != nil || a != 1.5 || b != 20 {
		t.Errorf("numbers = %v, %v, %v", a, b, err)
	}
	if err := db.numbers(ctx, "SELECT 'x'", &a); err == nil {
		t.Error("text was read as a number")
	}
	if err := db.numbers(ctx, "SELECT * FROM no_such_table", &a); !IsSQLError(err) {
		t.Errorf("a failed query returned %v", err)
	}
}

func TestSnowflakeMeasurementsReportFailures(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	db.Target = Snowflake
	if _, err := db.Stats(ctx, "no-such-query"); err == nil {
		t.Error("Stats accepted an unknown query ID")
	}
	if _, err := db.EstimatedBytes(ctx, "SELECT * FROM no_such_table"); err == nil {
		t.Error("EstimatedBytes accepted a query that cannot run")
	}
}
