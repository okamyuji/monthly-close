package prompt

import (
	"os"
	"strings"
	"testing"
)

const (
	root      = "../.."
	oldRule   = "締めた月の売上は、締めた後に変わってはいけません。"
	fixedRule = "締めた月でも、後から届いた行を含めます。"
	tlaModule = "MODULE MonthlyClose"
)

func build(t *testing.T, arm int, task string) string {
	t.Helper()
	p, err := Build(root, arm, task)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestArmsDifferOnlyInSpecification(t *testing.T) {
	has := map[int][3]bool{
		1: {false, false, false},
		2: {true, false, false},
		3: {false, true, false},
		4: {false, true, true},
	}
	schema, err := os.ReadFile(root + "/experiment/schema.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range Tasks {
		for arm, want := range has {
			p := build(t, arm, task)
			for i, s := range []string{oldRule, fixedRule, tlaModule} {
				if strings.Contains(p, s) != want[i] {
					t.Errorf("arm %d task %s: contains %q = %v, want %v", arm, task, s, !want[i], want[i])
				}
			}
			if !strings.Contains(p, string(schema)) {
				t.Errorf("arm %d task %s: schema is missing", arm, task)
			}
			request := p[strings.Index(p, "依頼: "):]
			if bare := build(t, 1, task); !strings.HasSuffix(bare, request) {
				t.Errorf("arm %d task %s: request differs from arm 1", arm, task)
			}
		}
	}
}

func TestArmFourOnlyAddsToArmThree(t *testing.T) {
	three, four := build(t, 3, "now"), build(t, 4, "now")
	before, after, _ := strings.Cut(three, "依頼: ")
	if !strings.HasPrefix(four, before) || !strings.HasSuffix(four, after) {
		t.Error("arm 4 does not keep the whole of arm 3")
	}
}

func TestBuildRejectsUnknownInput(t *testing.T) {
	for _, c := range []struct {
		root string
		arm  int
		task string
	}{{root, 0, "now"}, {root, 5, "now"}, {root, 1, "nope"}, {t.TempDir(), 1, "now"}} {
		if _, err := Build(c.root, c.arm, c.task); err == nil {
			t.Errorf("Build(%q, %d, %q) returned no error", c.root, c.arm, c.task)
		}
	}
}
