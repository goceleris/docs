// Package harness starts servers for the behaviour tests.
package harness

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"crypto/tls"
	"encoding/json"
	"errors"
	"github.com/goceleris/celeris"
	"golang.org/x/net/http2"
	"os"
	"os/exec"
	"path/filepath"
)

// Engines lists every engine that can run on this platform. A test that makes
// a claim about "the server" runs once per engine.
func Engines() []celeris.EngineType {
	if runtime.GOOS == "linux" {
		return []celeris.EngineType{celeris.Std, celeris.Epoll, celeris.IOUring, celeris.Adaptive}
	}
	return []celeris.EngineType{celeris.Std}
}

// EachEngine runs f as a subtest for every engine.
func EachEngine(t *testing.T, f func(t *testing.T, engine celeris.EngineType)) {
	t.Helper()
	for _, e := range Engines() {
		t.Run(e.String(), func(t *testing.T) { f(t, e) })
	}
}

// Start serves what register sets up on a free port and returns host:port.
// A server that does not start fails the test: a skipped engine proves nothing.
func Start(t *testing.T, cfg celeris.Config, register func(*celeris.Server)) string {
	t.Helper()
	addr, _ := StartStoppable(t, cfg, register)
	return addr
}

// StartStoppable is Start with the shutdown in the caller's hands. The function
// it returns begins the shutdown and waits for the server to stop. It is safe to
// call more than once, and the test's cleanup calls it too.
func StartStoppable(t *testing.T, cfg celeris.Config, register func(*celeris.Server)) (string, func()) {
	t.Helper()
	cfg.Addr = "127.0.0.1:0"
	for attempt := 1; ; attempt++ {
		addr, stop, err := start(t, cfg, register)
		if err == nil {
			return addr, stop
		}
		// An io_uring ring is memory the kernel may not have for a moment on
		// a loaded machine. That one failure is retried; any other is not.
		if attempt == 5 || !strings.Contains(err.Error(), "cannot allocate memory") {
			t.Fatalf("start %s: %v", cfg.Engine, err)
		}
		t.Logf("start %s: out of memory, trying again", cfg.Engine)
		time.Sleep(2 * time.Second)
	}
}

func start(t *testing.T, cfg celeris.Config, register func(*celeris.Server)) (string, func(), error) {
	t.Helper()
	s := celeris.New(cfg)
	register(s)
	failed := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := s.StartWithContext(ctx); err != nil {
			failed <- err
		}
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("server did not stop")
		}
	}
	t.Cleanup(stop)
	for range 500 {
		select {
		case err := <-failed:
			return "", stop, err
		default:
		}
		if a := s.Addr(); a != nil {
			if c, err := net.DialTimeout("tcp", a.String(), time.Second); err == nil {
				_ = c.Close()
				return a.String(), stop, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return "", stop, errors.New("no listener after 5s")
}

// Response is what a request got back.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// Do sends one request on its own connection, with the target written exactly
// as given (so a test can send "//a//b"). header lines are "Name: value".
func Do(t *testing.T, addr, method, target string, header ...string) Response {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nHost: example.test\r\nConnection: close\r\n", method, target)
	for _, h := range header {
		b.WriteString(h + "\r\n")
	}
	b.WriteString("\r\n")
	if _, err := io.WriteString(conn, b.String()); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(method, "http://example.test/", nil)
	res, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return Response{res.StatusCode, res.Header, string(body)}
}

// Stalled reports how long the slowest of several quick requests took while
// other connections were inside a handler on blockPath that sleeps. A sleeping
// handler that runs on an event loop delays every connection of that loop.
func Stalled(t *testing.T, addr, blockPath, quickPath string) time.Duration {
	t.Helper()
	for range 8 {
		go func() {
			if res, err := http.Get("http://" + addr + blockPath); err == nil {
				res.Body.Close()
			}
		}()
	}
	time.Sleep(100 * time.Millisecond)
	var worst time.Duration
	results := make(chan time.Duration, 16)
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 30 * time.Second}
	for range 16 {
		go func() {
			start := time.Now()
			if res, err := client.Get("http://" + addr + quickPath); err == nil {
				res.Body.Close()
			}
			results <- time.Since(start)
		}()
	}
	for range 16 {
		worst = max(worst, <-results)
	}
	return worst
}

// KeepAlive sends the paths as GET requests on one connection, one after the
// previous answer has arrived.
func KeepAlive(t testing.TB, addr string, paths ...string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(conn)
	for _, p := range paths {
		if err := get(conn, r, p); err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
	}
}

// HeldOpen opens n connections one by one, sends a request on each while the
// earlier ones stay open, and returns how many were answered.
func HeldOpen(t testing.TB, addr, path string, n int) int {
	t.Helper()
	served := 0
	for range n {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			continue
		}
		t.Cleanup(func() { _ = conn.Close() })
		_ = conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))
		if get(conn, bufio.NewReader(conn), path) == nil {
			served++
		}
	}
	return served
}

func get(conn net.Conn, r *bufio.Reader, path string) error {
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: example.test\r\n\r\n", path); err != nil {
		return err
	}
	res, err := http.ReadResponse(r, nil)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	return err
}

// Upload sends a POST with a body of size bytes and returns the status of the
// answer. It reads while it sends, so it sees an answer that arrives before the
// body is through. (Go's http.Client often reports the broken pipe instead.)
func Upload(t testing.TB, addr string, size int) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(conn, "POST / HTTP/1.1\r\nHost: example.test\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", size); err != nil {
		t.Fatal(err)
	}
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		_, _ = conn.Write(make([]byte, size)) // fails if the server stops reading
	}()
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("%d bytes: %v", size, err)
	}
	_ = res.Body.Close()
	_ = conn.Close()
	<-sent
	return res.StatusCode
}

// H2C returns a client that speaks HTTP/2 without TLS by prior knowledge.
func H2C() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, Transport: &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}}
}

// RunAt runs the program in dir with the text old in its main.go replaced by
// new, through a build overlay, and returns what it prints. A page's program
// names localhost, and the test's server is elsewhere.
func RunAt(t testing.TB, dir, old, new string) string {
	t.Helper()
	source, err := filepath.Abs(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(code), old) {
		t.Fatalf("%s does not contain %q", source, old)
	}
	tmp := t.TempDir()
	replaced := filepath.Join(tmp, "main.go")
	overlay := filepath.Join(tmp, "overlay.json")
	entry, err := json.Marshal(map[string]map[string]string{"Replace": {source: replaced}})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(
		os.WriteFile(replaced, []byte(strings.ReplaceAll(string(code), old, new)), 0o600),
		os.WriteFile(overlay, entry, 0o600),
	); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "run", "-overlay", overlay, "./"+dir).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}

// Service returns the address of a server the check command starts, from its
// environment variable. Without it the test fails on Linux, where the cluster
// and the sentinel are reachable, and is skipped elsewhere.
func Service(t testing.TB, name string) string {
	t.Helper()
	if v := os.Getenv(name); v != "" {
		return v
	}
	if runtime.GOOS == "linux" {
		t.Fatalf("%s is not set: run bun run check:docs, or bun scripts/docs-services.ts", name)
	}
	t.Skipf("%s is not set", name)
	return ""
}
