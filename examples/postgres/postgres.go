// Package pgexamples holds the examples of the PostgreSQL page.
package pgexamples

import (
	"context"
	"database/sql"
	"errors"
	"io"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/postgres"
)

// Query reads rows.
func Query(ctx context.Context, pool *postgres.Pool, above int) ([]string, error) {
	// docs:start query
	rows, err := pool.QueryContext(ctx,
		"SELECT name FROM users WHERE id > $1 ORDER BY id", above)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err() // always check
	// docs:end query
}

// One reads a single row.
func One(ctx context.Context, pool *postgres.Pool, id int) (string, error) {
	// docs:start row
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id = $1", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
	// docs:end row
}

// Rename changes two rows or none.
func Rename(ctx context.Context, pool *postgres.Pool, a, b int, name string) error {
	// docs:start tx
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after a Commit

	for _, id := range []int{a, b} {
		res, err := tx.ExecContext(ctx, "UPDATE users SET name = $1 WHERE id = $2", name, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("no such user") // the Rollback undoes the first
		}
	}
	return tx.Commit()
	// docs:end tx
}

// Standard uses database/sql.
func Standard(dsn string) (*sql.DB, error) {
	// docs:start sql
	// postgres.DriverName is registered by importing the package.
	return sql.Open(postgres.DriverName, dsn)
	// docs:end sql
}

// Load inserts many rows with COPY, then streams them back.
func Load(ctx context.Context, pool *postgres.Pool, w io.Writer) (int64, error) {
	// docs:start copy
	n, err := pool.CopyFrom(ctx, "users", []string{"id", "name"},
		postgres.CopyFromSlice([][]any{{100, "barbara"}, {101, "ken"}}))
	if err != nil {
		return 0, err
	}
	err = pool.CopyTo(ctx, "COPY users TO STDOUT", func(row []byte) error {
		_, err := w.Write(row) // one line of text per row
		return err
	})
	// docs:end copy
	return n, err
}

// Server uses a pool from a handler.
func Server(s *celeris.Server, dsn string) (func() error, error) {
	// docs:start server
	var pool *postgres.Pool
	var err error
	s.GET("/users/:id", func(c *celeris.Context) error {
		id, badID := c.ParamInt("id")
		if badID != nil {
			return celeris.NewHTTPError(400, "id must be a number")
		}
		var name string
		err := pool.QueryRow(c.Context(), "SELECT name FROM users WHERE id = $1", id).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return celeris.NewHTTPError(404, "no such user")
		}
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]string{"name": name})
	}).UsesDriver() // waits for the database: keep it off the event loop

	// Open after the routes are registered.
	pool, err = postgres.Open(dsn, postgres.WithEngine(s))
	// docs:end server
	if err != nil {
		return nil, err
	}
	return pool.Close, nil
}
