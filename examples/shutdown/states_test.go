package shutdown_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// These probes show what a client connection gets when Shutdown begins, for
// each state the connection is in and for each engine. The claims are the
// per-state list in the godoc of Server.Shutdown ("What a connection gets
// depends on what it has sent when Shutdown begins"). Every subtest logs one
// line, PROBE state=... engine=... client=... shutdown_returned_after=...ms,
// and asserts what the godoc says about its state and engine. The margins are
// wide: a loaded container is slower than the numbers the godoc quotes.

const stateCtx = 3 * time.Second // the context every probe gives Shutdown

// stateServer is a server a probe shuts down itself.
type stateServer struct {
	s    *celeris.Server
	addr string
}

// startState starts a server of engine e with a ShutdownTimeout of 3 s and the
// default ReadHeaderTimeout (10 s, set here so that the probe says it).
// tune may change the configuration; register adds the routes.
func startState(t *testing.T, e celeris.EngineType, tune func(*celeris.Config), register func(*celeris.Server)) *stateServer {
	t.Helper()
	cfg := celeris.Config{Engine: e, ShutdownTimeout: stateCtx, ReadHeaderTimeout: 10 * time.Second}
	if tune != nil {
		tune(&cfg)
	}
	var s *celeris.Server
	addr := harness.Start(t, cfg, func(x *celeris.Server) {
		s = x
		x.GET("/fast", func(c *celeris.Context) error { return c.String(200, "ok") })
		if register != nil {
			register(x)
		}
	})
	return &stateServer{s: s, addr: addr}
}

// shutdownRun is a Shutdown call under way.
type shutdownRun struct {
	done  chan struct{}
	err   error
	after time.Duration // from the call to its return
	at    time.Time     // when it returned
}

// shutdown begins Shutdown with a context of 3 s and returns at once.
func (p *stateServer) shutdown() *shutdownRun {
	r := &shutdownRun{done: make(chan struct{})}
	begun := time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), stateCtx)
		defer cancel()
		r.err = p.s.Shutdown(ctx)
		r.at = time.Now()
		r.after = r.at.Sub(begun)
		close(r.done)
	}()
	return r
}

// pending reports whether Shutdown has not returned yet.
func (r *shutdownRun) pending() bool {
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

// wait blocks until Shutdown has returned. It always does, by the context.
func (r *shutdownRun) wait(t *testing.T) {
	t.Helper()
	select {
	case <-r.done:
	case <-time.After(15 * time.Second):
		t.Fatal("Shutdown did not return")
	}
}

// probe logs the line the documentation table is built from.
func probe(t *testing.T, state string, e celeris.EngineType, client string, r *shutdownRun) {
	t.Helper()
	t.Logf("PROBE state=%s engine=%s client=%s shutdown_returned_after=%d", state, e, client, r.after.Milliseconds())
}

func dialState(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// keepAlive dials and sends one request that is answered, and keeps the
// connection open.
func keepAlive(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn := dialState(t, addr)
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, "GET /fast HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || string(body) != "ok" || res.Close {
		t.Fatalf("the first request: %d %q, close=%v", res.StatusCode, body, res.Close)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn
}

// outcome names how a read ended: EOF, reset, still open (the deadline passed
// with the connection open), or the error itself.
func outcome(err error) string {
	switch {
	case errors.Is(err, io.EOF):
		return "EOF"
	case errors.Is(err, syscall.ECONNRESET):
		return "reset"
	case errors.Is(err, os.ErrDeadlineExceeded):
		return "still open"
	default:
		return err.Error()
	}
}

// readUntil reads until the connection ends or limit passes, and returns what
// came, how long it took and how it ended.
func readUntil(conn net.Conn, limit time.Duration) (raw []byte, took time.Duration, end string) {
	start := time.Now()
	_ = conn.SetReadDeadline(start.Add(limit))
	buf := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buf)
		raw = append(raw, buf[:n]...)
		if err != nil {
			return raw, time.Since(start), outcome(err)
		}
	}
}

// answer is a response read from raw bytes.
type answer struct {
	status       int
	closes       bool // the client is told to close: res.Close
	closeHeaders int  // how many "Connection: close" lines the head has
	body         string
}

func parseAnswer(raw []byte) (answer, error) {
	res, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), nil)
	if err != nil {
		return answer{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	head, _, _ := strings.Cut(string(raw), "\r\n\r\n")
	return answer{res.StatusCode, res.Close, strings.Count(strings.ToLower(head), "\r\nconnection: close"), string(body)}, nil
}

// wantClosingAnswer fails unless raw is one 200 response with exactly one
// "Connection: close", and returns it.
func wantClosingAnswer(t *testing.T, raw []byte, body string) answer {
	t.Helper()
	a, err := parseAnswer(raw)
	if err != nil {
		t.Fatalf("no response in %q: %v", raw, err)
	}
	if a.status != 200 || a.body != body || !a.closes || a.closeHeaders != 1 {
		t.Errorf("the answer: status %d, body %q, close=%v, %d Connection: close lines; want 200, %q, one Connection: close", a.status, a.body, a.closes, a.closeHeaders, body)
	}
	return a
}

func describe(raw []byte, end string) string {
	if len(raw) == 0 {
		return end + " without an answer"
	}
	if a, err := parseAnswer(raw); err == nil {
		s := "answered " + http.StatusText(a.status)
		if a.closes {
			s += " with Connection: close"
		}
		return s + ", then " + end
	}
	return "bytes that are no response, then " + end
}

func TestShutdownByConnectionState(t *testing.T) {
	t.Run("idle_keepalive", stateIdle)
	t.Run("half_head_fragment", func(t *testing.T) {
		stateHalfHead(t, "half_head_fragment", "GET /fast", " HTTP/1.1\r\nHost: x\r\n\r\n")
	})
	t.Run("half_head_bare_crlf", func(t *testing.T) {
		stateHalfHead(t, "half_head_bare_crlf", "\r\n", "GET /fast HTTP/1.1\r\nHost: x\r\n\r\n")
	})
	t.Run("request_running", stateRunning)
	t.Run("response_going_out_reader_keeps_reading", func(t *testing.T) { stateResponse(t, true) })
	t.Run("response_going_out_reader_stops", func(t *testing.T) { stateResponse(t, false) })
	t.Run("silent_new_connection", stateSilent)
	t.Run("silent_then_request", stateSilentThenRequest)
}

// a) "An idle keep-alive connection, which has no request under way, is closed
// at once by std and epoll, and by an io_uring worker with no response going out."
func stateIdle(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		p := startState(t, e, nil, nil)
		conn := keepAlive(t, p.addr)
		r := p.shutdown()
		raw, took, end := readUntil(conn, 2500*time.Millisecond)
		r.wait(t)
		probe(t, "idle_keepalive", e, describe(raw, end)+" after "+took.Round(time.Millisecond).String(), r)
		if len(raw) != 0 || end != "EOF" {
			t.Errorf("the idle connection got %q and then %s; want EOF", raw, end)
		}
		if took > 2*time.Second {
			t.Errorf("the idle connection was closed after %v; want soon (the godoc says at once)", took)
		}
		if r.err != nil || r.after > 2*time.Second {
			t.Errorf("Shutdown returned %v after %v; want nil, quickly", r.err, r.after)
		}
	})
}

// b) "A head begun and not completed, a fragment or a bare CRLF, is a request
// in progress on epoll and io_uring ... std closes a keep-alive connection that
// has begun a head, or sent a bare CRLF, with the idle ones, without an answer,
// and Shutdown returns at once."
func stateHalfHead(t *testing.T, state, begin, rest string) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		p := startState(t, e, nil, nil)
		conn := keepAlive(t, p.addr)
		if _, err := io.WriteString(conn, begin); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond) // the server reads it before Shutdown begins
		r := p.shutdown()

		if e == celeris.Std {
			raw, took, end := readUntil(conn, 2500*time.Millisecond)
			r.wait(t)
			probe(t, state, e, describe(raw, end)+" after "+took.Round(time.Millisecond).String(), r)
			if len(raw) != 0 || end != "EOF" {
				t.Errorf("Std: the connection with half a head got %q and then %s; want it closed without an answer (EOF)", raw, end)
			}
			if r.err != nil || r.after > 1500*time.Millisecond {
				t.Errorf("Std: Shutdown returned %v after %v; want nil at once", r.err, r.after)
			}
			return
		}

		// epoll, io_uring, adaptive: the half head is a request in progress, and
		// Shutdown waits for it.
		time.Sleep(300 * time.Millisecond)
		if !r.pending() {
			t.Errorf("Shutdown returned after %v, before the head was complete; want it to wait (err %v)", r.after, r.err)
		}
		completed := time.Now()
		if _, err := io.WriteString(conn, rest); err != nil {
			t.Fatal(err)
		}
		raw, took, end := readUntil(conn, 3500*time.Millisecond)
		r.wait(t)
		probe(t, state, e, describe(raw, end)+" "+took.Round(time.Millisecond).String()+" after the head was completed", r)
		if state == "half_head_bare_crlf" {
			// A request after a leading CRLF: only what the server does with it is logged,
			// but an answer must be a closing one.
			if a, err := parseAnswer(raw); err == nil && a.status == 200 && (!a.closes || a.closeHeaders != 1) {
				t.Errorf("answered 200 without exactly one Connection: close (%d lines)", a.closeHeaders)
			}
		} else {
			wantClosingAnswer(t, raw, "ok")
			if end != "EOF" {
				t.Errorf("after the answer the connection ended with %s; want EOF", end)
			}
		}
		if r.err != nil {
			t.Errorf("Shutdown returned %v; want nil after the head was completed", r.err)
		}
		if r.at.Before(completed) || r.after < 250*time.Millisecond {
			t.Errorf("Shutdown returned after %v, before the head was completed (at +300 ms)", r.after)
		}
	})
}

// c) "A request in progress, whose head the server has read, is read on and
// answered, with Connection: close as above, on every engine." Shutdown waits
// for the handler.
func stateRunning(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		started := make(chan struct{}, 1)
		var handlerDone atomic.Int64 // unix nanoseconds
		p := startState(t, e, nil, func(s *celeris.Server) {
			s.GET("/slow", func(c *celeris.Context) error {
				started <- struct{}{}
				time.Sleep(500 * time.Millisecond)
				handlerDone.Store(time.Now().UnixNano())
				return c.String(200, "slow")
			})
		})
		conn := dialState(t, p.addr)
		if _, err := io.WriteString(conn, "GET /slow HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the handler did not start")
		}
		r := p.shutdown()
		raw, took, end := readUntil(conn, 5*time.Second)
		r.wait(t)
		probe(t, "request_running", e, describe(raw, end)+" after "+took.Round(time.Millisecond).String(), r)
		wantClosingAnswer(t, raw, "slow")
		if end != "EOF" {
			t.Errorf("after the answer the connection ended with %s; want EOF", end)
		}
		if r.err != nil {
			t.Errorf("Shutdown returned %v; want nil", r.err)
		}
		if done := handlerDone.Load(); done == 0 || r.at.UnixNano() < done {
			t.Errorf("Shutdown returned before the handler was done (handler done at %d, Shutdown at %d)", done, r.at.UnixNano())
		}
		if r.after < 300*time.Millisecond || r.after > 2500*time.Millisecond {
			t.Errorf("Shutdown returned after %v; want after the 500 ms handler, within the 3 s context", r.after)
		}
	})
}

// d) "a response still being sent when the ShutdownTimeout ends is cut off" on
// epoll, io_uring and adaptive; "on the Std engine ... a response still being
// sent finishes in the background" (graceful-shutdown.md). The body is bigger
// than the client's receive buffer and the server's send buffer together.
func stateResponse(t *testing.T, keepReading bool) {
	const size = 64 << 20
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		big := make([]byte, size)
		for i := range big {
			big[i] = byte(i)
		}
		p := startState(t, e, nil, func(s *celeris.Server) {
			s.GET("/big", func(c *celeris.Context) error { return c.Blob(200, "application/octet-stream", big) })
		})
		conn := dialState(t, p.addr)
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetReadBuffer(64 << 10)
		}
		if _, err := io.WriteString(conn, "GET /big HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
		br := bufio.NewReader(conn)
		res, err := http.ReadResponse(br, nil) // the head; the body stays unread
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		time.Sleep(500 * time.Millisecond) // the buffers are full, the rest waits in the server
		r := p.shutdown()

		if keepReading {
			time.Sleep(300 * time.Millisecond)
			body, err := io.ReadAll(res.Body)
			r.wait(t)
			probe(t, "response_going_out_reader_keeps_reading", e, "read "+strconv.Itoa(len(body))+" of "+strconv.Itoa(size)+" bytes, "+outcomeOf(err)+", Connection: close="+boolText(res.Close), r)
			if err != nil || len(body) != size {
				t.Errorf("a client that keeps reading got %d of %d bytes, %v; want the whole body", len(body), size, err)
			}
			// Not asserted: res.Close. The head of this response went out before
			// Shutdown began, and a response "whose head went out before Shutdown
			// began" keeps the head it sent (the godoc's "Not changed").
			if r.err != nil || r.after > 2800*time.Millisecond {
				t.Errorf("Shutdown returned %v after %v; want nil before the 3 s context ends", r.err, r.after)
			}
			return
		}

		// The client stops reading until the Shutdown context has ended.
		r.wait(t)
		_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
		body, err := io.ReadAll(res.Body)
		probe(t, "response_going_out_reader_stops", e, "read "+strconv.Itoa(len(body))+" of "+strconv.Itoa(size)+" bytes after Shutdown returned, "+outcomeOf(err)+" (Shutdown err: "+errText(r.err)+")", r)
		if r.after < 2500*time.Millisecond || r.after > 6*time.Second {
			t.Errorf("Shutdown returned after %v; want at the 3 s context (2.5 s to 6 s)", r.after)
		}
		if e == celeris.Std {
			if !errors.Is(r.err, context.DeadlineExceeded) {
				t.Errorf("Std: Shutdown returned %v at the deadline; want the context's error", r.err)
			}
			if err != nil || len(body) != size {
				t.Errorf("Std: the response read after the deadline is %d of %d bytes, %v; want it finished in the background", len(body), size, err)
			}
			return
		}
		// Native engines: the error is not asserted, the godoc says it can be nil at
		// the deadline (celeris#1225).
		if len(body) >= size {
			t.Errorf("the client got %d of %d bytes; want a short body", len(body), size)
		}
	})
}

// e) "A connection that has sent nothing is not answered by std, or by epoll and
// an io_uring worker with no response going out ... std keeps the connection
// open until its first request is read ... or until net/http closes it for
// being five seconds old, so a client that connects and sends nothing can hold
// Shutdown on std for about five seconds, within ctx."
//
// Std: with the 3 s context, Shutdown returns the context's error and the
// connection stays open (net/http's age rule counts whole seconds, so it cannot
// fire before about 4 s). Native: with TCP_DEFER_ACCEPT off the engine has
// accepted the connection and closes it at once; with it on (the default) the
// kernel holds it back, which is timing, and the next probe only logs that.
func stateSilent(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		p := startState(t, e, func(c *celeris.Config) { c.DisableDeferAccept = true }, nil)
		conn := dialState(t, p.addr)
		time.Sleep(300 * time.Millisecond) // the engine accepts it
		r := p.shutdown()
		raw, took, end := readUntil(conn, 1500*time.Millisecond)
		if e == celeris.Std {
			stillOpen := end == "still open" && len(raw) == 0
			r.wait(t)
			after, _, endAfter := readUntil(conn, 300*time.Millisecond)
			probe(t, "silent_new_connection", e, describe(raw, end)+" for "+took.Round(time.Millisecond).String()+"; after Shutdown returned: "+describe(after, endAfter), r)
			if !stillOpen {
				t.Errorf("Std: the silent connection got %q and then %s within 1.5 s; want it left open", raw, end)
			}
			if !errors.Is(r.err, context.DeadlineExceeded) || r.after < 2500*time.Millisecond {
				t.Errorf("Std: Shutdown returned %v after %v; want the context's error at the 3 s deadline", r.err, r.after)
			}
			if endAfter != "still open" || len(after) != 0 {
				t.Errorf("Std: the connection after Shutdown returned: %q, %s; want it still open", after, endAfter)
			}
			return
		}
		r.wait(t)
		probe(t, "silent_new_connection", e, describe(raw, end)+" after "+took.Round(time.Millisecond).String()+" (DisableDeferAccept)", r)
		if len(raw) != 0 || (end != "EOF" && end != "reset") {
			t.Errorf("the silent accepted connection got %q and then %s; want it closed at once", raw, end)
		}
		if took > 1200*time.Millisecond {
			t.Errorf("the silent accepted connection was closed after %v; want at once", took)
		}
		if r.err != nil || r.after > 2500*time.Millisecond {
			t.Errorf("Shutdown returned %v after %v; want nil, quickly", r.err, r.after)
		}
	})
}

// e) The request a silent connection sends once Shutdown has begun "is dropped
// there": std closes it without an answer, and epoll and an io_uring worker
// with no response going out reset it (held back by TCP_DEFER_ACCEPT) or close
// it. Whether it is the reset or the close is timing: logged, not asserted.
func stateSilentThenRequest(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		p := startState(t, e, nil, nil)
		conn := dialState(t, p.addr)
		time.Sleep(100 * time.Millisecond)
		r := p.shutdown()
		time.Sleep(300 * time.Millisecond)
		_, werr := io.WriteString(conn, "GET /fast HTTP/1.1\r\nHost: x\r\n\r\n")
		raw, took, end := readUntil(conn, 2*time.Second)
		r.wait(t)
		probe(t, "silent_then_request", e, "sent a request 400 ms after Shutdown began (write: "+errText(werr)+"): "+describe(raw, end)+" after "+took.Round(time.Millisecond).String(), r)
		if len(raw) != 0 {
			t.Errorf("the request of a silent connection was answered: %q", raw)
		}
		if end == "still open" {
			t.Errorf("the connection was left open 2 s after its request")
		}
		if r.err != nil || r.after > 2500*time.Millisecond {
			t.Errorf("Shutdown returned %v after %v; want nil, quickly", r.err, r.after)
		}
	})
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func errText(err error) string {
	if err == nil {
		return "nil"
	}
	return outcome(err)
}

func outcomeOf(err error) string {
	if err == nil {
		return "no error"
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return "unexpected EOF"
	}
	return outcome(err)
}
