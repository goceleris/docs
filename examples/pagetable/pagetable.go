// Package pagetable reads a hand-written Markdown table from a page, so that a
// test can use its rows as test cases.
package pagetable

import (
	"os"
	"strings"
	"testing"
)

// Read returns the rows of the table in file whose header cells are headers.
func Read(t testing.TB, file string, headers ...string) [][]string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		cells := split(line)
		switch {
		case !found:
			found = strings.Join(cells, "|") == strings.Join(headers, "|")
		case cells == nil:
			if len(rows) == 0 {
				t.Fatalf("%s: the table %v has no rows", file, headers)
			}
			return rows
		case !strings.HasPrefix(cells[0], "---"):
			rows = append(rows, cells)
		}
	}
	if len(rows) == 0 {
		t.Fatalf("%s: no table with the headers %v", file, headers)
	}
	return rows
}

func split(line string) []string {
	if !strings.HasPrefix(line, "|") {
		return nil
	}
	cells := strings.Split(strings.Trim(line, "|"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// Code returns the text of a cell that is one code span.
func Code(t testing.TB, cell string) string {
	t.Helper()
	text, ok := strings.CutPrefix(cell, "`")
	text, ok2 := strings.CutSuffix(text, "`")
	if !ok || !ok2 || strings.Contains(text, "`") {
		t.Fatalf("cell %q is not one code span", cell)
	}
	return text
}
