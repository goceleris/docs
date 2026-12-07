// Package shutdown holds the examples of the graceful shutdown page.
package shutdown

import (
	"context"
	"net"
	"time"

	"github.com/goceleris/celeris"
)

// docs:start signal

func serve(ctx context.Context, addr string, closeDB func()) error {
	s := celeris.New(celeris.Config{
		Addr:            addr,
		ShutdownTimeout: 15 * time.Second,
	})
	s.GET("/", func(c *celeris.Context) error { return c.String(200, "hello") })
	s.OnShutdown(func(ctx context.Context) { closeDB() })
	return s.StartWithContext(ctx) // returns when the shutdown is done
}

// docs:end signal

// docs:start shutdown

func stop(s *celeris.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.Shutdown(ctx) // nil once the requests in flight are done
}

// docs:end shutdown

// docs:start pause

func rotate(s *celeris.Server, reload func()) error {
	if err := s.PauseAccept(); err != nil {
		return err // celeris.ErrAcceptControlNotSupported on Std
	}
	reload()
	return s.ResumeAccept()
}

// docs:end pause

// docs:start inherit

func listener(envVar, addr string) (net.Listener, error) {
	ln, err := celeris.InheritListener(envVar)
	if err != nil || ln != nil {
		return ln, err // the one the old process passed on
	}
	return net.Listen("tcp", addr) // a first start
}

// docs:end inherit

// The functions above, for the tests.
var (
	Serve    = serve
	Stop     = stop
	Rotate   = rotate
	Listener = listener
)
