package common

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	RDB          *redis.Client
	RedisEnabled bool
)

// InitRedis connects to Redis when connString is set; with an empty string Redis stays disabled.
func InitRedis(connString string) error {
	if connString == "" {
		SysLog("REDIS_CONN_STRING not set, Redis disabled")
		RedisEnabled = false
		return nil
	}
	opt, err := redis.ParseURL(connString)
	if err != nil {
		return err
	}
	client := redis.NewClient(opt)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return err
	}
	RDB = client
	RedisEnabled = true
	SysLog("Redis connected")
	return nil
}
