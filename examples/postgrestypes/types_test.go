package pgtypes_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris/driver/postgres"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/postgrestypes"
)

var ctx = context.Background()

func open(t *testing.T) (*postgres.Pool, *sql.DB) {
	t.Helper()
	return openWith(t, "")
}

// openWith opens both APIs with extra DSN parameters, such as
// "auto_cache_statements=false".
func openWith(t *testing.T, params string) (*postgres.Pool, *sql.DB) {
	t.Helper()
	dsn := harness.Service(t, "DOCS_POSTGRES")
	if params != "" {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + params
	}
	pool, err := postgres.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	db, err := sql.Open("celeris-postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return pool, db
}

// scan reads one row through both APIs. where makes a query take an argument.
func scan(t *testing.T, expression string, withArgument bool, dest func() any) map[string]result {
	t.Helper()
	return scanWith(t, "", expression, withArgument, dest)
}

func scanWith(t *testing.T, params, expression string, withArgument bool, dest func() any) map[string]result {
	t.Helper()
	pool, db := openWith(t, params)
	query, args := "SELECT "+expression, []any(nil)
	if withArgument {
		query, args = query+" WHERE $1::int = 1", []any{1}
	}
	out := map[string]result{}
	d := dest()
	err := pool.QueryRow(ctx, query, args...).Scan(d)
	out["pool"] = result{d, err}
	d = dest()
	err = db.QueryRowContext(ctx, query, args...).Scan(d)
	out["sql"] = result{d, err}
	return out
}

type result struct {
	dest any
	err  error
}

func (r result) text() string {
	switch d := r.dest.(type) {
	case *string:
		return *d
	case *[]byte:
		return string(*d)
	case *int64:
		return fmt.Sprint(*d)
	case *any:
		return fmt.Sprintf("%T %s", *d, *d)
	}
	return ""
}

func str() any   { return new(string) }
func bytes() any { return new([]byte) }
func anyv() any  { return new(any) }

func TestExamples(t *testing.T) {
	pool, _ := open(t)
	for _, q := range []string{
		"DROP TABLE IF EXISTS orders",
		`CREATE TABLE orders (id int PRIMARY KEY, total numeric, created timestamptz,
			tags text[], address inet, location point, note text)`,
	} {
		if _, err := pool.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := ex.AddOrder(ctx, pool, 1, "12.50"); err != nil {
		t.Fatal(err)
	}
	o, err := ex.ReadOrder(ctx, pool, 1)
	if err != nil || o.Total != "12.50" || o.Note.Valid || o.Created.IsZero() {
		t.Errorf("order %+v, %v", o, err)
	}
	if tags, err := ex.ReadTags(ctx, pool, 1); err != nil || !slices.Equal(tags, []string{"new", "paid"}) {
		t.Errorf("tags %q, %v", tags, err)
	}
	note, created, err := ex.ReadNote(ctx, pool, 1)
	if err != nil || note != nil || !created.Valid {
		t.Errorf("note %v, created %+v, %v", note, created, err)
	}
	if address, err := ex.ReadAddress(ctx, pool, 1); err != nil || address != netip.MustParseAddr("10.0.0.7") {
		t.Errorf("address %v, %v", address, err)
	}
	if location, err := ex.ReadLocation(ctx, pool, 1); err != nil || location != "(2,3)" {
		t.Errorf("location %q, %v", location, err)
	}
}

// "A NULL in a plain destination gives the zero value on Pool and an error from
// database/sql."
func TestNullIntoPlainDestination(t *testing.T) {
	for _, withArgument := range []bool{false, true} {
		seven := func() any { n := int64(7); return &n }
		got := scan(t, "NULL::int8", withArgument, seven)
		if r := got["pool"]; r.err != nil || r.text() != "0" {
			t.Errorf("pool: %s, %v", r.text(), r.err)
		}
		if got["sql"].err == nil {
			t.Error("database/sql gave no error")
		}
	}
}

// "An array reads into any as []driver.Value on a query with arguments, and as
// the PostgreSQL literal in a []byte on a query without."
func TestArrayByQuery(t *testing.T) {
	for api, r := range scan(t, "ARRAY[1,NULL]::int4[]", true, anyv) {
		v, ok := (*r.dest.(*any)).([]driver.Value)
		if r.err != nil || !ok || len(v) != 2 || v[0] != int64(1) || v[1] != nil {
			t.Errorf("%s: %s, %v", api, r.text(), r.err)
		}
	}
	for api, r := range scan(t, "ARRAY[1,NULL]::int4[]", false, anyv) {
		if r.err != nil || r.text() != "[]uint8 {1,NULL}" {
			t.Errorf("%s: %s, %v", api, r.text(), r.err)
		}
	}
	for api, r := range scan(t, "ARRAY[1]::int4[]", true, str) {
		if r.err == nil {
			t.Errorf("%s: an array read into a string: %q", api, r.text())
		}
	}
}

// "On Pool, *[]byte gets the bytes as the server sent them."
func TestPoolBytesAreTheWireBytes(t *testing.T) {
	got := scan(t, "258::int4", true, bytes)
	if r := got["pool"]; r.err != nil || r.text() != "\x00\x00\x01\x02" {
		t.Errorf("pool: %q, %v", r.text(), r.err)
	}
	if r := got["sql"]; r.err != nil || r.text() != "258" {
		t.Errorf("database/sql: %q, %v", r.text(), r.err)
	}
	for api, r := range scan(t, "258::int4", true, str) {
		if r.err != nil || r.text() != "258" {
			t.Errorf("%s into a string: %q, %v", api, r.text(), r.err)
		}
	}
}

// "A type without a decoder comes back as the server's text on a query with
// arguments, because such a query is cached by default."
func TestNoDecoderCached(t *testing.T) {
	const column = "'(1,2)'::point"
	for _, dest := range []func() any{str, bytes, anyv} {
		for api, r := range scan(t, column, true, dest) {
			if r.err != nil || !strings.Contains(r.text(), "(1,2)") {
				t.Errorf("%s: %q, %v: want the text", api, r.text(), r.err)
			}
		}
	}
}

// The table of what a column without a decoder gives with
// auto_cache_statements=false, with query arguments and without.
func TestNoDecoder(t *testing.T) {
	const column = "'(1,2)'::point"
	const uncached = "auto_cache_statements=false"
	for api, r := range scanWith(t, uncached, column, false, str) {
		if r.err != nil || r.text() != "(1,2)" {
			t.Errorf("%s without arguments: %q, %v", api, r.text(), r.err)
		}
	}
	got := scanWith(t, uncached, column, true, str)
	if r := got["pool"]; r.err == nil || !strings.Contains(r.err.Error(), "::text") {
		t.Errorf("pool into a string: %q, %v", r.text(), r.err)
	}
	if r := got["sql"]; r.err != nil || r.text() == "(1,2)" || r.text() == "" {
		t.Errorf("database/sql into a string: %q, %v", r.text(), r.err)
	}
	for _, dest := range []func() any{bytes, anyv} {
		for api, r := range scanWith(t, uncached, column, true, dest) {
			if r.err != nil || strings.Contains(r.text(), "(1,2)") {
				t.Errorf("%s: %q, %v: want the binary form", api, r.text(), r.err)
			}
		}
	}
	// An enum array has no check at all, cached or not.
	_, db := open(t)
	for _, q := range []string{"DROP TYPE IF EXISTS mood", "CREATE TYPE mood AS ENUM ('happy')"} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, params := range []string{"", uncached} {
		for api, r := range scanWith(t, params, "ARRAY['happy']::mood[]", true, str) {
			if r.err != nil || r.text() == "{happy}" {
				t.Errorf("%s %s: %q, %v: want the binary form with no error", params, api, r.text(), r.err)
			}
		}
	}
}

// "jsonb reads into *string as JSON text", and a []byte argument is refused.
func TestJSONB(t *testing.T) {
	const column = `'{"a":1}'::jsonb`
	for _, withArgument := range []bool{false, true} {
		for api, r := range scan(t, column, withArgument, str) {
			if r.err != nil || r.text() != `{"a": 1}` {
				t.Errorf("%s: %q, %v", api, r.text(), r.err)
			}
		}
	}
	got := scan(t, column, true, bytes)
	if r := got["pool"]; r.err != nil || r.text() != "\x01{\"a\": 1}" {
		t.Errorf("pool bytes: %q, %v", r.text(), r.err)
	}
	pool, _ := open(t)
	var out string
	err := pool.QueryRow(ctx, "SELECT ($1::jsonb)::text", []byte(`{"a":1}`)).Scan(&out)
	if err == nil {
		t.Error("a []byte argument for jsonb was accepted")
	}
	if err := pool.QueryRow(ctx, "SELECT ($1::jsonb)::text", `{"a":1}`).Scan(&out); err != nil {
		t.Error(err)
	}
}

// "A two-dimensional array is an error as a column value."
func TestTwoDimensions(t *testing.T) {
	for api, r := range scan(t, "ARRAY[[1,2],[3,4]]::int4[]", true, anyv) {
		if r.err == nil {
			t.Errorf("%s: %s", api, r.text())
		}
	}
}

// "date, timestamp and timestamptz values come back in UTC."
func TestTimesAreUTC(t *testing.T) {
	for _, expression := range []string{"'2025-01-02'::date", "'2025-01-02 03:04'::timestamp", "'2025-01-02 03:04+02'::timestamptz"} {
		for _, withArgument := range []bool{false, true} {
			for api, r := range scan(t, expression, withArgument, anyv) {
				v, ok := (*r.dest.(*any)).(time.Time)
				if r.err != nil || !ok || v.Location() != time.UTC {
					t.Errorf("%s %s: %s, %v", api, expression, r.text(), r.err)
				}
			}
		}
	}
}

// "numeric scans into *float64 through database/sql and is an error on Pool."
func TestNumericIntoFloat(t *testing.T) {
	float := func() any { return new(float64) }
	for _, withArgument := range []bool{false, true} {
		got := scan(t, "12.5::numeric", withArgument, float)
		if got["pool"].err == nil {
			t.Error("pool read a numeric into a float64")
		}
		if r := got["sql"]; r.err != nil || *r.dest.(*float64) != 12.5 {
			t.Error("database/sql:", r.err)
		}
	}
}

// "An array does not scan into a Go slice such as *[]string."
func TestArrayIntoSlice(t *testing.T) {
	slice := func() any { return new([]string) }
	for _, withArgument := range []bool{false, true} {
		for api, r := range scan(t, "ARRAY['a']::text[]", withArgument, slice) {
			if r.err == nil {
				t.Errorf("%s: %v", api, r.dest)
			}
		}
	}
}

// "A NULL bytea leaves a []byte nil."
func TestNullBytes(t *testing.T) {
	for _, withArgument := range []bool{false, true} {
		for api, r := range scan(t, "NULL::bytea", withArgument, func() any { b := []byte("x"); return &b }) {
			if r.err != nil || *r.dest.(*[]byte) != nil {
				t.Errorf("%s: %q, %v", api, r.text(), r.err)
			}
		}
	}
}

// "An int also works for int8, and a string for varchar and jsonb. Pass NULL
// as nil."
func TestMoreArguments(t *testing.T) {
	pool, db := open(t)
	for query, arg := range map[string]any{
		"SELECT ($1::int8)::text": 5, "SELECT ($1::varchar)::text": "5",
		"SELECT ($1::jsonb)::text": "5", "SELECT coalesce($1::int8, 5)::text": nil,
	} {
		var a, b string
		errPool := pool.QueryRow(ctx, query, arg).Scan(&a)
		errSQL := db.QueryRowContext(ctx, query, arg).Scan(&b)
		if errPool != nil || errSQL != nil || a != "5" || b != "5" {
			t.Errorf("%s: %q %v, %q %v", query, a, errPool, b, errSQL)
		}
	}
}

// "On Pool, a pointer destination is nil for NULL, and a sql.Null* destination
// has Valid false. Both hold the value otherwise."
func TestPoolTellsNullApart(t *testing.T) {
	pool, db := open(t)
	for _, args := range [][]any{nil, {1}} {
		where := ""
		if args != nil {
			where = " WHERE $1::int = 1"
		}
		for _, value := range []string{"NULL", "0"} {
			pointer := new(int64)
			var nullable sql.NullInt64
			errPointer := pool.QueryRow(ctx, "SELECT "+value+"::int8"+where, args...).Scan(&pointer)
			errNullable := pool.QueryRow(ctx, "SELECT "+value+"::int8"+where, args...).Scan(&nullable)
			null := value == "NULL"
			if errPointer != nil || errNullable != nil || (pointer == nil) != null || nullable.Valid == null {
				t.Errorf("%s: %v %v, %+v %v", value, pointer, errPointer, nullable, errNullable)
			}
			pointer = new(int64)
			err := db.QueryRowContext(ctx, "SELECT "+value+"::int8"+where, args...).Scan(&pointer)
			if err != nil || (pointer == nil) != null {
				t.Errorf("database/sql %s: %v %v", value, pointer, err)
			}
		}
	}
}

// scanner is a sql.Scanner of one's own; it keeps what the driver hands it.
type scanner struct{ got any }

func (s *scanner) Scan(v any) error { s.got = v; return nil }

// "time, timetz, interval, inet, cidr, macaddr, macaddr8 and oid read as the
// text PostgreSQL prints": a *string gets the text through both APIs, any
// holds a string (an int64 for an oid), with arguments and without, and a
// Scanner of one's own on Pool gets the same value. On Pool a *[]byte keeps
// the wire bytes on a query with arguments.
func TestDecodedToText(t *testing.T) {
	pool, db := open(t) // one of each: a pool per case runs the server out of connections
	scan := func(expression string, withArgument bool, dest func() any) map[string]result {
		query, args := "SELECT "+expression, []any(nil)
		if withArgument {
			query, args = query+" WHERE $1::int = 1", []any{1}
		}
		out := map[string]result{}
		d := dest()
		err := pool.QueryRow(ctx, query, args...).Scan(d)
		out["pool"] = result{d, err}
		d = dest()
		err = db.QueryRowContext(ctx, query, args...).Scan(d)
		out["sql"] = result{d, err}
		return out
	}
	for _, c := range []struct{ expression, text string }{
		{"'04:05:06'::time", "04:05:06"},
		{"'04:05:06+02'::timetz", "04:05:06+02"},
		{"'1 day 2 hours'::interval", "1 day 02:00:00"},
		{"'10.0.0.7/32'::inet", "10.0.0.7"},
		{"'10.0.0.0/24'::cidr", "10.0.0.0/24"},
		{"'08:00:2b:01:02:03'::macaddr", "08:00:2b:01:02:03"},
		{"'08:00:2b:01:02:03:04:05'::macaddr8", "08:00:2b:01:02:03:04:05"},
		{"42::oid", "42"},
	} {
		var want any = c.text
		if c.text == "42" {
			want = int64(42)
		}
		for _, withArgument := range []bool{true, false} {
			for api, r := range scan(c.expression, withArgument, str) {
				if r.err != nil || r.text() != c.text {
					t.Errorf("%s %s args=%v into a string: %q, %v", c.expression, api, withArgument, r.text(), r.err)
				}
			}
			for api, r := range scan(c.expression, withArgument, anyv) {
				if r.err != nil || *r.dest.(*any) != want {
					t.Errorf("%s %s args=%v into any: %s, %v", c.expression, api, withArgument, r.text(), r.err)
				}
			}
			r := scan(c.expression, withArgument, func() any { return new(scanner) })["pool"]
			if r.err != nil || r.dest.(*scanner).got != want {
				t.Errorf("%s pool args=%v into a Scanner: %#v, %v", c.expression, withArgument, r.dest.(*scanner).got, r.err)
			}
		}
		if c.text != "42" {
			r := scan(c.expression, true, bytes)["pool"]
			if r.err != nil || r.text() == c.text {
				t.Errorf("%s pool into []byte: %q, %v: want the wire bytes", c.expression, r.text(), r.err)
			}
		}
	}
}

// "An interval read on a query with arguments is in the postgres style,
// whatever the session's IntervalStyle. On a query without arguments it is
// the server's own text, which follows IntervalStyle."
func TestIntervalStyle(t *testing.T) {
	dsn := harness.Service(t, "DOCS_POSTGRES")
	pool, err := postgres.Open(dsn, postgres.WithMaxOpen(1))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	db, err := sql.Open("celeris-postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	for _, style := range []struct{ name, without string }{
		{"iso_8601", "P1DT2H"},
		{"postgres", "1 day 02:00:00"},
	} {
		if _, err := pool.ExecContext(ctx, "SET IntervalStyle = "+style.name); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, "SET IntervalStyle = "+style.name); err != nil {
			t.Fatal(err)
		}
		for _, withArgument := range []bool{true, false} {
			query, args := "SELECT '1 day 2 hours'::interval", []any(nil)
			want := style.without
			if withArgument {
				query, args, want = query+" WHERE $1::int = 1", []any{1}, "1 day 02:00:00"
			}
			var a, b string
			errA := pool.QueryRow(ctx, query, args...).Scan(&a)
			errB := db.QueryRowContext(ctx, query, args...).Scan(&b)
			if errA != nil || errB != nil || a != want || b != want {
				t.Errorf("%s args=%v: pool %q %v, database/sql %q %v, want %q", style.name, withArgument, a, errA, b, errB, want)
			}
		}
	}
}

// "Through database/sql, scan a macaddr into a string and parse it with
// net.ParseMAC: a *net.HardwareAddr, a *net.IP or a *netip.Addr is an error."
func TestMACThroughDatabaseSQL(t *testing.T) {
	_, db := open(t)
	for _, withArgument := range []bool{true, false} {
		query, args := "SELECT '08:00:2b:01:02:03'::macaddr", []any(nil)
		if withArgument {
			query, args = query+" WHERE $1::int = 1", []any{1}
		}
		var s string
		if err := db.QueryRowContext(ctx, query, args...).Scan(&s); err != nil {
			t.Fatal(err)
		}
		if hw, err := net.ParseMAC(s); err != nil || hw.String() != "08:00:2b:01:02:03" {
			t.Errorf("args=%v: %v %v", withArgument, hw, err)
		}
		for _, dest := range []any{new(net.HardwareAddr), new(net.IP), new(netip.Addr)} {
			if err := db.QueryRowContext(ctx, query, args...).Scan(dest); err == nil {
				t.Errorf("args=%v: %T took the column", withArgument, dest)
			}
		}
	}
	var s string
	if err := db.QueryRowContext(ctx, "SELECT '10.0.0.0/24'::inet WHERE $1::int = 1", 1).Scan(&s); err != nil {
		t.Fatal(err)
	}
	if p, err := netip.ParsePrefix(s); err != nil || p.String() != "10.0.0.0/24" {
		t.Errorf("inet with a mask: %q %v %v", s, p, err)
	}
}
