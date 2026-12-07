// Package binding holds the examples of the binding and validation page.
package binding

import (
	"errors"
	"strings"

	"github.com/goceleris/celeris"
)

// docs:start body

type newUser struct {
	Name  string `json:"name" xml:"name"`
	Email string `json:"email" xml:"email"`
}

func create(s *celeris.Server) {
	s.POST("/users", func(c *celeris.Context) error {
		var u newUser
		if err := c.Bind(&u); err != nil {
			return err // 400 for a body that does not decode
		}
		return c.JSON(201, u)
	})
}

// docs:end body

// docs:start all

type search struct {
	Org   string `param:"org"`
	Query string `query:"q"`
	Page  int    `query:"page" default:"1"`
	Trace string `header:"x-trace-id"`
}

func find(s *celeris.Server) {
	s.GET("/orgs/:org/search", func(c *celeris.Context) error {
		var in search
		if err := c.BindAll(&in); err != nil {
			return err
		}
		return c.JSON(200, in)
	})
}

// docs:end all

// docs:start update

type rename struct {
	ID   int    `param:"id"`
	Name string `json:"name" form:"name"`
}

func update(s *celeris.Server) {
	s.PUT("/users/:id", func(c *celeris.Context) error {
		var in rename
		if err := c.BindAll(&in); err != nil {
			return err
		}
		return c.JSON(200, in)
	})
}

// docs:end update

// docs:start bad

func explain(s *celeris.Server) {
	s.GET("/items", func(c *celeris.Context) error {
		var in struct {
			Limit int `query:"limit"`
		}
		err := c.BindQuery(&in)
		var bad *celeris.BindError
		if errors.As(err, &bad) {
			return c.JSON(400, map[string]string{
				"field": bad.Key,
				"value": bad.Value,
			})
		}
		if err != nil {
			return err
		}
		return c.JSON(200, in)
	})
}

// docs:end bad

// docs:start validate

type signup struct {
	Email string `json:"email"`
}

type rules struct{}

func (rules) Validate(v any) error {
	if s, ok := v.(*signup); ok && !strings.Contains(s.Email, "@") {
		return celeris.NewHTTPError(422, "email is not valid")
	}
	return nil
}

func register(s *celeris.Server) {
	celeris.SetValidator(rules{}) // once, for the whole process
	s.POST("/signup", func(c *celeris.Context) error {
		var in signup
		if err := c.BindAndValidate(&in); err != nil {
			return err
		}
		return c.NoContent(204)
	})
}

// docs:end validate

// The functions above, for the tests.
var (
	Create   = create
	Find     = find
	Explain  = explain
	Register = register
	Update   = update
)
