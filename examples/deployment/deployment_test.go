package deployment_test

import (
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/deployment"
	"github.com/goceleris/docs/examples/harness"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

// The page's server answers the probes, takes the client address from a trusted
// proxy, and stops on its context.
func TestProduction(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- deployment.Production(ctx, addr) }()
	for range 500 {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, path := range []string{"/livez", "/readyz", "/startupz"} {
		if got := harness.Do(t, addr, "GET", path); got.Status != 200 {
			t.Errorf("%s: %d", path, got.Status)
		}
	}
	if got := harness.Do(t, addr, "GET", "/ip", "X-Forwarded-For: 203.0.113.9"); got.Body != "203.0.113.9" {
		t.Errorf("a trusted proxy: ClientIP = %q", got.Body)
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// "Without TrustedProxies, ClientIP is the address of the peer."
func TestClientIPWithoutProxies(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/ip", func(c *celeris.Context) error { return c.String(200, "%s", c.ClientIP()) })
		})
		if got := harness.Do(t, addr, "GET", "/ip", "X-Forwarded-For: 203.0.113.9"); got.Body != "127.0.0.1" {
			t.Errorf("ClientIP = %q", got.Body)
		}
	})
}

// "Celeris has no TLS": the server has no method that starts one.
func TestNoTLS(t *testing.T) {
	typ := reflect.TypeOf(&celeris.Server{})
	for i := range typ.NumMethod() {
		if name := typ.Method(i).Name; strings.Contains(strings.ToLower(name), "tls") {
			t.Errorf("Server has the method %s", name)
		}
	}
	if _, ok := reflect.TypeOf(celeris.Config{}).FieldByNameFunc(func(n string) bool {
		return strings.Contains(strings.ToLower(n), "tls") || strings.Contains(strings.ToLower(n), "cert")
	}); ok {
		t.Error("Config has a TLS field")
	}
}
