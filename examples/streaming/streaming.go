// Package streaming holds the examples of the streaming page.
package streaming

import (
	"fmt"
	"io"
	"time"

	"github.com/goceleris/celeris"
)

// Count streams one line per tick.
// docs:start stream
func Count(s *celeris.Server) {
	s.GET("/count", func(c *celeris.Context) error {
		sw := c.StreamWriter()
		if sw == nil { // a middleware is buffering the response
			return celeris.NewHTTPError(500, "cannot stream here")
		}
		done := c.Detach()
		send := func() {
			defer done()
			defer sw.Close()

			headers := [][2]string{{"content-type", "text/plain"}}
			if err := sw.WriteHeader(200, headers); err != nil {
				return
			}
			for i := range 5 {
				if _, err := fmt.Fprintln(sw, i); err != nil {
					return // the client has gone
				}
				if err := sw.Flush(); err != nil {
					return
				}
				time.Sleep(500 * time.Millisecond)
			}
		}
		if c.EngineSupportsAsyncDetach() {
			go send() // the handler returns, the stream goes on
		} else {
			send() // Std and HTTP/2 end the response with the handler
		}
		return nil
	}).Async()
}

// docs:end stream

// Export sends a reader's content in one response.
// docs:start reader
func Export(s *celeris.Server, open func() io.Reader) {
	s.GET("/export", func(c *celeris.Context) error {
		return c.StreamReader(200, "text/csv", open())
	})
}

// docs:end reader

// Raw takes over the connection.
// docs:start hijack
func Raw(s *celeris.Server) {
	s.GET("/raw", func(c *celeris.Context) error {
		conn, err := c.Hijack()
		if err != nil {
			return err
		}
		defer conn.Close()
		const reply = "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\nraw\n"
		_, err = io.WriteString(conn, reply)
		return err
	})
}

// docs:end hijack
