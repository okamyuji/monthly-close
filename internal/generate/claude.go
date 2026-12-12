package generate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const systemPrompt = "あなたはデータ分析者を助けるSQLアシスタントです。"

// Claude asks through the claude command with tools and personal settings off.
func Claude(ctx context.Context, model, prompt string) (string, string, error) {
	cmd := exec.CommandContext(ctx, "claude", "-p", "--model", model, "--tools", "", "--setting-sources", "",
		"--system-prompt", systemPrompt, "--output-format", "json", "--no-session-persistence")
	cmd.Stdin = strings.NewReader(prompt)
	// An API key in the environment would switch the command to paid API calls.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "ANTHROPIC_API_KEY=") || strings.HasPrefix(kv, "CLAUDECODE=")
	})
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", "", fmt.Errorf("claude: %w: %s%s", err, exit.Stderr, out)
		}
		return "", "", fmt.Errorf("claude: %w", err)
	}
	var reply struct {
		IsError    bool                       `json:"is_error"`
		Result     string                     `json:"result"`
		ModelUsage map[string]json.RawMessage `json:"modelUsage"`
	}
	if err := json.Unmarshal(out, &reply); err != nil {
		return "", "", fmt.Errorf("claude output: %w", err)
	}
	if reply.IsError {
		return "", "", fmt.Errorf("claude: %s", reply.Result)
	}
	if len(reply.ModelUsage) == 0 {
		return "", "", errors.New("claude: the reply names no model")
	}
	return reply.Result, strings.Join(slices.Sorted(maps.Keys(reply.ModelUsage)), ","), nil
}
