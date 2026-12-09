// Package judge 消费结果流并条件回写终态。
package judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/config"
	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/notify"
	"github.com/acm-oj/oj-go/internal/repository"
)

// ResultMessage 是 messages.md 定义的结果消息；StartedAt 用于开始事件。
type ResultMessage struct {
	SchemaVersion int              `json:"schemaVersion"`
	SubmissionID  int64            `json:"submissionId"`
	PublicID      string           `json:"publicId"`
	Owner         string           `json:"owner"`
	Status        string           `json:"status"`
	JudgeTimeMs   int64            `json:"judgeTimeMs"`
	JudgeMemoryKB int64            `json:"judgeMemoryKb"`
	ErrorMessage  *string          `json:"errorMessage"`
	Details       []dto.CaseResult `json:"details"`
	TraceID       string           `json:"traceId"`
	FinishedAt    string           `json:"finishedAt"`
	StartedAt     string           `json:"startedAt,omitempty"`
}

// Consumer 从结果流消费并写终态。
type Consumer struct {
	store     *repository.Store
	publisher *notify.Publisher
	client    *redis.Client
	owner     string
	cfg       config.Config
	name      string
}

// NewConsumer 构造结果消费者。
func NewConsumer(store *repository.Store, publisher *notify.Publisher, client *redis.Client, owner string, cfg config.Config) *Consumer {
	host, _ := os.Hostname()
	return &Consumer{
		store:     store,
		publisher: publisher,
		client:    client,
		owner:     owner,
		cfg:       cfg,
		name:      fmt.Sprintf("%s-%d", host, os.Getpid()),
	}
}

// Run 阻塞消费直到 ctx 结束。
func (c *Consumer) Run(ctx context.Context) {
	stream := constants.ResultStream(c.owner)
	group := constants.ResultGroup(c.owner)
	if err := c.client.XGroupCreateMkStream(ctx, stream, group, "0").Err(); err != nil &&
		!strings.Contains(err.Error(), "BUSYGROUP") {
		log.Printf("result consumer group create failed: stream=%s err=%v", stream, err)
	}
	log.Printf("result consumer started: stream=%s group=%s consumer=%s", stream, group, c.name)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		messages, err := c.client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: c.name,
			Streams:  []string{stream, ">"},
			Count:    10,
			Block:    2 * time.Second,
		}).Result()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("result xreadgroup failed: %v", err)
			time.Sleep(time.Second)
			continue
		}
		for _, streamResult := range messages {
			for _, message := range streamResult.Messages {
				c.handle(ctx, message)
			}
		}
	}
}

func (c *Consumer) handle(ctx context.Context, message redis.XMessage) {
	raw, ok := message.Values["payload"].(string)
	if !ok || raw == "" {
		log.Printf("result message missing payload: id=%s", message.ID)
		c.ack(ctx, message.ID)
		return
	}
	var result ResultMessage
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		log.Printf("result message invalid json: id=%s err=%v", message.ID, err)
		c.ack(ctx, message.ID)
		return
	}

	if result.Status == "" && result.StartedAt != "" {
		startedAt := parseTime(result.StartedAt)
		if _, err := c.store.MarkJudging(ctx, result.PublicID, startedAt); err != nil {
			log.Printf("mark judging failed: public_id=%s err=%v", result.PublicID, err)
			return
		}
		c.ack(ctx, message.ID)
		return
	}

	status, valid := constants.SubmissionStatusDB(result.Status)
	if !valid || !constants.IsTerminalSubmission(status) {
		log.Printf("result message invalid status: public_id=%s status=%s", result.PublicID, result.Status)
		c.ack(ctx, message.ID)
		return
	}

	detailJSON := marshalDetails(result.Details, c.cfg.JudgeDetailMax)
	var errorMessage *string
	if result.ErrorMessage != nil && *result.ErrorMessage != "" {
		messageText := truncate(*result.ErrorMessage, constants.ErrorMessageMaxChars)
		errorMessage = &messageText
	}
	finishedAt := parseTime(result.FinishedAt)

	applied, err := c.store.ApplyResult(ctx, result.PublicID, status,
		result.JudgeTimeMs, result.JudgeMemoryKB, errorMessage, detailJSON, finishedAt)
	if err != nil {
		log.Printf("apply result failed: public_id=%s err=%v", result.PublicID, err)
		return
	}
	if !applied {
		log.Printf("duplicate or already terminal result ignored: public_id=%s status=%s", result.PublicID, result.Status)
		c.ack(ctx, message.ID)
		return
	}

	if result.SubmissionID > 0 {
		c.client.SRem(ctx, constants.QueuedSet(c.owner), result.SubmissionID)
	}
	if err := c.publisher.PublishResult(ctx, result.PublicID, result.Status, result.JudgeTimeMs, result.JudgeMemoryKB); err != nil {
		// 推送失败不影响回写，由前端轮询兜底。
		log.Printf("publish ws result failed: public_id=%s err=%v", result.PublicID, err)
	}
	c.ack(ctx, message.ID)
}

func (c *Consumer) ack(ctx context.Context, messageID string) {
	if err := c.client.XAck(ctx, constants.ResultStream(c.owner), constants.ResultGroup(c.owner), messageID).Err(); err != nil {
		log.Printf("result xack failed: id=%s err=%v", messageID, err)
	}
}

func parseTime(value string) time.Time {
	if value != "" {
		if parsed, err := time.Parse(time.RFC3339, value); err == nil {
			return parsed
		}
		if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
			return parsed
		}
	}
	return time.Now()
}

func marshalDetails(details []dto.CaseResult, max int) *string {
	if len(details) == 0 {
		return nil
	}
	if max > 0 && len(details) > max {
		details = details[:max]
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return nil
	}
	value := string(raw)
	return &value
}

func truncate(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes])
}
