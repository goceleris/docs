package configuration_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// silentFor connects to addr, sends nothing, and reports how long the server
// took to end the connection: the time from the end of the connect to the read
// that returned an error, the bytes read on the way (a server may answer before
// it closes), and that error.
func silentFor(t *testing.T, addr string) (time.Duration, int, error) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	start := time.Now()
	_ = conn.SetReadDeadline(start.Add(8 * time.Second))
	buf := make([]byte, 4096)
	got := 0
	for {
		n, err := conn.Read(buf)
		got += n
		if err != nil {
			return time.Since(start), got, err
		}
	}
}

// "A connection that connects and sends nothing is first seen by the engine
// about one second after the connect (TCP_DEFER_ACCEPT, on by default) on epoll,
// io_uring and adaptive, so with a ReadHeaderTimeout of 1 s it is closed about
// 2 s after it connected; with DisableDeferAccept it is closed at about 1 s, and
// on std at about 1 s."
func TestSilentConnectionIsHeldBeforeReadHeaderTimeout(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		native := e != celeris.Std
		for _, tc := range []struct {
			name     string
			disable  bool
			lo, hi   time.Duration
			expected string
		}{
			// The deferral is 1.00 to 1.07 s, and ReadHeaderTimeout runs from the
			// engine's accept: about 2 s in all. The window is wide for a loaded
			// container.
			{"default", false, 1600 * time.Millisecond, 3000 * time.Millisecond, "about 2 s"},
			{"DisableDeferAccept", true, 700 * time.Millisecond, 1700 * time.Millisecond, "about 1 s"},
		} {
			lo, hi := tc.lo, tc.hi
			if !native {
				// std counts from the handshake, and has no deferral to switch off.
				lo, hi = 700*time.Millisecond, 1700*time.Millisecond
			}
			t.Run(tc.name, func(t *testing.T) {
				addr := harness.Start(t, celeris.Config{
					Engine:             e,
					ReadHeaderTimeout:  time.Second,
					DisableDeferAccept: tc.disable,
				}, func(s *celeris.Server) { s.GET("/", ok) })
				took, got, err := silentFor(t, addr)
				t.Logf("PROBE silent-connection engine=%s disable_defer_accept=%v read_header_timeout=1s closed_after=%v bytes=%d err=%v window=[%v,%v]",
					e, tc.disable, took.Round(time.Millisecond), got, err, lo, hi)
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					t.Fatalf("%s: the server had not closed a silent connection after %v", e, took)
				}
				if took < lo || took > hi {
					t.Errorf("%s defer-accept-disabled=%v: a silent connection was closed %v after it connected, want %s, in [%v, %v]",
						e, tc.disable, took.Round(time.Millisecond), tc.expected, lo, hi)
				}
			})
		}
	})
}

// startFails starts a server with the Config and reports the error Start
// returned, or started if the server was still up after 5 s.
func startFails(e celeris.EngineType, d time.Duration) (err error, started bool) {
	s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", SocketBusyPoll: d})
	s.GET("/", ok)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.StartWithContext(ctx) }()
	select {
	case err := <-done:
		return err, false
	case <-time.After(5 * time.Second):
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
		return nil, true
	}
}

// "SocketBusyPoll is 0 (off) or at least one microsecond, up to 2147483647
// microseconds: a negative value, or one under a microsecond, is a configuration
// error and the server does not start."
//
// The check is the same Validate every engine runs before it starts anything
// (the std engine ignores the option when it serves, not when it validates), so
// std refuses the same values. Start returns the error; nothing listens.
func TestSocketBusyPollRange(t *testing.T) {
	const most = 2147483647 * time.Microsecond
	refused := []struct {
		name string
		d    time.Duration
	}{
		{"-1ns", -1},
		{"-1us", -time.Microsecond},
		{"500ns", 500 * time.Nanosecond},
		{"1ns", time.Nanosecond},
		{"2147483648us", most + time.Microsecond},
	}
	served := []struct {
		name string
		d    time.Duration
	}{
		{"0", 0},
		{"1us", time.Microsecond},
		{"1.5us", 1500 * time.Nanosecond}, // the fraction is dropped
		{"50us", 50 * time.Microsecond},
		{"2147483647us", most},
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range refused {
			t.Run("refused "+tc.name, func(t *testing.T) {
				err, started := startFails(e, tc.d)
				t.Logf("PROBE busy-poll engine=%s value=%v refused=%v started=%v err=%v", e, tc.d, err != nil, started, err)
				if started || err == nil {
					t.Fatalf("%s: SocketBusyPoll %v: the server started (err %v)", e, tc.d, err)
				}
				if !strings.Contains(err.Error(), "socketBusyPoll") {
					t.Errorf("%s: SocketBusyPoll %v: the error does not name socketBusyPoll: %v", e, tc.d, err)
				}
			})
		}
		for _, tc := range served {
			t.Run("starts "+tc.name, func(t *testing.T) {
				addr := harness.Start(t, celeris.Config{Engine: e, SocketBusyPoll: tc.d}, func(s *celeris.Server) { s.GET("/", ok) })
				got := harness.Do(t, addr, "GET", "/").Status
				t.Logf("PROBE busy-poll engine=%s value=%v started=true status=%d", e, tc.d, got)
				if got != 204 {
					t.Errorf("%s: SocketBusyPoll %v: GET / answered %d, want 204", e, tc.d, got)
				}
			})
		}
	})
}

// rawH2 is a client that speaks HTTP/2 over cleartext by hand, one frame at a
// time, so that a test sends exactly the frames it means to and nothing else.
type rawH2 struct {
	t    *testing.T
	conn net.Conn
	fr   *http2.Framer
	addr string
	dec  *hpack.Decoder
	wmu  sync.Mutex // the framer does not take concurrent writes: a pinger, the test
	t0   time.Time  // the start of the clock a test measures from
}

// dialRawH2 connects, writes the preface and an empty SETTINGS, and takes the
// server's SETTINGS and acknowledges them, so that no frame of the client's
// lands between a HEADERS and a CONTINUATION later.
func dialRawH2(t *testing.T, addr string) *rawH2 {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	c := &rawH2{t: t, conn: conn, fr: http2.NewFramer(conn, conn), addr: addr, dec: hpack.NewDecoder(4096, nil)}
	if _, err := conn.Write([]byte(http2.ClientPreface)); err != nil {
		t.Fatal(err)
	}
	if err := c.fr.WriteSettings(); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		f, err := c.fr.ReadFrame()
		if err != nil {
			t.Fatalf("no SETTINGS from the server: %v", err)
		}
		if sf, ok := f.(*http2.SettingsFrame); ok && !sf.IsAck() {
			if err := c.fr.WriteSettingsAck(); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	c.t0 = time.Now()
	return c
}

// headers writes a HEADERS frame for stream id. endStream false leaves the
// request open for a body; endHeaders false leaves the header block open for a
// CONTINUATION. It starts the clock.
func (c *rawH2) headers(id uint32, method, path string, endStream, endHeaders bool) {
	c.t.Helper()
	var hb bytes.Buffer
	enc := hpack.NewEncoder(&hb)
	for _, f := range [][2]string{{":method", method}, {":scheme", "http"}, {":authority", c.addr}, {":path", path}} {
		_ = enc.WriteField(hpack.HeaderField{Name: f[0], Value: f[1]})
	}
	c.wmu.Lock()
	err := c.fr.WriteHeaders(http2.HeadersFrameParam{StreamID: id, BlockFragment: hb.Bytes(), EndStream: endStream, EndHeaders: endHeaders})
	c.wmu.Unlock()
	if err != nil {
		c.t.Fatal(err)
	}
	c.t0 = time.Now()
}

// every runs write every d until the returned stop is called.
func (c *rawH2) every(d time.Duration, write func(fr *http2.Framer)) (stop func()) {
	quit := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		tk := time.NewTicker(d)
		defer tk.Stop()
		for {
			select {
			case <-quit:
				return
			case <-tk.C:
				c.wmu.Lock()
				write(c.fr)
				c.wmu.Unlock()
			}
		}
	}()
	return func() { close(quit); <-done }
}

// h2Outcome is what the client saw of one stream and of its connection.
type h2Outcome struct {
	status   string        // :status of the HEADERS of the stream, "" if none
	statusAt time.Duration // since c.t0
	reset    bool          // RST_STREAM on the stream
	code     http2.ErrCode // its code
	resetAt  time.Duration
	goAway   bool // a GOAWAY
	goAwayAt time.Duration
	goCode   http2.ErrCode
	eof      bool // the connection ended
	eofAt    time.Duration
	open     bool // nothing ended it before the wait did
}

func (o h2Outcome) String() string {
	r := func(d time.Duration) time.Duration { return d.Round(time.Millisecond) }
	return "status=" + o.status + "@" + r(o.statusAt).String() +
		" rst=" + o.code.String() + "/" + boolS(o.reset) + "@" + r(o.resetAt).String() +
		" goaway=" + o.goCode.String() + "/" + boolS(o.goAway) + "@" + r(o.goAwayAt).String() +
		" eof=" + boolS(o.eof) + "@" + r(o.eofAt).String() + " open=" + boolS(o.open)
}

func boolS(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// await reads frames until stream id is reset (id != 0), a GOAWAY arrives, the
// connection ends, or within has passed since c.t0. It writes nothing. After a
// GOAWAY it waits up to a second more, to see the connection end.
func (c *rawH2) await(id uint32, within time.Duration) h2Outcome {
	c.t.Helper()
	var o h2Outcome
	_ = c.conn.SetReadDeadline(c.t0.Add(within))
	for {
		f, err := c.fr.ReadFrame()
		at := time.Since(c.t0)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				o.open = !o.goAway
				return o
			}
			o.eof, o.eofAt = true, at
			return o
		}
		switch f := f.(type) {
		case *http2.HeadersFrame:
			if f.StreamID == id && o.status == "" {
				if fields, derr := c.dec.DecodeFull(f.HeaderBlockFragment()); derr == nil {
					for _, h := range fields {
						if h.Name == ":status" {
							o.status, o.statusAt = h.Value, at
						}
					}
				}
			}
		case *http2.RSTStreamFrame:
			if id != 0 && f.StreamID == id {
				o.reset, o.code, o.resetAt = true, f.ErrCode, at
				return o
			}
		case *http2.GoAwayFrame:
			if !o.goAway {
				o.goAway, o.goCode, o.goAwayAt = true, f.ErrCode, at
				_ = c.conn.SetReadDeadline(time.Now().Add(time.Second))
			}
		}
	}
}

// "On HTTP/2 on the native engines ReadTimeout bounds each request from its
// HEADERS: a request that is not whole by then is answered 408 and its stream
// reset with RST_STREAM(NO_ERROR), and a DATA frame or a PING does not move the
// deadline. ReadHeaderTimeout bounds a header block: one that is not complete in
// time ends the connection with GOAWAY(ENHANCE_YOUR_CALM). IdleTimeout closes a
// connection with no stream open, and a PING does not keep it open."
func TestHTTP2TimeoutsOnTheNativeEngines(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the native engines run on Linux only")
	}
	register := func(s *celeris.Server) {
		s.GET("/", ok)
		s.POST("/", ok)
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			t.Skip("the sentences are about the native engines")
		}
		// (a) ReadTimeout 1 s, IdleTimeout off so that only the request's own
		// deadline is in play. The request is a POST whose body never comes.
		for _, tc := range []struct {
			name string
			keep bool // send a DATA byte and a PING every 200 ms
		}{
			{"ReadTimeout silent", false},
			{"ReadTimeout with DATA and PING", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				addr := harness.Start(t, celeris.Config{Engine: e, Protocol: celeris.H2C, ReadTimeout: time.Second, IdleTimeout: -1}, register)
				c := dialRawH2(t, addr)
				c.headers(1, "POST", "/", false, true)
				if tc.keep {
					stop := c.every(200*time.Millisecond, func(fr *http2.Framer) {
						_ = fr.WriteData(1, false, []byte{'x'})
						_ = fr.WritePing(false, [8]byte{'p', 'r', 'o', 'b', 'e'})
					})
					defer stop()
				}
				o := c.await(1, 6*time.Second)
				t.Logf("PROBE h2-read-timeout engine=%s read_timeout=1s keep_sending=%v %s", e, tc.keep, o)
				if o.eof || o.goAway || !o.reset {
					t.Fatalf("%s: want the stream answered and reset with the connection open, got %s", e, o)
				}
				if o.status != "408" {
					t.Errorf("%s: the answer was %q, want 408", e, o.status)
				}
				if o.statusAt > o.resetAt {
					t.Errorf("%s: the 408 came at %v, after the RST_STREAM at %v", e, o.statusAt, o.resetAt)
				}
				if o.code != http2.ErrCodeNo {
					t.Errorf("%s: RST_STREAM code %v, want NO_ERROR", e, o.code)
				}
				if o.resetAt < 700*time.Millisecond || o.resetAt > 3*time.Second {
					t.Errorf("%s: the stream was reset %v after its HEADERS, want about 1 s, in [0.7 s, 3 s]", e, o.resetAt.Round(time.Millisecond))
				}
			})
		}

		// (b) ReadHeaderTimeout 1 s: a HEADERS frame without END_HEADERS and no
		// CONTINUATION after it. The client writes nothing else, not even a
		// reply to a server frame: a frame between the two would be a protocol
		// error of its own.
		t.Run("ReadHeaderTimeout", func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e, Protocol: celeris.H2C, ReadHeaderTimeout: time.Second}, register)
			c := dialRawH2(t, addr)
			c.headers(1, "GET", "/", true, false)
			o := c.await(0, 6*time.Second)
			t.Logf("PROBE h2-read-header-timeout engine=%s read_header_timeout=1s %s", e, o)
			if !o.goAway {
				t.Fatalf("%s: want GOAWAY(ENHANCE_YOUR_CALM) for a header block left open, got %s", e, o)
			}
			if o.goCode != http2.ErrCodeEnhanceYourCalm {
				t.Errorf("%s: GOAWAY code %v, want ENHANCE_YOUR_CALM", e, o.goCode)
			}
			if o.goAwayAt < 700*time.Millisecond || o.goAwayAt > 4*time.Second {
				t.Errorf("%s: GOAWAY %v after the HEADERS, want about 1 s, in [0.7 s, 4 s]", e, o.goAwayAt.Round(time.Millisecond))
			}
		})

		// (c) IdleTimeout 1 s, no stream ever opened, a PING every 200 ms for 3 s.
		t.Run("IdleTimeout with PING", func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e, Protocol: celeris.H2C, IdleTimeout: time.Second}, register)
			c := dialRawH2(t, addr)
			stop := c.every(200*time.Millisecond, func(fr *http2.Framer) {
				_ = fr.WritePing(false, [8]byte{'i', 'd', 'l', 'e'})
			})
			defer stop()
			o := c.await(0, 3*time.Second)
			t.Logf("PROBE h2-idle-timeout engine=%s idle_timeout=1s ping_every=200ms %s", e, o)
			if o.open {
				t.Fatalf("%s: the connection was still open after 3 s of PINGs, want it closed at about 1 s: %s", e, o)
			}
			closedAt := o.eofAt
			if o.goAway {
				closedAt = o.goAwayAt
			}
			if closedAt < 700*time.Millisecond || closedAt > 2500*time.Millisecond {
				t.Errorf("%s: the connection ended %v after the handshake, want about 1 s, in [0.7 s, 2.5 s]: %s",
					e, closedAt.Round(time.Millisecond), o)
			}
		})
	})
}
