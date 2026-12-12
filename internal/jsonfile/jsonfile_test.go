package jsonfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "a.json")
	if err := Write(path, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	got, err := Read[int](path)
	if err != nil || len(got) != 2 || got[1] != 2 {
		t.Errorf("Read = %v, %v", got, err)
	}
	if left, _ := filepath.Glob(path + "?*"); len(left) != 0 {
		t.Errorf("temporary files are left: %v", left)
	}
}

func TestReadReportsMissingAndBrokenFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if _, err := Read[int](path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read[int](path); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("broken file: %v", err)
	}
}

func TestWriteReportsFailures(t *testing.T) {
	dir := t.TempDir()
	if err := Write(filepath.Join(dir, "a.json"), []any{func() {}}); err == nil {
		t.Error("a value that JSON cannot hold was accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(dir, "file", "a.json"), []int{1}); err == nil {
		t.Error("a path below a regular file was accepted")
	}
	if err := os.Mkdir(filepath.Join(dir, "b.json.tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(dir, "b.json"), []int{1}); err == nil {
		t.Error("a blocked temporary file was accepted")
	}
}
