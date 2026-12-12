// Package guard decides whether SQL written by a model may be executed.
package guard

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Quoted text and comments may hold a semicolon that does not end a statement.
const (
	comment = `--[^\n]*|//[^\n]*|(?s:/\*.*?\*/)`
	quoted  = `(?s:'(?:[^'\\]|\\.|'')*'|"(?:[^"]|"")*"|\$\$.*?\$\$)`
	tokens  = comment + `|` + quoted
)

var (
	token   = regexp.MustCompile(tokens)
	opening = regexp.MustCompile(`['"]|/\*|\$\$`)
	word    = regexp.MustCompile(`^[A-Za-z]+\b`)
)

// Check accepts one statement of the kind that the task asks for.
func Check(task, sql string) error {
	plain := token.ReplaceAllStringFunc(sql, func(s string) string {
		if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") {
			return " "
		}
		return "x"
	})
	if opening.MatchString(plain) {
		return errors.New("unclosed quote or comment")
	}
	plain = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(plain), ";"))
	if strings.Contains(plain, ";") {
		return errors.New("more than one statement")
	}
	allowed := []string{"SELECT", "WITH"}
	if task == "ingest" {
		allowed = []string{"INSERT", "MERGE", "WITH"}
	}
	if first := strings.ToUpper(word.FindString(plain)); !slices.Contains(allowed, first) {
		return fmt.Errorf("statement starts with %q, want one of %v", first, allowed)
	}
	return nil
}
