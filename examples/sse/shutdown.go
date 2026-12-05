package events

import (
	"context"

	"github.com/goceleris/celeris/middleware/sse"
)

func closeOnShutdown(b *sse.Broker) func(context.Context) {
	return func(context.Context) { b.Close() }
}
