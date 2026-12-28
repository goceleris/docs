package pgexamples_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris/driver/postgres"
	"github.com/goceleris/docs/examples/harness"
)

// The tests of this file are probes: each asserts one behaviour a page of the
// documentation states and logs what it saw ("PROBE <tag> key=value ...") so
// that a wrong assumption shows what really happens. They share the server with
// the other tests of the package, so each uses an application_name of its own
// where it counts connections, and creates only temporary tables.

// bhDSN is the Postgres DSN with extra parameters ("k=v") appended in the form
// the DSN has (URL or key=value).
func bhDSN(t *testing.T, params ...string) string {
	t.Helper()
	dsn := harness.Service(t, "DOCS_POSTGRES")
	for _, p := range params {
		switch {
		case strings.HasPrefix(dsn, "postgres://"), strings.HasPrefix(dsn, "postgresql://"):
			sep := "?"
			if strings.Contains(dsn, "?") {
				sep = "&"
			}
			dsn += sep + p
		default:
			dsn += " " + p
		}
	}
	return dsn
}

// bhApp is a application_name no other test uses.
func bhApp(tag string) string {
	return fmt.Sprintf("bh-%s-%d", tag, time.Now().UnixNano())
}

func bhOpen(t *testing.T, dsn string, opts ...postgres.Option) *postgres.Pool {
	t.Helper()
	pool, err := postgres.Open(dsn, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

// bhMonitor is a second pool, with an application_name of its own, that counts
// the connections of the others.
func bhMonitor(t *testing.T) *postgres.Pool {
	t.Helper()
	return bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("monitor")), postgres.WithMaxOpen(2))
}

// bhConns is the number of server connections whose application_name is app.
func bhConns(t *testing.T, mon *postgres.Pool, app string) int {
	t.Helper()
	var n int
	err := mon.QueryRow(ctx,
		"SELECT count(*) FROM pg_stat_activity WHERE application_name = $1 AND backend_type = 'client backend'",
		app).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// bhString runs a query and scans its one value into a string.
func bhString(pool *postgres.Pool, query string, args ...any) (string, error) {
	var s string
	err := pool.QueryRow(ctx, query, args...).Scan(&s)
	return s, err
}

// bhDrain runs a query through QueryContext and reads it to the end: the number
// of rows and the first error of the call, the iteration or the Close.
func bhDrain(pool *postgres.Pool, query string, args ...any) (int, error) {
	rows, err := pool.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n := 0
	for rows.Next() {
		n++
	}
	err = rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// "NOTIFY works on a Pool, LISTEN does not."
func TestNotifyWorksListenDoesNot(t *testing.T) {
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("notify")))
	if _, err := pool.ExecContext(ctx, "NOTIFY chan, 'x'"); err != nil {
		t.Errorf("NOTIFY: %v", err)
	}
	if _, err := pool.ExecContext(ctx, "SELECT pg_notify('chan','x')"); err != nil {
		t.Errorf("Exec of pg_notify: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM (SELECT pg_notify('chan','x')) s").Scan(&n); err != nil {
		t.Errorf("QueryRow of pg_notify: %v", err)
	}
	_, listenErr := pool.ExecContext(ctx, "LISTEN chan")
	_, unlistenErr := pool.ExecContext(ctx, "UNLISTEN chan")
	listenRows, queryErr := pool.QueryContext(ctx, "LISTEN chan")
	if listenRows != nil {
		_ = listenRows.Close()
	}
	t.Logf("PROBE listen exec_err=%q is_direct_mode_unsupported=%t", fmt.Sprint(listenErr), errors.Is(listenErr, postgres.ErrDirectModeUnsupported))
	t.Logf("PROBE unlisten exec_err=%q is_direct_mode_unsupported=%t", fmt.Sprint(unlistenErr), errors.Is(unlistenErr, postgres.ErrDirectModeUnsupported))
	t.Logf("PROBE listen_query err=%q is_direct_mode_unsupported=%t", fmt.Sprint(queryErr), errors.Is(queryErr, postgres.ErrDirectModeUnsupported))
	if !errors.Is(listenErr, postgres.ErrDirectModeUnsupported) {
		t.Errorf("LISTEN on a Pool: %v", listenErr)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Errorf("the pool after a refused LISTEN: %v", err)
	}

	db, err := sql.Open(postgres.DriverName, bhDSN(t, "application_name="+bhApp("notify-sql")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, sqlListen := db.ExecContext(ctx, "LISTEN chan")
	_, sqlNotify := db.ExecContext(ctx, "NOTIFY chan, 'x'")
	t.Logf("PROBE listen_database_sql listen_err=%q is_direct_mode_unsupported=%t notify_err=%v",
		fmt.Sprint(sqlListen), errors.Is(sqlListen, postgres.ErrDirectModeUnsupported), sqlNotify)
}

// "MaxIdleTime needs a longer health check" (celeris#1458, open: the health
// ping refreshes the last-use time of a connection, so a check shorter than
// MaxIdleTime keeps every idle connection open).
func TestMaxIdleTimeNeedsALongerHealthCheck(t *testing.T) {
	mon := bhMonitor(t)

	// busy makes two connections busy at once, then releases them.
	busy := func(t *testing.T, pool *postgres.Pool) {
		t.Helper()
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := pool.ExecContext(ctx, "SELECT pg_sleep(0.7)"); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
	}

	t.Run("health check shorter than MaxIdleTime", func(t *testing.T) {
		app := bhApp("idle-short")
		pool := bhOpen(t, bhDSN(t), postgres.WithApplication(app), postgres.WithMaxIdleTime(2*time.Second), postgres.WithHealthCheck(500*time.Millisecond))
		busy(t, pool)
		start := time.Now()
		t.Logf("PROBE idle_short at=0s server_conns=%d stats_open=%d", bhConns(t, mon, app), pool.Stats().Open)
		var last int
		for sec := 1; sec <= 7; sec++ {
			time.Sleep(time.Until(start.Add(time.Duration(sec) * time.Second)))
			last = bhConns(t, mon, app)
			t.Logf("PROBE idle_short at=%ds server_conns=%d stats_open=%d", sec, last, pool.Stats().Open)
		}
		if last != 2 {
			t.Errorf("after 7 s idle with MaxIdleTime 2s and HealthCheck 500ms: %d connections open, want 2 (the health ping refreshes the idle time)", last)
		}
	})

	t.Run("health check longer than MaxIdleTime", func(t *testing.T) {
		app := bhApp("idle-long")
		pool := bhOpen(t, bhDSN(t), postgres.WithApplication(app), postgres.WithMaxIdleTime(time.Second), postgres.WithHealthCheck(3*time.Second))
		busy(t, pool)
		start := time.Now()
		t.Logf("PROBE idle_long at=0s server_conns=%d stats_open=%d", bhConns(t, mon, app), pool.Stats().Open)
		var last int
		for sec := 1; sec <= 6; sec++ {
			time.Sleep(time.Until(start.Add(time.Duration(sec) * time.Second)))
			last = bhConns(t, mon, app)
			t.Logf("PROBE idle_long at=%ds server_conns=%d stats_open=%d", sec, last, pool.Stats().Open)
		}
		if last != 0 {
			t.Errorf("after 6 s idle with MaxIdleTime 1s and HealthCheck 3s: %d connections open, want 0", last)
		}
		time.Sleep(time.Second)
		t.Logf("PROBE idle_long at=7s server_conns=%d stats_open=%d", bhConns(t, mon, app), pool.Stats().Open)
	})
}

// "A Pool opened without an engine holds at most 4 connections per event-loop
// worker." The standalone loop has runtime.NumCPU() workers (not GOMAXPROCS), and
// the cap is workers*4: the test asserts that, and logs both counts.
func TestMaxOpenDefault(t *testing.T) {
	cpus, procs := runtime.NumCPU(), runtime.GOMAXPROCS(0)
	want := 4 * cpus
	t.Logf("PROBE maxopen NumCPU=%d GOMAXPROCS=%d want_numcpu=%d want_gomaxprocs=%d", cpus, procs, want, 4*procs)
	if want > 60 {
		t.Skipf("a cap of %d connections is too many for the server's max_connections", want)
	}
	mon := bhMonitor(t)
	app := bhApp("maxopen")
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(app))

	var peak, statsPeak atomic.Int64
	stop := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		for {
			select {
			case <-stop:
				return
			default:
			}
			var n int
			err := mon.QueryRow(ctx,
				"SELECT count(*) FROM pg_stat_activity WHERE application_name = $1 AND backend_type = 'client backend'",
				app).Scan(&n)
			if err == nil && int64(n) > peak.Load() {
				peak.Store(int64(n))
			}
			if o := int64(pool.Stats().Open); o > statsPeak.Load() {
				statsPeak.Store(o)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()

	calls := want + 8
	var wg sync.WaitGroup
	for range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := pool.ExecContext(ctx, "SELECT pg_sleep(1.5)"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(stop)
	<-sampled
	t.Logf("PROBE maxopen calls=%d server_peak=%d stats_peak=%d want=%d", calls, peak.Load(), statsPeak.Load(), want)
	if int(peak.Load()) != want {
		t.Errorf("peak of %d server connections, want 4*NumCPU = %d (4*GOMAXPROCS = %d)", peak.Load(), want, 4*procs)
	}
}

// "Session state stays on a pooled connection" (celeris#1409, open): SET on a
// Pool or a *sql.DB is seen by the next call on the same connection, SET LOCAL
// ends with the transaction.
func TestSessionStateStaysOnAPooledConnection(t *testing.T) {
	t.Run("Pool", func(t *testing.T) {
		pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("session")), postgres.WithMaxOpen(1))
		initial, err := bhString(pool, "SHOW TimeZone")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.ExecContext(ctx, "SET TIME ZONE 'Asia/Tokyo'"); err != nil {
			t.Fatal(err)
		}
		later, err := bhString(pool, "SHOW TimeZone")
		t.Logf("PROBE session_pool initial=%q after_set=%q err=%v", initial, later, err)
		if later != "Asia/Tokyo" {
			t.Errorf("SHOW TimeZone in a later call: %q (%v), want Asia/Tokyo", later, err)
		}

		tx, err := pool.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "SET LOCAL TIME ZONE 'Europe/Paris'"); err != nil {
			t.Fatal(err)
		}
		var inTx string
		if err := tx.QueryRow(ctx, "SHOW TimeZone").Scan(&inTx); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		after, err := bhString(pool, "SHOW TimeZone")
		t.Logf("PROBE session_pool_local in_tx=%q after_commit=%q err=%v", inTx, after, err)
		if inTx != "Europe/Paris" {
			t.Errorf("SHOW TimeZone inside the transaction: %q", inTx)
		}
		if after != "Asia/Tokyo" {
			t.Errorf("SHOW TimeZone after Commit: %q (%v), want Asia/Tokyo", after, err)
		}

		// set_config with is_local false is session state too; with true it ends with the transaction.
		if _, err := bhString(pool, "SELECT set_config('bh.probe', 'kept', false)"); err != nil {
			t.Fatal(err)
		}
		kept, err := bhString(pool, "SELECT current_setting('bh.probe')")
		t.Logf("PROBE session_pool_set_config value=%q err=%v", kept, err)
		if kept != "kept" {
			t.Errorf("set_config(.., false) in a later call: %q (%v)", kept, err)
		}
	})

	t.Run("database/sql", func(t *testing.T) {
		db, err := sql.Open(postgres.DriverName, bhDSN(t, "application_name="+bhApp("session-sql")))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		db.SetMaxOpenConns(1)
		// show returns the time zone; the pid of the backend that answered goes to the log, so
		// that a reset by DISCARD ALL (same pid) is told from a new connection (another pid).
		show := func() string {
			var s, pid string
			if err := db.QueryRowContext(ctx, "SELECT current_setting('TimeZone'), pg_backend_pid()::text").Scan(&s, &pid); err != nil {
				t.Fatal(err)
			}
			t.Logf("PROBE session_sql_show timezone=%q pid=%s open_conns=%d", s, pid, db.Stats().OpenConnections)
			return s
		}
		initial := show()
		if _, err := db.ExecContext(ctx, "SET TIME ZONE 'Asia/Tokyo'"); err != nil {
			t.Fatal(err)
		}
		later := show()
		t.Logf("PROBE session_sql initial=%q after_set=%q", initial, later)
		if later != "Asia/Tokyo" {
			t.Errorf("SHOW TimeZone in a later call: %q, want Asia/Tokyo", later)
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "SET LOCAL TIME ZONE 'Europe/Paris'"); err != nil {
			t.Fatal(err)
		}
		var inTx string
		if err := tx.QueryRowContext(ctx, "SHOW TimeZone").Scan(&inTx); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		after := show()
		t.Logf("PROBE session_sql_local in_tx=%q after_commit=%q", inTx, after)
		if inTx != "Europe/Paris" || after != "Asia/Tokyo" {
			t.Errorf("SET LOCAL: in the transaction %q, after Commit %q", inTx, after)
		}

		// BeginTx marks the session dirty and the driver's Commit clears the mark, so
		// the next reuse sends no DISCARD ALL: a SET made before the transaction stays.
		if _, err := db.ExecContext(ctx, "SET TIME ZONE 'Asia/Tokyo'"); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		afterCommit := show()
		t.Logf("PROBE session_sql_begin_commit set_before=%q after_BeginTx_Commit=%q reset_by_discard_all=%t", "Asia/Tokyo", afterCommit, afterCommit != "Asia/Tokyo")
		if afterCommit != "Asia/Tokyo" {
			t.Errorf("after BeginTx and Commit the setting is %q, want it kept", afterCommit)
		}

		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		afterRollback := show()
		t.Logf("PROBE session_sql_begin_rollback after_BeginTx_Rollback=%q reset_by_discard_all=%t", afterRollback, afterRollback != "Asia/Tokyo")
		if afterRollback != "Asia/Tokyo" {
			t.Errorf("after BeginTx and Rollback the setting is %q, want it kept", afterRollback)
		}

		// A Commit the server answers with ROLLBACK (the transaction had failed) leaves the
		// mark set, so the next reuse is expected to send DISCARD ALL.
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, failErr := tx.ExecContext(ctx, "SELECT 1/0")
		commitErr := tx.Commit()
		afterFailed := show()
		t.Logf("PROBE session_sql_failed_tx statement_err=%q commit_err=%q is_tx_commit_rollback=%t after=%q reset_by_discard_all=%t",
			fmt.Sprint(failErr), fmt.Sprint(commitErr), errors.Is(commitErr, postgres.ErrTxCommitRollback), afterFailed, afterFailed != "Asia/Tokyo")
	})
}

// "A date or timestamp read as text under a DateStyle other than ISO is an error
// that names DateStyle; extra_float_digits=0 shortens a float8 on the simple
// protocol, and an argument makes the statement exact."
func TestDateStyleAndExtraFloatDigits(t *testing.T) {
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("datestyle")), postgres.WithMaxOpen(1))
	exec := func(q string) {
		t.Helper()
		if _, err := pool.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	t.Cleanup(func() { _, _ = pool.ExecContext(ctx, "RESET ALL") })

	exec("SET DateStyle = 'SQL, DMY'")
	shown, _ := bhString(pool, "SHOW DateStyle")
	t.Logf("PROBE datestyle show=%q", shown)

	var d time.Time
	errTime := pool.QueryRow(ctx, "SELECT current_date").Scan(&d)
	_, errString := bhString(pool, "SELECT current_date")
	_, errTimestamp := bhString(pool, "SELECT now()::timestamp")
	_, errTimestamptz := bhString(pool, "SELECT now()::timestamptz")
	t.Logf("PROBE datestyle_noargs date_to_time_err=%q date_to_string_err=%q timestamp_to_string_err=%q timestamptz_to_string_err=%q",
		fmt.Sprint(errTime), fmt.Sprint(errString), fmt.Sprint(errTimestamp), fmt.Sprint(errTimestamptz))
	if errTime == nil || !strings.Contains(errTime.Error(), "DateStyle") {
		t.Errorf("SELECT current_date under DateStyle 'SQL, DMY' into a time.Time: %v, want an error that names DateStyle", errTime)
	}

	day := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	var got time.Time
	if err := pool.QueryRow(ctx, "SELECT $1::date", day).Scan(&got); err != nil {
		t.Errorf("SELECT $1::date with an argument under DateStyle 'SQL, DMY': %v", err)
	}
	t.Logf("PROBE datestyle_args value=%s", got.Format(time.RFC3339))
	if got.Year() != 2026 || got.Month() != 12 || got.Day() != 26 {
		t.Errorf("SELECT $1::date with %v: %v", day, got)
	}
	var ts time.Time
	errTS := pool.QueryRow(ctx, "SELECT $1::timestamptz", day.Add(10*time.Hour)).Scan(&ts)
	t.Logf("PROBE datestyle_args_timestamptz value=%s err=%v", ts.Format(time.RFC3339), errTS)

	exec("SET DateStyle = 'ISO, MDY'")
	var back time.Time
	if err := pool.QueryRow(ctx, "SELECT current_date").Scan(&back); err != nil {
		t.Errorf("SELECT current_date after SET DateStyle = 'ISO, MDY': %v", err)
	}
	t.Logf("PROBE datestyle_back value=%s", back.Format(time.RFC3339))

	exact := 0.30000000000000004
	exec("SET extra_float_digits = 0")
	var noArgs, withArg float64
	errNoArgs := pool.QueryRow(ctx, "SELECT 0.30000000000000004::float8").Scan(&noArgs)
	errWithArg := pool.QueryRow(ctx, "SELECT $1::float8", exact).Scan(&withArg)
	text, _ := bhString(pool, "SELECT 0.30000000000000004::float8::text")
	t.Logf("PROBE extra_float_digits_0 no_args=%v (%s) err=%v text=%q with_arg=%v (%s) err=%v",
		noArgs, fmt.Sprintf("%b", math.Float64bits(noArgs)), errNoArgs, text, withArg, fmt.Sprintf("%b", math.Float64bits(withArg)), errWithArg)
	if errNoArgs != nil || noArgs != 0.3 {
		t.Errorf("0.30000000000000004::float8 without arguments under extra_float_digits=0: %v (%v), want 0.3", noArgs, errNoArgs)
	}
	if errWithArg != nil || withArg != exact {
		t.Errorf("$1::float8 with 0.30000000000000004: %v (%v), want it exactly", withArg, errWithArg)
	}

	exec("RESET extra_float_digits")
	exec("RESET DateStyle")
	var again float64
	errAgain := pool.QueryRow(ctx, "SELECT 0.30000000000000004::float8").Scan(&again)
	t.Logf("PROBE extra_float_digits_reset no_args=%v err=%v", again, errAgain)
	if errAgain != nil || again != exact {
		t.Errorf("after RESET extra_float_digits: %v (%v)", again, errAgain)
	}
}

// "statement_cache_size=0 does not turn the cache off (0 is the default, 256);
// auto_cache_statements=false does."
func TestStatementCacheSizeZeroDoesNotDisableTheCache(t *testing.T) {
	// prepared opens a pool with the DSN parameters, runs the statement with an
	// argument three times through "via", and counts the named prepared
	// statements of the connection.
	prepared := func(t *testing.T, via string, params ...string) int {
		t.Helper()
		pool := bhOpen(t, bhDSN(t, params...), postgres.WithApplication(bhApp("cache")), postgres.WithMaxOpen(1))
		for i := range 3 {
			switch via {
			case "query":
				var n int
				if err := pool.QueryRow(ctx, "SELECT $1::int", i).Scan(&n); err != nil {
					t.Fatal(err)
				}
			case "exec":
				if _, err := pool.ExecContext(ctx, "SELECT $1::int", i); err != nil {
					t.Fatal(err)
				}
			}
		}
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_prepared_statements").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	size0 := prepared(t, "query", "statement_cache_size=0")
	off := prepared(t, "query", "auto_cache_statements=false")
	def := prepared(t, "query")
	both := prepared(t, "query", "statement_cache_size=0", "auto_cache_statements=false")
	size0Exec := prepared(t, "exec", "statement_cache_size=0")
	offExec := prepared(t, "exec", "auto_cache_statements=false")
	defExec := prepared(t, "exec")
	t.Logf("PROBE cache query: statement_cache_size=0 -> %d; auto_cache_statements=false -> %d; default -> %d; both -> %d", size0, off, def, both)
	t.Logf("PROBE cache exec: statement_cache_size=0 -> %d; auto_cache_statements=false -> %d; default -> %d", size0Exec, offExec, defExec)

	if size0 <= 0 {
		t.Errorf("with statement_cache_size=0 the connection holds %d prepared statements, want more than 0", size0)
	}
	if off != 0 {
		t.Errorf("with auto_cache_statements=false the connection holds %d prepared statements, want 0", off)
	}

	// The option and the DSN parameter are the same setting.
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("cache-opt")), postgres.WithMaxOpen(1), postgres.WithStatementCacheSize(0))
	for i := range 3 {
		var n int
		if err := pool.QueryRow(ctx, "SELECT $1::int", i).Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	var viaOption int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_prepared_statements").Scan(&viaOption); err != nil {
		t.Fatal(err)
	}
	t.Logf("PROBE cache option WithStatementCacheSize(0) -> %d", viaOption)
}

// "A statement that was cached and is then deallocated on the server (DEALLOCATE
// ALL) keeps failing with 26000 on QueryContext" (celeris#1454, open); an
// ExecContext with arguments prepares it again.
func TestCachedQueryAfterDeallocateAll(t *testing.T) {
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("dealloc")), postgres.WithMaxOpen(1))
	const q = "SELECT $1::int"
	for i := 1; i <= 2; i++ {
		n, err := bhDrain(pool, q, i)
		t.Logf("PROBE dealloc before call=%d rows=%d err=%v", i, n, err)
		if err != nil {
			t.Fatal(err)
		}
	}
	pid := func() string {
		s, err := bhString(pool, "SELECT pg_backend_pid()::text")
		if err != nil {
			return "error: " + err.Error()
		}
		return s
	}
	t.Logf("PROBE dealloc pid_before=%s", pid())
	var before int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_prepared_statements").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(ctx, "DEALLOCATE ALL"); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_prepared_statements").Scan(&after); err != nil {
		t.Fatal(err)
	}
	t.Logf("PROBE dealloc prepared_before=%d prepared_after=%d stats_open=%d", before, after, pool.Stats().Open)

	for attempt := 1; attempt <= 3; attempt++ {
		n, err := bhDrain(pool, q, attempt)
		var pg *postgres.PGError
		isPG := errors.As(err, &pg)
		code, msg := "", ""
		if isPG {
			code, msg = pg.Code, pg.Message
		}
		t.Logf("PROBE dealloc query_after attempt=%d rows=%d err=%q pgerror=%t code=%q message=%q stats_open=%d pid_after=%s", attempt, n, fmt.Sprint(err), isPG, code, msg, pool.Stats().Open, pid())
		if attempt <= 2 && (!isPG || code != "26000") {
			t.Errorf("QueryContext after DEALLOCATE ALL, attempt %d: %v, want a *PGError with code 26000", attempt, err)
		}
	}

	table := fmt.Sprintf("bh_dealloc_%d", time.Now().UnixNano())
	if _, err := pool.ExecContext(ctx, "CREATE TEMP TABLE IF NOT EXISTS "+table+" (v int)"); err != nil {
		t.Fatal(err)
	}
	_, errInsert := pool.ExecContext(ctx, "INSERT INTO "+table+" VALUES ($1)", 7)
	_, errExec := pool.ExecContext(ctx, q, 8)
	t.Logf("PROBE dealloc exec_after insert_err=%v select_exec_err=%v pid=%s", errInsert, errExec, pid())
	if errInsert != nil {
		t.Errorf("ExecContext with an argument after DEALLOCATE ALL: %v", errInsert)
	}
	n, err := bhDrain(pool, q, 9)
	t.Logf("PROBE dealloc query_after_exec rows=%d err=%v", n, err)
}

type bhMyInt int

// "A Pool accepts bool, int, int32, int64, float32, float64, string, []byte,
// time.Time and nil as arguments; every other kind is an error (the other kinds
// of the table are database/sql only)."
func TestArgumentKindsOnPool(t *testing.T) {
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("args")))

	accepted := []struct {
		name, cast string
		value      any
	}{
		{"bool", "bool", true},
		{"int", "int4", int(42)},
		{"int as int8", "int8", int(42)},
		{"int32", "int4", int32(42)},
		{"int64", "int8", int64(math.MaxInt64)},
		{"float32", "float4", float32(1.5)},
		{"float64", "float8", 1.5},
		{"float64 as numeric", "numeric", 1.5},
		{"string", "text", "x"},
		{"[]byte", "bytea", []byte{1, 2, 3}},
		{"[]byte as text", "text", []byte("abc")},
		{"time.Time as timestamptz", "timestamptz", time.Date(2026, 12, 26, 10, 11, 12, 0, time.UTC)},
		{"time.Time as date", "date", time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)},
		{"nil", "int4", nil},
	}
	for _, c := range accepted {
		query := "SELECT $1::" + c.cast
		var got any
		errQuery := pool.QueryRow(ctx, query, c.value).Scan(&got)
		_, errExec := pool.ExecContext(ctx, query, c.value)
		t.Logf("PROBE args accepted kind=%q cast=%s query_err=%v exec_err=%v got=%T(%v)", c.name, c.cast, errQuery, errExec, got, got)
		if errQuery != nil || errExec != nil {
			t.Errorf("%s as %s: QueryRow %v, ExecContext %v", c.name, c.cast, errQuery, errExec)
		}
	}

	str := "x"
	rejected := []struct {
		name  string
		value any
	}{
		{"int8", int8(1)},
		{"int16", int16(1)},
		{"uint", uint(1)},
		{"uint8", uint8(1)},
		{"uint16", uint16(1)},
		{"uint32", uint32(1)},
		{"uint64 small", uint64(1)},
		{"uint64 above MaxInt64", uint64(math.MaxInt64) + 1},
		{"own integer type", bhMyInt(1)},
		{"sql.NullInt64", sql.NullInt64{Int64: 1, Valid: true}},
		{"sql.NullString", sql.NullString{String: "x", Valid: true}},
		{"*string", &str},
		{"json.RawMessage", json.RawMessage(`{}`)},
		{"[]int", []int{1}},
	}
	for _, c := range rejected {
		errQuery := pool.QueryRow(ctx, "SELECT $1::int8", c.value).Scan(new(any))
		_, errExec := pool.ExecContext(ctx, "SELECT $1::int8", c.value)
		t.Logf("PROBE args rejected kind=%q query_err=%q exec_err=%q", c.name, fmt.Sprint(errQuery), fmt.Sprint(errExec))
		if errQuery == nil || errExec == nil {
			t.Errorf("%s: QueryRow returned %v, ExecContext returned %v, want an error from both", c.name, errQuery, errExec)
		}
	}
	if err := pool.Ping(ctx); err != nil {
		t.Errorf("the pool after the rejected arguments: %v", err)
	}

	// The same kinds through database/sql, for the comparison with the table: logged only.
	db, err := sql.Open(postgres.DriverName, bhDSN(t, "application_name="+bhApp("args-sql")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, c := range rejected {
		var s sql.NullString
		err := db.QueryRowContext(ctx, "SELECT $1::text", c.value).Scan(&s)
		t.Logf("PROBE args database_sql kind=%q err=%q value=%q", c.name, fmt.Sprint(err), s.String)
	}
}

// "What a *string receives: the text of the value, with and without arguments."
// A probe: it logs the string of each type on both paths, to learn where the two
// differ.
func TestTextOfStringDestinations(t *testing.T) {
	pool := bhOpen(t, bhDSN(t), postgres.WithApplication(bhApp("text")))
	tz, _ := bhString(pool, "SHOW TimeZone")
	t.Logf("PROBE text session TimeZone=%q", tz)

	ts := time.Date(2026, 12, 26, 10, 11, 12, 0, time.UTC)
	cases := []struct {
		typ     string
		literal string
		goValue any
		text    string
		// What a *string holds without arguments (the server's text) and with them.
		wantNoArgs, wantArgs string
	}{
		{"bool", "true", true, "true", "t", "true"},
		{"int4", "42", int32(42), "42", "42", "42"},
		{"float8", "1.5", 1.5, "1.5", "1.5", "1.5"},
		{"numeric", "1.50", 1.5, "1.50", "1.50", "1.5"},
		{"date", "2026-12-26", ts, "2026-12-26", "2026-12-26", "2026-12-26T00:00:00Z"},
		{"timestamp", "2026-12-26 10:11:12", ts, "2026-12-26 10:11:12", "2026-12-26 10:11:12", "2026-12-26T10:11:12Z"},
		{"timestamptz", "2026-12-26 10:11:12+00", ts, "2026-12-26 10:11:12+00", "2026-12-26 10:11:12+00", "2026-12-26T10:11:12Z"},
	}
	for _, c := range cases {
		noArgs, errNoArgs := bhString(pool, fmt.Sprintf("SELECT '%s'::%s", c.literal, c.typ))
		if errNoArgs != nil {
			t.Errorf("%s without arguments: %v", c.typ, errNoArgs)
		}
		query := "SELECT $1::" + c.typ
		viaGo, errGo := bhString(pool, query, c.goValue)
		viaText, errText := bhString(pool, query, c.text)
		t.Logf("PROBE text type=%s no_args=%q (err=%v) arg_go=%q (%T, err=%v) arg_text=%q (err=%v) same_as_no_args_go=%t same_as_no_args_text=%t",
			c.typ, noArgs, errNoArgs, viaGo, c.goValue, errGo, viaText, errText, viaGo == noArgs && errGo == nil, viaText == noArgs && errText == nil)
		if noArgs != c.wantNoArgs {
			t.Errorf("%s without arguments: %q, want %q", c.typ, noArgs, c.wantNoArgs)
		}
		if viaGo != c.wantArgs || errGo != nil {
			t.Errorf("%s with an argument: %q (%v), want %q", c.typ, viaGo, errGo, c.wantArgs)
		}
	}
}
