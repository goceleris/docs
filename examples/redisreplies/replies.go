// Package redisreplies holds the examples of the Redis replies page.
package redisreplies

import (
	"context"
	"errors"
	"fmt"

	"github.com/goceleris/celeris/driver/redis"
)

// docs:start do

// pairs counts the fields of a hash from the reply itself.
func pairs(
	ctx context.Context, client *redis.Client, key string,
) (int, error) {
	v, err := client.Do(ctx, "HGETALL", key)
	if err != nil {
		return 0, err
	}
	switch v.Type {
	case redis.TyMap: // RESP3
		return len(v.Map), nil
	case redis.TyArray: // RESP2: field, value, field, value
		return len(v.Array) / 2, nil
	}
	return 0, fmt.Errorf("HGETALL replied with %v", v.Type)
}

// docs:end do

// docs:start helpers

func helpers(ctx context.Context, client *redis.Client) error {
	kind, err := client.DoString(ctx, "TYPE", "queue")
	if err != nil {
		return err
	}
	length, err := client.DoInt(ctx, "LLEN", "queue")
	if err != nil {
		return err
	}
	jobs, err := client.DoSlice(ctx, "LRANGE", "queue", 0, 9)
	if err != nil {
		return err
	}
	fmt.Println(kind, length, jobs)
	return nil
}

// docs:end helpers

// docs:start missing

// names reads several keys and leaves out the ones that do not exist.
func names(
	ctx context.Context, client *redis.Client, keys ...any,
) ([]string, error) {
	v, err := client.Do(ctx, append([]any{"MGET"}, keys...)...)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, element := range v.Array {
		if element.Type != redis.TyNull {
			found = append(found, string(element.Str))
		}
	}
	return found, nil
}

// docs:end missing

// docs:start errors

func push(ctx context.Context, client *redis.Client, key string) error {
	_, err := client.Do(ctx, "LPUSH", key, "job")
	var reply *redis.RedisError
	if errors.As(err, &reply) && reply.Prefix == "WRONGTYPE" {
		return fmt.Errorf("%s is not a list: %w", key, err)
	}
	return err
}

// docs:end errors

// The functions above, for the tests.
var (
	Pairs   = pairs
	Helpers = helpers
	Names   = names
	Push    = push
)
