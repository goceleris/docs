package events_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/sse"
	"github.com/goceleris/docs/examples/harness"
	events "github.com/goceleris/docs/examples/sse"
)

type stream struct {
	res    *http.Response
	r      *bufio.Reader
	cancel context.CancelFunc
}

func open(t *testing.T, client *http.Client, url string, header ...string) *stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	client.Timeout = 0
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return &stream{res, bufio.NewReader(res.Body), cancel}
}

// next returns the next block of the stream, without its blank line.
func (s *stream) next() (string, error) {
	var block strings.Builder
	for {
		line, err := s.r.ReadString('\n')
		if err != nil {
			return block.String(), err
		}
		if line == "\n" {
			return block.String(), nil
		}
		block.WriteString(line)
	}
}

func (s *stream) expect(t *testing.T, want ...string) {
	t.Helper()
	for _, w := range want {
		got, err := s.next()
		if err != nil || !strings.Contains(got, w) {
			t.Fatalf("got %q %v, want %q", got, err, w)
		}
	}
}

func h1() *http.Client { return &http.Client{Transport: &http.Transport{DisableKeepAlives: true}} }

// Events arrive as they are sent, over HTTP/1.1 and HTTP/2, with the stream
// headers.
func TestClock(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { events.Clock(s, 50*time.Millisecond) })
		for _, client := range []*http.Client{h1(), harness.H2C()} {
			s := open(t, client, "http://"+addr+"/events")
			h := s.res.Header
			if s.res.StatusCode != 200 || h.Get("content-type") != "text/event-stream" || h.Get("cache-control") != "no-cache" || h.Get("x-accel-buffering") != "no" {
				t.Errorf("%d %v", s.res.StatusCode, h)
			}
			s.expect(t, "event: time\ndata: 20", "data: 20")
			s.cancel()
		}
	})
}

// "Context is cancelled when the client goes away."
func TestDisconnect(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		gone := make(chan struct{}, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{
				HeartbeatInterval: 100 * time.Millisecond,
				Handler: func(c *sse.Client) {
					_ = c.SendData("hi")
					<-c.Context().Done()
					gone <- struct{}{}
				},
			})).Async()
		})
		s := open(t, h1(), "http://"+addr+"/e")
		s.expect(t, "data: hi")
		s.cancel()
		select {
		case <-gone:
		case <-time.After(5 * time.Second):
			t.Error("the context was not cancelled")
		}
	})
}

// Heartbeats, the retry field, and the stream ending when Handler returns.
func TestHeartbeatRetryAndReturn(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{
				HeartbeatInterval: 100 * time.Millisecond,
				RetryInterval:     1500,
				Handler:           func(c *sse.Client) { time.Sleep(350 * time.Millisecond) },
			})).Async()
		})
		s := open(t, h1(), "http://"+addr+"/e")
		body, err := io.ReadAll(s.r)
		if err != nil || !strings.HasPrefix(string(body), "retry: 1500\n\n") || strings.Count(string(body), ": heartbeat") < 2 {
			t.Errorf("%q %v", body, err)
		}
	})
}

// "An error from OnConnect is the response, and Handler does not run."
func TestGuarded(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, events.Guarded)
		if got := harness.Do(t, addr, "GET", "/private"); got.Status != 401 || got.Body != "no token" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
		s := open(t, h1(), "http://"+addr+"/private?token=secret")
		s.expect(t, "data: welcome")
		if got := harness.Do(t, addr, "HEAD", "/private?token=secret"); got.Status != 200 || got.Body != "" {
			t.Errorf("HEAD: %d %q", got.Status, got.Body)
		}
	})
}

func TestBroker(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var publish func(string)
		var broker *sse.Broker
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { publish, broker = events.News(s) })
		a, b := open(t, h1(), "http://"+addr+"/news"), open(t, h1(), "http://"+addr+"/news")
		for range 100 {
			if broker.SubscriberCount() == 2 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		publish("first")
		a.expect(t, "data: first")
		b.expect(t, "data: first")
	})
}

// A returning client gets the events after its Last-Event-ID.
func TestReplay(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		items := func(context.Context) <-chan string {
			ch := make(chan string, 3)
			ch <- "item 0"
			ch <- "item 1"
			ch <- "item 2"
			close(ch)
			return ch
		}
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { events.Resume(s, items) })
		first := open(t, h1(), "http://"+addr+"/feed")
		first.expect(t, "id: 1\ndata: item 0", "id: 2\ndata: item 1", "id: 3\ndata: item 2")
		first.cancel()
		again := open(t, h1(), "http://"+addr+"/feed", "Last-Event-ID", "1")
		again.expect(t, "id: 2\ndata: item 1", "id: 3\ndata: item 2")
	})
}

// "Events published through a Broker are not stored." The first event the
// client's own Send stores gets id 1, although a Broker event went before it.
func TestBrokerIsNotStored(t *testing.T) {
	broker := sse.NewBroker(sse.BrokerConfig{})
	ready, received := make(chan struct{}, 1), make(chan struct{})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/e", sse.New(sse.Config{ReplayStore: sse.NewRingBuffer(10), Handler: func(c *sse.Client) {
			defer broker.Subscribe(c)()
			ready <- struct{}{}
			<-received
			_ = c.SendData("direct")
			<-c.Context().Done()
		}})).Async()
	})
	s := open(t, h1(), "http://"+addr+"/e")
	<-ready
	broker.Publish(sse.Event{Data: "broadcast"})
	s.expect(t, "data: broadcast")
	close(received)
	s.expect(t, "id: 1\ndata: direct")
}

// "Without Async, a stream over HTTP/2 on the Linux engines is refused."
func TestHTTP2WithoutAsync(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) { _ = c.SendData("hi") }}))
		})
		s := open(t, harness.H2C(), "http://"+addr+"/e")
		want := 500
		if e == celeris.Std {
			want = 200
		}
		if s.res.StatusCode != want {
			t.Errorf("%d, want %d", s.res.StatusCode, want)
		}
		if h := open(t, h1(), "http://"+addr+"/e"); h.res.StatusCode != 200 {
			t.Errorf("HTTP/1.1: %d", h.res.StatusCode)
		}
	})
}

// A ReplayStore is one log for the route: a client that asks for it gets what
// was sent to other clients.
func TestReplayIsShared(t *testing.T) {
	var n atomic.Int32
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/e", sse.New(sse.Config{ReplayStore: sse.NewRingBuffer(10), Handler: func(c *sse.Client) {
			_ = c.SendData(fmt.Sprintf("for client %d", n.Add(1)))
		}}))
	})
	open(t, h1(), "http://"+addr+"/e").expect(t, "data: for client 1")
	second := open(t, h1(), "http://"+addr+"/e", "Last-Event-ID", "0")
	second.expect(t, "data: for client 1")
}

// "Send returns an error once the stream has ended, and may be called from
// several goroutines."
func TestSend(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		after := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
				var wg sync.WaitGroup
				for range 10 {
					wg.Go(func() {
						for range 10 {
							_ = c.SendData("x")
						}
					})
				}
				wg.Wait()
				_ = c.Close()
				after <- c.SendData("late")
			}})).Async()
		})
		s := open(t, h1(), "http://"+addr+"/e")
		for range 100 {
			if got, err := s.next(); got != "data: x\n" || err != nil {
				t.Fatalf("%q %v", got, err)
			}
		}
		if err := <-after; err == nil {
			t.Error("Send after Close returned nil")
		}
	})
}

// "Send without a queue paces itself, so a slow client gets every event (96 MiB)."
func TestPacedSlowClient(t *testing.T) {
	const n = 96
	event := strings.Repeat("x", 1<<20-8)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { events.Feed(s, event, n) })
		res, err := h1().Get("http://" + addr + "/feed")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		r := bufio.NewReaderSize(res.Body, 64<<10)
		got := 0
		for {
			line, err := r.ReadString('\n')
			if strings.HasPrefix(line, "data: ") {
				got++
			}
			if err != nil || got == n {
				break
			}
			time.Sleep(30 * time.Millisecond) // a slow reader: about 3 s for all of it
		}
		if got != n {
			t.Errorf("%d of %d events", got, n)
		}
	})
}

// "A Broker subscriber's queue waits for a slow client and then drops, so the
// subscriber is not cut at 64 MiB: an event published once the client has
// caught up still arrives."
func TestBrokerSlowSubscriber(t *testing.T) {
	event := strings.Repeat("x", 1<<20-8)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		broker := sse.NewBroker(sse.BrokerConfig{})
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
				defer broker.Subscribe(c)()
				<-c.Context().Done()
			}})).Async()
		})
		res, err := h1().Get("http://" + addr + "/e")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		for i := 0; broker.SubscriberCount() == 0; i++ {
			if i == 100 {
				t.Fatal("no subscriber")
			}
			time.Sleep(20 * time.Millisecond)
		}
		for range 96 {
			broker.Publish(sse.Event{Data: event})
		}
		last := make(chan bool, 1)
		go func() {
			r := bufio.NewReaderSize(res.Body, 64<<10)
			for {
				line, err := r.ReadString('\n')
				if line == "data: last\n" {
					last <- true
					return
				}
				if err != nil {
					last <- false
					return
				}
				if strings.HasPrefix(line, "data: x") {
					time.Sleep(30 * time.Millisecond) // a slow reader
				}
			}
		}()
		time.Sleep(4 * time.Second) // the client catches up with what was kept
		broker.Publish(sse.Event{Data: "last"})
		select {
		case ok := <-last:
			if !ok {
				t.Errorf("the stream ended before the last event; dropped %d", broker.DroppedEvents())
			}
		case <-time.After(20 * time.Second):
			t.Errorf("no last event; dropped %d", broker.DroppedEvents())
		}
		t.Logf("%s: dropped %d", e, broker.DroppedEvents())
	})
}
