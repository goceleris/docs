// Package staticfiles holds the examples of the static files page.
package staticfiles

import (
	"embed"
	"io/fs"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/static"
)

// Directory serves a directory under a prefix.
func Directory(s *celeris.Server, dir string) {
	// docs:start directory
	s.Static("/assets", dir) // GET /assets/css/site.css
	// docs:end directory
}

// App serves a single-page application beside an API.
func App(s *celeris.Server, dir string) {
	// docs:start middleware
	s.Use(static.New(static.Config{
		Root:     dir,
		Prefix:   "/app",    // GET /app/...
		SPA:      true,      // unknown paths get index.html
		MaxAge:   time.Hour, // Cache-Control: max-age=3600
		Compress: true,      // use app.js.br or app.js.gz when present
	}))
	// docs:end middleware
}

// docs:start embed

//go:embed public
var files embed.FS

func serveEmbedded(s *celeris.Server) error {
	public, err := fs.Sub(files, "public")
	if err != nil {
		return err
	}
	s.Use(static.New(static.Config{FS: public, Prefix: "/static"}))
	return nil
}

// docs:end embed

// Embedded registers the embedded example.
func Embedded(s *celeris.Server) error { return serveEmbedded(s) }

// One sends single files from handlers.
func One(s *celeris.Server, reports string) {
	// docs:start one
	s.GET("/report", func(c *celeris.Context) error {
		return c.File(reports + "/latest.pdf") // a path your code chose
	})
	s.GET("/reports/*name", func(c *celeris.Context) error {
		c.Attachment("report.pdf")                     // download, not display
		return c.FileFromDir(reports, c.Param("name")) // a path from the client
	})
	s.GET("/theme.css", func(c *celeris.Context) error {
		return c.FileFromFS("public/css/site.css", files)
	})
	// docs:end one
}
