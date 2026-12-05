// docs:start program
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/goceleris/celeris/driver/postgres"
)

func main() {
	pool, err := postgres.Open(
		"postgres://postgres:docs@localhost:5432/postgres")
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	var sum int
	ctx := context.Background()
	err = pool.QueryRow(ctx, "SELECT $1::int + $2::int", 2, 3).Scan(&sum)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("sum:", sum)
}

// docs:end program
