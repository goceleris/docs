// Command server is the example of the deployment page: the production function
// behind a signal, configured by environment variables.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/goceleris/docs/examples/deployment"
)

// docs:start main

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)
	defer stop()

	notice := 5 * time.Second
	if v, err := time.ParseDuration(os.Getenv("NOTICE")); err == nil {
		notice = v
	}
	var proxies []string
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		proxies = strings.Split(v, ",")
	}
	if err := deployment.Production(ctx, ":8080", proxies, notice); err != nil {
		log.Fatal(err)
	}
}

// docs:end main
