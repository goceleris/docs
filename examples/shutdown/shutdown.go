// Package shutdown holds the examples of the graceful shutdown page.
package shutdown

import (
	"context"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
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

func run(addr string, closeDB func()) error {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)
	defer stop()
	return serve(ctx, addr, closeDB)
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

// docs:start handoff

func handOff(
	ln *net.TCPListener, binary string, args ...string,
) (*exec.Cmd, error) {
	file, err := ln.File() // a copy of the listening socket
	if err != nil {
		return nil, err
	}
	defer file.Close() // the child keeps its own copy
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), "LISTEN_FD=3")
	cmd.ExtraFiles = []*os.File{file} // the child's descriptor 3
	return cmd, cmd.Start()
}

// docs:end handoff

// docs:start inherit

func listener(envVar, addr string) (net.Listener, error) {
	ln, err := celeris.InheritListener(envVar)
	if err != nil || ln != nil {
		return ln, err // the one the old process passed on
	}
	return net.Listen("tcp", addr) // a first start
}

func start(ctx context.Context, s *celeris.Server, addr string) error {
	ln, err := listener("LISTEN_FD", addr)
	if err != nil {
		return err
	}
	return s.StartWithListenerAndContext(ctx, ln)
}

// docs:end inherit

// docs:start successor

// successor is the new process of a restart on the Linux engines: it starts
// on the address the old process still serves, which then stops.
func successor(ctx context.Context, addr string) error {
	s := celeris.New(celeris.Config{Addr: addr, ReusePort: true})
	s.GET("/", func(c *celeris.Context) error { return c.String(200, "new") })
	return s.StartWithContext(ctx)
}

// docs:end successor

// The functions above, for the tests.
var (
	Serve     = serve
	Stop      = stop
	Rotate    = rotate
	Listener  = listener
	Run       = run
	HandOff   = handOff
	Start     = start
	Successor = successor
)
