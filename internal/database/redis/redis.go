package redis

import (
	"fmt"
	"os"

	"github.com/redis/go-redis/v9"
)

func NewRedisCleint(port string) *redis.Client {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("localhost:%s", port),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       0,
	})

	return rdb
}
