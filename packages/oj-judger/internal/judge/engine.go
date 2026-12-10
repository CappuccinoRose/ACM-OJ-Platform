package judge

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/acm-oj/oj-judger/internal/config"
	"github.com/acm-oj/oj-judger/internal/protocol"
	"github.com/acm-oj/oj-judger/internal/queue"
)

// TaskExecutor 是调度器依赖的执行能力，便于单元测试替换。
type TaskExecutor interface {
	Execute(ctx context.Context, task protocol.Task) protocol.Result
}

// Engine 是调度器：按槽位拉取任务、写心跳、执行并发布结果。
type Engine struct {
	cfg      config.Config
	queue    queue.Queue
	executor TaskExecutor
	slots    chan struct{}
	wg       sync.WaitGroup
}

// NewEngine 构造调度器。
func NewEngine(cfg config.Config, taskQueue queue.Queue, executor TaskExecutor) *Engine {
	return &Engine{
		cfg:      cfg,
		queue:    taskQueue,
		executor: executor,
		slots:    make(chan struct{}, cfg.Slots),
	}
}

// Run 阻塞调度直到 ctx 结束；停止读取后等待在途任务自然结束。
func (e *Engine) Run(ctx context.Context) error {
	if err := e.queue.EnsureGroups(ctx); err != nil {
		return err
	}
	log.Printf("judge engine started: owner=%s slots=%d streams=%v group=%s consumer=%s",
		e.cfg.Owner, e.cfg.Slots, e.cfg.TaskStreams, e.cfg.ConsumerGroup, e.cfg.ConsumerName)

	lastReclaim := time.Time{}
	for {
		select {
		case <-ctx.Done():
			e.wg.Wait()
			log.Println("judge engine stopped")
			return nil
		default:
		}

		free := cap(e.slots) - len(e.slots)
		if free <= 0 {
			if !sleepContext(ctx, 50*time.Millisecond) {
				e.wg.Wait()
				return nil
			}
			continue
		}
		// 每 30 秒认领一次 PEL 中失联的任务；心跳仍存在的任务由原执行器完成。
		if time.Since(lastReclaim) >= 30*time.Second {
			lastReclaim = time.Now()
			e.reclaimStale(ctx, free)
			free = cap(e.slots) - len(e.slots)
			if free <= 0 {
				continue
			}
		}

		messages, err := e.queue.Read(ctx, free)
		if err != nil {
			if ctx.Err() != nil {
				e.wg.Wait()
				return nil
			}
			log.Printf("read tasks failed: %v", err)
			sleepContext(ctx, time.Second)
			continue
		}
		for _, message := range messages {
			select {
			case e.slots <- struct{}{}:
				e.wg.Add(1)
				go e.handle(message)
			case <-ctx.Done():
				e.wg.Wait()
				return nil
			}
		}
	}
}

// reclaimStale 认领失联任务；只有心跳键不存在时才重新判题，避免抢占在途任务。
func (e *Engine) reclaimStale(ctx context.Context, free int) {
	messages, err := e.queue.ClaimStale(ctx, e.cfg.HeartbeatTTL, free)
	if err != nil {
		log.Printf("reclaim stale tasks failed: %v", err)
		return
	}
	for _, message := range messages {
		var task protocol.Task
		if err := json.Unmarshal(message.Payload, &task); err != nil {
			log.Printf("stale task invalid json: stream=%s id=%s err=%v", message.Stream, message.ID, err)
			e.ack(message)
			continue
		}
		if err := task.Validate(e.cfg.AllowedOwners); err != nil {
			e.ack(message)
			continue
		}
		exists, err := e.queue.HeartbeatExists(ctx, task.SubmissionID)
		if err != nil {
			log.Printf("stale task heartbeat check failed: submission=%d err=%v", task.SubmissionID, err)
			continue
		}
		if exists {
			// 原执行器仍在刷新心跳，保持其所有权。
			continue
		}
		select {
		case e.slots <- struct{}{}:
			e.wg.Add(1)
			log.Printf("reclaimed stale task: submission=%d id=%s", task.SubmissionID, message.ID)
			go e.handle(message)
		case <-ctx.Done():
			return
		}
	}
}

func (e *Engine) handle(message queue.Message) {
	defer e.wg.Done()
	defer func() { <-e.slots }()
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("task panic: stream=%s id=%s err=%v", message.Stream, message.ID, recovered)
		}
	}()

	var task protocol.Task
	if err := json.Unmarshal(message.Payload, &task); err != nil {
		log.Printf("task invalid json: stream=%s id=%s err=%v", message.Stream, message.ID, err)
		e.ack(message)
		return
	}
	if err := task.Validate(e.cfg.AllowedOwners); err != nil {
		log.Printf("task rejected: stream=%s id=%s submission=%d err=%v",
			message.Stream, message.ID, task.SubmissionID, err)
		e.ack(message)
		return
	}

	ctx := context.Background()
	published := false
	stopHeartbeat := e.startHeartbeat(ctx, task.SubmissionID)
	defer func() { stopHeartbeat(published) }()

	e.publishStart(ctx, task)
	result := e.executor.Execute(ctx, task)
	if !protocol.IsTerminal(result.Status) {
		log.Printf("ALERT executor returned non-terminal status: submission=%d status=%s", task.SubmissionID, result.Status)
		result.Status = protocol.StatusRuntimeError
		result.ErrorMessage = strPtr("system error: invalid engine status")
	}
	if len(result.Details) > protocol.DetailMaxItems {
		result.Details = result.Details[:protocol.DetailMaxItems]
	}
	if result.ErrorMessage != nil {
		trimmed := sanitizeMessage(*result.ErrorMessage, protocol.ErrorMessageMax)
		result.ErrorMessage = &trimmed
	}
	raw, err := json.Marshal(result)
	if err != nil {
		log.Printf("result marshal failed: submission=%d err=%v", task.SubmissionID, err)
		return
	}
	if err := e.publishResult(ctx, task.Owner, raw); err != nil {
		log.Printf("ALERT result publish failed, moved to dead letter: submission=%d public_id=%s err=%v",
			task.SubmissionID, task.PublicID, err)
		if dlqErr := e.queue.PublishResultDLQ(ctx, task.Owner, raw, "result publish failed after retries"); dlqErr != nil {
			log.Printf("ALERT dead letter write failed: submission=%d err=%v", task.SubmissionID, dlqErr)
		}
		// 不 ACK：原始任务留在 PEL，等待运维脚本或 XAUTOCLAIM 重放。
		return
	}

	published = true
	e.ack(message)
	log.Printf("task finished: submission=%d status=%s", task.SubmissionID, result.Status)
}

func (e *Engine) ack(message queue.Message) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := e.queue.Ack(ctx, message.Stream, message.ID); err != nil {
		log.Printf("task ack failed: stream=%s id=%s err=%v", message.Stream, message.ID, err)
	}
}

func (e *Engine) publishStart(ctx context.Context, task protocol.Task) {
	event := protocol.StartEvent{
		SchemaVersion: protocol.SchemaVersion,
		SubmissionID:  task.SubmissionID,
		PublicID:      task.PublicID,
		Owner:         task.Owner,
		StartedAt:     time.Now().Format("2006-01-02T15:04:05.000Z07:00"),
		TraceID:       task.TraceID,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	for attempt := 0; attempt < 2; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, e.cfg.PublishTimeout)
		err = e.queue.PublishStart(attemptCtx, task.Owner, payload)
		cancel()
		if err == nil {
			return
		}
		if attempt == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	log.Printf("start event publish failed: submission=%d err=%v", task.SubmissionID, err)
}

// publishResult 首次失败后再重试 PublishRetries 次，单次 3 秒上限。
func (e *Engine) publishResult(ctx context.Context, owner string, payload []byte) error {
	var lastErr error
	for attempt := 0; attempt <= e.cfg.PublishRetries; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, e.cfg.PublishTimeout)
		err := e.queue.PublishResult(attemptCtx, owner, payload)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt < e.cfg.PublishRetries {
			time.Sleep(time.Duration(200*(attempt+1)) * time.Millisecond)
		}
	}
	return lastErr
}

// startHeartbeat 调度时立即写心跳，之后每 30 秒刷新，TTL 90 秒。
// 返回的停止函数在 clear=true 时删除心跳；发布失败时保留到 TTL 自然过期，
// 给运维重放死信留出窗口。
func (e *Engine) startHeartbeat(ctx context.Context, submissionID int64) func(clear bool) {
	write := func() {
		hbCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := e.queue.SetHeartbeat(hbCtx, submissionID, e.cfg.HeartbeatTTL); err != nil {
			log.Printf("heartbeat write failed: submission=%d err=%v", submissionID, err)
		}
	}
	write()

	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(e.cfg.HeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				write()
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()

	return func(clear bool) {
		once.Do(func() {
			close(done)
			if !clear {
				return
			}
			hbCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := e.queue.ClearHeartbeat(hbCtx, submissionID); err != nil {
				log.Printf("heartbeat clear failed: submission=%d err=%v", submissionID, err)
			}
		})
	}
}

func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
