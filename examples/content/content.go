// Package content holds the examples of the content middleware page.
package content

import (
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/cache"
	"github.com/goceleris/celeris/middleware/compress"
	"github.com/goceleris/celeris/middleware/etag"
	"github.com/goceleris/celeris/middleware/protobuf"
	"github.com/goceleris/celeris/middleware/swagger"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// docs:start compress

func compressed(s *celeris.Server) {
	s.Use(compress.New(compress.Config{MinLength: 512}))
}

// docs:end compress

// docs:start etag

func validated(s *celeris.Server) {
	s.Use(compress.New())
	s.Use(etag.New())
}

// docs:end etag

// docs:start cache

func cached(s *celeris.Server) {
	r := s.GET("/rates", cache.New(cache.Config{TTL: time.Minute}), rates)
	r.Async() // misses wait for one run of rates, off the event loop
}

// docs:end cache

func rates(c *celeris.Context) error {
	return c.String(200, "rates at %d", time.Now().UnixNano())
}

// docs:start protobuf

func echo(c *celeris.Context) error {
	var in wrapperspb.StringValue
	if err := protobuf.Bind(c, &in); err != nil {
		return celeris.NewHTTPError(400, "not a protobuf body")
	}
	return protobuf.Write(c, 200, wrapperspb.String("hello "+in.Value))
}

// docs:end protobuf

// docs:start swagger

func documented(s *celeris.Server, spec []byte) {
	s.Use(swagger.New(swagger.Config{SpecContent: spec, BasePath: "/docs"}))
}

// docs:end swagger

// The functions above, for the tests.
var (
	Compressed = compressed
	Validated  = validated
	Cached     = cached
	Echo       = echo
	Documented = documented
)
