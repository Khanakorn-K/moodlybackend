package repositoriesimpl

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	defaultCacheTTL     = 10 * time.Minute
	defaultRedisTimeout = 2 * time.Second
)

// getCache reads and JSON-unmarshals a cached value from Redis.
// Returns (nil, false) on nil client, cache miss, timeout, or invalid payload so callers fall back to DB.
func getCache[T any](client *redis.Client, key string) (*T, bool) {
	if client == nil {
		return nil, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultRedisTimeout)
	defer cancel()

	cached, err := client.Get(ctx, key).Result()
	if err != nil {
		return nil, false
	}

	var value T
	if err := json.Unmarshal([]byte(cached), &value); err != nil {
		return nil, false
	}

	return &value, true
}

// setCache JSON-marshals value and stores it in Redis with the given TTL.
func setCache(client *redis.Client, key string, value any, ttl time.Duration) {
	if client == nil {
		return
	}

	data, err := json.Marshal(value)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultRedisTimeout)
	defer cancel()

	_ = client.Set(ctx, key, data, ttl).Err()
}

// deleteCacheKeys removes exact cache keys from Redis.
func deleteCacheKeys(client *redis.Client, keys ...string) {
	if client == nil || len(keys) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultRedisTimeout)
	defer cancel()

	_ = client.Del(ctx, keys...).Err()
}

// deleteCacheByPatterns removes all keys matching the provided glob patterns using SCAN.
func deleteCacheByPatterns(client *redis.Client, patterns ...string) {
	if client == nil || len(patterns) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultRedisTimeout)
	defer cancel()

	for _, pattern := range patterns {
		iter := client.Scan(ctx, 0, pattern, 100).Iterator()
		var keys []string
		for iter.Next(ctx) {
			keys = append(keys, iter.Val())
			if len(keys) >= 100 {
				_ = client.Del(ctx, keys...).Err()
				keys = keys[:0]
			}
		}
		if len(keys) > 0 {
			_ = client.Del(ctx, keys...).Err()
		}
	}
}

// invalidateUserMoodCaches clears all mood-related caches (mood logs, insights, overview) for a user.
func invalidateUserMoodCaches(client *redis.Client, userID uint) {
	deleteCacheByPatterns(
		client,
		fmt.Sprintf("mood_logs:user:%d:*", userID),
		fmt.Sprintf("insights:user:%d:*", userID),
		fmt.Sprintf("overview:user:%d:*", userID),
	)
}
