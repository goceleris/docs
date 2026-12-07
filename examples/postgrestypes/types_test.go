package pgtypes_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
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
			tags text[], address inet, note text)`,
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
	if address, err := ex.ReadAddress(ctx, pool, 1); err != nil || address != "10.0.0.7/32" {
		t.Errorf("address %q, %v", address, err)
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
	const column = "'10.0.0.1/24'::inet"
	for _, dest := range []func() any{str, bytes, anyv} {
		for api, r := range scan(t, column, true, dest) {
			if r.err != nil || !strings.Contains(r.text(), "10.0.0.1/24") {
				t.Errorf("%s: %q, %v: want the text", api, r.text(), r.err)
			}
		}
	}
}

// The table of what a column without a decoder gives with
// auto_cache_statements=false, with query arguments and without.
func TestNoDecoder(t *testing.T) {
	const column = "'10.0.0.1/24'::inet"
	const uncached = "auto_cache_statements=false"
	for api, r := range scanWith(t, uncached, column, false, str) {
		if r.err != nil || r.text() != "10.0.0.1/24" {
			t.Errorf("%s without arguments: %q, %v", api, r.text(), r.err)
		}
	}
	got := scanWith(t, uncached, column, true, str)
	if r := got["pool"]; r.err == nil || !strings.Contains(r.err.Error(), "::text") {
		t.Errorf("pool into a string: %q, %v", r.text(), r.err)
	}
	if r := got["sql"]; r.err != nil || r.text() == "10.0.0.1/24" || r.text() == "" {
		t.Errorf("database/sql into a string: %q, %v", r.text(), r.err)
	}
	for _, dest := range []func() any{bytes, anyv} {
		for api, r := range scanWith(t, uncached, column, true, dest) {
			if r.err != nil || strings.Contains(r.text(), "10.0.0.1") {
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
