// Package pinning holds the examples of the CPU pinning page.
package pinning

import (
	"os/exec"

	"github.com/goceleris/celeris"
)

// Loops reports how many event loops the server started.
func Loops(s *celeris.Server) {
	// docs:start loops
	s.GET("/debug/loops", func(c *celeris.Context) error {
		info := s.EngineInfo()
		return c.String(200, "%d", info.Metrics.Workers)
	})
	// docs:end loops
}

// Command runs a program from a route that is not pinned.
func Command(s *celeris.Server) {
	// docs:start command
	s.GET("/convert", func(c *celeris.Context) error {
		out, err := exec.Command("nproc").Output() // may use every CPU
		if err != nil {
			return err
		}
		return c.Blob(200, "text/plain", out)
	}).Async()
	// docs:end command
}
