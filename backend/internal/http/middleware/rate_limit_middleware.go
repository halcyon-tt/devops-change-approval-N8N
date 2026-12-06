package middleware

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var slidingWindowLua = redis.NewScript(`
	local key = KEYS[1]
	local now = tonumber(ARGV[1])
	local window = tonumber(ARGV[2])
	local limit = tonumber(ARGV[3])
	local member = ARGV[4]

	redis.call("ZREMRANGEBYSCORE", key, 0, now - window)
	local count = redis.call("ZCARD", key)
	if count >= limit then
		return {0, 0}
	end

	redis.call("ZADD", key, now, member)
	redis.call("PEXPIRE", key, window)
	return {1, limit - count - 1}
	`)

func RateLimit(
	rdb *redis.Client,
	prefix string,
	limit int,
	window time.Duration,
	keyFn func(fiber.Ctx) string,
) fiber.Handler {
	return func(c fiber.Ctx) error {
		if rdb == nil {
			return c.Next()
		}
		id := keyFn(c)
		if id == "" {
			return c.Next()
		}
		key := fmt.Sprintf("rl:%s:%s", prefix, id)
		nowMs := time.Now().UnixMilli()
		member := fmt.Sprintf("%d-%s", nowMs, uuid.NewString())

		res, err := slidingWindowLua.Run(
			context.Background(),
			rdb,
			[]string{key},
			nowMs,
			window.Milliseconds(),
			limit,
			member,
		).Int64Slice()

		if err != nil || len(res) < 2 {
			return c.Next()
		}

		c.Set("X-RateLimit-Remaining", strconv.FormatInt(res[1], 10))
		if res[0] == 0 {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"message": "	请求过于频繁，请稍后再试",
			})
		}
		return c.Next()
	}
}
