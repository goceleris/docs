package upgrading

import (
	"io"
	"log/slog"
	"strings"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/celeristest"
	"github.com/goceleris/celeris/driver/postgres"
	"github.com/goceleris/celeris/driver/redis"
	"github.com/goceleris/celeris/middleware/basicauth"
	"github.com/goceleris/celeris/middleware/cache"
	"github.com/goceleris/celeris/middleware/csrf"
	"github.com/goceleris/celeris/middleware/ratelimit"
	"github.com/goceleris/celeris/middleware/recovery"
	"github.com/goceleris/celeris/middleware/session"
	"github.com/goceleris/celeris/middleware/store"
	"github.com/goceleris/celeris/middleware/swagger"
)

// replacements uses every name the table of the page says to write, so that
// the page stops compiling when one of them goes.
func replacements(s *celeris.Server, level slog.Level) {
	s.GET("/a", search).Async()
	s.GET("/b", search).Sync()
	s.GET("/c", func(c *celeris.Context) error {
		if v, ok := c.FormValueOK("body"); ok {
			return c.StreamReader(200, "text/plain", strings.NewReader(v))
		}
		return c.StreamReader(200, "text/plain", io.LimitReader(nil, 0))
	})

	r := recovery.Config{
		ErrorHandler: func(c *celeris.Context, err error) error { return err },
		LogLevel:     level,
	}
	_ = r.LogLevel.Level()

	var kv store.KV = store.NewMemoryKV(store.MemoryKVConfig{})
	_ = csrf.Config{Storage: kv}
	_ = session.Config{Store: kv}
	_ = ratelimit.Config{
		ErrorHandler: func(c *celeris.Context, err error) error { return err },
	}
	_ = basicauth.VerifyPassword(basicauth.HashPasswordPBKDF2("pw"), "pw")
	_ = cache.Config{DisableSingleflight: true, IgnoreCacheControl: true}
	_ = swagger.OAuth2Config{DisablePKCE: true}
	_ = celeristest.NewContext
	_ = celeristest.WithParam
	_ = postgres.ErrNoLastInsertID
	var (
		_ redis.Value
		_ redis.KV
		_ redis.Type
		_ *postgres.PGError
		_ celeris.EngineMetrics
	)
}
