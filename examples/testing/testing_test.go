package testing_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/celeristest"
	ex "github.com/goceleris/docs/examples/testing"
)

// docs:start greet

func TestGreet(t *testing.T) {
	ctx, rec := celeristest.NewContextT(t, "GET", "/hello/ada",
		celeristest.WithParam("name", "ada"),
	)
	if err := ex.Greet(ctx); err != nil {
		t.Fatal(err)
	}
	if rec.StatusCode != 200 || rec.BodyString() != "hello ada" {
		t.Errorf("%d %q", rec.StatusCode, rec.BodyString())
	}
}

// docs:end greet

// docs:start middleware

func TestRequireToken(t *testing.T) {
	final := func(c *celeris.Context) error { return c.String(200, "ok") }

	ctx, rec := celeristest.NewContextT(t, "GET", "/private",
		celeristest.WithHeader("authorization", "Bearer good-token"),
		celeristest.WithHandlers(ex.RequireToken, final),
	)
	if err := ex.RequireToken(ctx); err != nil { // the head of the chain
		t.Fatal(err)
	}
	if rec.StatusCode != 200 {
		t.Errorf("status %d", rec.StatusCode)
	}

	ctx, rec = celeristest.NewContextT(t, "GET", "/private",
		celeristest.WithHandlers(ex.RequireToken, final),
	)
	err := ex.RequireToken(ctx)
	if !errors.Is(err, celeris.ErrUnauthorized) || rec.StatusCode != 0 {
		t.Errorf("%v, status %d", err, rec.StatusCode)
	}
}

// docs:end middleware

// docs:start server

func TestServer(t *testing.T) {
	s := celeris.New(celeris.Config{Addr: "127.0.0.1:0"})
	s.GET("/hello/:name", ex.Greet)

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.StartWithContext(ctx) }()
	t.Cleanup(func() { stop(); <-done })

	for s.Addr() == nil { // the listener is bound once Addr is not nil
		select {
		case err := <-done:
			t.Fatal(err) // the server did not start
		case <-time.After(5 * time.Millisecond):
		}
	}
	res, err := http.Get("http://" + s.Addr().String() + "/hello/ada")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || string(body) != "hello ada" {
		t.Errorf("%d %q", res.StatusCode, body)
	}
}

// docs:end server

// "WithQuery adds to the query string, WithParam sets a path parameter,
// WithBody and WithContentType set the body, and a context made without a handler
// chain runs only the handler you call."
func TestOptions(t *testing.T) {
	read := func(c *celeris.Context) error {
		return c.String(200, "%s|%s|%s|%s|%s", c.Query("q"), c.Param("id"), c.Header("x-a"), c.Method(), c.Path())
	}
	ctx, rec := celeristest.NewContextT(t, "POST", "/items/7",
		celeristest.WithQuery("q", "go"),
		celeristest.WithParam("id", "7"),
		celeristest.WithHeader("x-a", "1"),
	)
	if err := read(ctx); err != nil || rec.BodyString() != "go|7|1|POST|/items/7" {
		t.Errorf("%v %q", err, rec.BodyString())
	}
	ctx, rec = celeristest.NewContextT(t, "POST", "/echo",
		celeristest.WithBody([]byte(`{"a":1}`)),
		celeristest.WithContentType("application/json"),
	)
	if err := func(c *celeris.Context) error { return c.Blob(200, c.Header("content-type"), c.Body()) }(ctx); err != nil ||
		rec.BodyString() != `{"a":1}` || rec.Header("content-type") != "application/json" {
		t.Errorf("%v %q %q", err, rec.BodyString(), rec.Header("content-type"))
	}
}

// "The recorder holds the status, the headers and the body."
func TestRecorder(t *testing.T) {
	ctx, rec := celeristest.NewContextT(t, "GET", "/")
	ctx.SetHeader("x-b", "2")
	if err := ctx.String(201, "made"); err != nil {
		t.Fatal(err)
	}
	if rec.StatusCode != 201 || rec.Header("x-b") != "2" || string(rec.Body) != "made" || len(rec.Headers) == 0 {
		t.Errorf("%d %v %q", rec.StatusCode, rec.Headers, rec.Body)
	}
}

// "WithTrustedProxies and WithRemoteAddr decide ClientIP."
func TestClientIPOptions(t *testing.T) {
	ctx, _ := celeristest.NewContextT(t, "GET", "/",
		celeristest.WithRemoteAddr("10.0.0.5:1234"),
		celeristest.WithTrustedProxies("10.0.0.0/8"),
		celeristest.WithHeader("x-forwarded-for", "203.0.113.9"),
	)
	if got := ctx.ClientIP(); got != "203.0.113.9" {
		t.Errorf("trusted: %q", got)
	}
	ctx, _ = celeristest.NewContextT(t, "GET", "/",
		celeristest.WithRemoteAddr("10.0.0.5:1234"),
		celeristest.WithHeader("x-forwarded-for", "203.0.113.9"),
	)
	if got := ctx.ClientIP(); got != "10.0.0.5" {
		t.Errorf("untrusted: %q", got)
	}
}

// "Each option sets what the matching Context method reads."
func TestEveryOption(t *testing.T) {
	ctx, _ := celeristest.NewContextT(t, "GET", "/users/9",
		celeristest.WithBasicAuth("ada", "pw"),
		celeristest.WithCookie("a", "1"),
		celeristest.WithFullPath("/users/:id"),
		celeristest.WithScheme("https"),
		celeristest.WithProtocol("2"),
	)
	if user, pass, ok := ctx.BasicAuth(); !ok || user != "ada" || pass != "pw" {
		t.Errorf("BasicAuth %q %q %v", user, pass, ok)
	}
	if v, err := ctx.Cookie("a"); err != nil || v != "1" {
		t.Errorf("Cookie %q %v", v, err)
	}
	if ctx.FullPath() != "/users/:id" || ctx.Scheme() != "https" || ctx.Protocol() != "2" {
		t.Errorf("%q %q %q", ctx.FullPath(), ctx.Scheme(), ctx.Protocol())
	}
}
