// Package routinghelpers holds the examples of the routing helpers page.
package routinghelpers

import (
	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
	"github.com/goceleris/celeris/middleware/methodoverride"
	"github.com/goceleris/celeris/middleware/proxy"
	"github.com/goceleris/celeris/middleware/redirect"
	"github.com/goceleris/celeris/middleware/rewrite"
)

// docs:start pre

func normalise(s *celeris.Server) {
	s.Pre(redirect.RemoveTrailingSlashRewrite())
	s.Pre(rewrite.New(rewrite.Config{
		Rules: []rewrite.Rule{
			{Pattern: `^/api/v1/(.*)$`, Replacement: "/api/v2/$1"},
		},
	}))
}

// docs:end pre

// docs:start redirect

func secure(s *celeris.Server) {
	s.Pre(redirect.HTTPSRedirect(redirect.Config{Code: 308}))
}

// docs:end redirect

// docs:start override

func forms(s *celeris.Server) {
	s.Pre(methodoverride.New())
	s.DELETE("/posts/:id", func(c *celeris.Context) error {
		return c.String(200, "deleted %s", c.Param("id"))
	})
}

// docs:end override

// docs:start proxy

func behindProxy(s *celeris.Server) {
	s.Pre(proxy.New(proxy.Config{
		TrustedProxies: []string{"10.0.0.0/8"},
	}))
}

// docs:end proxy

// docs:start tls

func terminated(s *celeris.Server, proxies []string) {
	// proxy first, so that the redirect sees the scheme the proxy sent
	s.Pre(proxy.New(proxy.Config{TrustedProxies: proxies}))
	s.Pre(redirect.HTTPSRedirect())
}

// docs:end tls

// docs:start probes

func probes(s *celeris.Server, ready func() bool) {
	s.Use(healthcheck.New(healthcheck.Config{
		ReadyChecker: func(*celeris.Context) bool { return ready() },
	}))
}

// docs:end probes

// The functions above, for the tests.
var (
	Normalise   = normalise
	Secure      = secure
	Forms       = forms
	BehindProxy = behindProxy
	Probes      = probes
	Terminated  = terminated
)
