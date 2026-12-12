// Package upgrading holds the code of the page on upgrading from v1.5.
package upgrading

import (
	"errors"
	"time"

	"github.com/goceleris/celeris"
)

// docs:start settings
// likeV15 asks for what v1.5 did where v1.6.0 chose otherwise.
func likeV15(proxies []string) celeris.Config {
	return celeris.Config{
		// Whose X-Forwarded-For ClientIP believes. v1.5 believed anyone's.
		TrustedProxies: proxies,
		// Bodies up to 100 MiB. The limit is now 4 MiB.
		MaxRequestBodySize: 100 << 20,
		// 405 again for HEAD and OPTIONS that no route names.
		DisableAutoHEAD:    true,
		DisableAutoOPTIONS: true,
		// v1.5 set this on every accepted socket.
		SocketBusyPoll: 50 * time.Microsecond,
	}
}

// docs:end settings

// LikeV15 is likeV15 for the tests.
func LikeV15(proxies []string) celeris.Config { return likeV15(proxies) }

// docs:start binderror
func search(c *celeris.Context) error {
	var q struct {
		Page int `query:"page"`
	}
	if err := c.BindQuery(&q); err != nil {
		// err.(*celeris.BindError) no longer matches a wrapped error.
		var bad *celeris.BindError
		if errors.As(err, &bad) {
			return celeris.NewHTTPError(400, "bad value for "+bad.Key)
		}
		return err // answered 400 as well
	}
	return c.String(200, "page %d", q.Page)
}

// docs:end binderror

// Search registers search.
func Search(s *celeris.Server) { s.GET("/search", search) }
