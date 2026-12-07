// Package requesthandling holds the examples of the request handling page.
package requesthandling

import (
	"io"

	"github.com/goceleris/celeris"
)

// docs:start query

func search(c *celeris.Context) error {
	term := c.Query("q")
	page := c.QueryInt("page", 1)
	tags := c.QueryValues("tag")
	return c.String(200, "%q page %d tags %q", term, page, tags)
}

// docs:end query

// docs:start headers

func whoami(c *celeris.Context) error {
	agent := c.Header("user-agent")
	session, err := c.Cookie("session")
	if err != nil {
		session = "none"
	}
	return c.String(200, "%s %s", agent, session)
}

// docs:end headers

// docs:start body

func store(c *celeris.Context) error {
	body := c.BodyCopy() // Body is valid only until the handler returns
	go func() { _ = len(body) }()
	return c.NoContent(202)
}

// docs:end body

// docs:start upload

func upload(c *celeris.Context) error {
	file, header, err := c.FormFile("file")
	if err != nil {
		return celeris.NewHTTPError(400, "no file")
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	note := c.FormValue("note")
	return c.String(200, "%s %d %s", header.Filename, len(data), note)
}

// docs:end upload

// The handlers above, for the tests.
var (
	Search = search
	Whoami = whoami
	Store  = store
	Upload = upload
)
