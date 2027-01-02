package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const tokenBucketLua = `
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local refill_rate = tonumber(ARGV[2])
local now_ms = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local data = redis.call("HMGET", key, "tokens", "last_refill")
local tokens = tonumber(data[1])
local last_refill = tonumber(data[2])

if tokens == nil then
	tokens = capacity
	last_refill = now_ms
else
	local elapsed_sec = math.max(0, (now_ms - last_refill) / 1000.0)
	tokens = math.min(capacity, tokens + elapsed_sec * refill_rate)
	last_refill = now_ms
end

local allowed = 0
if tokens >= requested then
	tokens = tokens - requested
	allowed = 1
end

redis.call("HSET", key, "tokens", tokens, "last_refill", last_refill)
redis.call("PEXPIRE", key, math.ceil((capacity / refill_rate) * 1000) + 1000)
return allowed
`

type ScriptRunner interface {
	EvalShaOrScript(ctx context.Context, script *redis.Script, keys []string, args ...any) (int64, error)
}

type redisRunner struct {
	client *redis.Client
}

func (r *redisRunner) EvalShaOrScript(ctx context.Context, script *redis.Script, keys []string, args ...any) (int64, error) {
	return script.Run(ctx, r.client, keys, args...).Int64()
}

type Limiter struct {
	runner     ScriptRunner
	script     *redis.Script
	capacity   int
	refillRate float64
}

func Connect(ctx context.Context, addr string) (*redis.Client, error) {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	client := redis.NewClient(&redis.Options{
		Addr: addr,
	})

	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("gagal ping redis: %w", err)
	}

	return client, nil
}

func NewLimiter(client *redis.Client, capacity int, refillPerSec float64) *Limiter {
	return NewLimiterWithRunner(&redisRunner{client: client}, capacity, refillPerSec)
}

func NewLimiterWithRunner(runner ScriptRunner, capacity int, refillPerSec float64) *Limiter {
	return &Limiter{
		runner:     runner,
		script:     redis.NewScript(tokenBucketLua),
		capacity:   capacity,
		refillRate: refillPerSec,
	}
}

func (l *Limiter) Allow(ctx context.Context, key string) (bool, error) {
	redisKey := "ratelimit:" + key
	nowMs := time.Now().UnixMilli()

	res, err := l.runner.EvalShaOrScript(ctx, l.script, []string{redisKey}, l.capacity, l.refillRate, nowMs, 1)
	if err != nil {
		return false, fmt.Errorf("gagal menjalankan rate limiter: %w", err)
	}

	return res == 1, nil
}
