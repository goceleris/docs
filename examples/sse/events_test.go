package events_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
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

// A returning client gets the events after its Last-Event-ID, then the live ones.
func TestReplay(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var publish func(string)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { publish = events.Resume(s) })
		for i := range 3 {
			publish(fmt.Sprintf("item %d", i))
		}
		again := open(t, h1(), "http://"+addr+"/feed", "Last-Event-ID", "1")
		again.expect(t, "id: 2\ndata: item 1", "id: 3\ndata: item 2")
		publish("item 3")
		again.expect(t, "id: 4\ndata: item 3")
	})
}

// "Publish records each event and gives it the ID the store assigns, replacing
// any ID you set." "A store belongs to one Broker ... a returning client gets
// what was published to every subscriber."
func TestReplayIDReplacesEventID(t *testing.T) {
	broker := sse.NewBroker(sse.BrokerConfig{ReplayStore: sse.NewRingBuffer(10)})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
			defer broker.Subscribe(c)()
			<-c.Context().Done()
		}})).Async()
	})
	broker.Publish(sse.Event{ID: "mine", Data: "a"})
	broker.Publish(sse.Event{ID: "yours", Data: "b"})
	open(t, h1(), "http://"+addr+"/e", "Last-Event-ID", "0").expect(t, "id: 1\ndata: a", "id: 2\ndata: b")
}

// "Only the Broker is recorded. A client's own Send is not, and neither is
// PublishPrepared."
func TestSendAndPublishPreparedAreNotRecorded(t *testing.T) {
	broker := sse.NewBroker(sse.BrokerConfig{ReplayStore: sse.NewRingBuffer(10)})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
			defer broker.Subscribe(c)()
			<-c.Context().Done()
		}})).Async()
		s.GET("/own", sse.New(sse.Config{Handler: func(c *sse.Client) {
			defer broker.Subscribe(c)()
			_ = c.SendData("direct")
			<-c.Context().Done()
		}})).Async()
	})
	broker.Publish(sse.Event{Data: "a"})
	broker.PublishPrepared(sse.NewPreparedEvent(sse.Event{Data: "prepared"}))
	broker.Publish(sse.Event{Data: "b"})
	open(t, h1(), "http://"+addr+"/own").expect(t, "data: direct")
	returning := open(t, h1(), "http://"+addr+"/e", "Last-Event-ID", "0")
	broker.Publish(sse.Event{Data: "c"})
	returning.expect(t, "id: 1\ndata: a", "id: 2\ndata: b", "id: 3\ndata: c")
}

// "An ID the store does not know, such as one that has aged out, gives the
// client a fresh start with live events only."
func TestUnknownIDIsAFreshStart(t *testing.T) {
	for _, id := range []string{"1", "not-a-number"} {
		broker := sse.NewBroker(sse.BrokerConfig{ReplayStore: sse.NewRingBuffer(2)})
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
				defer broker.Subscribe(c)()
				<-c.Context().Done()
			}})).Async()
		})
		for _, data := range []string{"a", "b", "c", "d"} {
			broker.Publish(sse.Event{Data: data}) // the ring keeps the last two
		}
		returning := open(t, h1(), "http://"+addr+"/e", "Last-Event-ID", id)
		time.Sleep(300 * time.Millisecond) // a replay, if there were one, would be written by now
		broker.Publish(sse.Event{Data: "e"})
		returning.expect(t, "id: 5\ndata: e")
	}
}

// idReader reads the event IDs of a stream in the background.
type idReader struct{ ch chan int }

func readIDs(s *stream) *idReader {
	r := &idReader{make(chan int, 4096)}
	go func() {
		defer close(r.ch)
		for {
			block, err := s.next()
			if err != nil {
				return
			}
			for line := range strings.SplitSeq(block, "\n") {
				if v, ok := strings.CutPrefix(line, "id: "); ok {
					n, _ := strconv.Atoi(v)
					r.ch <- n
				}
			}
		}
	}()
	return r
}

// drain returns the IDs that arrive until the stream is quiet for the given time.
func (r *idReader) drain(quiet time.Duration) []int {
	var ids []int
	for {
		select {
		case n, ok := <-r.ch:
			if !ok {
				return ids
			}
			ids = append(ids, n)
		case <-time.After(quiet):
			return ids
		}
	}
}

func closeSlow(*sse.Client, *sse.PreparedEvent) sse.BrokerPolicy { return sse.BrokerPolicyClose }
func dropSlow(*sse.Client, *sse.PreparedEvent) sse.BrokerPolicy  { return sse.BrokerPolicyDrop }

// "A Broker with a ReplayStore and no OnSlowSubscriber closes a subscriber that
// cannot keep up. A client that has received an event reconnects with its last
// ID and is caught up from the store, so it loses nothing the store still
// holds." "Drop loses events: the next event a live client receives moves its
// last ID past the ones it missed, so no reconnect recovers them."
func TestSlowSubscriberAndReplay(t *testing.T) {
	const total = 400
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name     string
			policy   func(*sse.Client, *sse.PreparedEvent) sse.BrokerPolicy
			lossless bool
		}{{"default", nil, true}, {"close", closeSlow, true}, {"drop", dropSlow, false}} {
			t.Run(tc.name, func(t *testing.T) {
				broker := sse.NewBroker(sse.BrokerConfig{ReplayStore: sse.NewRingBuffer(1000), SubscriberBuffer: 2, OnSlowSubscriber: tc.policy})
				subscribed := make(chan struct{}, 1)
				addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
					s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
						defer broker.Subscribe(c)()
						subscribed <- struct{}{}
						<-c.Context().Done()
					}})).Async()
				})
				stream := open(t, h1(), "http://"+addr+"/e")
				select {
				case <-subscribed:
				case <-time.After(10 * time.Second):
					t.Fatal("the client did not subscribe")
				}
				broker.Publish(sse.Event{Data: "first"}) // so that the client has an ID to resume from
				block, err := stream.next()              // the client reads nothing more until the burst is over
				if err != nil || !strings.HasPrefix(block, "id: 1\n") {
					t.Fatalf("the first event: %q, %v", block, err)
				}
				big := strings.Repeat("x", 64<<10)
				for range total {
					broker.Publish(sse.Event{Data: big}) // the client reads nothing meanwhile
				}
				live := readIDs(stream)
				got := append([]int{1}, live.drain(1500*time.Millisecond)...)
				broker.Publish(sse.Event{Data: "after"}) // the next event the client can receive
				got = append(got, live.drain(1500*time.Millisecond)...)
				seen := map[int]bool{}
				for _, id := range got {
					seen[id] = true
				}
				last := got[len(got)-1]
				again := open(t, h1(), "http://"+addr+"/e", "Last-Event-ID", strconv.Itoa(last))
				for _, id := range readIDs(again).drain(1500 * time.Millisecond) {
					seen[id] = true
				}
				lost := 0
				for id := 1; id <= total+2; id++ {
					if !seen[id] {
						lost++
					}
				}
				if tc.lossless && lost != 0 {
					t.Errorf("Close lost %d events, the live client's last ID was %d", lost, last)
				}
				if tc.lossless && last >= total {
					t.Errorf("Close did not cut the slow subscriber: its last ID was %d", last)
				}
				if !tc.lossless && (lost == 0 || last != total+2) {
					t.Errorf("Drop: %d events lost, last ID %d, want some lost and %d", lost, last, total+2)
				}
			})
		}
	})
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

// "With a queue and OnSlowClient, the queue waits the same way, so a slow client
// fills it and the policy runs." "A Broker subscriber's queue waits the same
// way, so it fills for a slow client and OnSlowSubscriber runs." Over HTTP/2 on
// Std: the client opens the stream and reads nothing.
func TestSlowPoliciesOverHTTP2OnStd(t *testing.T) {
	event := strings.Repeat("x", 1<<20-8)
	waitFor := func(t *testing.T, n *atomic.Int32, what string) {
		t.Helper()
		for i := 0; n.Load() == 0; i++ {
			if i == 400 {
				t.Fatalf("%s never ran", what)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	client := func() *http.Client { return &http.Client{Transport: harness.H2C().Transport} }
	t.Run("OnSlowClient", func(t *testing.T) {
		var ran atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{
				MaxQueueDepth: 2,
				OnSlowClient: func(*sse.Client, sse.Event) sse.ClientPolicy {
					ran.Add(1)
					return sse.ClientPolicyDrop
				},
				Handler: func(c *sse.Client) {
					for range 200 {
						if c.SendData(event) != nil {
							return
						}
						time.Sleep(5 * time.Millisecond) // a writer that is not blocked keeps up
					}
					<-c.Context().Done()
				},
			}))
		})
		res, err := client().Get("http://" + addr + "/e")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.ProtoMajor != 2 {
			t.Fatalf("the stream is %s, want HTTP/2", res.Proto)
		}
		waitFor(t, &ran, "OnSlowClient") // the client has read nothing
	})
	t.Run("OnSlowSubscriber", func(t *testing.T) {
		var ran atomic.Int32
		broker := sse.NewBroker(sse.BrokerConfig{
			SubscriberBuffer: 2,
			OnSlowSubscriber: func(*sse.Client, *sse.PreparedEvent) sse.BrokerPolicy {
				ran.Add(1)
				return sse.BrokerPolicyDrop
			},
		})
		t.Cleanup(broker.Close)
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
			s.GET("/e", sse.New(sse.Config{Handler: func(c *sse.Client) {
				defer broker.Subscribe(c)()
				<-c.Context().Done()
			}}))
		})
		res, err := client().Get("http://" + addr + "/e")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		for i := 0; broker.SubscriberCount() == 0; i++ {
			if i == 200 {
				t.Fatal("no subscriber")
			}
			time.Sleep(25 * time.Millisecond)
		}
		for range 200 {
			broker.Publish(sse.Event{Data: event})
			time.Sleep(5 * time.Millisecond)
		}
		waitFor(t, &ran, "OnSlowSubscriber")
	})
}
