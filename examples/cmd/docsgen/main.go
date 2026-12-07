// Command docsgen writes the option and method tables of the documentation
// pages from the celeris source that examples/go.mod pins.
//
// Each tables/<page>.json lists the tables of one page. The names (and the types
// of struct fields) come from the source. The one-line descriptions come from
// the JSON. Tables hold no signatures. It is an error if
//
//   - an exported method or field that a table selects has no row,
//   - a row names something the source does not have,
//   - a stated default is neither in the field's doc comment ("Default: x")
//     nor in the source line the row pins, or the pinned line is gone.
//
// A spec with "matrix" is a table of driver behaviour instead, built from the
// record in drivermatrix/ of what celeris's round-trip matrix did.
//
// Run from examples/:
//
//	go run ./cmd/docsgen          # rewrite the tables
//	go run ./cmd/docsgen -check   # fail if a page differs
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type spec struct {
	ID string `json:"id"`
	// A table of driver behaviour, built from drivermatrix/<Matrix>.json
	// instead of the source (see matrix.go).
	Matrix  string            `json:"matrix,omitempty"`
	Section string            `json:"section,omitempty"`
	Kind    string            `json:"kind,omitempty"`
	Gap     string            `json:"gap,omitempty"`
	Level   int               `json:"level,omitempty"` // entries: the heading level, 3 by default
	Lead    string            `json:"lead,omitempty"`
	Names   map[string]string `json:"names,omitempty"`
	// Package is the directory of the type inside the module, such as
	// "middleware/healthcheck". Empty for the root package.
	Package string `json:"package,omitempty"`
	// Methods selects exported methods of a type; Struct selects its fields;
	// Funcs selects the package functions that return this type.
	Funcs   string `json:"funcs,omitempty"`
	Methods string `json:"methods,omitempty"`
	Struct  string `json:"struct,omitempty"`
	// Match and Returns narrow the selection.
	Match   string            `json:"match,omitempty"`
	Returns string            `json:"returns,omitempty"`
	Headers []string          `json:"headers"`
	Rows    []row             `json:"rows"`
	Omit    map[string]string `json:"omit,omitempty"` // name: why it has no row
	// LeaveOut names by-design gaps (drivermatrix/by-design.json) whose cells a
	// scans table does not list: the destination does not give the value.
	LeaveOut []string `json:"leave_out,omitempty"`
	// Link makes each member name a link; {name} is replaced by the name.
	Link string `json:"link,omitempty"`
}

type row struct {
	Name    string   `json:"name,omitempty"`
	Same    []string `json:"same,omitempty"` // others described by the same line
	Default string   `json:"default,omitempty"`
	// Pin is the line of the source that sets the default, for a field whose
	// doc comment does not state it.
	Pin  *pin   `json:"pin,omitempty"`
	Text string `json:"text"`
	// ID is the matrix row a line of a "cases" table is about.
	ID string `json:"id,omitempty"`
}

type pin struct {
	File string `json:"file"`
	Line string `json:"line"`
}

type member struct {
	signature string // methods: "(a int) error"; fields: the type
	returns   string
	doc       string
}

type source struct {
	dir     string
	fset    *token.FileSet
	methods map[string]map[string]member
	fields  map[string]map[string]member
}

func main() {
	check := flag.Bool("check", false, "fail if a page differs, change nothing")
	pages := flag.String("pages", "../src/content/docs", "directory of the pages")
	tables := flag.String("tables", "tables", "directory of the table specs")
	flag.Parse()
	if err := run(*pages, *tables, *check); err != nil {
		fmt.Fprintln(os.Stderr, "docsgen:", err)
		os.Exit(1)
	}
}

func run(pages, tables string, check bool) error {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/goceleris/celeris").Output()
	if err != nil {
		return fmt.Errorf("go list: %w", err)
	}
	root := strings.TrimSpace(string(out))
	packages := map[string]*source{}
	files, err := filepath.Glob(filepath.Join(tables, "*.json"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no table specs in %s", tables)
	}
	var failures []error
	count := 0
	matrices := matrixSet{dir: "drivermatrix"}
	for _, file := range files {
		var specs []spec
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&specs); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		page := filepath.Join(pages, strings.TrimSuffix(filepath.Base(file), ".json")+".md")
		old, err := os.ReadFile(page)
		if err != nil {
			return err
		}
		text := string(old)
		ids := map[string]bool{}
		covered := coverage{}
		for _, s := range specs {
			ids[s.ID] = true
			count++
			var table string
			if s.Matrix != "" {
				table, err = matrices.render(s, covered)
			} else {
				if packages[s.Package] == nil {
					src, err := load(root, s.Package)
					if err != nil {
						return err
					}
					packages[s.Package] = src
				}
				table, err = render(packages[s.Package], s)
			}
			if err != nil {
				failures = append(failures, fmt.Errorf("%s, table %q: %w", page, s.ID, err))
				continue
			}
			open, end := "<!-- table: "+s.ID+" -->\n", "<!-- end table -->"
			before, rest, ok := strings.Cut(text, open)
			current, after, ok2 := strings.Cut(rest, end)
			if !ok || !ok2 {
				failures = append(failures, fmt.Errorf("%s: no %q block", page, s.ID))
				continue
			}
			if check && current != table {
				failures = append(failures, fmt.Errorf("%s, table %q differs from the source:\n%s", page, s.ID, diff(current, table)))
			}
			text = before + open + table + end + after
		}
		if err := matrices.missing(covered); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", page, err))
		}
		for _, m := range regexp.MustCompile(`<!-- table: (\S+) -->`).FindAllStringSubmatch(text, -1) {
			if !ids[m[1]] {
				failures = append(failures, fmt.Errorf("%s: table %q has no spec", page, m[1]))
			}
		}
		if !check && text != string(old) {
			if err := os.WriteFile(page, []byte(text), 0o644); err != nil {
				return err
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	fmt.Printf("%d tables match the source\n", count)
	return nil
}

func diff(have, want string) string {
	h, w := strings.Split(have, "\n"), strings.Split(want, "\n")
	var b strings.Builder
	for i := 0; i < max(len(h), len(w)); i++ {
		var a, c string
		if i < len(h) {
			a = h[i]
		}
		if i < len(w) {
			c = w[i]
		}
		if a != c {
			fmt.Fprintf(&b, "  page:   %s\n  source: %s\n", a, c)
		}
	}
	return b.String()
}

// load parses one package of the module at root. Pins stay relative to root.
func load(root, pkg string) (*source, error) {
	src := &source{dir: root, fset: token.NewFileSet(), methods: map[string]map[string]member{}, fields: map[string]map[string]member{}}
	files, err := filepath.Glob(filepath.Join(root, pkg, "*.go"))
	if err != nil {
		return nil, err
	}
	add := func(m map[string]map[string]member, owner, name string, v member) {
		if m[owner] == nil {
			m[owner] = map[string]member{}
		}
		m[owner][name] = v
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(src.fset, file, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				owner := "" // a package function
				if d.Recv != nil {
					owner = strings.TrimPrefix(src.print(d.Recv.List[0].Type), "*")
				}
				sig := strings.TrimPrefix(src.print(&ast.FuncType{Params: d.Type.Params, Results: d.Type.Results}), "func")
				returns := ""
				if d.Type.Results != nil {
					returns = strings.TrimLeft(src.print(d.Type.Results.List[0].Type), "*[]")
				}
				add(src.methods, owner, d.Name.Name, member{signature: sig, returns: returns, doc: d.Doc.Text()})
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					ts, ok := sp.(*ast.TypeSpec)
					if !ok {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					for _, field := range st.Fields.List {
						for _, name := range field.Names {
							if name.IsExported() {
								add(src.fields, ts.Name.Name, name.Name, member{signature: src.print(field.Type), doc: field.Doc.Text()})
							}
						}
					}
				}
			}
		}
	}
	return src, nil
}

func (s *source) print(node ast.Node) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, s.fset, node); err != nil {
		panic(err)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func render(src *source, s spec) (string, error) {
	var members map[string]member
	if s.Kind == "entries" {
		return renderEntries(src, s)
	}
	switch {
	case s.Methods != "" && s.Struct == "" && s.Funcs == "":
		members = src.methods[s.Methods]
	case s.Struct != "" && s.Methods == "" && s.Funcs == "":
		members = src.fields[s.Struct]
	case s.Funcs != "" && s.Methods == "" && s.Struct == "":
		members = map[string]member{}
		for name, m := range src.methods[""] {
			if m.returns == s.Funcs {
				members[name] = m
			}
		}
	default:
		return "", errors.New(`set exactly one of "funcs", "methods" and "struct"`)
	}
	match, err := regexp.Compile(s.Match)
	if err != nil {
		return "", err
	}
	selected := map[string]bool{}
	for name, m := range members {
		if match.MatchString(name) && (s.Returns == "" || m.returns == s.Returns) {
			selected[name] = true
		}
	}
	if len(selected) == 0 {
		return "", errors.New("the source has nothing this table selects")
	}

	defaults := false
	for _, r := range s.Rows {
		defaults = defaults || r.Default != ""
	}
	// Name and description, plus the default if the table has defaults, or the
	// type for any other table of fields. (Both would not fit a phone.)
	columns := 2
	if s.Struct != "" || defaults {
		columns = 3
	}
	if s.Funcs != "" && !defaults {
		columns = 2
	}
	if len(s.Headers) != columns {
		return "", fmt.Errorf("want %d headers, have %d", columns, len(s.Headers))
	}

	var b strings.Builder
	line := func(cells ...string) {
		for i, c := range cells {
			cells[i] = strings.ReplaceAll(c, "|", `\|`)
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	b.WriteString("\n")
	line(append([]string(nil), s.Headers...)...)
	b.WriteString("|" + strings.Repeat("---|", columns) + "\n")

	covered := map[string]bool{}
	for _, r := range s.Rows {
		first := members[r.Name]
		names := "`" + strings.Join(append([]string{r.Name}, r.Same...), "`, `") + "`"
		if s.Link != "" { // each name links to its entry, such as pkg.go.dev's
			var linked []string
			for _, n := range append([]string{r.Name}, r.Same...) {
				linked = append(linked, "[`"+n+"`]("+strings.ReplaceAll(s.Link, "{name}", n)+")")
			}
			names = strings.Join(linked, ", ")
		}
		for _, name := range append([]string{r.Name}, r.Same...) {
			_, found := members[name]
			if !found || !selected[name] {
				return "", fmt.Errorf("row %s: the source has no such member in this selection", name)
			}
			if covered[name] {
				return "", fmt.Errorf("%s has two rows", name)
			}
			covered[name] = true
		}
		switch {
		case s.Funcs != "" && defaults:
			if err := checkDefault(src.dir, r, first.doc); err != nil {
				return "", fmt.Errorf("row %s: %w", r.Name, err)
			}
			value := "none"
			switch {
			case r.Default == "required", strings.Contains(r.Default, " "):
				value = r.Default
			case r.Default != "":
				value = "`" + r.Default + "`"
			}
			line(names, value, r.Text)
		case s.Methods != "" || s.Funcs != "":
			line(names, r.Text)
		case defaults:
			if err := checkDefault(src.dir, r, first.doc); err != nil {
				return "", fmt.Errorf("row %s: %w", r.Name, err)
			}
			// A no-break space keeps "4 MiB" on one line.
			value := "none"
			if zero := zeroValue[first.signature]; zero != "" && r.Default == "" && !src.assigns(s.Package, r.Name) {
				value = "`" + zero + "`"
			}
			switch {
			case r.Default == "required", strings.Contains(r.Default, " ") && !strings.HasSuffix(r.Default, " MiB"):
				value = r.Default // a description, not a Go value
			case r.Default != "":
				value = "`" + strings.ReplaceAll(r.Default, " ", "\u00a0") + "`"
			}
			line("`"+r.Name+"`", value, r.Text)
		default:
			kind := "`" + first.signature + "`"
			if strings.Contains(first.signature, "func(") {
				kind = "function" // the signature is in the API reference
			}
			line(names, kind, r.Text)
		}
	}
	var missing []string
	for name := range selected {
		if !covered[name] && s.Omit[name] == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return "", fmt.Errorf("no row for %s (add one, or omit it with a reason)", strings.Join(missing, ", "))
	}
	return b.String(), nil
}

// The zero value shown for a field of these types that no code of its package
// gives another value.
var zeroValue = map[string]string{"bool": "false", "time.Duration": "0"}

// assigns reports whether the package sets a field of that name on a value.
func (s *source) assigns(pkg, field string) bool {
	files, _ := filepath.Glob(filepath.Join(s.dir, pkg, "*.go"))
	set := regexp.MustCompile(`\b(cfg|c|config)\.` + field + `\s*=[^=]`)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err == nil && !strings.HasSuffix(file, "_test.go") && set.Match(data) {
			return true
		}
	}
	return false
}

// How a default written for a reader appears in Go.
var spellings = []struct {
	reader *regexp.Regexp
	source string
}{
	{regexp.MustCompile(`^(\d+)s$`), "$1 *time.Second"},
	{regexp.MustCompile(`^(\d+)m$`), "$1 *time.Minute"},
	{regexp.MustCompile(`^(\d+) MiB$`), "$1 << 20"},
}

func checkDefault(dir string, r row, doc string) error {
	doc = strings.Join(strings.Fields(doc), " ")
	if r.Default == "" {
		if strings.Contains(doc, "Default:") {
			return errors.New("the doc comment states a default and the row has none")
		}
		return nil
	}
	if r.Pin == nil {
		stated := regexp.MustCompile(`[Dd]efault:?\s+` + regexp.QuoteMeta(r.Default) + `(\W|$)`)
		if !stated.MatchString(doc) {
			return fmt.Errorf("the doc comment does not state the default %q, and the row pins no source line", r.Default)
		}
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, r.Pin.File))
	if err != nil {
		return err
	}
	if !strings.Contains(string(data), r.Pin.Line) {
		return fmt.Errorf("default %q: %s no longer has the line %q", r.Default, r.Pin.File, r.Pin.Line)
	}
	if r.Default == "required" || strings.Contains(r.Default, " ") && !strings.HasSuffix(r.Default, " MiB") {
		return nil // words: the pinned line is all there is to check
	}
	squeeze := func(s string) string { return strings.ReplaceAll(s, " ", "") }
	want := r.Default
	for _, s := range spellings {
		if s.reader.MatchString(want) {
			want = s.reader.ReplaceAllString(want, s.source)
		}
	}
	if !regexp.MustCompile(`(^|[^0-9])` + regexp.QuoteMeta(squeeze(want))).MatchString(squeeze(r.Pin.Line)) {
		return fmt.Errorf("default %q is not what the pinned line %q sets", r.Default, r.Pin.Line)
	}
	return nil
}
