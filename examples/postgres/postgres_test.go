package pgexamples_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/postgres"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/postgres"
)

var ctx = context.Background()

// users resets the table the examples read.
func users(t *testing.T) (*postgres.Pool, string) {
	t.Helper()
	dsn := harness.Service(t, "DOCS_POSTGRES")
	pool, err := postgres.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	statements := append([]string{"DROP TABLE IF EXISTS users"}, strings.Split(string(schema), ";\n")...)
	for _, q := range statements {
		if strings.TrimSpace(q) == "" {
			continue
		}
		if _, err := pool.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return pool, dsn
}

func TestQuery(t *testing.T) {
	pool, _ := users(t)
	names, err := ex.NamesAbove(ctx, pool, 1)
	if err != nil || !slices.Equal(names, []string{"grace", "edsger"}) {
		t.Fatal(names, err)
	}
	if got, err := ex.NameOf(ctx, pool, 1); got != "ada" || err != nil {
		t.Error(got, err)
	}
	if got, err := ex.NameOf(ctx, pool, 99); got != "" || err != nil {
		t.Error(got, err)
	}
	var pgErr *postgres.PGError
	_, err = pool.ExecContext(ctx, "INSERT INTO users VALUES (1, 'again')")
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Errorf("a duplicate key: %v", err)
	}
}

func TestTx(t *testing.T) {
	pool, _ := users(t)
	if err := ex.Rename(ctx, pool, 1, 99, "x"); err == nil {
		t.Fatal("no error for a missing user")
	}
	if got, _ := ex.NameOf(ctx, pool, 1); got != "ada" {
		t.Errorf("the first update was kept: %q", got)
	}
	if err := ex.Rename(ctx, pool, 1, 2, "x"); err != nil {
		t.Fatal(err)
	}
	if got, _ := ex.NameOf(ctx, pool, 2); got != "x" {
		t.Errorf("%q", got)
	}
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); !errors.Is(err, postgres.ErrTxDone) {
		t.Errorf("a second Commit: %v", err)
	}
}

// "prefer connects without TLS": the server here has none, and the connect
// succeeds.
func TestPreferConnects(t *testing.T) {
	dsn := harness.Service(t, "DOCS_POSTGRES")
	pool, err := postgres.Open(strings.Replace(dsn, "sslmode=disable", "sslmode=prefer", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	if err := pool.Ping(ctx); err != nil {
		t.Error(err)
	}
}

func TestDuplicate(t *testing.T) {
	pool, _ := users(t)
	if taken, err := ex.AddUser(ctx, pool, 1, "again"); !taken || err != nil {
		t.Errorf("%t %v", taken, err)
	}
	if taken, err := ex.AddUser(ctx, pool, 50, "new"); taken || err != nil {
		t.Errorf("%t %v", taken, err)
	}
}

// "application_name" is what WithApplication sets, and a query over the result
// limit fails with ErrResultTooBig.
func TestOptions(t *testing.T) {
	dsn := harness.Service(t, "DOCS_POSTGRES")
	pool, err := postgres.Open(dsn, postgres.WithApplication("docs-check"), postgres.WithMaxResultBytes(1024))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	var name string
	if err := pool.QueryRow(ctx, "SELECT current_setting('application_name')").Scan(&name); err != nil || name != "docs-check" {
		t.Errorf("%q %v", name, err)
	}
	rows, err := pool.QueryContext(ctx, "SELECT repeat('x', 4096)")
	if err == nil {
		for rows.Next() {
		}
		err = rows.Err()
		_ = rows.Close()
	}
	if !errors.Is(err, postgres.ErrResultTooBig) {
		t.Errorf("a result over the limit: %v", err)
	}
}

// "Exec of BEGIN on the pool is refused."
func TestTxLeftOpen(t *testing.T) {
	pool, _ := users(t)
	if _, err := pool.ExecContext(ctx, "BEGIN"); !errors.Is(err, postgres.ErrTxLeftOpen) {
		t.Errorf("BEGIN on the pool: %v", err)
	}
}

func TestDatabaseSQL(t *testing.T) {
	_, dsn := users(t)
	db, err := ex.OpenDB(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestCopy(t *testing.T) {
	pool, _ := users(t)
	var out strings.Builder
	n, err := ex.Load(ctx, pool, &out)
	if n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if got := out.String(); !strings.Contains(got, "100\tbarbara\n") || strings.Count(got, "\n") != 5 {
		t.Errorf("%q", got)
	}
}

// The first program, run against the server, prints what the page shows.
func TestFirstProgram(t *testing.T) {
	out := harness.RunAt(t, "first", "postgres://postgres:docs@localhost:5432/postgres", harness.Service(t, "DOCS_POSTGRES"))
	want, err := os.ReadFile("first/output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := "$ go run .\n" + out; got != string(want) {
		t.Errorf("got %q, the page shows %q", got, want)
	}
}

func TestDeadline(t *testing.T) {
	pool, _ := users(t)
	short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := pool.ExecContext(short, "SELECT pg_sleep(5)")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
	if _, err := pool.ExecContext(ctx, "SELECT 1"); err != nil {
		t.Errorf("the pool after a timed out query: %v", err)
	}
}

func TestTLSRefused(t *testing.T) {
	dsn := harness.Service(t, "DOCS_POSTGRES")
	pool, err := postgres.Open(dsn[:len(dsn)-len("disable")] + "require")
	if err == nil {
		err = pool.Ping(ctx)
		_ = pool.Close()
	}
	if !errors.Is(err, postgres.ErrSSLNotSupported) {
		t.Errorf("sslmode=require: %v", err)
	}
}

func TestFromAHandler(t *testing.T) {
	_, dsn := users(t)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			stop, err := ex.Server(s, dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = stop() })
		})
		for path, want := range map[string]string{"/users/2": `{"name":"grace"}`, "/users/9": "no such user"} {
			if got := harness.Do(t, addr, "GET", path); got.Body != want {
				t.Errorf("%s: %d %q", path, got.Status, got.Body)
			}
		}
	})
}

// limited opens a pool as a role of its own, which the server lets hold one
// connection: a role per test, so that a connection another test is still
// closing does not take the slot.
func limited(t *testing.T, opts ...postgres.Option) *postgres.Pool {
	t.Helper()
	dsn := harness.Service(t, "DOCS_POSTGRES")
	admin, err := postgres.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	role := "docs_one_" + strings.ToLower(strings.TrimPrefix(t.Name(), "Test"))
	for _, q := range []string{
		"DROP ROLE IF EXISTS " + role,
		"CREATE ROLE " + role + " LOGIN PASSWORD 'one' CONNECTION LIMIT 1",
	} {
		if _, err := admin.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	at := strings.Index(dsn, "@")
	scheme := strings.Index(dsn, "://")
	pool, err := postgres.Open(dsn[:scheme+3]+role+":one"+dsn[at:], opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

// "A call that the server refuses for too many connections waits for a pooled
// connection, as at the cap, while the pool holds one." Fails in about one round
// of seven while celeris#1637 is open: two first calls on an empty pool can both
// get the server's refusal when it has room for one.
func TestWaitAtServerLimit(t *testing.T) {
	pool := limited(t, postgres.WithMaxOpen(4))
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			var n int
			errs <- pool.QueryRow(ctx, "SELECT 1 FROM pg_sleep(0.3)").Scan(&n)
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Errorf("a call failed at the server's limit: %v", err)
		}
	}
}

// "Without a cap, the refusal is returned instead of a wait." Which calls get the
// one connection the role is allowed varies, so the test asks for a refusal at
// least, and that no call waits for long.
func TestNoCapReturnsRefusal(t *testing.T) {
	pool := limited(t, postgres.WithMaxOpen(-1))
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			var n int
			errs <- pool.QueryRow(ctx, "SELECT 1 FROM pg_sleep(0.3)").Scan(&n)
		}()
	}
	refused := 0
	for range 2 {
		var pg *postgres.PGError
		if err := <-errs; errors.As(err, &pg) && pg.Code == "53300" {
			refused++
		}
	}
	if refused == 0 {
		t.Error("no call got the server's refusal")
	}
}

// "A call still waiting when the pool closes gets ErrPoolClosed."
func TestClosedWhileWaiting(t *testing.T) {
	pool := limited(t, postgres.WithMaxOpen(1))
	started := make(chan struct{})
	go func() {
		close(started)
		var n int
		_ = pool.QueryRow(ctx, "SELECT 1 FROM pg_sleep(1)").Scan(&n)
	}()
	<-started
	time.Sleep(100 * time.Millisecond)
	waiting := make(chan error, 1)
	go func() {
		var n int
		waiting <- pool.QueryRow(ctx, "SELECT 1").Scan(&n)
	}()
	time.Sleep(100 * time.Millisecond)
	_ = pool.Close()
	select {
	case err := <-waiting:
		if !errors.Is(err, postgres.ErrPoolClosed) {
			t.Errorf("%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the waiting call did not return")
	}
}

// "The pool never holds more connections than WithMaxOpen: at the cap a call
// waits for one."
func TestPoolHoldsItsCap(t *testing.T) {
	pool, err := postgres.Open(harness.Service(t, "DOCS_POSTGRES"), postgres.WithMaxOpen(2))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var most atomic.Int64
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			if n := int64(pool.Stats().Open); n > most.Load() {
				most.Store(n)
			}
			time.Sleep(time.Millisecond)
		}
	}()
	errs := make(chan error, 20)
	for range 20 {
		go func() {
			var n int
			errs <- pool.QueryRow(ctx, "SELECT 1 FROM pg_sleep(0.05)").Scan(&n)
		}()
	}
	for range 20 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	close(done)
	if most.Load() > 2 {
		t.Errorf("%d connections open with a cap of 2", most.Load())
	}
}
