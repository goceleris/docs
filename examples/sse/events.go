// Package events holds the examples of the server-sent events page.
package events

import (
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/sse"
)

// Clock sends the time every interval until the client leaves.
// docs:start basic
func Clock(s *celeris.Server, interval time.Duration) {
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
}

// docs:end basic

// Guarded rejects a client before the stream starts.
// docs:start connect
func Guarded(s *celeris.Server) {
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
}

// docs:end connect

// Greeted sends a first event from OnConnect, before Handler runs.
// docs:start greet
func Greeted(s *celeris.Server, news *sse.Broker) {
	s.GET("/live", sse.New(sse.Config{
		OnConnect: func(c *celeris.Context, client *sse.Client) error {
			return client.SendData("hello") // sent after the headers
		},
		Handler: func(client *sse.Client) {
			defer news.Subscribe(client)()
			<-client.Context().Done()
		},
	})).Async()
}

// docs:end greet

// News fans one event out to every subscriber.
// docs:start broker
func News(s *celeris.Server) (publish func(string), broker *sse.Broker) {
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
	return publish, news
}

// docs:end broker

// Resume replays what a returning client missed.
// docs:start replay
func Resume(s *celeris.Server) (publish func(string)) {
	news := sse.NewBroker(sse.BrokerConfig{
		ReplayStore: sse.NewRingBuffer(1000), // the last 1000 events
	})
	s.GET("/feed", sse.New(sse.Config{
		Handler: func(client *sse.Client) {
			unsubscribe := news.Subscribe(client) // replays to a returner
			defer unsubscribe()
			<-client.Context().Done()
		},
	})).Async()
	s.OnShutdown(closeOnShutdown(news))

	return func(headline string) {
		news.Publish(sse.Event{Data: headline}) // recorded, then sent
	}
}

// docs:end replay

// Feed sends n events of size bytes to a client that may read slowly.
// docs:start paced
func Feed(s *celeris.Server, event string, n int) {
	s.GET("/feed", sse.New(sse.Config{
		Handler: func(client *sse.Client) {
			for range n {
				if client.SendData(event) != nil {
					return // the client left, or the stream ended
				}
			}
		},
	})).Async()
}

// docs:end paced
