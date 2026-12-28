package observability_test

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/requestid"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/observability"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type recorded struct {
	mu      sync.Mutex
	records []map[string]string
}

func (r *recorded) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorded) Handle(_ context.Context, rec slog.Record) error {
	m := map[string]string{"message": rec.Message, "level": rec.Level.String()}
	rec.Attrs(func(a slog.Attr) bool { m[a.Key] = a.Value.String(); return true })
	r.mu.Lock()
	r.records = append(r.records, m)
	r.mu.Unlock()
	return nil
}

// last waits for the request's record: a client can have the response before
// the handler chain has logged it (on Std the response is flushed as it is written).
func (r *recorded) last(t *testing.T) map[string]string {
	t.Helper()
	for range 200 {
		r.mu.Lock()
		n := len(r.records)
		var m map[string]string
		if n > 0 {
			m = r.records[n-1]
		}
		r.mu.Unlock()
		if m != nil {
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the request was not logged")
	return nil
}
func (r *recorded) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *recorded) WithGroup(string) slog.Handler      { return r }

// "The collector counts requests, 5xx responses and open connections."
func TestCollector(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var s *celeris.Server
		addr := harness.Start(t, celeris.Config{Engine: e}, func(x *celeris.Server) {
			s = x
			x.GET("/ok", func(c *celeris.Context) error { return c.NoContent(204) })
			x.GET("/boom", func(c *celeris.Context) error { return celeris.NewHTTPError(500, "boom") })
		})
		for _, p := range []string{"/ok", "/ok", "/boom"} {
			harness.Do(t, addr, "GET", p)
		}
		total, failed, _ := ex.Requests(s)
		if total < 3 || failed != 1 {
			t.Errorf("requests %d, 5xx %d", total, failed)
		}
		off := celeris.New(celeris.Config{Engine: e, DisableMetrics: true})
		if off.Collector() != nil {
			t.Error("DisableMetrics left a collector")
		}
	})
}

// The request log, the redaction, the request ID in it, and the optional attributes.
func TestLogs(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		rec := &recorded{}
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.LogRequests(s, slog.New(rec))
			s.GET("/hello/:name", func(c *celeris.Context) error { return c.String(200, "hi") })
		})
		harness.Do(t, addr, "GET", "/hello/ada", "X-Request-Id: abc", "Authorization: Bearer secret", "User-Agent: probe")
		got := rec.last(t)
		for _, key := range []string{"method", "path", "status", "latency", "bytes", "client_ip", "request_id", "route"} {
			if got[key] == "" {
				t.Errorf("the entry has no %q: %v", key, got)
			}
		}
		if got["method"] != "GET" || got["path"] != "/hello/ada" || got["status"] != "200" || got["route"] != "/hello/:name" || got["request_id"] != "abc" {
			t.Errorf("%v", got)
		}
		if got["header.authorization"] != "[REDACTED]" {
			t.Errorf("authorization: %q", got["header.authorization"])
		}
		for _, key := range []string{"host", "user_agent", "referer", "pid", "query"} {
			if _, ok := got[key]; ok {
				t.Errorf("%q is logged without being asked for", key)
			}
		}
	})
}

// The request ID: sent back, kept when the client sends one, replaced when the
// proxy is not trusted.
func TestRequestID(t *testing.T) {
	for name, tc := range map[string]struct {
		trust bool
		sent  string
		same  bool
	}{"kept": {true, "abc", true}, "replaced": {false, "abc", false}} {
		mw := requestid.New(requestid.Config{DisableTrustProxy: !tc.trust})
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
			s.Use(mw)
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "%s", requestid.FromContext(c)) })
		})
		with := harness.Do(t, addr, "GET", "/", "X-Request-Id: "+tc.sent)
		if (with.Header.Get("X-Request-Id") == tc.sent) != tc.same || with.Body != with.Header.Get("X-Request-Id") {
			t.Errorf("%s: header %q body %q", name, with.Header.Get("X-Request-Id"), with.Body)
		}
		without := harness.Do(t, addr, "GET", "/")
		if id := without.Header.Get("X-Request-Id"); len(id) != 36 {
			t.Errorf("%s: a generated ID is %q", name, id)
		}
	}
}

// The Prometheus endpoint: names and labels.
func TestMetricsEndpoint(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.ServeMetrics(s)
			s.GET("/hello/:name", func(c *celeris.Context) error { return c.String(200, "hi") })
		})
		harness.Do(t, addr, "GET", "/hello/ada")
		body := harness.Do(t, addr, "GET", "/metrics").Body
		for _, want := range []string{
			`celeris_requests_total{method="GET",path="/hello/:name",status="200"} 1`,
			"celeris_request_duration_seconds_count{",
			"celeris_response_size_bytes_count{",
			"celeris_active_requests ",
			"go_goroutines",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("/metrics has no %q", want)
			}
		}
	})
}

// The OpenTelemetry spans.
func TestOtel(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		exporter := tracetest.NewInMemoryExporter()
		provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.TraceRequests(s, provider)
			s.GET("/hello/:name", func(c *celeris.Context) error { return c.String(200, "hi") })
		})
		harness.Do(t, addr, "GET", "/hello/ada", "Traceparent: 00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
		var spans tracetest.SpanStubs
		for range 100 { // the span ends just after the response is sent
			if spans = exporter.GetSpans(); len(spans) > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if len(spans) != 1 {
			t.Fatalf("%d spans", len(spans))
		}
		span := spans[0]
		attrs := map[string]string{}
		for _, a := range span.Attributes {
			attrs[string(a.Key)] = a.Value.Emit()
		}
		if span.Name != "GET /hello/:name" || span.Parent.TraceID().String() != "0af7651916cd43dd8448eb211c80319c" ||
			attrs["http.route"] != "/hello/:name" || attrs["http.response.status_code"] != "200" || attrs["http.request.method"] != "GET" {
			t.Errorf("%q parent %v %v", span.Name, span.Parent, attrs)
		}
		if _, ok := attrs["client.address"]; ok {
			t.Error("the client address is recorded without CollectClientIP")
		}
	})
}

// "A request from the machine itself is let in by default, and `AuthFunc` decides for
// every other."
func TestInspect(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, allow := range []func(*celeris.Context) bool{nil, func(*celeris.Context) bool { return false }} {
			addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Inspect(s, allow) })
			want := 200
			if allow != nil {
				want = 403
			}
			for _, path := range []string{"/debug/celeris/status", "/debug/pprof/cmdline"} {
				if got := harness.Do(t, addr, "GET", path); got.Status != want {
					t.Errorf("%s: %d, want %d", path, got.Status, want)
				}
			}
		}
	})
}

// "`/routes` lists the routes of the server."
func TestDebugRoutes(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Inspect(s, nil)
			s.GET("/orders", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		got := harness.Do(t, addr, "GET", "/debug/celeris/routes")
		if got.Status != 200 || !strings.Contains(got.Body, "/orders") {
			t.Errorf("%d %s", got.Status, got.Body)
		}
	})
}
