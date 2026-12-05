//go:build linux

package pinning_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	pinning "github.com/goceleris/docs/examples/cpu-pinning"
	"github.com/goceleris/docs/examples/harness"
)

var native = []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive}

func allowed(status string) string {
	for _, line := range strings.Split(status, "\n") {
		if v, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// pinnedThreads returns the CPUs that threads of this process are pinned to
// one each.
func pinnedThreads() map[string]int {
	m := map[string]int{}
	files, _ := filepath.Glob("/proc/self/task/*/status")
	for _, f := range files {
		data, _ := os.ReadFile(f)
		if list := allowed(string(data)); !strings.ContainsAny(list, ",-") && list != "" {
			m[list]++
		}
	}
	return m
}

func self() string {
	data, _ := os.ReadFile("/proc/thread-self/status")
	return allowed(string(data))
}

// The default is GOMAXPROCS loops, each pinned to a CPU of its own, and
// Config.Workers sets the number.
func TestLoopsPinned(t *testing.T) {
	if runtime.NumCPU() < 4 {
		t.Skip("needs 4 CPUs")
	}
	for _, e := range native {
		for _, workers := range []int{0, 3} {
			t.Run(e.String()+"/"+strconv.Itoa(workers), func(t *testing.T) {
				addr := harness.Start(t, celeris.Config{Engine: e, Workers: workers}, pinning.Loops)
				want := workers
				if want == 0 {
					want = runtime.GOMAXPROCS(0)
				}
				if got := harness.Do(t, addr, "GET", "/debug/loops"); got.Body != strconv.Itoa(want) {
					t.Errorf("loops %q, want %d", got.Body, want)
				}
				if pinned := pinnedThreads(); len(pinned) != want {
					t.Errorf("%d loops, threads pinned to %v", want, pinned)
				}
			})
		}
	}
}

func TestOneWorkerRefused(t *testing.T) {
	for _, e := range append(native, celeris.Std) {
		if err := celeris.New(celeris.Config{Addr: "127.0.0.1:0", Engine: e, Workers: 1}).Start(); err == nil {
			t.Errorf("%v: Workers 1 was accepted", e)
		}
	}
}

// Loops are pinned inside the CPUs the process may use. The test runs itself
// again under taskset.
func TestPinnedInsideAllowedSet(t *testing.T) {
	if os.Getenv("PINNING_CHILD") == "" {
		if runtime.NumCPU() < 4 {
			t.Skip("needs 4 CPUs")
		}
		child := exec.Command("taskset", "-c", "2,3", os.Args[0], "-test.run=^TestPinnedInsideAllowedSet$", "-test.v")
		child.Env = append(os.Environ(), "PINNING_CHILD=1")
		if out, err := child.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	for _, e := range native {
		t.Run(e.String(), func(t *testing.T) {
			harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(*celeris.Server) {})
			pinned := pinnedThreads()
			if pinned["2"] == 0 || pinned["3"] == 0 || len(pinned) != 2 {
				t.Errorf("threads pinned to %v, the process may use 2 and 3", pinned)
			}
		})
	}
}

// A handler on an event loop runs on that loop's CPU. An Async one does not.
func TestHandlersInheritThePin(t *testing.T) {
	if runtime.NumCPU() < 4 {
		t.Skip("needs 4 CPUs")
	}
	for _, e := range native {
		t.Run(e.String(), func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
				report := func(c *celeris.Context) error { return c.String(200, "%s", self()) }
				s.GET("/inline", report)
				s.GET("/async", report).Async()
				pinning.Command(s)
			})
			if got := harness.Do(t, addr, "GET", "/inline"); strings.ContainsAny(got.Body, ",-") {
				t.Errorf("inline handler may use %s", got.Body)
			}
			if got := harness.Do(t, addr, "GET", "/async"); !strings.ContainsAny(got.Body, ",-") {
				t.Errorf("async handler is pinned to %s", got.Body)
			}
			got := harness.Do(t, addr, "GET", "/convert")
			if n, _ := strconv.Atoi(strings.TrimSpace(got.Body)); n < 2 {
				t.Errorf("nproc from the route: %q", got.Body)
			}
		})
	}
}
