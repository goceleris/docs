// Package contextref holds the example of the Context API reference.
package contextref

import "github.com/goceleris/celeris"

// docs:start profile

func profile(s *celeris.Server) {
	s.GET("/users/:id", func(c *celeris.Context) error {
		id, err := c.ParamInt("id") // the request line and parameters
		if err != nil {
			return celeris.NewHTTPError(400, "the id is not a number")
		}
		lang := c.AcceptsLanguages("en", "fr") // headers, cookies, the body
		c.SetHeader("content-language", lang)  // response headers
		return c.JSON(200, map[string]any{"id": id, "lang": lang})
	})
}

// docs:end profile

// Profile is profile, for the tests.
var Profile = profile
