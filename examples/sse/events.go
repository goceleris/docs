// Package events holds the examples of the server-sent events page.
package events

import (
	"context"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/sse"
)

// Clock sends the time every interval until the client leaves.
func Clock(s *celeris.Server, interval time.Duration) {
	// docs:start basic
	s.GET("/events", sse.New(sse.Config{
		Handler: func(client *sse.Client) {
			tick := time.NewTicker(interval)
			defer tick.Stop()
			for {
				select {
				case <-client.Context().Done():
					return // the client has gone
				case now := <-tick.C:
					err := client.Send(sse.Event{
						Event: "time",
						Data:  now.Format(time.RFC3339),
					})
					if err != nil {
						return
					}
				}
			}
		},
	})).Async()
	// docs:end basic
}

// Guarded rejects a client before the stream starts.
func Guarded(s *celeris.Server) {
	// docs:start connect
	s.GET("/private", sse.New(sse.Config{
		OnConnect: func(c *celeris.Context, client *sse.Client) error {
			if c.Query("token") != "secret" {
				return celeris.NewHTTPError(401, "no token")
			}
			return nil
		},
		Handler: func(client *sse.Client) {
			_ = client.SendData("welcome")
		},
	})).Async()
	// docs:end connect
}

// News fans one event out to every subscriber.
func News(s *celeris.Server) (publish func(string), broker *sse.Broker) {
	// docs:start broker
	news := sse.NewBroker(sse.BrokerConfig{})
	s.GET("/news", sse.New(sse.Config{
		Handler: func(client *sse.Client) {
			unsubscribe := news.Subscribe(client)
			defer unsubscribe()
			<-client.Context().Done()
		},
	})).Async()
	s.OnShutdown(closeOnShutdown(news))

	publish = func(headline string) {
		news.Publish(sse.Event{Data: headline}) // to every client
	}
	// docs:end broker
	return publish, news
}

// Resume replays what a returning client missed.
func Resume(s *celeris.Server, updates func(context.Context) <-chan string) {
	// docs:start replay
	history := sse.NewRingBuffer(1000) // the last 1000 events
	s.GET("/feed", sse.New(sse.Config{
		ReplayStore: history,
		Handler: func(client *sse.Client) {
			for line := range updates(client.Context()) {
				if client.SendData(line) != nil { // recorded in history
					return
				}
			}
		},
	})).Async()
	// docs:end replay
}
