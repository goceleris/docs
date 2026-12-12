package behaviour_test

import "github.com/goceleris/celeris"

// Tests of behaviour that is expected to change go here, one per open defect.
// None is open now: the shutdown deadline of the native engines was the last.

func ok(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error { return c.String(200, "%s %s", name, c.Param("id")) }
}
