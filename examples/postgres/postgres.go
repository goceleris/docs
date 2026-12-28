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

// docs:start query

// namesAbove returns the names of the users with an id above the given one.
func namesAbove(
	ctx context.Context, pool *postgres.Pool, id int,
) ([]string, error) {
	rows, err := pool.QueryContext(ctx,
		"SELECT name FROM users WHERE id > $1 ORDER BY id", id)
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
	return names, rows.Err() // an error can end the loop early
}

// docs:end query

// docs:start row

// nameOf returns "" when there is no such user.
func nameOf(ctx context.Context, pool *postgres.Pool, id int) (string, error) {
	var name string
	row := pool.QueryRow(ctx, "SELECT name FROM users WHERE id = $1", id)
	err := row.Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// docs:end row

// docs:start unique

// addUser reports whether the id was already taken.
func addUser(
	ctx context.Context, pool *postgres.Pool, id int, name string,
) (bool, error) {
	const insert = "INSERT INTO users VALUES ($1, $2)"
	_, err := pool.ExecContext(ctx, insert, id, name)
	var pgErr *postgres.PGError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return true, nil
	}
	return false, err
}

// docs:end unique

// docs:start tx

// rename gives two users a new name, or neither of them.
func rename(
	ctx context.Context, pool *postgres.Pool, a, b int, name string,
) error {
	tx, err := pool.BeginTx(ctx, nil) // nil: the default isolation level
	if err != nil {
		return err
	}
	defer tx.Rollback() // after a Commit it changes nothing

	const update = "UPDATE users SET name = $1 WHERE id = $2"
	for _, id := range []int{a, b} {
		res, err := tx.ExecContext(ctx, update, name, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("no such user") // the Rollback undoes both
		}
	}
	return tx.Commit()
}

// docs:end tx

// docs:start sql

// openDB returns a *sql.DB for code that asks for one.
func openDB(dsn string) (*sql.DB, error) {
	// Importing the package registers postgres.DriverName.
	return sql.Open(postgres.DriverName, dsn)
}

// docs:end sql

// docs:start copy

// load adds two users with COPY and writes the whole table to w.
func load(
	ctx context.Context, pool *postgres.Pool, w io.Writer,
) (int64, error) {
	n, err := pool.CopyFrom(ctx, "users", []string{"id", "name"},
		postgres.CopyFromSlice([][]any{{100, "barbara"}, {101, "ken"}}))
	if err != nil {
		return 0, err
	}
	err = pool.CopyTo(ctx, "COPY users TO STDOUT", func(row []byte) error {
		_, err := w.Write(row) // one line of text for each row
		return err
	})
	return n, err
}

// docs:end copy

// The functions above, for the tests.
var (
	NamesAbove = namesAbove
	NameOf     = nameOf
	Rename     = rename
	AddUser    = addUser
	OpenDB     = openDB
	Load       = load
)

// docs:start server

func register(s *celeris.Server, dsn string) (*postgres.Pool, error) {
	var pool *postgres.Pool
	s.GET("/users/:id", func(c *celeris.Context) error {
		id, parseErr := c.ParamInt("id")
		if parseErr != nil {
			return celeris.NewHTTPError(400, "id must be a number")
		}
		name, err := nameOf(c.Context(), pool, id)
		if err != nil {
			return err
		}
		if name == "" {
			return celeris.NewHTTPError(404, "no such user")
		}
		return c.JSON(200, map[string]string{"name": name})
	}).UsesDriver() // a query waits: keep it off the event loop

	// Open the pool after registering the routes.
	pool, err := postgres.Open(dsn, postgres.WithEngine(s))
	if err != nil {
		return nil, err
	}
	return pool, nil
}

// docs:end server

// Server is register, for the tests.
func Server(s *celeris.Server, dsn string) (func() error, error) {
	pool, err := register(s, dsn)
	if err != nil {
		return nil, err
	}
	return pool.Close, nil
}
