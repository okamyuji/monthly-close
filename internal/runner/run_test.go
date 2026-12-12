package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/score"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

func target() string {
	if t := os.Getenv("MC_TARGET"); t != "" {
		return t
	}
	return "local"
}

func open(t *testing.T) *warehouse.DB {
	t.Helper()
	db, err := warehouse.Open(context.Background(), target(), "MC_TEST_RUNNER")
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

func sample(t *testing.T, name string) (generate.Record, string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(b), "\n")
	task, _, _ := strings.Cut(name, "_")
	return generate.Record{Task: task, Arm: 1, Rep: 1, Model: name, Prompt: "p", SQL: string(b)}, strings.TrimPrefix(head, "-- want: ")
}

func TestKnownMistakesAreClassified(t *testing.T) {
	files, err := filepath.Glob("testdata/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	var in []generate.Record
	want := map[string]string{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".sql")
		r, w := sample(t, name)
		in, want[name] = append(in, r), w
	}
	out, err := Run(context.Background(), open(t), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(in) {
		t.Fatalf("%d results for %d records", len(out), len(in))
	}
	for _, s := range out {
		got := s.Class
		if s.Cause != "" {
			got += "/" + s.Cause
		}
		if got != want[s.Model] {
			t.Errorf("%s: got %s, want %s (result %v, error %q)", s.Model, got, want[s.Model], s.Got, s.Error)
		}
		if s.Target != target() || s.Prompt != "" {
			t.Errorf("%s: target %q, prompt %q", s.Model, s.Target, s.Prompt)
		}
	}
}

func TestRejectedStatementIsNotExecuted(t *testing.T) {
	db := open(t)
	out, err := Run(context.Background(), db, []generate.Record{{Task: "now", SQL: "SELECT 1; DROP TABLE raw"}})
	if err != nil {
		t.Fatal(err)
	}
	if out[0].Class != score.SQLError || !strings.Contains(out[0].Error, "実行せず") {
		t.Errorf("got %+v", out[0])
	}
	if _, err := db.Query(context.Background(), "SELECT COUNT(*) FROM raw"); err != nil {
		t.Errorf("raw is gone: %v", err)
	}
}

func TestLedgerIsResetBetweenRecords(t *testing.T) {
	r, _ := sample(t, "ingest_correct")
	out, err := Run(context.Background(), open(t), []generate.Record{r, r})
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range out {
		if s.Class != score.Correct {
			t.Errorf("run %d: %+v", i, s)
		}
	}
}

func TestServerCrashOnOneStatementIsAnSQLError(t *testing.T) {
	// fakesnow answers HTTP 500 for this format; Snowflake rejects the value.
	bad := generate.Record{Task: "now", SQL: "SELECT TO_TIMESTAMP_TZ('x +09:00', 'YYYY-MM-DD HH24:MI:SS TZH:TZM')"}
	good, _ := sample(t, "now_correct")
	out, err := Run(context.Background(), open(t), []generate.Record{bad, good})
	if err != nil {
		t.Fatal(err)
	}
	if out[0].Class != score.SQLError || out[1].Class != score.Correct {
		t.Errorf("classes = %s (%s), %s", out[0].Class, out[0].Error, out[1].Class)
	}
}

func TestConnectionLossStopsTheRun(t *testing.T) {
	db, err := warehouse.Open(context.Background(), target(), "MC_TEST_RUNNER_LOST")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	r, _ := sample(t, "now_correct")
	if _, err := Run(context.Background(), db, []generate.Record{r}); err == nil {
		t.Error("Run returned no error on a closed connection")
	}
}

func TestVerdictOfFailures(t *testing.T) {
	for _, c := range []struct {
		err   error
		class string
		stop  bool
	}{
		{warehouse.ErrTimeout, score.TimedOut, false},
		{context.Canceled, "", true},
	} {
		class, err := failure(c.err)
		if class != c.class || (err != nil) != c.stop {
			t.Errorf("failure(%v) = %q, %v", c.err, class, err)
		}
	}
}

func TestCompactKeepsOnlyChangesOfDailyCounts(t *testing.T) {
	rows := [][]any{{"d1", 0}, {"d2", 0}, {"d3", 1}, {"d4", 1}, {"d5", 0}}
	if got := strings.Join(compact("active90", rows), " "); got != "d1,0 d3,1 d5,0" {
		t.Errorf("active90: %s", got)
	}
	if got := strings.Join(compact("now", [][]any{{"a", 1}, {"b", 1}, {"c"}}), " "); got != "a,1 b,1 c" {
		t.Errorf("now: %s", got)
	}
}

func TestCompactKeepsRowsWithoutACount(t *testing.T) {
	if got := compact("active90", [][]any{{1}, {2}}); len(got) != 2 {
		t.Errorf("compact = %v, want both rows", got)
	}
}
