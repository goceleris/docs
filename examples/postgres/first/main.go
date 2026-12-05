// docs:start program
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/goceleris/celeris/driver/postgres"
)

func main() {
	dsn := flag.String("dsn", "postgres://postgres:docs@localhost:5432/postgres?sslmode=disable", "database")
	flag.Parse()

	pool, err := postgres.Open(*dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	var sum int
	err = pool.QueryRow(context.Background(), "SELECT $1::int + $2::int", 2, 3).Scan(&sum)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("sum:", sum)
}

// docs:end program
