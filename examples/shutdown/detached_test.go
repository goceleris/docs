package shutdown_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// "On the Linux engines over HTTP/1.1, the server does not wait for a request
// you took over with `Detach`. It sends what is queued and closes the
// connection, so a response still being written is cut. Finish such work before
// you stop the server."
func TestShutdownDoesNotWaitForADetachedRequest(t *testing.T) {
	const chunks, gap = 40, 100 * time.Millisecond
	ran := false
	for _, e := range harness.Engines() {
		if e == celeris.Std {
			continue
		}
		ran = true
		for _, finish := range []bool{false, true} {
			name := e.String() + "/cut"
			if finish {
				name = e.String() + "/finished first"
			}
			t.Run(name, func(t *testing.T) {
				finished := make(chan struct{})
				addr, stop := harness.StartStoppable(t, celeris.Config{Engine: e, ShutdownTimeout: 10 * time.Second}, func(s *celeris.Server) {
					s.GET("/slow", func(c *celeris.Context) error {
						sw := c.StreamWriter()
						done := c.Detach()
						go func() {
							defer close(finished) // runs after done()
							defer done()
							_ = sw.WriteHeader(200, [][2]string{{"content-type", "text/plain"}})
							for range chunks {
								if _, err := sw.Write([]byte("chunk;")); err != nil {
									return
								}
								time.Sleep(gap)
							}
							_ = sw.Close()
						}()
						return nil
					}).Async()
				})
				conn, err := net.Dial("tcp", addr)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = conn.Close() }()
				_, _ = io.WriteString(conn, "GET /slow HTTP/1.1\r\nHost: x\r\n\r\n")
				_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
				res, err := http.ReadResponse(bufio.NewReader(conn), nil)
				if err != nil {
					t.Fatal(err)
				}
				time.Sleep(3 * gap) // some chunks are out, many are not
				if finish {
					<-finished
				}
				begun := time.Now()
				stopped := make(chan struct{})
				go func() { stop(); close(stopped) }()
				body, readErr := io.ReadAll(res.Body)
				select {
				case <-stopped:
				case <-time.After(15 * time.Second):
					t.Fatal("Shutdown did not return")
				}
				took := time.Since(begun)
				whole := readErr == nil && len(body) == chunks*len("chunk;")
				if finish {
					if !whole {
						t.Errorf("finished work: %d bytes, %v; want the whole response", len(body), readErr)
					}
					return
				}
				if whole || took > time.Duration(chunks-5)*gap {
					t.Errorf("a detached request still being written: %d bytes, %v, Shutdown took %v; want a cut response and no wait", len(body), readErr, took)
				}
			})
		}
	}
	if !ran {
		t.Skip("the Linux engines only")
	}
}
