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
	usage := errors.New("usage: mc generate [flags]")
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
	}
	return usage
}
