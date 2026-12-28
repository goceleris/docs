// docs:start program
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/goceleris/celeris/driver/redis"
)

func main() {
	client, err := redis.NewClient("localhost:6379")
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
