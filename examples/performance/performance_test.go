package performance_test

import (
	"runtime"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/pprof"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/performance"
)

func quick(c *celeris.Context) error { return c.NoContent(204) }

// "pprof answers the loopback and refuses everyone else."
func TestPprofAccess(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Profiled(s) })
		if got := harness.Do(t, addr, "GET", "/debug/pprof/cmdline"); got.Status != 200 {
			t.Errorf("from the loopback: %d", got.Status)
		}
		closed := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(pprof.New(pprof.Config{AuthFunc: func(*celeris.Context) bool { return false }}))
		})
		if got := harness.Do(t, closed, "GET", "/debug/pprof/cmdline"); got.Status != 403 {
			t.Errorf("AuthFunc false: %d", got.Status)
		}
	})
}

// "A profile through Use holds the event loop that read the request on the native
// engines. Through an Async route it does not."
func TestProfileHoldsALoop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		for _, async := range []bool{false, true} {
			addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(s *celeris.Server) {
				if async {
					ex.Profiled(s)
				} else {
					s.Use(pprof.New())
				}
				s.GET("/quick", quick)
			})
			worst := harness.Stalled(t, addr, "/debug/pprof/profile?seconds=2", "/quick")
			if held := worst > 300*time.Millisecond; held == async {
				t.Errorf("%s async=%v: the slowest other request took %v", e, async, worst)
			}
			time.Sleep(3 * time.Second)
		}
	}
}
