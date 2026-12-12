package runner

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/score"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

func TestPickTakesAtMostThreePerGroup(t *testing.T) {
	var in []Scored
	for _, rep := range []int{5, 4, 3, 2, 1} {
		class := score.Correct
		if rep == 2 {
			class = score.SQLError
		}
		in = append(in, Scored{Record: generate.Record{Model: "m", Arm: 1, Task: "now", Rep: rep}, Class: class})
	}
	in = append(in, Scored{Record: generate.Record{Model: "m", Arm: 2, Task: "now", Rep: 9}, Class: score.Correct})
	var got []int
	for _, r := range Pick(in, 3) {
		got = append(got, r.Arm*100+r.Rep)
	}
	if want := []int{101, 103, 104, 209}; !reflect.DeepEqual(got, want) {
		t.Errorf("Pick = %v, want %v", got, want)
	}
	if in[0].Rep != 5 {
		t.Error("Pick changed the order of its input")
	}
}

func TestScale(t *testing.T) {
	const rows = 10000
	var in []generate.Record
	for _, name := range []string{"now_correct", "closed_correct", "ingest_correct", "ingest_resend", "active90_correct", "now_syntax"} {
		r, _ := sample(t, name)
		in = append(in, r)
	}
	out, err := Scale(context.Background(), open(t), rows, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(in) {
		t.Fatalf("%d results for %d records", len(out), len(in))
	}
	for i, s := range out {
		want := Finished
		if i == 5 {
			want = score.SQLError
		}
		if s.Outcome != want || s.Rows != rows || s.Target != target() || s.Prompt != "" {
			t.Errorf("%s: %+v", s.Model, s)
		}
	}
	if got := *out[4].MaxJoinRows; got <= 10*rows {
		t.Errorf("active90 joined %v rows, want more than %d", got, 10*rows)
	}
	if got := *out[0].MaxJoinRows; got > 10*rows {
		t.Errorf("now joined %v rows", got)
	}
}

func TestLocalIngestHasNoJoinMeasurement(t *testing.T) {
	r, _ := sample(t, "ingest_correct")
	out, err := Scale(context.Background(), open(t), 1000, []generate.Record{r})
	if err != nil {
		t.Fatal(err)
	}
	if (out[0].MaxJoinRows == nil) != (target() == warehouse.Local) {
		t.Errorf("joined rows = %v on %s", out[0].MaxJoinRows, target())
	}
}

func TestScaleRestoresTheLedgerForEachIngest(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	r, _ := sample(t, "ingest_resend")
	if _, err := Scale(ctx, db, 1000, []generate.Record{r, r}); err != nil {
		t.Fatal(err)
	}
	// 990 events of load 1 and 10 of load 2, bought by a hundredth as many customers.
	got, err := db.Query(ctx, "SELECT COUNT(*), COUNT(DISTINCT customer_id) FROM ledger")
	if err != nil || fmt.Sprint(got.Rows) != "[[1000 10]]" {
		t.Errorf("ledger rows and customers = %v, %v, want [[1000 10]]", got.Rows, err)
	}
	drop := generate.Record{Task: "closed", SQL: "DROP TABLE first_load"}
	if out, err := Scale(ctx, db, 1000, []generate.Record{drop, r}); err == nil || len(out) != 1 {
		t.Errorf("Scale = %v, %v, want one result and an error", out, err)
	}
}

func TestWarehouseMustBeAStandardXSmall(t *testing.T) {
	row := func(kind, size string) [][]any { return [][]any{{"W", "STARTED", kind, size}} }
	for _, c := range []struct {
		rows [][]any
		ok   bool
	}{
		{row("STANDARD", "X-Small"), true},
		{row("ADAPTIVE", "X-Small"), false},
		{row("STANDARD", "Small"), false},
		{nil, false},
	} {
		if err := checkWarehouse(c.rows); (err == nil) != c.ok {
			t.Errorf("checkWarehouse(%v) = %v", c.rows, err)
		}
	}
}
