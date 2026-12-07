// Package configuration holds the examples of the configuration page.
package configuration

import (
	"time"

	"github.com/goceleris/celeris"
)

// docs:start config

func configure() celeris.Config {
	return celeris.Config{
		Addr:               ":8080",
		ReadTimeout:        30 * time.Second,
		MaxRequestBodySize: 16 << 20, // 16 MiB
	}
}

// docs:end config

// docs:start callbacks

func watched(connections *int64) celeris.Config {
	return celeris.Config{
		OnConnect:    func(addr string) { *connections++ },
		OnDisconnect: func(addr string) { *connections-- },
	}
}

// docs:end callbacks

// The functions above, for the tests.
var (
	Configure = configure
	Watched   = watched
)
