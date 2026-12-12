// Package prompt builds the text given to the model for each specification level.
package prompt

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Tasks are the keys of experiment/requests.json, in report order.
var Tasks = []string{"now", "closed", "ingest", "active90"}

// Arms are the specification levels, from the bare request to the TLA+ module.
var Arms = []int{1, 2, 3, 4}

var specifications = map[int][]string{
	1: {},
	2: {"experiment/definition-v1.md"},
	3: {"experiment/definition-v2.md"},
	4: {"experiment/definition-v2.md", "experiment/tla-intro.md", "tla/MonthlyClose.tla"},
}

// Build returns the prompt for one arm and task. root is the repository directory.
func Build(root string, arm int, task string) (string, error) {
	files, ok := specifications[arm]
	if !ok {
		return "", fmt.Errorf("unknown arm %d", arm)
	}
	raw, err := os.ReadFile(filepath.Join(root, "experiment/requests.json"))
	if err != nil {
		return "", err
	}
	var requests map[string]string
	if err := json.Unmarshal(raw, &requests); err != nil {
		return "", fmt.Errorf("requests.json: %w", err)
	}
	request, ok := requests[task]
	if !ok {
		return "", fmt.Errorf("unknown task %q", task)
	}
	var b strings.Builder
	b.WriteString("Snowflakeの次の表を使います。\n")
	for _, f := range append([]string{"experiment/schema.md"}, files...) {
		text, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return "", err
		}
		b.Write(text)
		b.WriteString("\n")
	}
	b.WriteString("依頼: " + request + "\n\nSnowflakeのSQL文を1つだけ返してください。説明は不要です。")
	return b.String(), nil
}
