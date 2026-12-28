// Tests of the getting-started page. They build the programs the page includes,
// run the page's curl commands against them, and run its install commands.
package gettingstarted_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	"golang.org/x/net/http2"
)

const addr = "localhost:8080" // the programs listen where the page says they do

func run(t *testing.T, dir string) *exec.Cmd {
	t.Helper()
	if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		c.Close()
		t.Fatalf("something else is already listening on %s", addr)
	}
	bin := filepath.Join(t.TempDir(), "app")
	if out, err := exec.Command("go", "build", "-o", bin, "./"+dir).CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", dir, err, out)
	}
	cmd := exec.Command(bin)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	for range 300 {
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			c.Close()
			return cmd
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s did not listen on %s", dir, addr)
	return nil
}

// curl runs each "$ curl …" line of the file and compares what curl prints with
// the lines that follow it: the output block on the page.
func curl(t *testing.T, file string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cmd string
	var want []string
	check := func() {
		if cmd == "" {
			return
		}
		args := strings.Fields(cmd)
		out, err := exec.Command(args[0], append([]string{"-sS"}, args[1:]...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
		if got, w := strings.TrimRight(string(out), "\n"), strings.Join(want, "\n"); got != w {
			t.Errorf("%s\n  page shows: %q\n  it printed: %q", cmd, w, got)
		}
	}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if rest, ok := strings.CutPrefix(line, "$ "); ok {
			check()
			cmd, want = rest, nil
			continue
		}
		want = append(want, line)
	}
	check()
}

func TestHello(t *testing.T) {
	run(t, "hello")
	curl(t, "hello/curl.txt")
}

// "The same port also accepts HTTP/2 without TLS (h2c)."
func TestHelloSpeaksH2C(t *testing.T) {
	run(t, "hello")
	client := &http.Client{Transport: &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, a string, _ *tls.Config) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, a)
		},
	}}
	res, err := client.Get("http://" + addr + "/hello")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.ProtoMajor != 2 || string(body) != "Hello, World!" {
		t.Fatalf("got HTTP/%d %q", res.ProtoMajor, body)
	}
}

func TestApp(t *testing.T) {
	run(t, "app")
	curl(t, "app/curl.txt")
	// "…answers 400 with that message."
	res, err := http.Get("http://" + addr + "/users/ada")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Errorf("status %d, the page says 400", res.StatusCode)
	}
}

// "Press Ctrl-C … the program exits."
func TestAppStopsOnInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no SIGINT")
	}
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		cmd := run(t, "app")
		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("after %v: %v", sig, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("still running 10s after %v", sig)
		}
	}
}

// "…the server stops accepting connections and waits for the requests in
// flight before StartWithContext returns."
func TestShutdownWaitsForRequestsInFlight(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, engine celeris.EngineType) {
		for _, async := range []bool{false, true} {
			t.Run(fmt.Sprintf("async=%t", async), func(t *testing.T) { shutdownWaits(t, engine, async) })
		}
	})
}

func shutdownWaits(t *testing.T, engine celeris.EngineType, async bool) {
	s := celeris.New(celeris.Config{Addr: "127.0.0.1:0", Engine: engine})
	entered := make(chan struct{})
	route := s.GET("/slow", func(c *celeris.Context) error {
		close(entered)
		time.Sleep(800 * time.Millisecond)
		return c.String(200, "done")
	})
	if async {
		route.Async()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	returned := make(chan error, 1)
	go func() { returned <- s.StartWithContext(ctx) }()
	for s.Addr() == nil {
		select {
		case err := <-returned:
			t.Fatalf("the server did not start: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	time.Sleep(100 * time.Millisecond)
	got := make(chan string, 1)
	go func() {
		res, err := http.Get("http://" + s.Addr().String() + "/slow")
		if err != nil {
			got <- err.Error()
			return
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		got <- string(b)
	}()
	<-entered
	start := time.Now()
	cancel()
	if err := <-returned; err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < 700*time.Millisecond {
		t.Errorf("returned after %v, before the request finished", waited)
	}
	if body := <-got; body != "done" {
		t.Errorf("the request in flight got %q", body)
	}
}

// "On Linux, Celeris runs its own engine…; elsewhere it uses net/http."
func TestDefaultEngine(t *testing.T) {
	s := celeris.New(celeris.Config{Addr: "127.0.0.1:0"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.StartWithContext(ctx) }()
	defer func() { cancel(); <-done }()
	for range 500 {
		if s.EngineInfo() != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	want := celeris.Std
	if runtime.GOOS == "linux" {
		want = celeris.Adaptive
	}
	if info := s.EngineInfo(); info == nil || info.Type == celeris.Std != (want == celeris.Std) {
		t.Fatalf("engine = %+v, want %s", info, want)
	} else {
		t.Logf("default engine here: %s", info.Type)
	}
}

// The install commands of the page, with the release replaced by the version
// these tests are pinned to (the tag the page names does not exist before the
// release).
func TestInstallCommands(t *testing.T) {
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Version}}", "github.com/goceleris/celeris").Output()
	if err != nil {
		t.Fatal(err)
	}
	pinned := strings.TrimSpace(string(out))
	program, err := os.ReadFile("hello/main.go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	sh := strings.ReplaceAll(string(script), "@latest", "@"+pinned)
	cmd := exec.Command("sh", "-eu", "-c", sh+"\ncat > main.go <<'PROGRAM'\n"+string(program)+"PROGRAM\ngo mod tidy\ngo build -o hello .\n")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off")
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, o)
	}
}

// "The server logs the engine and the address it is listening on, then waits."
func TestStartIsLogged(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "hello")
	if out, err := exec.Command("go", "build", "-o", bin, "./hello").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, bin).CombinedOutput()
	if ctx.Err() == nil {
		t.Fatalf("the program did not wait:\n%s", out)
	}
	for _, want := range []string{"engine=", "listening", "addr="} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %q in the log:\n%s", want, out)
		}
	}
}

// "A panic in a handler becomes a 500 and the server keeps serving."
func TestPanicAnswers500(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/boom", func(*celeris.Context) error { panic("boom") })
			s.GET("/ok", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		if got := harness.Do(t, addr, "GET", "/boom"); got.Status != 500 {
			t.Errorf("panicking handler answered %d", got.Status)
		}
		if got := harness.Do(t, addr, "GET", "/ok"); got.Status != 204 {
			t.Errorf("after the panic: %d", got.Status)
		}
	})
}

// "A body over MaxRequestBodySize is refused with 413 before the handler runs."
func TestBodyLimit(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var ran atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.POST("/", func(c *celeris.Context) error { ran.Add(1); return c.NoContent(204) })
		})
		for size, status := range map[int]int{4 << 20: 204, 4<<20 + 1: 413} {
			if got := harness.Upload(t, addr, size); got != status {
				t.Errorf("%d bytes: %d, want %d", size, got, status)
			}
		}
		// HTTP/2 refuses it too, as a 413 or a reset stream.
		h2 := &http.Client{Transport: &http2.Transport{AllowHTTP: true, DialTLSContext: func(ctx context.Context, network, a string, _ *tls.Config) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, a)
		}}}
		res, err := h2.Post("http://"+addr+"/", "application/octet-stream", bytes.NewReader(make([]byte, 4<<20+1)))
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode != 413 {
				t.Errorf("HTTP/2: %d", res.StatusCode)
			}
		}
		if ran.Load() != 1 {
			t.Errorf("the handler ran %d times, want 1", ran.Load())
		}
	})
}

// "A client that has not sent its headers after 10 seconds is disconnected."
func TestSlowHeadersAreCutOff(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		t.Parallel()
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		start := time.Now()
		if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: example.test\r\n"); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(start.Add(20 * time.Second))
		_, err = io.ReadAll(conn) // returns when the server closes
		took := time.Since(start)
		if took < 9*time.Second || took > 14*time.Second {
			t.Errorf("closed after %v (%v), want about 10s", took.Round(time.Millisecond), err)
		}
	})
}
