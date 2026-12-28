// Package knownlimits holds the code of the Known limits page.
package knownlimits

import (
	"context"
	"crypto/tls"
	"net"

	"github.com/goceleris/celeris"
)

func hello(c *celeris.Context) error {
	return c.String(200, "hello")
}

// docs:start https
// HTTPS serves TLS from a Std server.
func HTTPS(ctx context.Context, ln net.Listener, cfg *tls.Config) error {
	s := celeris.New(celeris.Config{Engine: celeris.Std})
	s.GET("/", hello)
	return s.StartWithListenerAndContext(ctx, tls.NewListener(ln, cfg))
}

// docs:end https
