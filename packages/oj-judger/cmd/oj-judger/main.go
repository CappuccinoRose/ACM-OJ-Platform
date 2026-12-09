// oj-judger 在 M2 提供假引擎：消费任务流，按代码中的显式标记产出 AC/WA 等终态。
//
// 显式标记（用于端到端验证，不影响真实判题口径）：
//
//	__WA__  → WRONG_ANSWER
//	__TLE__ → TIME_LIMIT_EXCEEDED
//	__MLE__ → MEMORY_LIMIT_EXCEEDED
//	__RE__  → RUNTIME_ERROR
//	__CE__  → COMPILE_ERROR
//
// 未命中标记时返回 ACCEPTED。
// 真实沙箱、五语言镜像与心跳巡检在 M3 实现；开始事件、结果消息与 ACK 时机
// 已按 packages/oj-common/proto/messages.md 固定。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/redis/go-redis/v9"
)

const (
	statusAccepted            = "ACCEPTED"
	statusWrongAnswer         = "WRONG_ANSWER"
	statusTimeLimitExceeded   = "TIME_LIMIT_EXCEEDED"
	statusMemoryLimitExceeded = "MEMORY_LIMIT_EXCEEDED"
	statusRuntimeError        = "RUNTIME_ERROR"
	statusCompileError        = "COMPILE_ERROR"
)

type taskMessage struct {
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

type caseResult struct {
	CaseNo   int64  `json:"caseNo"`
	Status   string `json:"status"`
	TimeMs   int64  `json:"timeMs"`
	MemoryKB int64  `json:"memoryKb"`
}

type resultMessage struct {
	SchemaVersion int          `json:"schemaVersion"`
	SubmissionID  int64        `json:"submissionId"`
	PublicID      string       `json:"publicId"`
	Owner         string       `json:"owner"`
	Status        string       `json:"status"`
	JudgeTimeMs   int64        `json:"judgeTimeMs"`
	JudgeMemoryKB int64        `json:"judgeMemoryKb"`
	ErrorMessage  *string      `json:"errorMessage"`
	Details       []caseResult `json:"details"`
	TraceID       string       `json:"traceId"`
	FinishedAt    string       `json:"finishedAt"`
}

type startEvent struct {
	SchemaVersion int    `json:"schemaVersion"`
	SubmissionID  int64  `json:"submissionId"`
	PublicID      string `json:"publicId"`
	Owner         string `json:"owner"`
	StartedAt     string `json:"startedAt"`
	TraceID       string `json:"traceId"`
}

type config struct {
	owner         string
	slots         int
	taskStreams   []string
	resultStream  string
	group         string
	redisAddr     string
	redisPassword string
	redisDB       int
	delay         time.Duration
	forcedStatus  string
}

func main() {
	cfg := loadConfig()
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.redisAddr,
		Password: cfg.redisPassword,
		DB:       cfg.redisDB,
	})
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatalf("oj-judger redis: %v", err)
	}
	defer client.Close()

	for _, stream := range cfg.taskStreams {
		if err := client.XGroupCreateMkStream(ctx, stream, cfg.group, "0").Err(); err != nil &&
			!strings.Contains(err.Error(), "BUSYGROUP") {
			log.Printf("create consumer group failed: stream=%s err=%v", stream, err)
		}
	}

	host, _ := os.Hostname()
	consumer := fmt.Sprintf("%s-%d", host, os.Getpid())
	log.Printf("oj-judger fake engine started: owner=%s slots=%d streams=%v result=%s group=%s consumer=%s",
		cfg.owner, cfg.slots, cfg.taskStreams, cfg.resultStream, cfg.group, consumer)

	semaphore := make(chan struct{}, cfg.slots)
	var wait sync.WaitGroup
	for {
		select {
		case <-ctx.Done():
			wait.Wait()
			log.Println("oj-judger stopped")
			return
		default:
		}
		streams := make([]string, 0, len(cfg.taskStreams)*2)
		for _, stream := range cfg.taskStreams {
			streams = append(streams, stream, ">")
		}
		messages, err := client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    cfg.group,
			Consumer: consumer,
			Streams:  streams,
			Count:    int64(cfg.slots),
			Block:    2 * time.Second,
		}).Result()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				wait.Wait()
				return
			}
			log.Printf("xreadgroup failed: %v", err)
			time.Sleep(time.Second)
			continue
		}
		for _, stream := range messages {
			for _, message := range stream.Messages {
				semaphore <- struct{}{}
				wait.Add(1)
				go func(streamName string, message redis.XMessage) {
					defer wait.Done()
					defer func() { <-semaphore }()
					process(ctx, client, cfg, streamName, message)
				}(stream.Stream, message)
			}
		}
	}
}

func process(ctx context.Context, client *redis.Client, cfg config, streamName string, message redis.XMessage) {
	raw, ok := message.Values["payload"].(string)
	if !ok || raw == "" {
		log.Printf("task missing payload: id=%s", message.ID)
		ack(ctx, client, cfg, streamName, message.ID)
		return
	}
	var task taskMessage
	if err := json.Unmarshal([]byte(raw), &task); err != nil {
		log.Printf("task invalid json: id=%s err=%v", message.ID, err)
		ack(ctx, client, cfg, streamName, message.ID)
		return
	}

	publishStart(ctx, client, cfg, task)
	time.Sleep(cfg.delay)

	result := buildResult(cfg, task)
	payload, err := json.Marshal(result)
	if err != nil {
		log.Printf("result marshal failed: public_id=%s err=%v", task.PublicID, err)
		return
	}
	if err := client.XAdd(ctx, &redis.XAddArgs{
		Stream: cfg.resultStream,
		Values: map[string]any{"payload": string(payload)},
	}).Err(); err != nil {
		// 发布失败不 ACK，任务留在 PEL 由其他消费者重投。
		log.Printf("publish result failed: public_id=%s err=%v", task.PublicID, err)
		return
	}
	ack(ctx, client, cfg, streamName, message.ID)
	client.SRem(ctx, "judge:queued:"+cfg.owner, task.SubmissionID)
}

func publishStart(ctx context.Context, client *redis.Client, cfg config, task taskMessage) {
	event := startEvent{
		SchemaVersion: 1,
		SubmissionID:  task.SubmissionID,
		PublicID:      task.PublicID,
		Owner:         cfg.owner,
		StartedAt:     time.Now().Format("2006-01-02T15:04:05.000Z07:00"),
		TraceID:       task.TraceID,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	if err := client.XAdd(ctx, &redis.XAddArgs{
		Stream: cfg.resultStream,
		Values: map[string]any{"payload": string(payload)},
	}).Err(); err != nil {
		log.Printf("publish start event failed: public_id=%s err=%v", task.PublicID, err)
	}
}

func buildResult(cfg config, task taskMessage) resultMessage {
	status := decideStatus(cfg, task.Code)
	caseCount := task.CaseCount
	if caseCount < 1 {
		caseCount = 1
	}
	failCase := caseCount
	details := make([]caseResult, 0, minInt64(caseCount, 50))
	for caseNo := int64(1); caseNo <= caseCount && caseNo <= 50; caseNo++ {
		caseStatus := statusAccepted
		if caseNo == failCase && status != statusAccepted {
			caseStatus = status
		}
		details = append(details, caseResult{
			CaseNo:   caseNo,
			Status:   caseStatus,
			TimeMs:   8 + caseNo,
			MemoryKB: 16200 + caseNo*120,
		})
	}
	if status == statusCompileError {
		details = nil
	}
	errorMessage := errorFor(status, failCase)
	finishedAt := time.Now().Format("2006-01-02T15:04:05.000Z07:00")
	return resultMessage{
		SchemaVersion: 1,
		SubmissionID:  task.SubmissionID,
		PublicID:      task.PublicID,
		Owner:         cfg.owner,
		Status:        status,
		JudgeTimeMs:   8 + caseCount,
		JudgeMemoryKB: 16200 + failCase*120,
		ErrorMessage:  errorMessage,
		Details:       details,
		TraceID:       task.TraceID,
		FinishedAt:    finishedAt,
	}
}

func decideStatus(cfg config, code string) string {
	if cfg.forcedStatus != "" {
		return cfg.forcedStatus
	}
	switch {
	case strings.Contains(code, "__CE__"):
		return statusCompileError
	case strings.Contains(code, "__WA__"):
		return statusWrongAnswer
	case strings.Contains(code, "__TLE__"):
		return statusTimeLimitExceeded
	case strings.Contains(code, "__MLE__"):
		return statusMemoryLimitExceeded
	case strings.Contains(code, "__RE__"):
		return statusRuntimeError
	default:
		return statusAccepted
	}
}

func errorFor(status string, caseNo int64) *string {
	var message string
	switch status {
	case statusWrongAnswer:
		message = fmt.Sprintf("case %d: output mismatch", caseNo)
	case statusTimeLimitExceeded:
		message = fmt.Sprintf("case %d: time limit exceeded", caseNo)
	case statusMemoryLimitExceeded:
		message = fmt.Sprintf("case %d: memory limit exceeded", caseNo)
	case statusRuntimeError:
		message = fmt.Sprintf("case %d: runtime error", caseNo)
	case statusCompileError:
		message = "compilation error"
	default:
		return nil
	}
	return &message
}

func ack(ctx context.Context, client *redis.Client, cfg config, stream, messageID string) {
	if err := client.XAck(ctx, stream, cfg.group, messageID).Err(); err != nil {
		log.Printf("xack failed: stream=%s id=%s err=%v", stream, messageID, err)
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func loadConfig() config {
	owner := envOr("ENGINE_OWNER", "go")
	streams := strings.Split(envOr("ENGINE_TASK_STREAMS", "judge:tasks:"+owner), ",")
	for i := range streams {
		streams[i] = strings.TrimSpace(streams[i])
	}
	return config{
		owner:         owner,
		slots:         envInt("ENGINE_SLOTS", 4),
		taskStreams:   streams,
		resultStream:  envOr("ENGINE_RESULT_STREAM", "judge:results:"+owner),
		group:         envOr("ENGINE_CONSUMER_GROUP", "judge-workers-"+owner),
		redisAddr:     envOr("REDIS_ADDR", "127.0.0.1:6379"),
		redisPassword: envOr("REDIS_PASSWORD", ""),
		redisDB:       envInt("REDIS_DB_QUEUE", 1),
		delay:         time.Duration(envInt("FAKE_ENGINE_DELAY_MS", 120)) * time.Millisecond,
		forcedStatus:  envOr("FAKE_ENGINE_STATUS", ""),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
