package engines_test

import (
	"bufio"
	"net"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/engines"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/pagetable"
)

const page = "../../src/content/docs/engines.md"

// "EngineInfo is nil before the server starts, and names the engine after."
func TestRunning(t *testing.T) {
	if s := engines.EpollServer(); engines.Running(s) != "not started" {
		t.Error(engines.Running(s))
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var s *celeris.Server
		harness.Start(t, celeris.Config{Engine: e}, func(x *celeris.Server) { s = x; x.GET("/", func(c *celeris.Context) error { return nil }) })
		if got := engines.Running(s); got != e.String() {
			t.Errorf("asked for %s, running %s", e, got)
		}
	})
}

// "On a platform other than Linux only Std starts": here, where it can be seen.
func TestEnginesRequireLinux(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("every engine starts here")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0"})
		if err := s.Start(); err == nil || !strings.Contains(err.Error(), "requires Linux") {
			t.Errorf("%s: %v", e, err)
		}
	}
}

// What each engine does with each Protocol, against the page's table.
func TestProtocolTable(t *testing.T) {
	rows := pagetable.Read(t, page, "`Protocol`", "HTTP/1.1 request", "HTTP/2 with prior knowledge", "`Upgrade: h2c` request")
	cells := map[string]func(celeris.EngineType) string{
		"answered": func(celeris.EngineType) string { return "answered" },
		"refused":  func(celeris.EngineType) string { return "refused" },
		"answered on `Std`, refused on the native engines": func(e celeris.EngineType) string {
			if e == celeris.Std {
				return "answered"
			}
			return "refused"
		},
		"answered over HTTP/1.1": func(celeris.EngineType) string { return "http1" },
		"answered over HTTP/1.1 on `Std`, connection closed on the native engines": func(e celeris.EngineType) string {
			if e == celeris.Std {
				return "http1"
			}
			return "closed"
		},
		"switches to HTTP/2": func(celeris.EngineType) string { return "101" },
	}
	protocols := map[string]celeris.Protocol{"HTTP1": celeris.HTTP1, "H2C": celeris.H2C, "Auto": celeris.Auto}
	for _, row := range rows {
		proto, ok := protocols[pagetable.Code(t, row[0])]
		if !ok {
			t.Fatalf("unknown protocol %q", row[0])
		}
		harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
			addr := harness.Start(t, celeris.Config{Engine: e, Protocol: proto}, func(s *celeris.Server) {
				s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
			})
			got := [3]string{"refused", "refused", "closed"}
			if res, err := http.Get("http://" + addr + "/"); err == nil {
				got[0] = "answered"
				res.Body.Close()
			}
			if res, err := harness.H2C().Get("http://" + addr + "/"); err == nil && res.ProtoMajor == 2 {
				got[1] = "answered"
				res.Body.Close()
			}
			if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\nConnection: Upgrade, HTTP2-Settings\r\nUpgrade: h2c\r\nHTTP2-Settings: AAMAAABkAAQAoAAAAAIAAAAA\r\n\r\n"))
				if line, err := bufio.NewReader(c).ReadString('\n'); err == nil {
					switch {
					case strings.Contains(line, "101"):
						got[2] = "101"
					case strings.Contains(line, "200"):
						got[2] = "http1"
					}
				}
				_ = c.Close()
			}
			for i, cell := range row[1:] {
				want, ok := cells[cell]
				if !ok {
					t.Fatalf("the test does not know the cell %q", cell)
				}
				if got[i] != want(e) {
					t.Errorf("%s on %s, column %d: %s, the page says %q", row[0], e, i+1, got[i], cell)
				}
			}
		})
	}
}
