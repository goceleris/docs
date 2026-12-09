package chat_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"sync"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/websocket"
	"github.com/goceleris/docs/examples/harness"
	chat "github.com/goceleris/docs/examples/websocket"
)

func dial(t *testing.T, addr, target string, header ...string) *harness.WS {
	t.Helper()
	ws, res := harness.DialWS(t, addr, target, header...)
	if ws == nil {
		t.Fatalf("%s: %d", target, res.StatusCode)
	}
	return ws
}

func expect(t *testing.T, ws *harness.WS, opcode byte, payload string) {
	t.Helper()
	op, got, err := ws.Read()
	if err != nil || op != opcode || string(got) != payload {
		t.Fatalf("got %d %q %v, want %d %q", op, got, err, opcode, payload)
	}
}

func TestEcho(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, chat.Echo)
		ws := dial(t, addr, "/ws")
		for _, msg := range []string{"one", "two"} {
			if err := ws.Send(harness.Text, []byte(msg)); err != nil {
				t.Fatal(err)
			}
			expect(t, ws, harness.Text, msg)
		}
		// A ping is answered without the handler doing anything.
		_ = ws.Send(harness.Ping, []byte("p"))
		expect(t, ws, harness.Pong, "p")
		// A request that is no upgrade goes past the middleware.
		if got := harness.Do(t, addr, "GET", "/ws"); got.Status != 200 || got.Body != "" {
			t.Errorf("plain GET: %d %q", got.Status, got.Body)
		}
	})
}

func TestHandlerReturnCloses(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", websocket.New(websocket.Config{Handler: func(*websocket.Conn) {}}))
		})
		ws := dial(t, addr, "/")
		op, _, err := ws.Read()
		if err == nil && op != harness.Close {
			t.Errorf("frame %d", op)
		}
		if _, _, err := ws.Read(); !errors.Is(err, io.EOF) {
			t.Logf("after the close frame: %v", err)
		}
	})
}

// The default accepts the same origin, or none on plain HTTP.
func TestOrigin(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			chat.Echo(s)
			chat.Origins(s)
		})
		for _, c := range []struct {
			target, header string
			ok             bool
		}{
			{"/ws", "", true},
			{"/ws", "Origin: http://example.test", true},
			{"/ws", "Origin: http://evil.example", false},
			{"/feed", "Origin: https://app.example.com", true},
			{"/feed", "Origin: http://example.test", false},
		} {
			var header []string
			if c.header != "" {
				header = []string{c.header}
			}
			ws, res := harness.DialWS(t, addr, c.target, header...)
			if (ws != nil) != c.ok || !c.ok && res.StatusCode != 403 {
				t.Errorf("%s %q: %d", c.target, c.header, res.StatusCode)
			}
		}
	})
}

// "Any number of goroutines may write."
func TestConcurrentWrites(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", websocket.New(websocket.Config{Handler: func(c *websocket.Conn) {
				var wg sync.WaitGroup
				for range 20 {
					wg.Go(func() {
						for range 20 {
							_ = c.WriteText(bytes.Repeat([]byte("x"), 100))
						}
					})
				}
				wg.Wait()
				_, _, _ = c.ReadMessage()
			}}))
		})
		ws := dial(t, addr, "/")
		for range 400 {
			expect(t, ws, harness.Text, string(bytes.Repeat([]byte("x"), 100)))
		}
	})
}

// "IdleTimeout closes a connection that sends nothing for that long."
// "SetReadDeadline does nothing on the Linux engines."
func TestIdleAndDeadline(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		result := make(chan time.Duration, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/idle", websocket.New(websocket.Config{IdleTimeout: time.Second, Handler: func(c *websocket.Conn) {
				start := time.Now()
				_, _, _ = c.ReadMessage()
				result <- time.Since(start)
			}}))
			s.GET("/deadline", websocket.New(websocket.Config{Handler: func(c *websocket.Conn) {
				start := time.Now()
				if err := c.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
					t.Error(err)
				}
				_, _, _ = c.ReadMessage()
				result <- time.Since(start)
			}}))
		})
		dial(t, addr, "/idle")
		select {
		case took := <-result:
			if took < 800*time.Millisecond || took > 5*time.Second {
				t.Errorf("idle connection read returned after %v", took)
			}
		case <-time.After(6 * time.Second):
			t.Error("IdleTimeout did not close the connection")
		}
		ws := dial(t, addr, "/deadline")
		select {
		case took := <-result:
			if e != celeris.Std {
				t.Errorf("the deadline ended the read after %v", took)
			}
		case <-time.After(1500 * time.Millisecond):
			if e == celeris.Std {
				t.Error("the deadline did not end the read")
			}
			_ = ws.Conn.Close()
			<-result
		}
	})
}

func TestRoom(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var room *websocket.Hub
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { room = chat.Room(s) })
		a, b := dial(t, addr, "/room"), dial(t, addr, "/room")
		for range 100 {
			if room.Len() == 2 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		_ = a.Send(harness.Text, []byte("hi"))
		expect(t, a, harness.Text, "hi")
		expect(t, b, harness.Text, "hi")
	})
}

// "ReadLimit is the largest message."
func TestReadLimit(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		got := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", websocket.New(websocket.Config{ReadLimit: 10, Handler: func(c *websocket.Conn) {
				_, _, err := c.ReadMessage()
				got <- err
			}}))
		})
		ws := dial(t, addr, "/")
		_ = ws.Send(harness.Text, bytes.Repeat([]byte("x"), 11))
		select {
		case err := <-got:
			if err == nil {
				t.Error("an oversize message was read")
			}
		case <-time.After(3 * time.Second):
			t.Error("no result")
		}
	})
}

// "GCPercent is applied when the server starts and put back when it stops."
func TestGCPercent(t *testing.T) {
	read := func() int { v := debug.SetGCPercent(100); debug.SetGCPercent(v); return v }
	before := read()
	cfg := chat.Tune() // as printed: the default engine
	t.Run("running", func(t *testing.T) {
		harness.Start(t, cfg, func(*celeris.Server) {})
		if got := read(); got != 400 {
			t.Errorf("while running: %d", got)
		}
	})
	for range 100 {
		if read() == before {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("after: %d, was %d", read(), before)
}

// "A message is written whole, so messages from different goroutines never mix."
func TestConcurrentWritersDoNotMix(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", websocket.New(websocket.Config{Handler: func(c *websocket.Conn) {
				var wg sync.WaitGroup
				for i := range 8 {
					wg.Go(func() {
						for range 25 {
							_ = c.WriteBinary(bytes.Repeat([]byte{byte('a' + i)}, 64<<10))
						}
					})
				}
				wg.Wait()
				_, _, _ = c.ReadMessage()
			}}))
		})
		ws := dial(t, addr, "/")
		for n := range 200 {
			op, got, err := ws.Read()
			if err != nil || op != 2 || len(got) != 64<<10 || len(bytes.Trim(got, string(got[:1]))) != 0 {
				t.Fatalf("message %d: opcode %d, %d bytes, %v", n, op, len(got), err)
			}
		}
	})
}

// "A pinging client and a writing handler do not disturb each other": the
// pooled write buffer case, on every engine.
func TestPingsWhileWriting(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", websocket.New(websocket.Config{WriteBufferPool: &bufferPool{}, Handler: func(c *websocket.Conn) {
				for range 200 {
					_ = c.WriteText([]byte("x"))
				}
				_, _, _ = c.ReadMessage()
			}}))
		})
		ws := dial(t, addr, "/")
		for range 50 {
			_ = ws.Send(harness.Ping, []byte("p"))
		}
		texts, pongs := 0, 0
		for texts < 200 || pongs < 50 {
			op, _, err := ws.Read()
			if err != nil {
				t.Fatalf("after %d texts and %d pongs: %v", texts, pongs, err)
			}
			switch op {
			case harness.Text:
				texts++
			case harness.Pong:
				pongs++
			}
		}
	})
}

// "Only one writer from NextWriter can be open at a time. A second NextWriter
// returns an error, and so does WriteMessage until the first writer is closed."
func TestNextWriterOneAtATime(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", websocket.New(websocket.Config{Handler: func(c *websocket.Conn) {
				first, err := c.NextWriter(websocket.TextMessage)
				if err != nil {
					return
				}
				_, second := c.NextWriter(websocket.TextMessage)
				whole := c.WriteText([]byte("whole"))
				_, _ = first.Write([]byte("in pieces"))
				_ = first.Close()
				after := c.WriteText([]byte("after"))
				_ = c.WriteText([]byte(fmt.Sprintf("second=%t whole=%t after=%t", second != nil, whole != nil, after == nil)))
			}}))
		})
		ws := dial(t, addr, "/")
		expect(t, ws, harness.Text, "in pieces") // the first fragment
		expect(t, ws, 0, "")                     // Close ends the message
		expect(t, ws, harness.Text, "after")
		expect(t, ws, harness.Text, "second=true whole=true after=true")
	})
}

// bufferPool is the smallest BufferPool.
type bufferPool struct{ p sync.Pool }

func (b *bufferPool) Get(dst io.Writer) *bufio.Writer {
	if w, ok := b.p.Get().(*bufio.Writer); ok {
		w.Reset(dst)
		return w
	}
	return bufio.NewWriterSize(dst, 4096)
}

func (b *bufferPool) Put(w *bufio.Writer) { b.p.Put(w) }

// "On a native engine a client that stops reading is cut off once 64 MiB are
// unsent. The next write returns an error that matches websocket.ErrWriteClosed
// and celeris.ErrStreamRefused."
func TestRefusedWrite(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			result := make(chan error, 1)
			var sent int
			addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
				s.GET("/ws", websocket.New(websocket.Config{
					Handler: func(c *websocket.Conn) {
						msg := make([]byte, 1<<20)
						for range 512 {
							if err := c.WriteMessage(websocket.BinaryMessage, msg); err != nil {
								result <- err
								return
							}
							sent++
						}
						result <- nil
					},
				}))
			})
			dial(t, addr, "/ws") // and never read
			select {
			case err := <-result:
				if !errors.Is(err, websocket.ErrWriteClosed) || !errors.Is(err, celeris.ErrStreamRefused) {
					t.Fatalf("after %d MiB: %v", sent, err)
				}
				if sent < 64 {
					t.Errorf("refused after %d MiB", sent)
				}
				t.Logf("refused after %d MiB", sent)
			case <-time.After(60 * time.Second):
				t.Fatal("no write was refused")
			}
		})
	}
}
