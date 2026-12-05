package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const library = `package lib

// Config configures it.
type Config struct {
	// Size is a size. Default: 4.
	Size int
	// Wait is a duration.
	Wait int64
}
`

// Each way a table can disagree with the source is an error.
func TestRender(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lib.go"), []byte(library), 0o600); err != nil {
		t.Fatal(err)
	}
	src, err := load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	waitPin := &pin{File: "lib.go", Line: "// Wait is a duration."}
	table := func(rows ...row) spec {
		return spec{Struct: "Config", Headers: []string{"Field", "Default", "Does"}, Rows: rows}
	}
	size := row{Name: "Size", Default: "4", Text: "s"}
	wait := row{Name: "Wait", Default: "duration", Pin: waitPin, Text: "w"}
	if _, err := render(src, table(size, wait)); err != nil {
		t.Fatalf("a table that agrees: %v", err)
	}
	for name, tc := range map[string]struct {
		spec  spec
		error string
	}{
		"a field without a row":          {table(size), "no row for Wait"},
		"no default where one is stated": {table(row{Name: "Size", Text: "s"}, wait), "states a default"},
		"a row without a field":          {table(size, wait, row{Name: "Gone", Default: "1"}), "no such member"},
		"a default the doc does not say": {table(row{Name: "Size", Default: "8"}, wait), "does not state the default"},
		"a pinned line that is gone":     {table(size, row{Name: "Wait", Default: "9s", Pin: &pin{File: "lib.go", Line: "9 * time.Second"}}), "no longer has the line"},
		"a pin that sets another value":  {table(size, row{Name: "Wait", Default: "9s", Pin: waitPin}), "is not what the pinned line"},
	} {
		if _, err := render(src, tc.spec); err == nil || !strings.Contains(err.Error(), tc.error) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Members that share a line are listed by name, without signatures.
func TestRenderNames(t *testing.T) {
	dir := t.TempDir()
	code := "package lib\n\ntype C struct{}\n\nfunc (C) Get(k string) string { return k }\n\nfunc (C) GetBytes(k []byte) []byte { return k }\n"
	if err := os.WriteFile(filepath.Join(dir, "lib.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	src, err := load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := render(src, spec{Methods: "C", Headers: []string{"Method", "Does"}, Rows: []row{{Name: "Get", Same: []string{"GetBytes"}, Text: "t"}}})
	if err != nil || !strings.Contains(got, "| `Get`, `GetBytes` | t |") || strings.Contains(got, "string") {
		t.Errorf("%q %v", got, err)
	}
}
