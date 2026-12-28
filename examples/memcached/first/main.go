// docs:start program
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/goceleris/celeris/driver/memcached"
)

func main() {
	client, err := memcached.NewClient("localhost:11211")
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.Set(ctx, "greeting", "hello", time.Minute); err != nil {
		log.Fatal(err)
	}
	value, err := client.Get(ctx, "greeting")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(value)

	_, err = client.Get(ctx, "nothing")
	fmt.Println(err)
}

// docs:end program
