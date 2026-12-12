// Package warehouse runs SQL on fakesnow or on Snowflake through one session.
package warehouse

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	sf "github.com/snowflakedb/gosnowflake/v2"
)

// Limit is how long one statement may run.
const Limit = 60 * time.Second

// The targets accepted by Open.
const (
	Local     = "local"
	Snowflake = "snowflake"
)

// ErrTimeout reports a statement that ran past its limit.
var ErrTimeout = errors.New("statement timeout")

// Error numbers of Snowflake.
const (
	statementTimeout     = 630
	subqueryWithManyRows = 90150
)

var errCrashed = errors.New("fakesnow crashed on the statement")

// DB is one session with a schema of its own.
type DB struct {
	Target  string
	schema  string
	pool    *sql.DB
	conn    *sql.Conn
	timeout time.Duration
}

// Result holds the rows of a query as the driver returned them.
type Result struct {
	Rows    [][]any
	QueryID string
	Elapsed time.Duration
}

// Open connects to target and creates schema, replacing an old one.
func Open(ctx context.Context, target, schema string) (*DB, error) {
	dsn := "autoConfig"
	switch target {
	case Local:
		dsn = "user:pw@127.0.0.1:18617/d/s?account=fakesnow&protocol=http&maxRetryCount=1"
	case Snowflake:
		if err := os.Setenv("SNOWFLAKE_DEFAULT_CONNECTION_NAME", "monthly_close"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown target %q, want %s or %s", target, Local, Snowflake)
	}
	pool, err := sql.Open("snowflake", dsn)
	if err != nil {
		return nil, err
	}
	// USE and ALTER SESSION hold for one session, so the pool must not add another.
	conn, err := pool.Conn(ctx)
	if err != nil {
		return nil, errors.Join(err, pool.Close())
	}
	db := &DB{Target: target, schema: schema, pool: pool, conn: conn}
	if err := db.prepare(ctx); err != nil {
		return nil, errors.Join(err, db.Close(ctx))
	}
	return db, nil
}

func (db *DB) prepare(ctx context.Context) error {
	setup := []string{
		"USE DATABASE monthly_close",
		// fakesnow cannot replace a schema that still holds tables.
		"DROP SCHEMA IF EXISTS " + db.schema, "CREATE SCHEMA " + db.schema, "USE SCHEMA " + db.schema,
	}
	if db.Target == Local {
		setup = append([]string{"CREATE DATABASE IF NOT EXISTS monthly_close"}, setup...)
		setup = append(setup, "PRAGMA enable_profiling='json'", "PRAGMA profiling_output='"+profilePath+"'")
	} else {
		setup = append(setup, "ALTER SESSION SET USE_CACHED_RESULT = FALSE",
			// The default of a new account. It decides which comparisons of dates and times hold.
			"ALTER SESSION SET TIMEZONE = 'America/Los_Angeles'")
	}
	if err := db.SetTimeout(ctx, Limit); err != nil {
		return err
	}
	for _, q := range setup {
		if err := db.Exec(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// SetTimeout changes the limit of later statements. Snowflake rounds it up to seconds.
func (db *DB) SetTimeout(ctx context.Context, d time.Duration) error {
	if db.Target == Local {
		db.timeout = d
		return nil
	}
	// The server enforces the limit; the client waits longer and then gives up on the network.
	db.timeout = d + 30*time.Second
	return db.Exec(ctx, fmt.Sprintf("ALTER SESSION SET STATEMENT_TIMEOUT_IN_SECONDS = %.0f", math.Ceil(d.Seconds())))
}

// Close drops the schema and ends the session, also after ctx was canceled.
func (db *DB) Close(ctx context.Context) error {
	err := db.Exec(context.WithoutCancel(ctx), "DROP SCHEMA IF EXISTS monthly_close."+db.schema)
	return errors.Join(err, db.conn.Close(), db.pool.Close())
}

// Exec runs a statement whose rows do not matter.
func (db *DB) Exec(ctx context.Context, query string) error {
	_, err := db.Query(ctx, query)
	return err
}

// Query runs one statement and reads all rows.
func (db *DB) Query(ctx context.Context, query string) (Result, error) {
	limited, cancel := context.WithTimeout(ctx, db.timeout)
	defer cancel()
	ids := make(chan string, 1)
	start := time.Now()
	rows, err := db.conn.QueryContext(sf.WithQueryIDChan(limited, ids), query)
	if err != nil {
		return Result{}, db.classify(limited, err)
	}
	result := Result{QueryID: <-ids}
	result.Rows, err = readAll(rows)
	if err != nil {
		return Result{}, db.classify(limited, err)
	}
	result.Elapsed = time.Since(start)
	return result, nil
}

func readAll(rows *sql.Rows) (_ [][]any, err error) {
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out [][]any
	for rows.Next() {
		row := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range row {
			targets[i] = &row[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (db *DB) classify(ctx context.Context, err error) error {
	var e *sf.SnowflakeError
	if errors.As(err, &e) && e.Number == statementTimeout {
		return ErrTimeout
	}
	// fakesnow has no statement timeout, so the client's limit stands in for it.
	if db.Target == Local && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimeout
	}
	// fakesnow answers 500 when DuckDB raises an error that it does not translate.
	if db.Target == Local && strings.Contains(err.Error(), "HTTP Status: 500") {
		return fmt.Errorf("%w: %w", errCrashed, err)
	}
	return err
}

// IsSQLError reports whether the server rejected the statement itself. Other
// errors, such as a suspended warehouse, would fail every later statement too.
func IsSQLError(err error) bool {
	if errors.Is(err, errCrashed) {
		return true
	}
	var e *sf.SnowflakeError
	if !errors.As(err, &e) {
		return false
	}
	switch e.SQLState {
	case "42501": // missing privilege
		return false
	case "22000": // covers faults of the statement and of the warehouse
		return e.Number == subqueryWithManyRows
	case "02000", "99999": // unknown function; not implemented in fakesnow
		return true
	}
	return strings.HasPrefix(e.SQLState, "42") || strings.HasPrefix(e.SQLState, "22")
}
