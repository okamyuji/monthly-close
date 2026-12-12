// Command mc runs the experiment: generate SQL, score it, and report.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/jsonfile"
	"github.com/okamyuji/monthly-close/internal/report"
	"github.com/okamyuji/monthly-close/internal/runner"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

const (
	sqlFile   = "data/sql.json"
	picksFile = "data/result-snowflake.json"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "mc:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	usage := errors.New("usage: mc generate|run|scale|report [flags]")
	if len(args) == 0 {
		return usage
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	switch args[0] {
	case "generate":
		reps := flags.Int("reps", 10, "answers per arm, task and model")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *reps < 1 {
			return errors.New("reps must be 1 or more")
		}
		return generate.Run(ctx, sqlFile, ".", *reps, generate.Claude)
	case "run":
		target := flags.String("target", warehouse.Local, "local or snowflake")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return scoreAll(ctx, *target)
	case "scale":
		target := flags.String("target", warehouse.Local, "local or snowflake")
		rows := flags.Int("rows", 1_000_000, "events to generate")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *rows < 1000 {
			return errors.New("rows must be 1000 or more")
		}
		return scaleAll(ctx, *target, *rows)
	case "report":
		return writeReport()
	}
	return usage
}

func scoreAll(ctx context.Context, target string) (err error) {
	records, err := jsonfile.Read[generate.Record](sqlFile)
	if err != nil {
		return err
	}
	db, err := warehouse.Open(ctx, target, "MC_RUN")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close(ctx)) }()
	scored, err := runner.Run(ctx, db, records)
	if err != nil {
		return err
	}
	return jsonfile.Write("data/result-"+target+".json", scored)
}

// scaleAll measures the same statements on both targets: those that were
// correct on Snowflake.
func scaleAll(ctx context.Context, target string, rows int) (err error) {
	scored, err := jsonfile.Read[runner.Scored](picksFile)
	if err != nil {
		return err
	}
	db, err := warehouse.Open(ctx, target, "MC_RUN")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close(ctx)) }()
	scaled, err := runner.Scale(ctx, db, rows, runner.Pick(scored, 3))
	if err != nil && len(scaled) == 0 {
		return err
	}
	if err != nil {
		// A failed run may have cost an hour, so its measurements are kept beside the last full run.
		return errors.Join(err, jsonfile.Write("data/scale-"+target+".partial.json", scaled))
	}
	return jsonfile.Write("data/scale-"+target+".json", scaled)
}

func writeReport() error {
	var scored []runner.Scored
	var scaled []runner.Scaled
	for _, target := range []string{warehouse.Local, warehouse.Snowflake} {
		a, errScored := jsonfile.Read[runner.Scored]("data/result-" + target + ".json")
		b, errScaled := jsonfile.Read[runner.Scaled]("data/scale-" + target + ".json")
		if err := errors.Join(errScored, errScaled); err != nil {
			return err
		}
		scored, scaled = append(scored, a...), append(scaled, b...)
	}
	text, err := report.Markdown(scored, scaled)
	if err != nil {
		return err
	}
	return os.WriteFile("data/report.md", []byte(text), 0o644)
}
