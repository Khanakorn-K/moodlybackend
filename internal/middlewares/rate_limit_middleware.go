package middlewares

import (
	"context"
	"fmt"
	"log"
	"math"
	"moodly/pkg"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const rateLimitRedisTimeout = 2 * time.Second

// Atomic fixed-window counter: increments key, sets expiration on first hit,
// and repairs expiration if an existing key lacks a TTL.
var rateLimitScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
local ttl = redis.call("PTTL", KEYS[1])
if ttl < 0 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
	ttl = tonumber(ARGV[1])
end
return {current, ttl}
`)

// RateLimitConfig configures the Redis-backed rate limiter middleware.
type RateLimitConfig struct {
	Limit   int
	Window  time.Duration
	Prefix  string
	KeyFunc func(*gin.Context) string
}

// RateLimitMiddleware enforces a fixed-window request limit backed by Redis.
// Fails open when Redis is nil or unreachable so API availability is preserved.
func RateLimitMiddleware(client *redis.Client, cfg RateLimitConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		if client == nil || cfg.Limit <= 0 || cfg.Window <= 0 {
			c.Next()
			return
		}

		identifier := defaultRateLimitIdentifier(c)
		if cfg.KeyFunc != nil {
			if custom := cfg.KeyFunc(c); custom != "" {
				identifier = custom
			}
		}

		prefix := cfg.Prefix
		if prefix == "" {
			prefix = "global"
		}

		key := fmt.Sprintf("rate_limit:%s:%s", prefix, identifier)

		ctx, cancel := context.WithTimeout(c.Request.Context(), rateLimitRedisTimeout)
		defer cancel()

		res, err := rateLimitScript.Run(ctx, client, []string{key}, cfg.Window.Milliseconds()).Result()
		if err != nil {
			log.Println("warning: rate limiter redis error (failing open):", err)
			c.Next()
			return
		}

		count, pttlMs, ok := parseRateLimitResult(res)
		if !ok {
			c.Next()
			return
		}

		remaining := cfg.Limit - int(count)
		if remaining < 0 {
			remaining = 0
		}

		resetDuration := time.Duration(pttlMs) * time.Millisecond
		if resetDuration <= 0 {
			resetDuration = cfg.Window
		}
		resetAt := time.Now().Add(resetDuration).Unix()

		c.Header("X-RateLimit-Limit", strconv.Itoa(cfg.Limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		c.Header("X-RateLimit-Reset", strconv.FormatInt(resetAt, 10))

		if int(count) > cfg.Limit {
			retryAfter := int(math.Ceil(resetDuration.Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}

			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"message":     "too many requests, please try again later",
				"retry_after": retryAfter,
			})
			return
		}

		c.Next()
	}
}

func defaultRateLimitIdentifier(c *gin.Context) string {
	if userID, ok := pkg.GetUserIDFromContext(c); ok && userID > 0 {
		return fmt.Sprintf("user:%d", userID)
	}
	return fmt.Sprintf("ip:%s", c.ClientIP())
}

func parseRateLimitResult(res any) (int64, int64, bool) {
	values, ok := res.([]any)
	if !ok || len(values) < 2 {
		return 0, 0, false
	}

	count, ok1 := values[0].(int64)
	pttlMs, ok2 := values[1].(int64)
	if !ok1 || !ok2 {
		return 0, 0, false
	}

	return count, pttlMs, true
}
