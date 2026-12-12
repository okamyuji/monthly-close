package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/jsonfile"
	"github.com/okamyuji/monthly-close/internal/runner"
	"github.com/okamyuji/monthly-close/internal/score"
)

func TestRunRejectsBadArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := jsonfile.Write(sqlFile, []generate.Record{}); err != nil {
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
