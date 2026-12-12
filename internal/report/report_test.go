package report

import (
	"os"
	"strings"
	"testing"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/runner"
	"github.com/okamyuji/monthly-close/internal/score"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

func record(arm int, task string, rep int) generate.Record {
	return generate.Record{Model: "m", Arm: arm, Task: task, Rep: rep, SQL: "SELECT 1"}
}

func both(r generate.Record, local, real score.Verdict) []runner.Scored {
	return []runner.Scored{
		{Record: r, Target: warehouse.Local, Class: local.Class, Cause: local.Cause},
		{Record: r, Target: warehouse.Snowflake, Class: real.Class, Cause: real.Cause},
	}
}

func cost(r generate.Record, local, real string, seconds float64, joined *float64) []runner.Scaled {
	return []runner.Scaled{
		{Record: r, Target: warehouse.Local, Outcome: local, Rows: 100, MaxJoinRows: joined},
		{Record: r, Target: warehouse.Snowflake, Outcome: real, Rows: 10000, Seconds: seconds},
	}
}

func sample() ([]runner.Scored, []runner.Scaled) {
	ok := score.Verdict{Class: score.Correct}
	zone := score.Verdict{Class: score.WrongAmount, Cause: "時差"}
	var scored []runner.Scored
	for _, s := range [][]runner.Scored{
		both(record(1, "now", 1), ok, zone),
		both(record(1, "now", 2), ok, zone),
		both(record(1, "now", 3), zone, zone),
		both(record(1, "active90", 1), ok, score.Verdict{Class: score.SQLError}),
		both(record(3, "now", 1), ok, ok),
		both(record(3, "active90", 1), ok, ok),
	} {
		scored = append(scored, s...)
	}
	few, limit, many := 5.0, 1000.0, 1001.0
	var scaled []runner.Scaled
	for _, s := range [][]runner.Scaled{
		cost(record(3, "now", 1), runner.Finished, runner.Finished, 4, &few),
		cost(record(3, "now", 2), runner.Finished, runner.Finished, 1, &limit),
		cost(record(3, "now", 3), runner.Finished, runner.Finished, 2.5, &many),
		cost(record(3, "ingest", 1), runner.Finished, runner.Finished, 3, nil),
		cost(record(3, "ingest", 2), runner.Finished, runner.Finished, 4, nil),
		cost(record(3, "active90", 1), runner.Finished, score.TimedOut, 0, &many),
		cost(record(3, "active90", 2), score.TimedOut, score.TimedOut, 0, nil),
		cost(record(3, "active90", 3), runner.Finished, score.TimedOut, 0, &few),
	} {
		scaled = append(scaled, s...)
	}
	return scored, scaled
}

func TestMarkdown(t *testing.T) {
	want, err := os.ReadFile("testdata/golden.md")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Markdown(sample()); err != nil || got != string(want) {
		t.Errorf("error %v, got:\n%s", err, got)
	}
}

func TestMarkdownRejectsIncompleteData(t *testing.T) {
	scored, scaled := sample()
	if _, err := Markdown(scored[1:], scaled); err == nil || !strings.Contains(err.Error(), "arm 1 now m rep 1") {
		t.Errorf("a missing local score returned %v", err)
	}
	if _, err := Markdown(scored[:len(scored)-1], scaled); err == nil {
		t.Error("a missing Snowflake score was accepted")
	}
	if _, err := Markdown(scored, scaled[:len(scaled)-1]); err == nil {
		t.Error("a missing Snowflake measurement was accepted")
	}
}

func TestMarkdownWithoutMeasurementsAtScale(t *testing.T) {
	scored, _ := sample()
	if got, err := Markdown(scored, nil); err != nil || strings.Contains(got, "行、ローカルは") {
		t.Errorf("error %v, got:\n%s", err, got)
	}
}
