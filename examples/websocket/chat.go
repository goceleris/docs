// Package chat holds the examples of the WebSocket page.
package chat

import (
	"context"
	"net/url"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/websocket"
)

// Echo answers every message with itself.
// docs:start echo
func Echo(s *celeris.Server) {
	s.GET("/ws", websocket.New(websocket.Config{
		Handler: func(c *websocket.Conn) {
			for {
				kind, msg, err := c.ReadMessage()
				if err != nil {
					return // closed: returning ends the connection
				}
				if err := c.WriteMessage(kind, msg); err != nil {
					return
				}
			}
		},
		IdleTimeout: time.Minute,
	}))
}

// docs:end echo

// Origins accepts browsers from one other site.
// docs:start origin
func Origins(s *celeris.Server) {
	s.GET("/feed", websocket.New(websocket.Config{
		CheckOrigin: func(c *celeris.Context) bool {
			origin, err := url.Parse(c.Header("origin"))
			return err == nil && origin.Host == "app.example.com"
		},
		Handler: func(c *websocket.Conn) {
			_ = c.WriteText([]byte("hello"))
		},
	}))
}

// docs:end origin

// Room sends what one client says to all of them.
// docs:start hub
func Room(s *celeris.Server) *websocket.Hub {
	room := websocket.NewHub(websocket.HubConfig{})
	s.GET("/room", websocket.New(websocket.Config{
		Handler: func(c *websocket.Conn) {
			leave := room.Register(c)
			defer leave()
			for {
				_, msg, err := c.ReadMessage()
				if err != nil {
					return
				}
				_, _ = room.Broadcast(websocket.TextMessage, msg)
			}
		},
	}))
	s.OnShutdown(func(context.Context) { room.Close() })
	return room
}

// docs:end hub

// Tune raises the garbage collector's target for large messages.
// docs:start gc
func Tune() celeris.Config {
	cfg := celeris.Config{
		Addr:      ":8080",
		GCPercent: 400, // 0, the default, leaves the runtime alone
	}
	return cfg
}

// docs:end gc
