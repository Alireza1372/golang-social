package cache

import "github.com/redis/go-redis/v9"

//"github.com/go-redis/redis/v8"
//"github.com/redis/go-redis"

func NewRedisClient(addr string, pw string, db int) *redis.Client {

	return redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: pw,
		DB:       db,
	})
}
