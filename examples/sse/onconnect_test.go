package events_test

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/sse"
	"github.com/goceleris/docs/examples/harness"
	events "github.com/goceleris/docs/examples/sse"
)

// raw sends a GET and returns the status line, the headers and a reader on
// the body, as they arrive on the wire.
func raw(t *testing.T, addr, path string) (string, string, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	_, _ = io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	r := bufio.NewReaderSize(conn, 1<<20)
	status, _ := r.ReadString('\n')
	var head strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil || line == "\r\n" {
			break
		}
		head.WriteString(strings.ToLower(line))
	}
	return status, head.String(), r
}

// "OnConnect may also send to the client or subscribe it to a Broker.
// Nothing reaches the connection before the response headers: what the
// client is given until then is written right after them."
func TestGreeted(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		news := sse.NewBroker(sse.BrokerConfig{})
		t.Cleanup(news.Close)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { events.Greeted(s, news) })
		status, head, r := raw(t, addr, "/live")
		if !strings.HasPrefix(status, "HTTP/1.1 200") || !strings.Contains(head, "content-type: text/event-stream") {
			t.Fatalf("%q %q", status, head)
		}
		s := &stream{r: chunked(r, head)}
		s.expect(t, "data: hello")
		for range 50 {
			if news.SubscriberCount() > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		news.Publish(sse.Event{Data: "news"})
		s.expect(t, "data: news")
	})
}

// chunked undoes a chunked body, so that the events can be read as lines.
func chunked(r *bufio.Reader, head string) *bufio.Reader {
	if !strings.Contains(head, "transfer-encoding: chunked") {
		return r
	}
	pr, pw := io.Pipe()
	go func() {
		for {
			size, err := r.ReadString('\n')
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			n, err := strconv.ParseInt(strings.TrimSpace(size), 16, 64)
			if err != nil || n == 0 {
				pw.CloseWithError(io.EOF)
				return
			}
			if _, err := io.CopyN(pw, r, n); err != nil {
				pw.CloseWithError(err)
				return
			}
			_, _ = r.ReadString('\n')
		}
	}()
	return bufio.NewReader(pr)
}

// "Until the headers are written the client is treated as one that reads
// nothing." A blocking Send holds up to 4 MiB and then returns
// ErrWaitBeforeDetach; ClientPolicyBlock on a full queue returns it at once;
// a queue under the default policy drops what does not fit; SendComment
// holds up to 64 MiB, then returns ErrStreamRefused and ends the stream.
func TestBeforeTheStart(t *testing.T) {
	event := strings.Repeat("x", 64<<10)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		type result struct {
			sent    int
			err     error
			dropped uint64
		}
		results := make(chan result, 1)
		var handled atomic.Int32 // Handler runs for /comments or /rejected
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/blocking", sse.New(sse.Config{
				OnConnect: func(c *celeris.Context, client *sse.Client) error {
					n := 0
					var err error
					for ; n < 200; n++ {
						if err = client.SendData(event); err != nil {
							break
						}
					}
					results <- result{sent: n, err: err}
					return nil
				},
				Handler: func(client *sse.Client) {},
			})).Async()
			s.GET("/block", sse.New(sse.Config{
				MaxQueueDepth: 2,
				OnSlowClient:  func(*sse.Client, sse.Event) sse.ClientPolicy { return sse.ClientPolicyBlock },
				OnConnect: func(c *celeris.Context, client *sse.Client) error {
					n := 0
					var err error
					for ; n < 5; n++ {
						if err = client.SendData("e"); err != nil {
							break
						}
					}
					results <- result{sent: n, err: err}
					return nil
				},
				Handler: func(client *sse.Client) {},
			})).Async()
			s.GET("/drop", sse.New(sse.Config{
				MaxQueueDepth: 2,
				OnConnect: func(c *celeris.Context, client *sse.Client) error {
					var err error
					for i := range 5 {
						if err = client.SendData(string(rune('a' + i))); err != nil {
							break
						}
					}
					results <- result{sent: 5, err: err, dropped: client.DroppedEvents()}
					return nil
				},
				Handler: func(client *sse.Client) {},
			})).Async()
			s.GET("/comments", sse.New(sse.Config{
				OnConnect: func(c *celeris.Context, client *sse.Client) error {
					n := 0
					var err error
					for ; n < 200; n++ {
						if err = client.SendComment(strings.Repeat("c", 1<<20)); err != nil {
							break
						}
					}
					results <- result{sent: n, err: err}
					return nil
				},
				Handler: func(client *sse.Client) { handled.Add(1) },
			})).Async()
			s.GET("/rejected", sse.New(sse.Config{
				OnConnect: func(c *celeris.Context, client *sse.Client) error {
					_ = client.SendData("held")
					return celeris.NewHTTPError(403, "no")
				},
				Handler: func(client *sse.Client) { handled.Add(1) },
			})).Async()
		})

		// A blocking Send: about 4 MiB taken, then ErrWaitBeforeDetach;
		// what was taken arrives.
		status, head, r := raw(t, addr, "/blocking")
		got := <-results
		if !errors.Is(got.err, celeris.ErrWaitBeforeDetach) || got.sent*len(event) > 4<<20 || got.sent*len(event) < 4<<20-len(event) {
			t.Errorf("blocking: %d taken, %v", got.sent, got.err)
		}
		if !strings.HasPrefix(status, "HTTP/1.1 200") || !strings.Contains(head, "text/event-stream") {
			t.Fatalf("blocking: %q %q", status, head)
		}
		s := &stream{r: chunked(r, head)}
		for i := range got.sent {
			if block, err := s.next(); err != nil || !strings.HasPrefix(block, "data: x") {
				t.Fatalf("blocking: event %d: %.40q %v", i, block, err)
			}
		}

		// ClientPolicyBlock on a full queue: ErrWaitBeforeDetach at once.
		raw(t, addr, "/block")
		got = <-results
		if got.sent != 2 || !errors.Is(got.err, celeris.ErrWaitBeforeDetach) {
			t.Errorf("block: %d taken, %v", got.sent, got.err)
		}

		// The default policy on a full queue: the rest is dropped and counted.
		_, head, r = raw(t, addr, "/drop")
		got = <-results
		if got.err != nil || got.dropped != 3 {
			t.Errorf("drop: %v, %d dropped", got.err, got.dropped)
		}
		s = &stream{r: chunked(r, head)}
		s.expect(t, "data: a", "data: b")

		// SendComment: about 64 MiB held, then ErrStreamRefused; the client
		// gets the headers and the end, and Handler does not run.
		status, head, r = raw(t, addr, "/comments")
		got = <-results
		if !errors.Is(got.err, celeris.ErrStreamRefused) || got.sent > 64 || got.sent < 63 {
			t.Errorf("comments: %d taken, %v", got.sent, got.err)
		}
		body, _ := io.ReadAll(chunked(r, head))
		if !strings.HasPrefix(status, "HTTP/1.1 200") || strings.Contains(string(body), "ccc") {
			t.Errorf("comments: %q, %d bytes of body", status, len(body))
		}

		// A rejection: what was held is dropped, and the rejection is the
		// response.
		if res := harness.Do(t, addr, "GET", "/rejected"); res.Status != 403 || strings.Contains(res.Body, "held") {
			t.Errorf("rejected: %d %q", res.Status, res.Body)
		}

		time.Sleep(100 * time.Millisecond)
		if n := handled.Load(); n != 0 {
			t.Errorf("Handler ran %d times for a stream that did not start", n)
		}
	})
}
