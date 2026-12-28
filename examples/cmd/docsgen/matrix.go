package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type matrixRow struct {
	ID      string
	Label   string
	Returns string
	Works   []string
	Null    []string
	Fails   []matrixFailure
}

type matrixFailure struct {
	Dest, Gap string
	Scope     []string // api/protocol, such as "pool/ext"
}

func onlyPool(scopes []string) bool {
	return !slices.ContainsFunc(scopes, func(s string) bool { return !strings.HasPrefix(s, "pool/") })
}

type matrixRecord struct {
	Celeris  string
	Sections []struct {
		ID   string
		Rows []matrixRow
	}
}

type matrixSet struct {
	dir     string
	records map[string]*matrixRecord
	version string
}

// coverage holds, per "matrix/section" a page uses, the rows its tables show or
// omit.
type coverage map[string]map[string]bool

func (m *matrixSet) rows(name, section string) ([]matrixRow, error) {
	if m.version == "" {
		out, err := exec.Command("go", "list", "-m", "-f", "{{.Version}}", "github.com/goceleris/celeris").Output()
		if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		m.version = strings.TrimSpace(string(out))
		if dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/goceleris/celeris").Output(); err == nil {
			if text, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "PROVISIONAL")); err == nil {
				m.version += " provisional " + strings.Fields(string(text))[0]
			}
		}
		m.records = map[string]*matrixRecord{}
	}
	rec := m.records[name]
	if rec == nil {
		data, err := os.ReadFile(filepath.Join(m.dir, name+".json"))
		if err != nil {
			return nil, err
		}
		rec = &matrixRecord{}
		if err := json.Unmarshal(data, rec); err != nil {
			return nil, err
		}
		m.records[name] = rec
	}
	if rec.Celeris != m.version {
		return nil, fmt.Errorf("%s.json records celeris %s and go.mod requires %s: run bun scripts/update-driver-matrix.ts", name, rec.Celeris, m.version)
	}
	for _, s := range rec.Sections {
		if s.ID == section {
			return s.Rows, nil
		}
	}
	return nil, fmt.Errorf("%s.json has no section %q", name, section)
}

// missing reports rows of a used section that no table shows or omits.
func (m *matrixSet) missing(c coverage) error {
	var out []string
	for key, seen := range c {
		name, section, _ := strings.Cut(key, "/")
		rows, err := m.rows(name, section)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if !seen[r.ID] {
				out = append(out, key+"/"+r.ID)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return errors.New("no table shows or omits " + strings.Join(out, ", "))
}

func (m *matrixSet) render(s spec, covered coverage) (string, error) {
	rows, err := m.rows(s.Matrix, s.Section)
	if err != nil {
		return "", err
	}
	key := s.Matrix + "/" + s.Section
	if covered[key] == nil {
		covered[key] = map[string]bool{}
	}
	known := map[string]matrixRow{}
	for _, r := range rows {
		known[r.ID] = r
	}
	for id := range s.Omit {
		if _, ok := known[id]; !ok {
			return "", fmt.Errorf("omit: the matrix has no row %q", id)
		}
		covered[key][id] = true
	}
	for id := range s.Names {
		if _, ok := known[id]; !ok {
			return "", fmt.Errorf("names: the matrix has no row %q", id)
		}
	}
	name := func(r matrixRow) string {
		if n := s.Names[r.ID]; n != "" {
			return n
		}
		return "`" + r.Label + "`"
	}
	shown := func(r matrixRow) { covered[key][r.ID] = true }

	leftOut, err := byDesignCells(s.Matrix, s.LeaveOut)
	if err != nil {
		return "", err
	}
	switch s.Kind {
	case "scans": // what a column reads into
		return groupedTable(s, rows, shown, name, func(r matrixRow) ([]string, error) {
			// Arrays are decoded on some queries only, so a page names them
			// in a sentence of their own (a "list" table).
			if !slices.Contains(r.Works, "any") || r.Returns == "`[]driver.Value`" {
				return nil, nil
			}
			typed := slices.DeleteFunc(slices.Clone(r.Works), func(d string) bool {
				return d == "any" || leftOut[s.Section+"/"+r.ID+" "+d]
			})
			if len(s.Headers) == 3 {
				return []string{r.Returns, code(typed)}, nil
			}
			return []string{r.Returns, code(typed), code(r.Null)}, nil
		})
	case "arguments": // which column types a Go value can be written to
		return groupedTable(s, rows, shown, name, func(r matrixRow) ([]string, error) {
			columns, api := r.Works, "both"
			var sqlOnly []string // passes through database/sql, fails on Pool
			for _, f := range r.Fails {
				if onlyPool(f.Scope) {
					sqlOnly = append(sqlOnly, f.Dest)
				}
			}
			if len(sqlOnly) > 0 {
				if len(columns) > 0 {
					return nil, fmt.Errorf("row %s works on both for some columns and on database/sql only for others: the table cannot say that", r.ID)
				}
				columns, api = sqlOnly, "`database/sql`"
			}
			if len(columns) == 0 {
				return nil, nil
			}
			// The matrix tests char(4). The page speaks of char(n).
			return []string{strings.ReplaceAll(code(columns), "char(4)", "char(n)"), api}, nil
		})
	case "helpers":
		return groupedTable(s, rows, shown, name, func(r matrixRow) ([]string, error) {
			if len(r.Fails) > 0 || len(r.Works) == 0 {
				return nil, fmt.Errorf("row %s: a helper fails in the matrix, say so on the page", r.ID)
			}
			return []string{code(r.Works)}, nil
		})
	case "replies":
		returns := regexp.MustCompile("^`Value.Type` is `(\\w+)`(?:, the payload is in `Value.(\\w+)`)?" +
			"(?:; on RESP2 the server sends `(\\w+)` instead(?:, with the payload in `Value.(\\w+)`)?)?$")
		return groupedTable(s, rows, shown, name, func(r matrixRow) ([]string, error) {
			p := returns.FindStringSubmatch(r.Returns)
			if p == nil || len(r.Fails) > 0 {
				return nil, fmt.Errorf("row %s: unexpected record %q", r.ID, r.Returns)
			}
			field := func(f string) string {
				if f == "" {
					return "none"
				}
				return "`" + f + "`"
			}
			resp2 := "the same"
			if p[3] != "" {
				resp2 = "`" + p[3] + "` in " + field(p[4])
			}
			return []string{"`" + p[1] + "`", field(p[2]), resp2}, nil
		})
	case "list": // the rows that fail for one gap, named in a sentence
		var names []string
		for _, r := range rows {
			if s.Omit[r.ID] == "" && slices.ContainsFunc(r.Fails, func(f matrixFailure) bool { return f.Gap == s.Gap }) {
				names = append(names, name(r))
				shown(r)
			}
		}
		if len(names) < 2 {
			return "", fmt.Errorf("the matrix has %d rows that fail for gap %q: rewrite this part of the page", len(names), s.Gap)
		}
		last := len(names) - 1
		return "\n" + s.Lead + " " + strings.Join(names[:last], ", ") + " and " + names[last] + ".\n\n", nil
	case "cases": // lines written by hand, each held to a row that passes
		var b strings.Builder
		header(&b, s.Headers)
		for _, line := range s.Rows {
			r, ok := known[line.ID]
			if !ok {
				return "", fmt.Errorf("the matrix has no row %q", line.ID)
			}
			if len(r.Fails) > 0 {
				return "", fmt.Errorf("row %s fails in the matrix, say so on the page", r.ID)
			}
			shown(r)
			tableLine(&b, line.Name, line.Text)
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("unknown kind %q", s.Kind)
}

// groupedTable renders one line per distinct set of cells, naming every row
// that has it. A nil set of cells leaves the row to another table.
func groupedTable(s spec, rows []matrixRow, shown func(matrixRow), name func(matrixRow) string, cells func(matrixRow) ([]string, error)) (string, error) {
	type group struct {
		names []string
		cells []string
	}
	var groups []*group
	byCells := map[string]*group{}
	for _, r := range rows {
		if _, omitted := s.Omit[r.ID]; omitted {
			continue
		}
		c, err := cells(r)
		if err != nil {
			return "", err
		}
		if c == nil {
			continue
		}
		if len(c) != len(s.Headers)-1 {
			return "", fmt.Errorf("want %d headers", len(c)+1)
		}
		shown(r)
		k := strings.Join(c, "\x00")
		if byCells[k] == nil {
			byCells[k] = &group{cells: c}
			groups = append(groups, byCells[k])
		}
		byCells[k].names = append(byCells[k].names, name(r))
	}
	if len(groups) == 0 {
		return "", errors.New("the matrix has nothing this table selects")
	}
	var b strings.Builder
	header(&b, s.Headers)
	for _, g := range groups {
		tableLine(&b, append([]string{strings.Join(g.names, ", ")}, g.cells...)...)
	}
	return b.String(), nil
}

func header(b *strings.Builder, names []string) {
	b.WriteString("\n")
	tableLine(b, names...)
	b.WriteString("|" + strings.Repeat("---|", len(names)) + "\n")
}

func tableLine(b *strings.Builder, cells ...string) {
	escaped := make([]string, len(cells))
	for i, c := range cells {
		escaped[i] = strings.ReplaceAll(c, "|", `\|`)
	}
	b.WriteString("| " + strings.Join(escaped, " | ") + " |\n")
}

// code writes a list of Go or SQL names as cells hold them.
func code(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return "`" + strings.Join(names, "`, `") + "`"
}

// byDesignCells returns the cells drivermatrix/by-design.json lists under the
// given gaps of one driver, as "section/row dest".
func byDesignCells(driver string, gaps []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(gaps) == 0 {
		return out, nil
	}
	raw, err := os.ReadFile(filepath.Join("drivermatrix", "by-design.json"))
	if err != nil {
		return nil, err
	}
	var reviewed map[string]map[string]struct {
		Cells []string `json:"cells"`
	}
	if err := json.Unmarshal(raw, &reviewed); err != nil {
		return nil, err
	}
	for _, g := range gaps {
		gap, ok := reviewed[driver][g]
		if !ok {
			return nil, fmt.Errorf("leave_out: by-design.json has no gap %s for %s", g, driver)
		}
		for _, c := range gap.Cells {
			out[c] = true
		}
	}
	return out, nil
}
