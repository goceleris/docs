package streaming_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/streaming"
)

// lines reads a response line by line and returns the arrival times.
func lines(t *testing.T, client *http.Client, url string) (first, all time.Duration, body string) {
	t.Helper()
	start := time.Now()
	res, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	r := bufio.NewReader(res.Body)
	for {
		line, err := r.ReadString('\n')
		if line != "" && first == 0 {
			first = time.Since(start)
		}
		body += line
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			return first, time.Since(start), body
		}
	}
}

// Each line reaches the client while the handler is still sending, on every
// engine, over HTTP/1.1 and HTTP/2. WriteTimeout does not cut the stream.
func TestStreamArrivesAsItIsSent(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, WriteTimeout: time.Second}, func(s *celeris.Server) {
			streaming.Count(s)
		})
		h1 := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
		for name, client := range map[string]*http.Client{"HTTP/1.1": h1, "HTTP/2": harness.H2C()} {
			client.Timeout = 10 * time.Second
			first, all, body := lines(t, client, "http://"+addr+"/count")
			if body != "0\n1\n2\n3\n4\n" {
				t.Errorf("%s: %q", name, body)
			}
			if first > time.Second || all < 2*time.Second {
				t.Errorf("%s: first line after %v, all after %v", name, first, all)
			}
		}
	})
}

// "A write fails once the client has gone."
func TestStreamSeesDisconnect(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ended := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/count", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				done := c.Detach()
				send := func() {
					var err error
					defer func() { done(); ended <- err }()
					if err = sw.WriteHeader(200, nil); err != nil {
						return
					}
					for range 100 {
						if _, err = sw.Write([]byte("x\n")); err != nil {
							return
						}
						if err = sw.Flush(); err != nil {
							return
						}
						time.Sleep(50 * time.Millisecond)
					}
				}
				if c.EngineSupportsAsyncDetach() {
					go send()
				} else {
					send()
				}
				return nil
			}).Async()
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "GET /count HTTP/1.1\r\nHost: x\r\n\r\n")
		buf := make([]byte, 64)
		_, _ = conn.Read(buf)
		_ = conn.Close()
		select {
		case err := <-ended:
			if err == nil {
				t.Error("the stream ran to the end without an error")
			}
		case <-time.After(4 * time.Second):
			t.Error("the stream did not notice that the client had gone")
		}
	})
}

// "On the Linux engines over HTTP/1.1, Write and Close return an error that
// matches net.ErrClosed once the client has gone." Std reports the client's
// departure as net/http does, with an error of its own.
func TestGoneClientErrorMatchesErrClosed(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		type verdict struct{ write, flush, closed error }
		out := make(chan verdict, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/gone", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				done := c.Detach()
				send := func() {
					defer done()
					var v verdict
					defer func() { out <- v }()
					if err := sw.WriteHeader(200, nil); err != nil {
						v.write = err
						return
					}
					for range 200 {
						if _, v.write = sw.Write([]byte("x\n")); v.write != nil {
							break
						}
						if v.flush = sw.Flush(); v.flush != nil && e == celeris.Std {
							break
						}
						time.Sleep(25 * time.Millisecond)
					}
					v.closed = sw.Close()
				}
				if c.EngineSupportsAsyncDetach() {
					go send()
				} else {
					send()
				}
				return nil
			}).Async()
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "GET /gone HTTP/1.1\r\nHost: x\r\n\r\n")
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, _ = conn.Read(make([]byte, 128))
		_ = conn.Close()
		select {
		case v := <-out:
			t.Logf("%s: Write %v, Flush %v, Close %v", e, v.write, v.flush, v.closed)
			if e == celeris.Std {
				if v.write == nil && v.flush == nil {
					t.Error("neither Write nor Flush reported that the client had gone")
				}
				return
			}
			if v.write == nil {
				t.Fatal("Write never reported that the client had gone")
			}
			if !errors.Is(v.write, net.ErrClosed) {
				t.Errorf("Write: %v, want an error that matches net.ErrClosed", v.write)
			}
			if !errors.Is(v.closed, net.ErrClosed) {
				t.Errorf("Close: %v, want an error that matches net.ErrClosed", v.closed)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the stream did not notice that the client had gone")
		}
	})
}

type slow struct{ left int }

func (s *slow) Read(p []byte) (int, error) {
	if s.left == 0 {
		return 0, io.EOF
	}
	s.left--
	time.Sleep(200 * time.Millisecond)
	return copy(p, "row\n"), nil
}

// "StreamReader reads everything before it writes anything."
func TestStreamReaderBuffers(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			streaming.Export(s, func() io.Reader { return &slow{left: 5} })
		})
		first, _, body := lines(t, &http.Client{Timeout: 10 * time.Second}, "http://"+addr+"/export")
		if body != strings.Repeat("row\n", 5) || first < 800*time.Millisecond {
			t.Errorf("first line after %v: %q", first, body)
		}
	})
}

type endless struct{}

func (endless) Read(p []byte) (int, error) { return len(p), nil }

// "A reader of more than 100 MiB is a 413."
func TestStreamReaderCap(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			streaming.Export(s, func() io.Reader { return endless{} })
		})
		if got := harness.Do(t, addr, "GET", "/export"); got.Status != 413 {
			t.Errorf("%d", got.Status)
		}
	})
}

// An error returned before anything is sent through the writer is answered as
// usual.
func TestErrorBeforeFirstWrite(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				_ = c.StreamWriter()
				return celeris.NewHTTPError(403, "not you")
			})
		})
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 403 || got.Body != "not you" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

// "Behind a middleware that buffers the response, StreamWriter returns nil."
func TestStreamBehindBuffer(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error {
				c.BufferResponse()
				if err := c.Next(); err != nil {
					c.DiscardBufferedResponse()
					return err
				}
				return c.FlushResponse()
			})
			streaming.Count(s)
		})
		if got := harness.Do(t, addr, "GET", "/count"); got.Status != 500 || got.Body != "cannot stream here" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

// "EngineSupportsAsyncDetach is false on Std and over HTTP/2."
func TestAsyncDetachSupport(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "%t", c.EngineSupportsAsyncDetach()) })
		})
		if got := harness.Do(t, addr, "GET", "/"); got.Body != fmt.Sprint(e != celeris.Std) {
			t.Errorf("HTTP/1.1: %s", got.Body)
		}
		res, err := harness.H2C().Get("http://" + addr + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if body, _ := io.ReadAll(res.Body); string(body) != "false" {
			t.Errorf("HTTP/2: %s", body)
		}
	})
}

// "Hijack gives you the connection, on HTTP/1.1."
func TestHijack(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		seen := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			streaming.Raw(s)
			s.GET("/h2", func(c *celeris.Context) error {
				_, err := c.Hijack()
				seen <- err
				return c.NoContent(204)
			})
		})
		if got := harness.Do(t, addr, "GET", "/raw"); got.Status != 200 || got.Body != "raw\n" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
		res, err := harness.H2C().Get("http://" + addr + "/h2")
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if err := <-seen; !errors.Is(err, celeris.ErrHijackNotSupported) {
			t.Errorf("Hijack over HTTP/2: %v", err)
		}
	})
}

// "With WaitDrain the stream never has more than about 8 MiB unsent, so a slow
// client gets every byte; without it a native engine cuts it at 64 MiB."
func TestWaitDrainKeepsSlowClient(t *testing.T) {
	const chunks = 96 // MiB, more than the 64 MiB limit
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			streaming.Big(s, make([]byte, 1<<20), chunks)
		})
		res, err := http.Get("http://" + addr + "/big")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		buf := make([]byte, 256<<10)
		total := 0
		for {
			n, err := res.Body.Read(buf)
			total += n
			if err != nil {
				break
			}
			time.Sleep(2 * time.Millisecond) // a slow reader
		}
		if total != chunks<<20 {
			t.Errorf("got %d MiB of %d", total>>20, chunks)
		}
	})
}

// "WaitDrain before Detach returns ErrWaitBeforeDetach on a native engine."
func TestWaitBeforeDetach(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				err := sw.WaitDrain(c.Context(), 0)
				if sw.WriteHeader(200, nil) != nil {
					return nil
				}
				_, _ = fmt.Fprint(sw, errors.Is(err, celeris.ErrWaitBeforeDetach))
				return sw.Close()
			})
		})
		want := "true"
		if e == celeris.Std {
			want = "false" // Std writes through the kernel and never waits
		}
		if got := harness.Do(t, addr, "GET", "/"); got.Body != want {
			t.Errorf("%q, want %q", got.Body, want)
		}
	})
}

// "On Std a write after the handler returned returns ErrStreamEnded and sends
// nothing." On the Linux engines over HTTP/1.1 the late write without Detach is
// not sent either; what it returns is logged (nil at this pin).
func TestLateWriteEnded(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		late := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				if sw.WriteHeader(200, nil) != nil {
					return nil
				}
				_, _ = fmt.Fprint(sw, "in time")
				go func() {
					time.Sleep(200 * time.Millisecond) // the handler has returned
					_, err := fmt.Fprint(sw, "too late")
					late <- err
				}()
				return nil
			})
		})
		got := harness.Do(t, addr, "GET", "/")
		if strings.Contains(got.Body, "too late") {
			t.Errorf("the late write reached the response: %q", got.Body)
		}
		err := <-late
		if e == celeris.Std && !errors.Is(err, celeris.ErrStreamEnded) {
			t.Errorf("the late write returned %v", err)
		}
		t.Logf("%s: the late write returned %v", e, err)
	})
}

// "Before Detach nothing is sent, so on the Linux engines over HTTP/1.1 a stream
// that writes more than 64 MiB without Detach is refused at the mark."
func TestOverCapWithoutDetach(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		result := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				chunk := make([]byte, 1<<20)
				var err error
				for range 70 {
					if _, err = sw.Write(chunk); err != nil {
						break
					}
				}
				result <- err
				return nil
			})
		})
		go func() {
			if res, err := http.Get("http://" + addr + "/"); err == nil {
				_, _ = io.Copy(io.Discard, res.Body)
				_ = res.Body.Close()
			}
		}()
		err := <-result
		if e == celeris.Std {
			if err != nil {
				t.Errorf("std: %v", err)
			}
			return
		}
		if !errors.Is(err, celeris.ErrStreamRefused) {
			t.Errorf("a 70 MiB stream without Detach: %v", err)
		}
	})
}

// "A handler that detaches, returns an error and never calls the function it
// got: on the Linux engines over HTTP/1.1 the client has no answer, and its
// connection ends when the server shuts down."
func TestDetachWithoutTheFunctionLeavesTheClientWaiting(t *testing.T) {
	ran := false
	for _, e := range harness.Engines() {
		if e == celeris.Std {
			continue
		}
		ran = true
		t.Run(e.String(), func(t *testing.T) {
			addr, stop := harness.StartStoppable(t, celeris.Config{Engine: e, ShutdownTimeout: 3 * time.Second}, func(s *celeris.Server) {
				s.GET("/lost", func(c *celeris.Context) error {
					_ = c.Detach() // the function is never called
					return errors.New("failed after Detach")
				}).Async()
			})
			conn, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_, _ = io.WriteString(conn, "GET /lost HTTP/1.1\r\nHost: x\r\n\r\n")
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 512)
			if n, err := conn.Read(buf); err == nil || n > 0 {
				t.Fatalf("after 2 seconds the client has %q, %v; want no answer", buf[:n], err)
			}
			go stop()
			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			start := time.Now()
			var got []byte
			for {
				n, err := conn.Read(buf)
				got = append(got, buf[:n]...)
				if err != nil {
					if ne, ok := err.(net.Error); ok && ne.Timeout() {
						t.Fatalf("the connection did not end within 15 seconds of the shutdown, after %q", got)
					}
					break
				}
			}
			t.Logf("%s: the connection ended %v after the shutdown began, with %d bytes", e, time.Since(start).Round(100*time.Millisecond), len(got))
		})
	}
	if !ran {
		t.Skip("the Linux engines only")
	}
}

// "If the function is called after 500 ms, the client gets the answer of the
// error only then."
func TestDetachFailureAnswerWaitsForTheFunction(t *testing.T) {
	ran := false
	for _, e := range harness.Engines() {
		if e == celeris.Std {
			continue
		}
		ran = true
		t.Run(e.String(), func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
				s.GET("/late", func(c *celeris.Context) error {
					done := c.Detach()
					go func() {
						time.Sleep(500 * time.Millisecond)
						done()
					}()
					return errors.New("failed after Detach")
				}).Async()
			})
			conn, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			start := time.Now()
			_, _ = io.WriteString(conn, "GET /late HTTP/1.1\r\nHost: x\r\n\r\n")
			_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
			if n, err := conn.Read(make([]byte, 512)); err == nil || n > 0 {
				t.Fatalf("after 300 ms the client already has %d bytes, %v", n, err)
			}
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			res, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != 500 {
				t.Errorf("status %d, want 500", res.StatusCode)
			}
			if took := time.Since(start); took < 450*time.Millisecond {
				t.Errorf("the answer came after %v, before the function was called", took)
			}
		})
	}
	if !ran {
		t.Skip("the Linux engines only")
	}
}
