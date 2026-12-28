package main

import (
	"log"

	"github.com/goceleris/celeris"
)

func main() {
	s := celeris.New(celeris.Config{Addr: ":8080"})

	s.GET("/hello", func(c *celeris.Context) error {
		return c.String(200, "Hello, World!")
	})

	log.Fatal(s.Start())
}
