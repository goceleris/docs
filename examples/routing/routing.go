// Package routing holds the examples of the routing page. The page shows the
// regions between the docs:start and docs:end markers; routing_test.go runs
// the same functions and checks what the page says about them.
package routing

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/goceleris/celeris"
)

// The handlers the snippets name. Each answers with its own name, so a test can
// tell which route a request reached.
func say(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error {
		c.AddHeader("x-ran", name)
		return c.String(200, "%s", name)
	}
}

func through(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error {
		c.AddHeader("x-ran", name)
		return c.Next()
	}
}

var (
	listUsers   = say("listUsers")
	createUser  = say("createUser")
	showUser    = say("showUser")
	deleteUser  = say("deleteUser")
	showMe      = say("showMe")
	showStatus  = say("showStatus")
	showPost    = say("showPost")
	buildReport = say("buildReport")
	showReport  = say("showReport")

	requireAdmin = through("requireAdmin")
	requireToken = through("requireToken")
)

// Register is the first snippet of the page.
func Register(s *celeris.Server) {
	// docs:start register
	s.GET("/users", listUsers)
	s.POST("/users", createUser)
	s.GET("/users/:id", showUser)
	s.DELETE("/users/:id", requireAdmin, deleteUser) // middleware, then handler
	// docs:end register
}

// Patterns shows the three kinds of segment.
func Patterns(s *celeris.Server) {
	showFile := func(c *celeris.Context) error { return c.String(200, "showFile path=%q", c.Param("path")) }
	// docs:start patterns
	s.GET("/users/me", showMe)
	s.GET("/users/:id", showUser)
	s.GET("/files/*path", showFile)
	// docs:end patterns
}

// Params reads a path parameter.
func Params(s *celeris.Server) {
	// docs:start params
	s.GET("/orders/:id", func(c *celeris.Context) error {
		id, err := c.ParamInt64("id")
		if err != nil {
			return celeris.NewHTTPError(400, "id must be a number")
		}
		return c.JSON(200, map[string]int64{"id": id})
	})
	// docs:end params
}

// Keep stores a parameter beyond the request.
func Keep(s *celeris.Server, seen chan<- string) {
	s.GET("/visit/:name", func(c *celeris.Context) error {
		// docs:start keep
		name := strings.Clone(c.Param("name")) // safe to keep
		// docs:end keep
		seen <- name
		return c.NoContent(204)
	})
}

// Groups shares a prefix and middleware.
func Groups(s *celeris.Server) {
	// docs:start groups
	api := s.Group("/api")
	api.GET("/status", showStatus) // GET /api/status

	v1 := api.Group("/v1", requireToken)
	v1.GET("/users", listUsers) // GET /api/v1/users, after requireToken
	// docs:end groups
}

// Names builds URLs from route names.
func Names(s *celeris.Server) (string, string, error) {
	// docs:start names
	s.GET("/users/:id/posts/:post", showPost).Name("post")

	// Both return "/users/42/posts/7".
	byPosition, err := s.URL("post", "42", "7")
	if err != nil {
		log.Fatal(err)
	}
	byName, err := s.URLMap("post", map[string]string{
		"id": "42", "post": "7",
	})
	// docs:end names
	return byPosition, byName, err
}

// Unmatched answers requests no route takes.
func Unmatched(s *celeris.Server) {
	// docs:start unmatched
	s.NotFound(func(c *celeris.Context) error {
		return c.JSON(404, map[string]string{"error": "no such resource"})
	})
	s.MethodNotAllowed(func(c *celeris.Context) error {
		return c.JSON(405, map[string]string{"error": "method not allowed"})
	})
	// docs:end unmatched
}

// Dispatch moves blocking routes off the event loop.
func Dispatch(s *celeris.Server) {
	// docs:start dispatch
	s.GET("/report", buildReport).Async()

	reports := s.Group("/reports").Async()
	reports.GET("/:id", showReport)
	// docs:end dispatch
}

// List prints the route table.
func List(s *celeris.Server) []string {
	var lines []string
	// docs:start list
	for _, r := range s.Routes() {
		log.Println(r.Method, r.Path)
		// docs:end list
		lines = append(lines, r.Method+" "+r.Path)
		// docs:start list
	}
	// docs:end list
	return lines
}

// StdMethods is used by the tests.
var StdMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead, http.MethodOptions}

// IsDuplicateName reports whether err is the error TryName returns for a taken name.
func IsDuplicateName(err error) bool { return errors.Is(err, celeris.ErrDuplicateRouteName) }
