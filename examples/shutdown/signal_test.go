//go:build !windows

package shutdown_test

import (
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/goceleris/docs/examples/shutdown"
)

// "In main, the signal makes the context": the example's run stops on SIGTERM.
func TestRunStopsOnSIGTERM(t *testing.T) {
	done := make(chan error, 1)
	var closed atomic.Bool
	s := shutdown.NewServer("127.0.0.1:0", func() { closed.Store(true) })
	go func() { done <- shutdown.Run(s) }()
	own(t, s, done)
	time.Sleep(100 * time.Millisecond) // the handler is installed before the listener is up
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	select {
	case err := <-done:
		if err != nil || !closed.Load() {
			t.Errorf("Run returned %v, hook ran = %v", err, closed.Load())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return")
	}
}
