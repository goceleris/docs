// Package interop holds the examples of the net/http interop page.
package interop

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/adapters"
)

// docs:start adapt

func legacy(s *celeris.Server) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello from %s", r.RemoteAddr)
	})
	s.Any("/legacy/*rest", celeris.Adapt(http.StripPrefix("/legacy", mux)))
}

// docs:end adapt

// docs:start tohandler

func mounted() http.Handler {
	mux := http.NewServeMux()
	ping := func(c *celeris.Context) error { return c.String(200, "pong") }
	mux.Handle("GET /api/ping", celeris.ToHandler(ping))
	return mux // serve it with http.Server as usual
}

// docs:end tohandler

// docs:start wrap

func onlyFromOffice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-office") == "" {
			http.Error(w, "office only", http.StatusForbidden)
			return // next is not called, so the chain stops
		}
		next.ServeHTTP(w, r)
	})
}

func wrapped(s *celeris.Server) {
	s.Use(adapters.WrapMiddleware(onlyFromOffice))
	s.GET("/report", func(c *celeris.Context) error {
		return c.String(200, "report")
	})
}

// docs:end wrap

// docs:start proxy

func forward(s *celeris.Server, backend string) error {
	target, err := url.Parse(backend)
	if err != nil {
		return err
	}
	s.Any("/api/*rest", adapters.ReverseProxy(target))
	return nil
}

// docs:end proxy

// The functions above, for the tests.
var (
	Legacy  = legacy
	Mounted = mounted
	Wrapped = wrapped
	Forward = forward
)
