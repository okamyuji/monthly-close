package warehouse

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	sf "github.com/snowflakedb/gosnowflake/v2"
)

func target() string {
	if t := os.Getenv("MC_TARGET"); t != "" {
		return t
	}
	return "local"
}

func open(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), target(), "MC_TEST_WAREHOUSE")
	if err != nil {
		t.Fatalf("run make up first: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return db
}

func TestQueryReturnsRowsAndQueryID(t *testing.T) {
	got, err := open(t).Query(context.Background(), "SELECT 'a', 1 UNION ALL SELECT 'b', 2 ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	if s := fmt.Sprint(got.Rows); s != "[[a 1] [b 2]]" {
		t.Errorf("rows = %s", s)
	}
	if got.QueryID == "" || got.Elapsed <= 0 {
		t.Errorf("query ID %q, elapsed %v", got.QueryID, got.Elapsed)
	}
}

func TestErrorsOfTheStatementAreSQLErrors(t *testing.T) {
	db := open(t)
	for _, q := range []string{"SELECT FROM WHERE", "SELECT * FROM no_such_table"} {
		_, err := db.Query(context.Background(), q)
		if err == nil || !IsSQLError(err) {
			t.Errorf("%s: %v is not reported as an SQL error", q, err)
		}
	}
	if err := db.Exec(context.Background(), "INSERT INTO no_such_table SELECT 1"); !IsSQLError(err) {
		t.Errorf("Exec: %v is not reported as an SQL error", err)
	}
}

func TestTimeout(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	if err := db.SetTimeout(ctx, 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	const slow = `WITH b AS (SELECT SEQ4() AS id, MOD(SEQ4(), 1000) AS k FROM TABLE(GENERATOR(ROWCOUNT => 2000000)))
 SELECT SUM(x.id * y.id) FROM b x JOIN b y ON x.k = y.k`
	if _, err := db.Query(ctx, slow); !errors.Is(err, ErrTimeout) {
		t.Fatalf("error = %v, want ErrTimeout", err)
	}
	if err := db.SetTimeout(ctx, Limit); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(ctx, "SELECT 1"); err != nil {
		t.Errorf("the session is unusable after a timeout: %v", err)
	}
}

func TestClosedConnectionIsNotAnSQLError(t *testing.T) {
	db, err := Open(context.Background(), target(), "MC_TEST_WAREHOUSE_CLOSED")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, err = db.Query(context.Background(), "SELECT 1")
	if err == nil || IsSQLError(err) || errors.Is(err, ErrTimeout) {
		t.Errorf("error = %v, want a connection error", err)
	}
}

func TestCloseDropsTheSchemaAfterAnInterrupt(t *testing.T) {
	ctx := context.Background()
	first, err := Open(ctx, target(), "MC_TEST_WAREHOUSE_DROP")
	if err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := first.Close(canceled); err != nil {
		t.Fatal(err)
	}
	got, err := open(t).Query(ctx, "SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = 'MC_TEST_WAREHOUSE_DROP'")
	if err != nil || fmt.Sprint(got.Rows) != "[[0]]" {
		t.Errorf("schemas left = %v, %v", got.Rows, err)
	}
}

func TestOpenRejectsUnknownTarget(t *testing.T) {
	if _, err := Open(context.Background(), "nope", "S"); err == nil {
		t.Error("Open accepted an unknown target")
	}
}

func TestOpenReportsMissingSnowflakeSettings(t *testing.T) {
	t.Setenv("SNOWFLAKE_HOME", t.TempDir())
	if db, err := Open(context.Background(), Snowflake, "MC_TEST_MISSING"); err == nil || db != nil {
		t.Errorf("Open = %v, %v, want only an error", db, err)
	}
}

func TestClientWaitsLongerThanTheSnowflakeLimit(t *testing.T) {
	db := open(t)
	db.Target = Snowflake
	// fakesnow does not know the setting and rejects it.
	if err := db.SetTimeout(context.Background(), 5*time.Second); err != nil && target() == Snowflake {
		t.Fatal(err)
	}
	if db.timeout != 35*time.Second {
		t.Errorf("client timeout = %v, want 35s", db.timeout)
	}
}

func TestOpenReplacesALeftoverSchema(t *testing.T) {
	ctx := context.Background()
	left := open(t)
	if err := left.Exec(ctx, "CREATE TABLE leftover(a INT)"); err != nil {
		t.Fatal(err)
	}
	if err := open(t).Exec(ctx, "SELECT * FROM leftover"); !IsSQLError(err) {
		t.Errorf("the old table is still there: %v", err)
	}
}

func TestOnlyFaultsOfTheStatementAreSQLErrors(t *testing.T) {
	for _, c := range []struct {
		number int
		state  string
		want   bool
	}{
		{1003, "42000", true},   // syntax error
		{2003, "42S02", true},   // unknown table
		{2139, "02000", true},   // unknown function
		{100051, "22012", true}, // division by zero
		{90150, "22000", true},  // subquery with two rows
		{9999, "99999", true},   // not implemented in fakesnow
		{3001, "42501", false},  // missing privilege
		{606, "57P03", false},   // no warehouse
		{90000, "22000", false}, // mixed state, such as a suspended warehouse
		{260000, "", false},     // failure of the driver
	} {
		if got := IsSQLError(&sf.SnowflakeError{Number: c.number, SQLState: c.state}); got != c.want {
			t.Errorf("IsSQLError(%d, %s) = %v, want %v", c.number, c.state, got, c.want)
		}
	}
	if IsSQLError(errors.New("connection refused")) {
		t.Error("a lost connection counts as an SQL error")
	}
}

func TestCrashOnAStatementIsAnSQLError(t *testing.T) {
	db := open(t)
	// fakesnow answers HTTP 500 for this format; Snowflake rejects the value.
	if err := db.Exec(context.Background(), "SELECT TO_TIMESTAMP_TZ('x +09:00', 'YYYY-MM-DD HH24:MI:SS TZH:TZM')"); !IsSQLError(err) {
		t.Errorf("error = %v, want an SQL error", err)
	}
	if err := db.Exec(context.Background(), "SELECT 1"); err != nil {
		t.Errorf("the session is lost: %v", err)
	}
}
