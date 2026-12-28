package contextref_test

import (
	"testing"

	"github.com/goceleris/celeris"
	ex "github.com/goceleris/docs/examples/contextref"
	"github.com/goceleris/docs/examples/harness"
)

// "The handler reads a number from the path and a language, and answers JSON."
func TestProfile(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Profile)
		got := harness.Do(t, addr, "GET", "/users/7", "accept-language: fr")
		if got.Status != 200 || got.Body != `{"id":7,"lang":"fr"}` || got.Header.Get("content-language") != "fr" {
			t.Errorf("%d %q %q", got.Status, got.Body, got.Header.Get("content-language"))
		}
		if got := harness.Do(t, addr, "GET", "/users/x"); got.Status != 400 {
			t.Errorf("not a number: %d", got.Status)
		}
	})
}
