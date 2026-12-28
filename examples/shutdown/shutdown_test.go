package shutdown_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/shutdown"
)

// own waits until s, started in a goroutine that sends its return to done,
// is listening, and returns its address. A start that fails ends the test at
// once with the error, so no request goes to another server.
func own(t *testing.T, s *celeris.Server, done <-chan error) string {
	t.Helper()
	for range 500 {
		select {
		case err := <-done:
			t.Fatalf("the server did not start: %v", err)
		default:
		}
		if a := s.Addr(); a != nil {
			if c, err := net.DialTimeout("tcp", a.String(), time.Second); err == nil {
				_ = c.Close()
				return a.String()
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the server is not listening after 5s")
	return ""
}

// "The server finishes the requests in flight, runs the OnShutdown hooks, and
// StartWithContext returns."
func TestSignalContext(t *testing.T) {
	var closed atomic.Bool
	s := shutdown.NewServer("127.0.0.1:0", func() { closed.Store(true) })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.StartWithContext(ctx) }()
	addr := own(t, s, done)
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 200 {
		t.Fatal(got.Status)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil || !closed.Load() {
			t.Errorf("StartWithContext returned %v, hook ran = %v", err, closed.Load())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("StartWithContext did not return")
	}
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		_ = c.Close()
		t.Error("the port still accepts connections")
	}
}

// "A request in flight when the context is cancelled is answered", and "the hooks
// run in the order registered, with one deadline of ShutdownTimeout".
func TestDrainAndHooks(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var order []string
		var deadline time.Time
		ctx, cancel := context.WithCancel(context.Background())
		s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", ShutdownTimeout: 7 * time.Second})
		started := make(chan struct{})
		s.GET("/fast", func(c *celeris.Context) error { return c.String(200, "ok") })
		s.GET("/slow", func(c *celeris.Context) error {
			close(started)
			time.Sleep(400 * time.Millisecond)
			return c.String(200, "done")
		})
		s.OnShutdown(func(ctx context.Context) { order = append(order, "first"); deadline, _ = ctx.Deadline() })
		s.OnShutdown(func(ctx context.Context) { order = append(order, "second") })
		done := make(chan error, 1)
		go func() { done <- s.StartWithContext(ctx) }()
		addr := own(t, s, done)
		// An idle keep-alive connection: one answered request, then silence.
		idle, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer idle.Close()
		_, _ = idle.Write([]byte("GET /fast HTTP/1.1\r\nHost: x\r\n\r\n"))
		_ = idle.SetReadDeadline(time.Now().Add(5 * time.Second))
		if n, _ := idle.Read(make([]byte, 512)); n == 0 {
			t.Fatal("no answer on the idle connection")
		}
		reply := make(chan harness.Response, 1)
		go func() { reply <- harness.Do(t, addr, "GET", "/slow") }()
		<-started
		cancelled := time.Now()
		cancel()
		if got := <-reply; got.Status != 200 || got.Body != "done" {
			t.Errorf("the request in flight: %d %q", got.Status, got.Body)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
		_ = idle.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := idle.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("the idle connection was not closed: %v", err)
		}
		if len(order) != 2 || order[0] != "first" || order[1] != "second" {
			t.Errorf("hooks ran %v", order)
		}
		if left := deadline.Sub(cancelled); left < 6*time.Second || left > 7*time.Second+time.Second {
			t.Errorf("the hook's deadline is %v after the cancel, want about 7s", left)
		}
	})
}

// "Shutdown returns nil when the requests are done, and the error of its context
// when they are not."
func TestShutdownMethod(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var s *celeris.Server
		release := make(chan struct{})
		addr := harness.Start(t, celeris.Config{Engine: e}, func(x *celeris.Server) {
			s = x
			x.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
			x.GET("/hold", func(c *celeris.Context) error { <-release; return c.NoContent(204) })
		})
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 204 {
			t.Fatal(got.Status)
		}
		if err := shutdown.Stop(s); err != nil {
			t.Errorf("no request in flight: %v", err)
		}
		close(release)

		release = make(chan struct{})
		addr = harness.Start(t, celeris.Config{Engine: e}, func(x *celeris.Server) {
			s = x
			x.GET("/hold", func(c *celeris.Context) error { <-release; return c.NoContent(204) })
		})
		go func() { _, _ = http.Get("http://" + addr + "/hold") }()
		time.Sleep(200 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if err := s.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("a request still running: %v", err)
		}
		close(release)
	})
}

// "PauseAccept stops new connections and keeps the open ones. ResumeAccept
// accepts again. The Std engine returns ErrAcceptControlNotSupported."
func TestPauseAccept(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var s *celeris.Server
		addr := harness.Start(t, celeris.Config{Engine: e, DisableDeferAccept: true}, func(x *celeris.Server) {
			s = x
			x.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		reloaded := false
		err := shutdown.Rotate(s, func() {
			reloaded = true
			if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
				// A connection may complete the handshake in the backlog: it is not served.
				_ = c.SetDeadline(time.Now().Add(500 * time.Millisecond))
				_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
				buf := make([]byte, 1)
				if n, _ := c.Read(buf); n > 0 {
					t.Error("a connection was served while accepting was paused")
				}
				_ = c.Close()
			}
		})
		if e == celeris.Std {
			if !errors.Is(err, celeris.ErrAcceptControlNotSupported) || reloaded {
				t.Errorf("Std: %v", err)
			}
			return
		}
		if err != nil || !reloaded {
			t.Fatalf("Rotate: %v", err)
		}
		// ResumeAccept returns before the workers listen again: retry briefly.
		for i := 0; ; i++ {
			c, err := net.DialTimeout("tcp", addr, time.Second)
			if err == nil {
				_ = c.Close()
				break
			}
			if i == 50 {
				t.Fatalf("not listening 1 s after ResumeAccept: %v", err)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 204 {
			t.Errorf("after ResumeAccept: %d", got.Status)
		}
	})
}

// "InheritListener reads a descriptor number from the variable, and returns nil
// when it is not set."
func TestInheritListener(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("descriptors")
	}
	const name = "DOCS_LISTEN_FD"
	t.Setenv(name, "")
	if ln, err := shutdown.Listener(name, "127.0.0.1:0"); err != nil || ln == nil {
		t.Fatal("a first start:", ln, err)
	} else {
		_ = ln.Close()
	}
	parent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	file, err := parent.(*net.TCPListener).File() // a copy of the descriptor, as a child would inherit
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(name, strconv.Itoa(int(file.Fd())))
	ln, err := shutdown.Listener(name, "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if ln.Addr().String() != parent.Addr().String() {
		t.Errorf("inherited %s, the parent listens on %s", ln.Addr(), parent.Addr())
	}
	_ = ln.Close()
	_ = os.Unsetenv(name)
}

// "Leave Config.Addr empty: an Addr that differs from the listener is a
// configuration error."
func TestListenerAndAddr(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := celeris.New(celeris.Config{Engine: celeris.Std, Addr: "127.0.0.1:1"})
	if err := s.StartWithListenerAndContext(context.Background(), ln); err == nil || !strings.Contains(err.Error(), "ambiguous configuration") {
		t.Errorf("a different Addr: %v", err)
	}
	ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s = celeris.New(celeris.Config{Engine: celeris.Std})
	s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
	done := make(chan error, 1)
	go func() { done <- s.StartWithListenerAndContext(ctx, ln) }()
	if got := harness.Do(t, own(t, s, done), "GET", "/"); got.Status != 204 {
		t.Errorf("%d", got.Status)
	}
	cancel()
	<-done
}

// "On the native engines PauseAccept waits about 1.5 seconds, and DisableDeferAccept
// removes the wait."
func TestPauseWait(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the native engines are Linux only")
	}
	for _, disable := range []bool{false, true} {
		var s *celeris.Server
		harness.Start(t, celeris.Config{Engine: celeris.Epoll, DisableDeferAccept: disable}, func(x *celeris.Server) {
			s = x
			x.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		start := time.Now()
		if err := s.PauseAccept(); err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		_ = s.ResumeAccept()
		if disable && took > 500*time.Millisecond || !disable && took < time.Second {
			t.Errorf("DisableDeferAccept %v: PauseAccept took %v", disable, took)
		}
	}
}

// "When the deadline passes, StartWithContext returns even if a request is still
// running, and the handler is not stopped."
func TestDeadlineReturnsWithRequestsRunning(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ctx, cancel := context.WithCancel(context.Background())
		s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", ShutdownTimeout: 500 * time.Millisecond})
		started := make(chan struct{})
		var finished atomic.Bool
		s.GET("/hang", func(c *celeris.Context) error {
			close(started)
			time.Sleep(2 * time.Second)
			finished.Store(true)
			return c.String(200, "late")
		})
		done := make(chan error, 1)
		go func() { done <- s.StartWithContext(ctx) }()
		addr := own(t, s, done)
		go func() {
			client := &http.Client{Timeout: 10 * time.Second}
			if res, err := client.Get("http://" + addr + "/hang"); err == nil {
				res.Body.Close()
			}
		}()
		<-started
		cancel()
		begin := time.Now()
		err := <-done
		if took := time.Since(begin); err != nil || took < 300*time.Millisecond || took > 1500*time.Millisecond {
			t.Errorf("StartWithContext returned %v after %v, want nil at about 500ms", err, took)
		}
		time.Sleep(2500 * time.Millisecond)
		if !finished.Load() {
			t.Error("the handler was stopped")
		}
	})
}

// "On the epoll, io_uring and adaptive engines, a response still being sent when
// the ShutdownTimeout ends is cut off: the client receives a short body." and
// "On the std engine, Start returns at the ShutdownTimeout and a response still
// being sent finishes in the background." A 16 MiB response goes to a client that
// reads slowly, and the server is stopped with a 100 ms timeout once it started.
func TestResponseBeingSentAtTheDeadline(t *testing.T) {
	const size = 16 << 20
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", ShutdownTimeout: 100 * time.Millisecond})
		payload := make([]byte, size)
		s.GET("/big", func(c *celeris.Context) error { return c.Blob(200, "application/octet-stream", payload) })
		done := make(chan error, 1)
		go func() { done <- s.StartWithContext(ctx) }()
		addr := own(t, s, done)

		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.(*net.TCPConn).SetReadBuffer(64 << 10)
		_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
		if _, err := io.WriteString(conn, "GET /big HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReaderSize(conn, 4<<10), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()

		var got int
		var readErr error
		var returned time.Duration
		var stopped time.Time
		chunk := make([]byte, 32<<10)
		for readErr == nil {
			n, err := res.Body.Read(chunk)
			got += n
			readErr = err
			if stopped.IsZero() {
				stopped = time.Now()
				cancel()
				go func() {
					<-done
					returned = time.Since(stopped)
					done <- nil
				}()
			}
			time.Sleep(10 * time.Millisecond)
		}
		<-done
		if returned > 2*time.Second {
			t.Errorf("Start returned %v after the stop, want about 100ms", returned)
		}
		if e == celeris.Std {
			if got != size || readErr != io.EOF {
				t.Errorf("std: %d of %d bytes, %v: the response should finish", got, size, readErr)
			}
			return
		}
		if got >= size || !errors.Is(readErr, io.ErrUnexpectedEOF) {
			t.Errorf("%v: %d of %d bytes, %v: the body should be short", e, got, size, readErr)
		}
	})
}

// "While the server drains, a new connection is not answered, so a probe fails."
func TestNoAnswerWhileDraining(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", ShutdownTimeout: 5 * time.Second})
		started := make(chan struct{})
		s.GET("/hold", func(c *celeris.Context) error {
			close(started)
			time.Sleep(1500 * time.Millisecond)
			return c.NoContent(204)
		})
		s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		done := make(chan error, 1)
		go func() { done <- s.StartWithContext(ctx) }()
		addr := own(t, s, done)
		go func() {
			if res, err := http.Get("http://" + addr + "/hold"); err == nil {
				res.Body.Close()
			}
		}()
		<-started
		cancel()
		time.Sleep(300 * time.Millisecond) // the drain has begun
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(700 * time.Millisecond))
			_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
			if n, _ := c.Read(make([]byte, 1)); n > 0 {
				t.Error("a connection made during the drain was answered")
			}
		}
		<-done
	})
}

// "Shutdown runs the hooks too, with its own context."
func TestShutdownRunsHooks(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var ran bool
		var hookDeadline time.Time
		var s *celeris.Server
		harness.Start(t, celeris.Config{Engine: e, ShutdownTimeout: 20 * time.Second}, func(x *celeris.Server) {
			s = x
			x.OnShutdown(func(ctx context.Context) { ran = true; hookDeadline, _ = ctx.Deadline() })
		})
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		want, _ := ctx.Deadline()
		if err := s.Shutdown(ctx); err != nil || !ran {
			t.Fatalf("Shutdown: %v, hook ran = %v", err, ran)
		}
		if diff := hookDeadline.Sub(want); diff < -50*time.Millisecond || diff > 50*time.Millisecond {
			t.Errorf("the hook's deadline is %v from the context's, and ShutdownTimeout is 20s", diff)
		}
	})
}

// "The child inherits the listening socket through ExtraFiles and the
// variable": the child runs the page's start, on the Std engine it prints, and
// answers on the parent's socket.
func TestHandOff(t *testing.T) {
	if out, fd := os.Getenv("DOCS_OUT"), os.Getenv("LISTEN_FD"); out != "" && fd != "" {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
		defer stop()
		err := shutdown.Start(ctx, "", func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "child") })
		})
		_ = os.WriteFile(out, []byte(fmt.Sprint("returned ", err)), 0o600)
		os.Exit(0)
	}
	if runtime.GOOS == "windows" {
		t.Skip("descriptors")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	out := filepath.Join(t.TempDir(), "child.txt")
	t.Setenv("DOCS_OUT", out) // the child is this test binary, run as the child
	cmd, err := shutdown.HandOff(ln.(*net.TCPListener), os.Args[0], "-test.run=^TestHandOff$")
	if err != nil {
		t.Fatal(err)
	}
	// The parent does not accept, so only the child can answer on ln.
	client := &http.Client{Timeout: 2 * time.Second}
	var body string
	for range 100 {
		if res, err := client.Get("http://" + ln.Addr().String() + "/"); err == nil {
			b, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			body = string(b)
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if body != "child" {
		t.Errorf("the parent's socket answered %q, want the child's answer", body)
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != "returned <nil>" {
		t.Errorf("the child's start %s", got)
	}
}

// "A first start, with the variable unset, listens on the address and serves",
// on the Std engine the example prints.
func TestStartWithoutInheritance(t *testing.T) {
	t.Setenv("LISTEN_FD", "")
	ctx, cancel := context.WithCancel(context.Background())
	servers := make(chan *celeris.Server, 1)
	done := make(chan error, 1)
	go func() {
		done <- shutdown.Start(ctx, "127.0.0.1:0", func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
			servers <- s
		})
	}()
	var s *celeris.Server
	select {
	case s = <-servers:
	case err := <-done:
		t.Fatalf("start: %v", err)
	}
	addr := own(t, s, done)
	if info := s.EngineInfo(); info == nil || info.Type != celeris.Std {
		t.Errorf("engine %v, want std", info)
	}
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 204 {
		t.Errorf("%d", got.Status)
	}
	cancel()
	<-done
}

// "On the Linux engines a new process started on the same address with
// ReusePort takes over without a refused connection when the old one stops."
// The successor runs as printed (the default engine); the old server runs on
// each Linux engine, on a port of its own, and answers with a token that no
// other server gives, so the test sees that the successor joined it.
func TestNativeRestartWithReusePort(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("ReusePort is Linux only")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			token := fmt.Sprintf("old %d %s", os.Getpid(), t.Name())
			oldCtx, stopOld := context.WithCancel(context.Background())
			defer stopOld()
			old := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0"})
			old.GET("/", func(c *celeris.Context) error { return c.String(200, "%s", token) })
			oldDone := make(chan error, 1)
			go func() { oldDone <- old.StartWithContext(oldCtx) }()
			addr := own(t, old, oldDone)

			var refused, fromOld, fromNew, foreign atomic.Int64
			stop := make(chan struct{})
			hammered := make(chan struct{})
			go func() {
				defer close(hammered)
				client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 2 * time.Second}
				for {
					select {
					case <-stop:
						return
					default:
					}
					res, err := client.Get("http://" + addr + "/")
					if err != nil {
						if strings.Contains(err.Error(), "refused") {
							refused.Add(1)
						}
						continue
					}
					body, _ := io.ReadAll(res.Body)
					_ = res.Body.Close()
					switch string(body) {
					case token:
						fromOld.Add(1)
					case "new":
						fromNew.Add(1)
					default:
						foreign.Add(1)
					}
				}
			}()
			newCtx, stopNew := context.WithCancel(context.Background())
			defer stopNew()
			newDone := make(chan error, 1)
			go func() { newDone <- shutdown.Successor(newCtx, addr) }()
			// The successor has joined once it answers, while the old one still does.
			for i := 0; fromNew.Load() == 0; i++ {
				select {
				case err := <-newDone:
					t.Fatalf("the new process did not start: %v", err)
				default:
				}
				if i == 500 {
					t.Fatal("the new process did not answer in 5s")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if fromOld.Load() == 0 {
				t.Fatal("no answer from the old server of this test")
			}
			stopOld()
			if err := <-oldDone; err != nil {
				t.Errorf("the old server returned %v", err)
			}
			time.Sleep(500 * time.Millisecond)
			close(stop)
			<-hammered
			if refused.Load() != 0 || foreign.Load() != 0 {
				t.Errorf("%d connections refused, %d foreign answers; %d from the old server, %d from the new", refused.Load(), foreign.Load(), fromOld.Load(), fromNew.Load())
			}
		})
	}
}
