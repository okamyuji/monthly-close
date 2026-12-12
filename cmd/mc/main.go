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
	"github.com/okamyuji/monthly-close/internal/runner"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

const sqlFile = "data/sql.json"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "mc:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	usage := errors.New("usage: mc generate|run [flags]")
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
