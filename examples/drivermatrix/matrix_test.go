// Package drivermatrix_test produces the data behind the driver reference
// tables. It runs celeris's own round-trip matrix for each driver against a real
// server, with the known-bug cells switched on, and records what each cell did.
// The JSON files beside it are that record, and cmd/docsgen renders them.
//
// celeris also commits a table per driver (testdata/supported.json), built from
// its hand-kept bug list without a server. Where that table and the matrix
// disagree, the JSON here says so and the matrix is what the pages state.
//
// The test needs Linux, where the write limits of the event loop apply. To
// rewrite the JSON after moving the pin: bun scripts/update-driver-matrix.ts
package drivermatrix_test

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/goceleris/docs/examples/harness"
)

//go:embed dump
var dumps embed.FS

type driver struct {
	name, tags, run, env, service string
	// unlogged lists failing cells the matrix does not label itself.
	unlogged map[string]string
}

var drivers = []driver{
	{
		name: "postgres", tags: "postgres pgrtbugs",
		run: "^(TestDocsDump|TestRoundTripTypes|TestRoundTripArgs)$",
		env: "CELERIS_PG_DSN", service: "DOCS_POSTGRES",
	},
	{
		name: "redis", tags: "redis redisrtbugs",
		run: "^(TestDocsDump|TestRESP.*)$",
		env: "CELERIS_REDIS_ADDR", service: "DOCS_REDIS",
		// The 4 MiB and 17 MiB writes (rtBulkSizesOverLinuxCap).
		unlogged: map[string]string{
			"TestRESPLargeAndBinaryBulk/resp2/size_4194317":  "R3",
			"TestRESPLargeAndBinaryBulk/resp3/size_4194317":  "R3",
			"TestRESPLargeAndBinaryBulk/resp2/size_17825792": "R3",
			"TestRESPLargeAndBinaryBulk/resp3/size_17825792": "R3",
		},
	},
	{
		name: "memcached", tags: "memcached mcrtbugs",
		run: "^(TestDocsDump|TestRoundTrip.*|TestGetsEmptyValue)$",
		env: "CELERIS_MEMCACHED_ADDR", service: "DOCS_MEMCACHED",
	},
}

type failure struct {
	Dest  string   `json:"dest"`
	Gap   string   `json:"gap"`
	Scope []string `json:"scope"`
}

type row struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Returns  string    `json:"returns,omitempty"`
	Works    []string  `json:"works"`
	Null     []string  `json:"null,omitempty"`
	ByDesign []string  `json:"by_design,omitempty"`
	Fails    []failure `json:"fails,omitempty"`
}

type section struct {
	ID   string `json:"id"`
	Rows []row  `json:"rows"`
}

type record struct {
	Celeris  string    `json:"celeris"`
	Command  string    `json:"command"`
	Sections []section `json:"sections"`
	// Disagrees lists where celeris's committed supported.json says otherwise.
	Disagrees []string `json:"disagrees_with_supported_json"`
	// SupportedVersion is the version of that supported.json.
	SupportedVersion int `json:"supported_json_version"`
}

// dumped is what the dump test inside the conformance package writes: the
// library's own names for the rows its test cases belong to.
type dumped struct {
	// Postgres: one entry per matrix case.
	Types []struct {
		Case, Row, Label, Returns, Null string
		Native                          []string
		Str, Bytes, Arg                 bool
	} `json:",omitempty"`
	Args []struct {
		Case, Row, Label, Column string
		Gaps                     map[string]string // by api
	} `json:",omitempty"`
	// Redis and memcached: the library's rows as they stand.
	Sections []section `json:",omitempty"`
}

type result struct {
	pass bool
	gap  string // the id of the "known bug:" line the cell logged
}

func TestMatrix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the matrix runs on Linux: bun run check:docs does that in Docker")
	}
	version, dir := goList(t, "{{.Version}}"), goList(t, "{{.Dir}}")
	if text, err := os.ReadFile(filepath.Join(dir, "PROVISIONAL")); err == nil {
		// A library that is main plus reviewed pull requests, not a release.
		version += " provisional " + strings.Fields(string(text))[0]
	}
	module := filepath.Join(t.TempDir(), "celeris")
	if err := os.CopyFS(module, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	for _, d := range drivers {
		t.Run(d.name, func(t *testing.T) {
			got := d.record(t, module)
			got.Celeris = version
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(got); err != nil {
				t.Fatal(err)
			}
			if out := os.Getenv("MATRIX_OUT"); out != "" {
				if err := os.WriteFile(filepath.Join(out, d.name+".json"), buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(d.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want, buf.Bytes()) {
				t.Fatalf("%s.json is not what the matrix gives now.\nRun bun scripts/update-driver-matrix.ts, then go run ./cmd/docsgen, and read the diff.", d.name)
			}
		})
	}
}

func goList(t *testing.T, format string) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", format, "github.com/goceleris/celeris").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// record runs one driver's matrix in the copy of the module.
func (d driver) record(t *testing.T, module string) record {
	t.Helper()
	pkg := "./test/conformance/" + d.name + "/"
	source, err := dumps.ReadFile("dump/" + d.name + ".go.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, pkg, "zz_docs_dump_test.go"), source, 0o600); err != nil {
		t.Fatal(err)
	}
	address := harness.Service(t, d.service)
	dumpFile := filepath.Join(t.TempDir(), "dump.json")

	args := []string{"test", "-count=1", "-tags", d.tags, "-run", d.run, "-json", pkg}
	cmd := exec.Command("go", args...)
	cmd.Dir = module
	cmd.Env = append(os.Environ(), d.env+"="+address, "DOCS_DUMP="+dumpFile)
	out, runErr := cmd.Output() // fails when a known-bug cell fails
	results := parse(t, out)
	if len(results) == 0 {
		t.Fatalf("no tests ran: %v\n%s", runErr, out)
	}

	raw, err := os.ReadFile(dumpFile)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var dump dumped
	if err := json.Unmarshal(raw, &dump); err != nil {
		t.Fatal(err)
	}

	// A failure nobody has labelled is news, not a table cell.
	for name, r := range results {
		if !r.pass && r.gap == "" {
			if r.gap = d.unlogged[name]; r.gap == "" {
				t.Errorf("%s failed and is not a known bug", name)
			}
			results[name] = r
		}
	}

	rec := record{Command: "go test -count=1 -tags '" + d.tags + "' -run '" + d.run + "' -json " + pkg}
	if d.name == "postgres" {
		rec.Sections = postgresSections(t, dump, results)
	} else {
		rec.Sections = closeFixed(dump.Sections, results)
	}
	rec.Disagrees, rec.SupportedVersion = disagreements(t, filepath.Join(module, pkg, "testdata", "supported.json"), rec.Sections)
	return rec
}

// parse reads go test -json and keeps the tests that have no subtests.
func parse(t *testing.T, out []byte) map[string]result {
	t.Helper()
	all := map[string]result{}
	logged := map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, 1<<24)
	for lines.Scan() {
		var e struct{ Action, Test, Output string }
		if json.Unmarshal(lines.Bytes(), &e) != nil || e.Test == "" || e.Test == "TestDocsDump" {
			continue
		}
		switch e.Action {
		case "output":
			if _, note, ok := strings.Cut(e.Output, "known bug: "); ok {
				logged[e.Test] = strings.Fields(note)[0]
			}
		case "pass", "fail":
			all[e.Test] = result{pass: e.Action == "pass"}
		case "skip":
			t.Errorf("%s was skipped, so it proves nothing", e.Test)
		}
	}
	for name := range all {
		for parent := name; strings.Contains(parent, "/"); {
			parent = parent[:strings.LastIndex(parent, "/")]
			delete(all, parent)
		}
	}
	for name, r := range all {
		r.gap = logged[name]
		all[name] = r
	}
	return all
}

// cells collects, per destination, the variants in which it failed.
type cells struct {
	order []string
	fails map[string]map[string][]string // dest -> gap -> scopes
}

func (c *cells) add(dest, scope string, r result) {
	if c.fails == nil {
		c.fails = map[string]map[string][]string{}
	}
	if !slices.Contains(c.order, dest) {
		c.order = append(c.order, dest)
		c.fails[dest] = map[string][]string{}
	}
	if !r.pass && !slices.Contains(c.fails[dest][r.gap], scope) {
		c.fails[dest][r.gap] = append(c.fails[dest][r.gap], scope)
	}
}

func (c *cells) fill(r *row) {
	r.Works = []string{}
	for _, dest := range c.order {
		if len(c.fails[dest]) == 0 {
			r.Works = append(r.Works, dest)
			continue
		}
		gaps := make([]string, 0, len(c.fails[dest]))
		for g := range c.fails[dest] {
			gaps = append(gaps, g)
		}
		sort.Strings(gaps)
		for _, g := range gaps {
			scopes := c.fails[dest][g]
			sort.Strings(scopes)
			r.Fails = append(r.Fails, failure{dest, g, scopes})
		}
	}
}

// The api/protocol pairs of the matrix (rtVariants in celeris).
var variants = []string{
	"sql/simple", "sql/ext", "sql/nocache", "sql/prep",
	"pool/simple", "pool/ext", "pool/nocache",
}

func postgresSections(t *testing.T, dump dumped, results map[string]result) []section {
	t.Helper()
	get := func(name string) result {
		t.Helper()
		r, ok := results[name]
		if !ok {
			t.Errorf("the matrix has no cell %s", name)
		}
		return r
	}
	build := func(id string, each func(add func(rowID, label, returns string) (*row, *cells))) section {
		var order []string
		rows := map[string]*row{}
		found := map[string]*cells{}
		each(func(rowID, label, returns string) (*row, *cells) {
			if rows[rowID] == nil {
				order = append(order, rowID)
				rows[rowID] = &row{ID: rowID, Label: label, Returns: returns}
				found[rowID] = &cells{}
			}
			return rows[rowID], found[rowID]
		})
		s := section{ID: id}
		for _, rowID := range order {
			found[rowID].fill(rows[rowID])
			s.Rows = append(s.Rows, *rows[rowID])
		}
		return s
	}

	types := build("column-types", func(add func(string, string, string) (*row, *cells)) {
		for _, c := range dump.Types {
			r, found := add(c.Row, c.Label, c.Returns)
			for _, v := range variants {
				prefix := "TestRoundTripTypes/" + c.Case + "/" + v + "/"
				// Row 1 is written by SQL, rows 2 and 3 by the two APIs.
				found.add("any", v, get(prefix+"row1/any"))
				if c.Arg {
					found.add("any", v, get(prefix+"row2/any"))
					found.add("any", v, get(prefix+"row3/any"))
				}
				for i, dest := range c.Native {
					found.add(dest, v, get(fmt.Sprintf("%srow1/native%d", prefix, i)))
				}
				if c.Str {
					found.add("*string", v, get(prefix+"row1/str"))
				}
				if c.Bytes {
					found.add("*[]byte", v, get(prefix+"row1/bytes"))
				}
				if c.Null != "" && get(prefix+"row4/null").pass && v == variants[0] && !slices.Contains(r.Null, c.Null) {
					r.Null = append(r.Null, c.Null)
				}
			}
		}
	})
	arguments := build("argument-kinds", func(add func(string, string, string) (*row, *cells)) {
		for _, c := range dump.Args {
			_, found := add(c.Row, c.Label, "")
			for _, v := range variants {
				api, protocol, _ := strings.Cut(v, "/")
				if protocol == "simple" {
					continue // an argument needs the extended protocol
				}
				r := get("TestRoundTripArgs/" + c.Case + "/" + v)
				if !r.pass {
					r.gap = c.Gaps[api]
				}
				found.add(c.Column, v, r)
			}
		}
	})
	return []section{types, arguments}
}

// closeFixed moves a destination from fails to works when no cell of the matrix
// fails for its gap any more.
func closeFixed(sections []section, results map[string]result) []section {
	open := map[string]bool{}
	for _, r := range results {
		if !r.pass {
			open[r.gap] = true
		}
	}
	for i := range sections {
		for j := range sections[i].Rows {
			r := &sections[i].Rows[j]
			var still []failure
			for _, f := range r.Fails {
				if open[f.Gap] {
					still = append(still, f)
				} else if !slices.Contains(r.Works, f.Dest) {
					r.Works = append(r.Works, f.Dest)
				}
			}
			r.Fails = still
		}
	}
	return sections
}

// disagreements compares the record with celeris's committed table.
func disagreements(t *testing.T, path string, ours []section) ([]string, int) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var theirs struct {
		Version  int
		Sections []section
		Gaps     []struct {
			ID      string `json:"id"`
			Release string `json:"release"`
		}
	}
	if err := json.Unmarshal(raw, &theirs); err != nil {
		t.Fatal(err)
	}
	if theirs.Version != 1 && theirs.Version != 2 {
		t.Fatalf("%s has version %d, which this test does not know", path, theirs.Version)
	}
	flat := func(sections []section) map[string]string {
		m := map[string]string{}
		for _, s := range sections {
			for _, r := range s.Rows {
				key := s.ID + "/" + r.ID + " "
				for _, d := range r.Works {
					m[key+d] = "works"
				}
				for _, f := range r.Fails {
					m[key+f.Dest] = strings.TrimSpace(m[key+f.Dest] + " fails " + f.Gap + " in " + strings.Join(f.Scope, ","))
				}
			}
		}
		return m
	}
	// From version 2 a gap can be by design: the cell does what the docs say,
	// and the matrix records it as working. Compare it so.
	byDesign := map[string]bool{}
	for _, g := range theirs.Gaps {
		if g.Release == "by_design" {
			byDesign[g.ID] = true
		}
	}
	out := reviewedByDesign(t, path, theirs.Sections, byDesign)
	for si := range theirs.Sections {
		for ri := range theirs.Sections[si].Rows {
			r := &theirs.Sections[si].Rows[ri]
			orig := slices.Clone(r.Fails)
			var kept []failure
			for _, f := range orig {
				if !byDesign[f.Gap] {
					kept = append(kept, f)
					continue
				}
				failsElsewhere := false
				for _, g := range orig {
					if g.Dest == f.Dest && !byDesign[g.Gap] {
						failsElsewhere = true
					}
				}
				if !failsElsewhere && !slices.Contains(r.Works, f.Dest) {
					r.Works = append(r.Works, f.Dest)
				}
			}
			r.Fails = kept
		}
	}
	a, b := flat(ours), flat(theirs.Sections)
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	for k := range keys {
		if a[k] != b[k] {
			out = append(out, fmt.Sprintf("%s: supported.json %q, matrix %q", k, b[k], a[k]))
		}
	}
	sort.Strings(out)
	return out, theirs.Version
}

// reviewedByDesign checks every cell supported.json calls by design against
// by-design.json, which holds, for each such gap, the summary the docs were
// checked against, the sentence the page states for it, and its cells. A cell
// or a summary that changed, or a page that no longer says it, is a difference:
// the docs follow the library's behaviour, and a by-design gap is behaviour.
func reviewedByDesign(t *testing.T, path string, sections []section, byDesign map[string]bool) []string {
	t.Helper()
	driver := filepath.Base(filepath.Dir(filepath.Dir(path)))
	raw, err := os.ReadFile("by-design.json")
	if err != nil {
		t.Fatal(err)
	}
	var reviewed map[string]map[string]struct {
		Summary string   `json:"summary"`
		Page    string   `json:"page"`
		States  string   `json:"states"`
		Cells   []string `json:"cells"`
	}
	if err := json.Unmarshal(raw, &reviewed); err != nil {
		t.Fatal(err)
	}
	var theirs struct {
		Gaps []struct {
			ID      string `json:"id"`
			Release string `json:"release"`
			Summary string `json:"summary"`
		}
	}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(src, &theirs); err != nil {
		t.Fatal(err)
	}
	var out []string
	cells := map[string]map[string]bool{}
	for _, s := range sections {
		for _, r := range s.Rows {
			for _, f := range r.Fails {
				if byDesign[f.Gap] {
					if cells[f.Gap] == nil {
						cells[f.Gap] = map[string]bool{}
					}
					cells[f.Gap][s.ID+"/"+r.ID+" "+f.Dest] = true
				}
			}
		}
	}
	for _, g := range theirs.Gaps {
		if g.Release != "by_design" {
			continue
		}
		rev, ok := reviewed[driver][g.ID]
		if !ok {
			out = append(out, fmt.Sprintf("by design %s: not reviewed in by-design.json", g.ID))
			continue
		}
		if rev.Summary != g.Summary {
			out = append(out, fmt.Sprintf("by design %s: its summary changed; check the page and by-design.json", g.ID))
		}
		if rev.Page != "" {
			page, err := os.ReadFile(filepath.Join("..", "..", "src", "content", "docs", rev.Page))
			if err != nil || !strings.Contains(string(page), rev.States) {
				out = append(out, fmt.Sprintf("by design %s: %s no longer says %q", g.ID, rev.Page, rev.States))
			}
		}
		listed := map[string]bool{}
		for _, c := range rev.Cells {
			listed[c] = true
			if !cells[g.ID][c] {
				out = append(out, fmt.Sprintf("%s: by-design.json lists it under %s, supported.json does not", c, g.ID))
			}
		}
		for c := range cells[g.ID] {
			if !listed[c] {
				out = append(out, fmt.Sprintf("%s: supported.json calls it %s, by design, and by-design.json does not list it", c, g.ID))
			}
		}
	}
	return out
}
