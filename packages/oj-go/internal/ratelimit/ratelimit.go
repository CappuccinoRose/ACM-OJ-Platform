// Package ratelimit 基于 Redis 有序集合实现提交接口的滑动窗口限流。
package ratelimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/constants"
)

const slidingWindowScript = `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local member = ARGV[2]
local limit = tonumber(ARGV[3])
local window = tonumber(ARGV[4])
redis.call('ZREMRANGEBYSCORE', key, 0, now - window)
local count = redis.call('ZCARD', key)
if count >= limit then
  local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
  local retry = window
  if oldest[2] then
    retry = window - (now - tonumber(oldest[2]))
  end
  if retry < 0 then retry = 0 end
  return {0, retry}
end
redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window * 2)
return {1, 0}
`

// Limiter 按用户限流，阈值固定为每秒 1 次。
type Limiter struct {
	client *redis.Client
	script *redis.Script
}

// New 构造限流器；client 必须指向 Redis 限流逻辑库。
func New(client *redis.Client) *Limiter {
	return &Limiter{client: client, script: redis.NewScript(slidingWindowScript)}
}

// Allow 返回是否放行；被拒绝时给出建议等待毫秒数。
func (l *Limiter) Allow(ctx context.Context, userID int64) (bool, int64, error) {
	now := time.Now().UnixMilli()
	member := strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(now, 10) + ":" + randomSuffix()
	raw, err := l.script.Run(ctx, l.client,
		[]string{"rate:submit:" + strconv.FormatInt(userID, 10)},
		now,
		member,
		constants.SubmitRatePerSecond,
		1000,
	).Result()
	if err != nil {
		return false, 0, err
	}
	values, ok := raw.([]any)
	if !ok || len(values) != 2 {
		return false, 0, nil
	}
	return toInt64(values[0]) == 1, toInt64(values[1]), nil
}

func toInt64(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	default:
		return 0
	}
}

func randomSuffix() string {
	buffer := make([]byte, 4)
	if _, err := rand.Read(buffer); err != nil {
		return "0"
	}
	return hex.EncodeToString(buffer)
}
