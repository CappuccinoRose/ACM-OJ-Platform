// Package queue 封装 Redis Streams 的任务读取、结果发布与死信写入。
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Message 是一条任务消息及其所在流，用于精确 ACK。
type Message struct {
	Stream  string
	ID      string
	Payload []byte
}

// Queue 是调度器依赖的队列能力；便于用假实现做单元测试。
type Queue interface {
	EnsureGroups(ctx context.Context) error
	Read(ctx context.Context, count int) ([]Message, error)
	ClaimStale(ctx context.Context, minIdle time.Duration, count int) ([]Message, error)
	HeartbeatExists(ctx context.Context, submissionID int64) (bool, error)
	Ack(ctx context.Context, stream, id string) error
	PublishStart(ctx context.Context, owner string, payload []byte) error
	PublishResult(ctx context.Context, owner string, payload []byte) error
	PublishResultDLQ(ctx context.Context, owner string, payload []byte, reason string) error
	SetHeartbeat(ctx context.Context, submissionID int64, ttl time.Duration) error
	ClearHeartbeat(ctx context.Context, submissionID int64) error
	Close() error
}

// RedisQueue 是 Queue 的 Redis Streams 实现。
type RedisQueue struct {
	client   *redis.Client
	streams  []string
	group    string
	consumer string
}

// NewRedis 创建队列客户端。
func NewRedis(addr, password string, db int, streams []string, group, consumer string) *RedisQueue {
	client := redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: db})
	return &RedisQueue{client: client, streams: streams, group: group, consumer: consumer}
}

// Ping 检查 Redis 可用性。
func (q *RedisQueue) Ping(ctx context.Context) error {
	return q.client.Ping(ctx).Err()
}

// EnsureGroups 为每条任务流创建消费组。
func (q *RedisQueue) EnsureGroups(ctx context.Context) error {
	for _, stream := range q.streams {
		err := q.client.XGroupCreateMkStream(ctx, stream, q.group, "0").Err()
		if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
			return fmt.Errorf("create group for %s: %w", stream, err)
		}
	}
	return nil
}

// Read 从所有任务流的新消息中读取，最多 count 条。
func (q *RedisQueue) Read(ctx context.Context, count int) ([]Message, error) {
	if count < 1 {
		count = 1
	}
	streams := make([]string, 0, len(q.streams)*2)
	for _, stream := range q.streams {
		streams = append(streams, stream, ">")
	}
	result, err := q.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    q.group,
		Consumer: q.consumer,
		Streams:  streams,
		Count:    int64(count),
		Block:    2 * time.Second,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	messages := make([]Message, 0, count)
	for _, stream := range result {
		for _, item := range stream.Messages {
			raw, _ := item.Values["payload"].(string)
			messages = append(messages, Message{Stream: stream.Stream, ID: item.ID, Payload: []byte(raw)})
		}
	}
	return messages, nil
}

// ClaimStale 认领 PEL 中空闲超过 minIdle 的任务，用于消费确认失败后的重投。
func (q *RedisQueue) ClaimStale(ctx context.Context, minIdle time.Duration, count int) ([]Message, error) {
	if count < 1 {
		count = 1
	}
	var claimed []Message
	for _, stream := range q.streams {
		messages, _, err := q.client.XAutoClaim(ctx, &redis.XAutoClaimArgs{
			Stream:   stream,
			Group:    q.group,
			Consumer: q.consumer,
			MinIdle:  minIdle,
			Start:    "0-0",
			Count:    int64(count),
		}).Result()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, item := range messages {
			raw, _ := item.Values["payload"].(string)
			claimed = append(claimed, Message{Stream: stream, ID: item.ID, Payload: []byte(raw)})
		}
	}
	return claimed, nil
}

// HeartbeatExists 判断提交是否仍被某个执行器持有。
func (q *RedisQueue) HeartbeatExists(ctx context.Context, submissionID int64) (bool, error) {
	count, err := q.client.Exists(ctx, heartbeatKey(submissionID)).Result()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Ack 确认任务已成功发布结果。
func (q *RedisQueue) Ack(ctx context.Context, stream, id string) error {
	return q.client.XAck(ctx, stream, q.group, id).Err()
}

// PublishStart 发布开始事件。
func (q *RedisQueue) PublishStart(ctx context.Context, owner string, payload []byte) error {
	return q.add(ctx, "judge:results:"+owner, payload)
}

// PublishResult 发布终态结果。
func (q *RedisQueue) PublishResult(ctx context.Context, owner string, payload []byte) error {
	return q.add(ctx, "judge:results:"+owner, payload)
}

// PublishResultDLQ 在结果重试仍失败后写入死信；死信只含结果消息，不含用例内容。
func (q *RedisQueue) PublishResultDLQ(ctx context.Context, owner string, payload []byte, reason string) error {
	entry := map[string]any{
		"payload":   string(payload),
		"reason":    reason,
		"failedAt":  time.Now().Format(time.RFC3339Nano),
		"source":    "judge:results:" + owner,
		"schemaVer": 1,
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return q.add(ctx, "judge:results:dlq:"+owner, raw)
}

// SetHeartbeat 写入 TTL 心跳。
func (q *RedisQueue) SetHeartbeat(ctx context.Context, submissionID int64, ttl time.Duration) error {
	return q.client.Set(ctx, heartbeatKey(submissionID), time.Now().UnixMilli(), ttl).Err()
}

// ClearHeartbeat 删除心跳键。
func (q *RedisQueue) ClearHeartbeat(ctx context.Context, submissionID int64) error {
	return q.client.Del(ctx, heartbeatKey(submissionID)).Err()
}

// Close 关闭 Redis 连接。
func (q *RedisQueue) Close() error { return q.client.Close() }

func (q *RedisQueue) add(ctx context.Context, stream string, payload []byte) error {
	return q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		Values: map[string]any{"payload": string(payload)},
	}).Err()
}

func heartbeatKey(submissionID int64) string {
	return fmt.Sprintf("judge:heartbeat:%d", submissionID)
}
