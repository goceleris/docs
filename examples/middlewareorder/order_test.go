package middlewareorder_test

import (
	"slices"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/middlewareorder"
)

// "Pre runs first and is finished before routing. Then the middleware of the server, of
// the group and of the route runs, and each continues when the next returns."
func TestOrder(t *testing.T) {
	var trail []string
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { ex.Register(s, &trail) })
	harness.Do(t, addr, "GET", "/api/ping")
	want := []string{"pre in", "pre out", "server in", "group in", "route in", "handler", "route out", "group out", "server out"}
	if !slices.Equal(trail, want) {
		t.Errorf("%q", trail)
	}
}

// "A middleware that returns without calling Next stops the chain."
func TestStopsTheChain(t *testing.T) {
	ran := false
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Use(func(c *celeris.Context) error { return c.String(403, "no") })
		s.GET("/", func(c *celeris.Context) error { ran = true; return c.String(200, "yes") })
	})
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 403 || ran {
		t.Errorf("%d, the handler ran = %v", got.Status, ran)
	}
}
