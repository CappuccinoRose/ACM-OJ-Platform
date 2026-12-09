// Package queue 封装 Redis Streams 任务投递与限流脚本。
package queue

import (
	"context"
	"encoding/json"

	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/constants"
)

// TaskMessage 是 messages.md 定义的任务消息。
type TaskMessage struct {
	SchemaVersion int    `json:"schemaVersion"`
	SubmissionID  int64  `json:"submissionId"`
	PublicID      string `json:"publicId"`
	ProblemID     int64  `json:"problemId"`
	UserID        int64  `json:"userId"`
	Owner         string `json:"owner"`
	Language      string `json:"language"`
	Code          string `json:"code"`
	TimeLimitMs   int64  `json:"timeLimitMs"`
	MemoryLimitMb int64  `json:"memoryLimitMb"`
	CaseVersion   int64  `json:"caseVersion"`
	CaseCount     int64  `json:"caseCount"`
	TraceID       string `json:"traceId"`
	EnqueuedAt    string `json:"enqueuedAt"`
}

// Publisher 负责追加任务流并登记 judge:queued:<owner> 集合。
type Publisher struct {
	client *redis.Client
	owner  string
}

// NewPublisher 构造投递器。
func NewPublisher(client *redis.Client, owner string) *Publisher {
	return &Publisher{client: client, owner: owner}
}

// Publish 投递任务；返回错误时由调用方记录，记录本身不回滚。
func (p *Publisher) Publish(ctx context.Context, message TaskMessage) error {
	if message.Owner == "" {
		message.Owner = p.owner
	}
	if message.SchemaVersion == 0 {
		message.SchemaVersion = 1
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	stream := constants.TaskStream(message.Owner)
	pipe := p.client.TxPipeline()
	pipe.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		Values: map[string]any{"payload": string(payload)},
	})
	pipe.SAdd(ctx, constants.QueuedSet(message.Owner), message.SubmissionID)
	_, err = pipe.Exec(ctx)
	return err
}
