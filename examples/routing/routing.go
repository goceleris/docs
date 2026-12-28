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
// docs:start register
func Register(s *celeris.Server) {
	s.GET("/users", listUsers)
	s.POST("/users", createUser)
	s.GET("/users/:id", showUser)
	s.DELETE("/users/:id", requireAdmin, deleteUser) // middleware, then handler
}

// docs:end register

// Patterns shows the three kinds of segment.
// docs:start patterns
func Patterns(s *celeris.Server) {
	showFile := func(c *celeris.Context) error {
		return c.String(200, "showFile path=%q", c.Param("path"))
	}
	s.GET("/users/me", showMe)
	s.GET("/users/:id", showUser)
	s.GET("/files/*path", showFile)
}

// docs:end patterns

// Params reads a path parameter.
// docs:start params
func Params(s *celeris.Server) {
	s.GET("/orders/:id", func(c *celeris.Context) error {
		id, err := c.ParamInt64("id")
		if err != nil {
			return celeris.NewHTTPError(400, "id must be a number")
		}
		return c.JSON(200, map[string]int64{"id": id})
	})
}

// docs:end params

// docs:start keep
func Keep(s *celeris.Server, seen chan<- string) {
	s.GET("/visit/:name", func(c *celeris.Context) error {
		name := strings.Clone(c.Param("name")) // a copy, safe to keep
		seen <- name
		return c.NoContent(204)
	})
}

// docs:end keep

// Groups shares a prefix and middleware.
// docs:start groups
func Groups(s *celeris.Server) {
	api := s.Group("/api")
	api.GET("/status", showStatus) // GET /api/status

	v1 := api.Group("/v1", requireToken)
	v1.GET("/users", listUsers) // GET /api/v1/users, after requireToken
}

// docs:end groups

// Names builds URLs from route names.
// docs:start names
func Names(s *celeris.Server) (string, string, error) {
	s.GET("/users/:id/posts/:post", showPost).Name("post")

	// Both return "/users/42/posts/7".
	byPosition, err := s.URL("post", "42", "7")
	if err != nil {
		log.Fatal(err)
	}
	byName, err := s.URLMap("post", map[string]string{
		"id": "42", "post": "7",
	})
	return byPosition, byName, err
}

// docs:end names

// Unmatched answers requests no route takes.
// docs:start unmatched
func Unmatched(s *celeris.Server) {
	s.NotFound(func(c *celeris.Context) error {
		return c.JSON(404, map[string]string{"error": "no such resource"})
	})
	s.MethodNotAllowed(func(c *celeris.Context) error {
		return c.JSON(405, map[string]string{"error": "method not allowed"})
	})
}

// docs:end unmatched

// Dispatch moves blocking routes off the event loop.
// docs:start dispatch
func Dispatch(s *celeris.Server) {
	s.GET("/report", buildReport).Async()

	reports := s.Group("/reports").Async()
	reports.GET("/:id", showReport)
}

// docs:end dispatch

// docs:start list
func printRoutes(s *celeris.Server) {
	for _, r := range s.Routes() {
		log.Println(r.Method, r.Path)
	}
}

// docs:end list

// List prints the route table and returns its lines for the tests.
func List(s *celeris.Server) []string {
	printRoutes(s)
	var lines []string
	for _, r := range s.Routes() {
		lines = append(lines, r.Method+" "+r.Path)
	}
	return lines
}

// StdMethods is used by the tests.
var StdMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead, http.MethodOptions}

// IsDuplicateName reports whether err is the error TryName returns for a taken name.
func IsDuplicateName(err error) bool { return errors.Is(err, celeris.ErrDuplicateRouteName) }
