package errorhandling

import (
	"errors"

	"github.com/goceleris/celeris"
)

// ReturnForTest registers the Return example over a fake store.
func ReturnForTest(s *celeris.Server) {
	Return(s, func(id string) (user, error) {
		switch id {
		case "none":
			return user{}, errNoRows
		case "down":
			return user{}, errors.New("connection refused")
		}
		return user{Name: "ada"}, nil
	})
}
