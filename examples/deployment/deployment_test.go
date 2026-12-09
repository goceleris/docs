package deployment_test

import (
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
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
// proxy, fails readiness when the signal arrives, and stops after the notice.
func TestProduction(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- deployment.Production(ctx, addr, []string{"127.0.0.0/8"}, time.Second) }()
	// The example takes an address, so the test cannot ask the server for it:
	// it waits for an answer only this server gives (/whoami), and a start that
	// fails ends the test with its error before any request is checked.
	for i := 0; ; i++ {
		select {
		case err := <-done:
			t.Fatalf("the server did not start: %v", err)
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			got := harness.Do(t, addr, "GET", "/whoami")
			if got.Status == 200 && got.Body == "ip=127.0.0.1 host=example.test" {
				break
			}
		}
		if i == 500 {
			t.Fatal("no answer from the example's server in 5s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, path := range []string{"/livez", "/readyz", "/startupz"} {
		if got := harness.Do(t, addr, "GET", path); got.Status != 200 {
			t.Errorf("%s: %d", path, got.Status)
		}
	}
	if got := harness.Do(t, addr, "GET", "/whoami", "X-Forwarded-For: 203.0.113.9"); !strings.HasPrefix(got.Body, "ip=203.0.113.9 ") {
		t.Errorf("a trusted proxy: ClientIP = %q", got.Body)
	}
	cancel() // the signal
	time.Sleep(300 * time.Millisecond)
	if got := harness.Do(t, addr, "GET", "/readyz"); got.Status != 503 {
		t.Errorf("/readyz after the signal: %d, want 503", got.Status)
	}
	if got := harness.Do(t, addr, "GET", "/whoami"); got.Status != 200 {
		t.Errorf("the server stopped answering during the notice: %d", got.Status)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop")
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

// "The server reads X-Forwarded-For from right to left and returns the first address
// outside TrustedProxies, so an address a client puts at the front is ignored."
func TestForwardedForRules(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, TrustedProxies: []string{"127.0.0.0/8", "10.0.0.0/8"}}, func(s *celeris.Server) {
			s.GET("/ip", func(c *celeris.Context) error { return c.String(200, "%s", c.ClientIP()) })
		})
		for forwarded, want := range map[string]string{
			"203.0.113.9":                         "203.0.113.9",
			"9.9.9.9, 203.0.113.9":                "203.0.113.9", // a client wrote the first one
			"203.0.113.9, 10.0.0.5":               "203.0.113.9", // a trusted proxy on the way
			"9.9.9.9":                             "9.9.9.9",     // a trusted peer can set any address
			"203.0.113.9, 198.51.100.7, 10.0.0.5": "198.51.100.7",
		} {
			if got := harness.Do(t, addr, "GET", "/ip", "X-Forwarded-For: "+forwarded); got.Body != want {
				t.Errorf("X-Forwarded-For %q: ClientIP = %q, want %q", forwarded, got.Body, want)
			}
		}
	})
}

// "ReadyChecker decides /readyz": a checker that says no is a 503.
func TestReadyChecker(t *testing.T) {
	ready := true
	mw := healthcheck.New(healthcheck.Config{ReadyChecker: func(*celeris.Context) bool { return ready }})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { s.Use(mw) })
	if got := harness.Do(t, addr, "GET", "/readyz").Status; got != 200 {
		t.Errorf("ready: %d", got)
	}
	ready = false
	if got := harness.Do(t, addr, "GET", "/readyz").Status; got != 503 {
		t.Errorf("not ready: %d", got)
	}
	if got := harness.Do(t, addr, "GET", "/livez").Status; got != 200 {
		t.Errorf("live while not ready: %d", got)
	}
}
