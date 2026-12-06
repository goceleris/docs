// Package pgtypes holds the examples of the PostgreSQL types page.
package pgtypes

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"time"

	"github.com/goceleris/celeris/driver/postgres"
)

// docs:start scan

type order struct {
	Total   string // numeric: the decimal text, so nothing is rounded
	Created time.Time
	Note    sql.NullString // Valid is false for NULL
}

func readOrder(
	ctx context.Context, pool *postgres.Pool, id int,
) (order, error) {
	var o order
	err := pool.QueryRow(ctx,
		"SELECT total, created, note FROM orders WHERE id = $1", id,
	).Scan(&o.Total, &o.Created, &o.Note)
	return o, err
}

// docs:end scan

// docs:start null

func readNote(
	ctx context.Context, pool *postgres.Pool, id int,
) (*string, sql.NullTime, error) {
	var note *string         // nil for NULL
	var created sql.NullTime // Valid is false for NULL
	err := pool.QueryRow(ctx,
		"SELECT note, created FROM orders WHERE id = $1", id,
	).Scan(&note, &created)
	return note, created, err
}

// docs:end null

// docs:start array

func readTags(
	ctx context.Context, pool *postgres.Pool, id int,
) ([]string, error) {
	var column any
	err := pool.QueryRow(ctx,
		"SELECT tags FROM orders WHERE id = $1", id, // a query with arguments
	).Scan(&column)
	if err != nil {
		return nil, err
	}
	var tags []string
	elements, _ := column.([]driver.Value) // nil for a NULL column
	for _, element := range elements {
		tag, _ := element.(string) // "" for a NULL element
		tags = append(tags, tag)
	}
	return tags, nil
}

// docs:end array

// docs:start cast

func readAddress(
	ctx context.Context, pool *postgres.Pool, id int,
) (string, error) {
	var address string // address is an inet column
	err := pool.QueryRow(ctx,
		"SELECT address::text FROM orders WHERE id = $1", id,
	).Scan(&address)
	return address, err
}

// docs:end cast

// docs:start args

func addOrder(
	ctx context.Context, pool *postgres.Pool, id int, total string,
) error {
	_, err := pool.ExecContext(ctx,
		`INSERT INTO orders (id, total, created, tags, address, note)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		id,
		total,         // numeric, from its decimal text
		time.Now(),    // timestamptz
		"{new,paid}",  // text[], as a PostgreSQL array literal
		"10.0.0.7/32", // inet, from its text form
		nil,           // NULL
	)
	return err
}

// docs:end args

// The functions above, for the tests.
var (
	ReadOrder   = readOrder
	ReadNote    = readNote
	ReadTags    = readTags
	ReadAddress = readAddress
	AddOrder    = addOrder
)
