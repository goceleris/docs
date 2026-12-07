// Package responses holds the examples of the responses page.
package responses

import (
	"time"

	"github.com/goceleris/celeris"
)

// docs:start json

type user struct {
	ID   int    `json:"id" xml:"id"`
	Name string `json:"name" xml:"name"`
}

func show(s *celeris.Server) {
	s.GET("/users/:id", func(c *celeris.Context) error {
		return c.JSON(200, user{ID: 7, Name: "Ada"})
	})
}

// docs:end json

// docs:start headers

func download(s *celeris.Server) {
	s.GET("/report", func(c *celeris.Context) error {
		c.SetHeader("cache-control", "no-store") // one value
		c.AddHeader("link", "</style.css>; rel=preload")
		c.AddHeader("link", "</app.js>; rel=preload") // a second line
		c.Attachment("report.csv")
		return c.Blob(200, "text/csv", []byte("id,name\n7,Ada\n"))
	})
}

// docs:end headers

// docs:start cookies

func theme(s *celeris.Server) {
	s.POST("/theme", func(c *celeris.Context) error {
		c.SetCookie(&celeris.Cookie{
			Name:     "theme",
			Value:    "dark",
			Path:     "/",
			MaxAge:   int((30 * 24 * time.Hour).Seconds()),
			Secure:   true,
			HTTPOnly: true,
			SameSite: celeris.SameSiteLaxMode,
		})
		return c.NoContent(204)
	})
	s.DELETE("/theme", func(c *celeris.Context) error {
		c.DeleteCookie("theme", "/") // the same path as when it was set
		return c.NoContent(204)
	})
}

// docs:end cookies

// docs:start negotiate

func either(s *celeris.Server) {
	s.GET("/me", func(c *celeris.Context) error {
		return c.Respond(200, user{ID: 7, Name: "Ada"}) // JSON, XML or text
	})
	s.GET("/page", func(c *celeris.Context) error {
		switch c.Negotiate("text/html", "application/json") {
		case "text/html":
			return c.HTML(200, "<p>Ada</p>")
		case "application/json":
			return c.JSON(200, user{ID: 7, Name: "Ada"})
		}
		return c.NoContent(406)
	})
}

// docs:end negotiate

// docs:start redirect

func moved(s *celeris.Server) {
	s.GET("/old", func(c *celeris.Context) error {
		return c.Redirect(308, "/new") // 308 keeps the method
	})
}

// docs:end redirect

// The functions above, for the tests.
var (
	Show     = show
	Download = download
	Theme    = theme
	Either   = either
	Moved    = moved
)
