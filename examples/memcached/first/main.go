// docs:start program
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/goceleris/celeris/driver/memcached"
)

func main() {
	addr := flag.String("addr", "localhost:11211", "memcached address")
	flag.Parse()

	client, err := memcached.NewClient(*addr)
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
