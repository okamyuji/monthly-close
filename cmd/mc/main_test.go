package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/jsonfile"
	"github.com/okamyuji/monthly-close/internal/runner"
	"github.com/okamyuji/monthly-close/internal/score"
)

func TestRunRejectsBadArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := errors.Join(jsonfile.Write(sqlFile, []generate.Record{}), jsonfile.Write(picksFile, []runner.Scored{})); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "usage"},
		{[]string{"nope"}, "usage"},
		{[]string{"generate", "-reps", "0"}, "reps"},
		{[]string{"generate", "-unknown"}, "unknown"},
		{[]string{"run", "-target", "nope"}, "nope"},
		{[]string{"run", "-unknown"}, "unknown"},
		{[]string{"scale", "-target", "nope"}, "nope"},
		{[]string{"scale", "-rows", "999"}, "rows"},
		{[]string{"scale", "-unknown"}, "unknown"},
	} {
		err := run(context.Background(), c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("run(%q) = %v, want an error about %q", c.args, err, c.want)
		}
	}
}

func TestRunScoresSavedSQL(t *testing.T) {
	t.Chdir(t.TempDir())
	in := []generate.Record{{Model: "m", Arm: 1, Task: "closed", Rep: 1, SQL: "SELECT 10200"}}
	if err := jsonfile.Write(sqlFile, in); err != nil {
		t.Fatal(err)
	}
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	os.Args = []string{"mc", "run", "-target", "local"}
	main()
	got, err := jsonfile.Read[runner.Scored]("data/result-local.json")
	if err != nil || len(got) != 1 || got[0].Class != score.Correct {
		t.Errorf("saved %+v, %v", got, err)
	}
}

func TestRunNeedsGeneratedSQL(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := run(context.Background(), []string{"run", "-target", "local"}); err == nil {
		t.Error("run returned no error without data/sql.json")
	}
}

func TestScaleSavesWhatItMeasured(t *testing.T) {
	t.Chdir(t.TempDir())
	pick := func(arm, rep int, task, sql string) runner.Scored {
		return runner.Scored{Record: generate.Record{Model: "m", Arm: arm, Task: task, Rep: rep, SQL: sql}, Class: score.Correct}
	}
	insert := "INSERT INTO ledger SELECT * FROM raw WHERE load_id = {load_id}"
	good := []runner.Scored{
		pick(1, 1, "closed", "SELECT 1"), pick(1, 2, "closed", "SELECT 1"), pick(1, 3, "closed", "SELECT 1"),
		pick(1, 4, "closed", "SELECT 1"), pick(2, 1, "ingest", insert),
	}
	// Losing first_load breaks the preparation of the next ingest record.
	broken := []runner.Scored{pick(1, 1, "closed", "DROP TABLE first_load"), pick(2, 1, "ingest", insert)}
	for _, c := range []struct {
		in    []runner.Scored
		fails bool
		file  string
		saved int
	}{
		{good, false, "data/scale-local.json", 4},
		{broken, true, "data/scale-local.partial.json", 1},
		{broken, true, "data/scale-local.json", 4},
	} {
		if err := jsonfile.Write(picksFile, c.in); err != nil {
			t.Fatal(err)
		}
		err := run(context.Background(), []string{"scale", "-target", "local", "-rows", "1000"})
		got, readErr := jsonfile.Read[runner.Scaled](c.file)
		if (err != nil) != c.fails || readErr != nil || len(got) != c.saved {
			t.Errorf("error %v, %v with %d records in %s, want %d", err, readErr, len(got), c.file, c.saved)
		}
	}
}

func TestScaleKeepsPartialWhenPreparationFails(t *testing.T) {
	t.Chdir(t.TempDir())
	partial := "data/scale-local.partial.json"
	if err := errors.Join(jsonfile.Write(picksFile, []runner.Scored{}), jsonfile.Write(partial, []runner.Scaled{{Rows: 7}})); err != nil {
		t.Fatal(err)
	}
	// Creating this many rows takes longer than the deadline.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := run(ctx, []string{"scale", "-target", "local", "-rows", "50000000"})
	if err == nil || !strings.Contains(err.Error(), "set up") {
		t.Fatalf("error = %v, want one from the preparation", err)
	}
	if got, err := jsonfile.Read[runner.Scaled](partial); err != nil || len(got) != 1 || got[0].Rows != 7 {
		t.Errorf("partial = %+v, %v, want the earlier record", got, err)
	}
}

func TestScaleNeedsSnowflakeResults(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := run(context.Background(), []string{"scale", "-target", "local"}); err == nil {
		t.Error("scale returned no error without " + picksFile)
	}
}

func TestReportJoinsBothTargets(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := run(context.Background(), []string{"report"}); err == nil {
		t.Error("report returned no error without results")
	}
	r := generate.Record{Model: "m", Arm: 1, Task: "now", Rep: 1}
	write := func(target string) {
		err := errors.Join(
			jsonfile.Write("data/result-"+target+".json", []runner.Scored{{Record: r, Target: target, Class: score.Correct}}),
			jsonfile.Write("data/scale-"+target+".json", []runner.Scaled{{Record: r, Target: target, Outcome: runner.Finished}}))
		if err != nil {
			t.Fatal(err)
		}
	}
	write("local")
	write("snowflake")
	if err := run(context.Background(), []string{"report"}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile("data/report.md"); err != nil || !strings.Contains(string(b), "| 1 | 1/1（100%） | 1/1（100%） |") {
		t.Errorf("report = %s, %v", b, err)
	}
	if err := jsonfile.Write("data/scale-local.json", []runner.Scaled{}); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"report"}); err == nil {
		t.Error("report accepted a missing measurement")
	}
}
