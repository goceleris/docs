// Package streaming holds the examples of the streaming page.
package streaming

import (
	"fmt"
	"io"
	"time"

	"github.com/goceleris/celeris"
)

// Count streams one line per tick.
func Count(s *celeris.Server, n int, tick time.Duration, ended chan<- error) {
	// docs:start stream
	s.GET("/count", func(c *celeris.Context) error {
		sw := c.StreamWriter()
		if sw == nil { // a middleware is buffering the response
			return celeris.NewHTTPError(500, "cannot stream here")
		}
		done := c.Detach()
		send := func() {
			var err error
			defer func() { done(); finished(ended, err) }()
			defer sw.Close()

			headers := [][2]string{{"content-type", "text/plain"}}
			if err = sw.WriteHeader(200, headers); err != nil {
				return
			}
			for i := range n {
				if _, err = sw.Write(fmt.Appendf(nil, "%d\n", i)); err != nil {
					return // the client is gone
				}
				if err = sw.Flush(); err != nil {
					return
				}
				time.Sleep(tick)
			}
		}
		if c.EngineSupportsAsyncDetach() {
			go send() // the handler returns, the stream goes on
		} else {
			send() // Std and HTTP/2 end the response with the handler
		}
		return nil
	}).Async()
	// docs:end stream
}

func finished(ch chan<- error, err error) {
	if ch != nil {
		ch <- err
	}
}

// Export sends a reader's content in one response.
func Export(s *celeris.Server, open func() io.Reader) {
	// docs:start reader
	s.GET("/export", func(c *celeris.Context) error {
		return c.StreamReader(200, "text/csv", open())
	})
	// docs:end reader
}

// Raw takes over the connection.
func Raw(s *celeris.Server) {
	// docs:start hijack
	s.GET("/raw", func(c *celeris.Context) error {
		conn, err := c.Hijack()
		if err != nil {
			return err
		}
		defer conn.Close()
		_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\nraw\n")
		return err
	})
	// docs:end hijack
}
