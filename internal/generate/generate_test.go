package generate

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const root = "../.."

func read(t *testing.T, path string) []Record {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []Record
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExtractSQL(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"```sql\nSELECT 1;\n```", "SELECT 1"},
		{"前置き\n```SQL\nSELECT 1\n```", "SELECT 1"},
		{"SELECT 1", "SELECT 1"},
		{" SELECT 1 ; \n", "SELECT 1"},
		{"```\nSELECT 1\n```\n```sql\nSELECT 2\n```", "SELECT 1"},
		{"```sql\n\n```", ""},
		{"```snowflake\nSELECT 1\n```", "SELECT 1"},
	} {
		if got := extractSQL(c.in); got != c.want {
			t.Errorf("extractSQL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRunResumesAfterFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sql.json")
	var calls atomic.Int32
	failing := func(_ context.Context, model, _ string) (string, string, error) {
		if calls.Add(1) > 4 {
			return "", "", errors.New("usage limit")
		}
		return "SELECT 1", model + "-id", nil
	}
	err := Run(context.Background(), path, root, 2, failing)
	if err == nil || !strings.Contains(err.Error(), "usage limit") {
		t.Fatalf("Run error = %v, want usage limit", err)
	}
	if n := len(read(t, path)); n != 4 {
		t.Fatalf("saved %d records after the failure, want 4", n)
	}

	calls.Store(0)
	working := func(_ context.Context, model, _ string) (string, string, error) {
		calls.Add(1)
		return "SELECT 2", model + "-id", nil
	}
	if err := Run(context.Background(), path, root, 2, working); err != nil {
		t.Fatal(err)
	}
	const total = 4 * 4 * 2 * 2
	if got := calls.Load(); got != total-4 {
		t.Errorf("second run made %d calls, want %d", got, total-4)
	}
	seen := map[string]int{}
	old := 0
	last := ""
	for _, r := range read(t, path) {
		if r.key() < last {
			t.Errorf("record %s is saved after %s", r.key(), last)
		}
		last = r.key()
		seen[r.key()]++
		if r.SQL == "SELECT 1" {
			old++
		}
		if r.ModelID != r.Model+"-id" || !strings.Contains(r.Prompt, "依頼: ") {
			t.Errorf("record %s lacks its model ID or prompt", r.key())
		}
	}
	if len(seen) != total || old != 4 {
		t.Errorf("got %d distinct records with %d kept, want %d with 4", len(seen), old, total)
	}
}

func TestRunRejectsEmptySQL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sql.json")
	empty := func(context.Context, string, string) (string, string, error) { return "```sql\n```", "id", nil }
	if err := Run(context.Background(), path, root, 1, empty); err == nil {
		t.Fatal("Run returned no error for an empty answer")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an empty answer was saved: %v", err)
	}
}

func TestRunStopsOnBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sql.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	ask := func(context.Context, string, string) (string, string, error) { return "SELECT 1", "id", nil }
	if err := Run(context.Background(), path, root, 1, ask); err == nil {
		t.Fatal("Run overwrote a file it could not read")
	}
}

// fakeClaude puts a script named claude first in PATH.
func fakeClaude(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestClaudeSendsPromptWithoutPersonalSettings(t *testing.T) {
	out := filepath.Join(t.TempDir(), "seen")
	t.Setenv("ANTHROPIC_API_KEY", "not-a-real-key")
	t.Setenv("CLAUDECODE", "1")
	fakeClaude(t, `{ printf '[%s]' "$@"; cat; env | grep -E '^(ANTHROPIC_API_KEY|CLAUDECODE)='; } > `+out+`
echo '{"result":"SELECT 1","modelUsage":{"claude-x":{}}}'`)
	text, id, err := Claude(context.Background(), "haiku", "PROMPT")
	if err != nil || text != "SELECT 1" || id != "claude-x" {
		t.Fatalf("Claude = %q, %q, %v", text, id, err)
	}
	seen, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "[-p][--model][haiku][--tools][][--setting-sources][][--system-prompt][" + systemPrompt +
		"][--output-format][json][--no-session-persistence]PROMPT"
	if string(seen) != want {
		t.Errorf("claude saw %q, want %q", seen, want)
	}
}

func TestClaudeReportsFailures(t *testing.T) {
	for name, script := range map[string]string{
		"exit code":     `echo boom >&2; exit 1`,
		"error result":  `echo '{"is_error":true,"result":"limit reached","modelUsage":{"m":{}}}'`,
		"broken output": `echo nope`,
		"no model":      `echo '{"result":"SELECT 1"}'`,
	} {
		t.Run(name, func(t *testing.T) {
			fakeClaude(t, script)
			if _, _, err := Claude(context.Background(), "haiku", "p"); err == nil {
				t.Error("Claude returned no error")
			}
		})
	}
}

func TestRunRejectsRecordsFromAnOlderPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sql.json")
	old := `[{"model":"haiku","arm":1,"task":"now","rep":1,"prompt":"old","sql":"SELECT 1"}]`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	ask := func(context.Context, string, string) (string, string, error) { return "SELECT 1", "id", nil }
	if err := Run(context.Background(), path, root, 1, ask); err == nil || !strings.Contains(err.Error(), "prompt") {
		t.Fatalf("Run error = %v, want one about the changed prompt", err)
	}
}
