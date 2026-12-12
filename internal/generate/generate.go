// Package generate asks models for SQL and keeps every answer in one JSON file.
package generate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/okamyuji/monthly-close/internal/prompt"
)

// Models are the names passed to the claude command.
var Models = []string{"haiku", "sonnet"}

const workers = 4

// Record is one answer with the prompt that produced it.
type Record struct {
	Model   string `json:"model"`
	ModelID string `json:"model_id"`
	Arm     int    `json:"arm"`
	Task    string `json:"task"`
	Rep     int    `json:"rep"`
	Prompt  string `json:"prompt"`
	SQL     string `json:"sql"`
}

func (r Record) key() string {
	return fmt.Sprintf("%d/%s/%s/%03d", r.Arm, r.Task, r.Model, r.Rep)
}

// Ask sends one prompt to a model and returns the answer and the exact model ID.
type Ask func(ctx context.Context, model, prompt string) (text, modelID string, err error)

var codeBlock = regexp.MustCompile("(?is)```(?:sql)?[ \t]*\n(.*?)```")

func extractSQL(text string) string {
	if m := codeBlock.FindStringSubmatch(text); m != nil {
		text = m[1]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), ";"))
}

// Run fills path with reps answers per arm, task and model. Answers already in
// the file are kept, so a stopped run continues where it left off.
func Run(ctx context.Context, path, root string, reps int, ask Ask) error {
	done, err := Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	todo, err := missing(root, reps, done)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	jobs := make(chan Record)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for r := range jobs {
				if err := answer(ctx, &r, ask); err != nil {
					cancel(err)
					return
				}
				mu.Lock()
				done = append(done, r)
				err := save(path, done)
				mu.Unlock()
				if err != nil {
					cancel(err)
					return
				}
			}
		})
	}
feed:
	for _, r := range todo {
		select {
		case jobs <- r:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	return context.Cause(ctx)
}

func missing(root string, reps int, done []Record) ([]Record, error) {
	have := map[string]string{}
	for _, r := range done {
		have[r.key()] = r.Prompt
	}
	var todo []Record
	for rep := range reps {
		for _, arm := range prompt.Arms {
			for _, task := range prompt.Tasks {
				text, err := prompt.Build(root, arm, task)
				if err != nil {
					return nil, err
				}
				for _, model := range Models {
					r := Record{Model: model, Arm: arm, Task: task, Rep: rep + 1, Prompt: text}
					old, ok := have[r.key()]
					if !ok {
						todo = append(todo, r)
					} else if old != text {
						return nil, fmt.Errorf("%s was made with another prompt; delete the file and start again", r.key())
					}
				}
			}
		}
	}
	return todo, nil
}

func answer(ctx context.Context, r *Record, ask Ask) error {
	text, id, err := ask(ctx, r.Model, r.Prompt)
	if err != nil {
		return fmt.Errorf("%s: %w", r.key(), err)
	}
	r.ModelID, r.SQL = id, extractSQL(text)
	if r.SQL == "" {
		return fmt.Errorf("%s: the answer holds no SQL", r.key())
	}
	return nil
}

// Load reads the records in path.
func Load(path string) ([]Record, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var records []Record
	if err := json.Unmarshal(b, &records); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return records, nil
}

func save(path string, records []Record) error {
	sort.Slice(records, func(i, j int) bool { return records[i].key() < records[j].key() })
	b, err := json.MarshalIndent(records, "", " ")
	if err != nil {
		return err
	}
	// Rename keeps the old file whole when the process dies during the write.
	if err := os.WriteFile(path+".tmp", append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
