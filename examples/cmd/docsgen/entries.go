package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// renderEntries writes a headed entry for each field of a struct, in the order of
// the rows: the name as the heading, then the type and the default, then the
// line. A reference page uses it where each member needs more than a line.
//
//	### `ReadTimeout`
//
//	Type `time.Duration`. Default `60s`.
//
//	The line of the row.
func renderEntries(src *source, s spec) (string, error) {
	members := src.fields[s.Struct]
	if s.Struct == "" || members == nil {
		return "", errors.New(`"entries" takes a "struct" the source has`)
	}
	level := s.Level
	if level == 0 {
		level = 3
	}
	var b strings.Builder
	covered := map[string]bool{}
	for _, r := range s.Rows {
		m, ok := members[r.Name]
		if !ok {
			return "", fmt.Errorf("row %s: the source has no such field", r.Name)
		}
		if covered[r.Name] {
			return "", fmt.Errorf("%s has two rows", r.Name)
		}
		covered[r.Name] = true
		if err := checkDefault(src.dir, r, m.doc); err != nil {
			return "", fmt.Errorf("row %s: %w", r.Name, err)
		}
		kind := "`" + m.signature + "`"
		if strings.HasPrefix(m.signature, "func") {
			kind = "function"
		}
		facts := "Type " + kind + "."
		switch {
		case strings.Contains(r.Default, " ") && !strings.HasSuffix(r.Default, " MiB"):
			facts += " Default: " + r.Default + "." // words, not a value
		case r.Default != "":
			facts += " Default `" + strings.ReplaceAll(r.Default, " ", "\u00a0") + "`."
		}
		fmt.Fprintf(&b, "\n%s `%s`\n\n%s\n\n%s\n", strings.Repeat("#", level), r.Name, facts, r.Text)
	}
	var missing []string
	for name := range members {
		if !covered[name] && s.Omit[name] == "" {
			missing = append(missing, name)
		}
	}
	// A page lists the fields it needs. The others are in the API reference.
	if len(missing) > 0 && s.Omit["*"] == "" {
		sort.Strings(missing)
		return "", fmt.Errorf("no entry for %s (add one, or omit it with a reason)", strings.Join(missing, ", "))
	}
	return b.String(), nil
}
