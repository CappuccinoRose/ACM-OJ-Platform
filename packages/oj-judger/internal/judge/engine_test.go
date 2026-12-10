package judge

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/acm-oj/oj-judger/internal/config"
	"github.com/acm-oj/oj-judger/internal/protocol"
	"github.com/acm-oj/oj-judger/internal/queue"
)

type fakeQueue struct {
	mu sync.Mutex

	readFn   func(ctx context.Context, count int) ([]queue.Message, error)
	acks     []string
	starts   [][]byte
	results  [][]byte
	owners   []string
	dlq      [][]byte
	hbSets   int
	hbClears int
	attempts int

	publishErr   error
	publishBlock chan struct{}
	publishGate  chan struct{}

	stale           []queue.Message
	heartbeatExists bool
}

func (q *fakeQueue) EnsureGroups(context.Context) error { return nil }

func (q *fakeQueue) Read(ctx context.Context, count int) ([]queue.Message, error) {
	if q.readFn != nil {
		return q.readFn(ctx, count)
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func (q *fakeQueue) ClaimStale(context.Context, time.Duration, int) ([]queue.Message, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	messages := q.stale
	q.stale = nil
	return messages, nil
}

func (q *fakeQueue) HeartbeatExists(context.Context, int64) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.heartbeatExists, nil
}

func (q *fakeQueue) Ack(_ context.Context, _ string, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.acks = append(q.acks, id)
	return nil
}

func (q *fakeQueue) PublishStart(_ context.Context, _ string, payload []byte) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.starts = append(q.starts, append([]byte(nil), payload...))
	return nil
}

func (q *fakeQueue) PublishResult(_ context.Context, owner string, payload []byte) error {
	q.mu.Lock()
	q.attempts++
	block := q.publishBlock
	gate := q.publishGate
	err := q.publishErr
	q.mu.Unlock()

	if gate != nil {
		block <- struct{}{}
		<-gate
	}
	if err != nil {
		return err
	}
	q.mu.Lock()
	q.results = append(q.results, append([]byte(nil), payload...))
	q.owners = append(q.owners, owner)
	q.mu.Unlock()
	return nil
}

func (q *fakeQueue) PublishResultDLQ(_ context.Context, _ string, payload []byte, _ string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.dlq = append(q.dlq, append([]byte(nil), payload...))
	return nil
}

func (q *fakeQueue) SetHeartbeat(context.Context, int64, time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.hbSets++
	return nil
}

func (q *fakeQueue) ClearHeartbeat(context.Context, int64) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.hbClears++
	return nil
}

func (q *fakeQueue) Close() error { return nil }

type fakeTaskExecutor struct {
	result protocol.Result
	delay  time.Duration
}

func (f *fakeTaskExecutor) Execute(_ context.Context, task protocol.Task) protocol.Result {
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	result := f.result
	result.SubmissionID = task.SubmissionID
	result.PublicID = task.PublicID
	result.Owner = task.Owner
	result.TraceID = task.TraceID
	if result.Status == "" {
		result.Status = protocol.StatusAccepted
	}
	return result
}

func engineConfig() config.Config {
	return config.Config{
		Owner:             "go",
		Slots:             1,
		TaskStreams:       []string{"judge:tasks:go"},
		ConsumerGroup:     "judge-workers-go",
		ConsumerName:      "test",
		AllowedOwners:     map[string]bool{"go": true, "spring": true, "fastapi": true},
		PublishTimeout:    50 * time.Millisecond,
		PublishRetries:    3,
		HeartbeatInterval: 10 * time.Millisecond,
		HeartbeatTTL:      100 * time.Millisecond,
	}
}

func taskPayload(t *testing.T) []byte {
	t.Helper()
	task := baseTask()
	task.Owner = "go"
	raw, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func runHandle(engine *Engine, payload []byte) {
	engine.slots <- struct{}{}
	engine.wg.Add(1)
	engine.handle(queue.Message{Stream: "judge:tasks:go", ID: "1-0", Payload: payload})
}

func TestEnginePublishesStartAndResultThenAck(t *testing.T) {
	queue := &fakeQueue{}
	executor := &fakeTaskExecutor{result: protocol.Result{Status: protocol.StatusAccepted}}
	engine := NewEngine(engineConfig(), queue, executor)

	runHandle(engine, taskPayload(t))

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.acks) != 1 || queue.acks[0] != "1-0" {
		t.Fatalf("task must be acked after publish, acks=%v", queue.acks)
	}
	if len(queue.starts) != 1 {
		t.Fatalf("start event missing: %d", len(queue.starts))
	}
	if len(queue.results) != 1 || len(queue.owners) != 1 || queue.owners[0] != "go" {
		t.Fatalf("result missing or wrong owner: %v", queue.owners)
	}
	if queue.hbSets < 1 || queue.hbClears != 1 {
		t.Fatalf("heartbeat lifecycle mismatch: sets=%d clears=%d", queue.hbSets, queue.hbClears)
	}
	if len(queue.dlq) != 0 {
		t.Fatalf("unexpected dead letter: %d", len(queue.dlq))
	}
}

func TestEngineAcksOnlyAfterSuccessfulPublish(t *testing.T) {
	queue := &fakeQueue{
		publishBlock: make(chan struct{}, 1),
		publishGate:  make(chan struct{}),
	}
	executor := &fakeTaskExecutor{result: protocol.Result{Status: protocol.StatusAccepted}}
	engine := NewEngine(engineConfig(), queue, executor)

	done := make(chan struct{})
	go func() {
		runHandle(engine, taskPayload(t))
		close(done)
	}()

	select {
	case <-queue.publishBlock:
	case <-time.After(time.Second):
		t.Fatal("publish not attempted")
	}
	queue.mu.Lock()
	acksWhilePublishing := len(queue.acks)
	queue.mu.Unlock()
	if acksWhilePublishing != 0 {
		t.Fatal("task must not be acked before result publish succeeds")
	}
	close(queue.publishGate)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handle did not finish")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.acks) != 1 {
		t.Fatalf("task must be acked after publish, got %d", len(queue.acks))
	}
}

func TestEnginePublishFailureMovesToDLQWithoutAck(t *testing.T) {
	queue := &fakeQueue{publishErr: errors.New("redis down")}
	executor := &fakeTaskExecutor{result: protocol.Result{Status: protocol.StatusAccepted}}
	engine := NewEngine(engineConfig(), queue, executor)

	runHandle(engine, taskPayload(t))

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.attempts != 4 {
		t.Fatalf("expected initial attempt plus 3 retries, got %d", queue.attempts)
	}
	if len(queue.dlq) != 1 {
		t.Fatalf("result must enter dead letter, got %d", len(queue.dlq))
	}
	if len(queue.acks) != 0 {
		t.Fatal("failed publish must leave original task in PEL")
	}
	if queue.hbClears != 0 {
		t.Fatal("heartbeat should be left to expire so ops can replay the dead letter")
	}
}

func TestEngineRefreshesHeartbeatDuringExecution(t *testing.T) {
	queue := &fakeQueue{}
	executor := &fakeTaskExecutor{result: protocol.Result{Status: protocol.StatusAccepted}, delay: 55 * time.Millisecond}
	engine := NewEngine(engineConfig(), queue, executor)

	runHandle(engine, taskPayload(t))

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.hbSets < 3 {
		t.Fatalf("heartbeat must refresh during execution, got %d writes", queue.hbSets)
	}
}

func TestEngineRejectsInvalidTask(t *testing.T) {
	queue := &fakeQueue{}
	engine := NewEngine(engineConfig(), queue, &fakeTaskExecutor{})

	runHandle(engine, []byte(`{"schemaVersion":2}`))

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.acks) != 1 {
		t.Fatal("invalid task must be acked to avoid poisoning")
	}
	if len(queue.results) != 0 || len(queue.starts) != 0 {
		t.Fatal("invalid task must not be judged")
	}
}

func TestEnginePublishesToTaskOwnerStream(t *testing.T) {
	queue := &fakeQueue{}
	engine := NewEngine(engineConfig(), queue, &fakeTaskExecutor{})
	task := baseTask()
	task.Owner = "spring"
	raw, _ := json.Marshal(task)

	runHandle(engine, raw)

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.owners) != 1 || queue.owners[0] != "spring" {
		t.Fatalf("result must go to task owner stream, got %v", queue.owners)
	}
}

func TestEngineReclaimsStaleTaskWithoutHeartbeat(t *testing.T) {
	queue := &fakeQueue{
		stale: []queue.Message{{
			Stream:  "judge:tasks:go",
			ID:      "stale-1",
			Payload: taskPayload(t),
		}},
		heartbeatExists: false,
	}
	engine := NewEngine(engineConfig(), queue, &fakeTaskExecutor{})

	engine.reclaimStale(context.Background(), 1)
	engine.wg.Wait()

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.results) != 1 || len(queue.acks) != 1 {
		t.Fatalf("stale task must be judged and acked: results=%d acks=%d", len(queue.results), len(queue.acks))
	}
}

func TestEngineDoesNotStealTaskWithLiveHeartbeat(t *testing.T) {
	queue := &fakeQueue{
		stale: []queue.Message{{
			Stream:  "judge:tasks:go",
			ID:      "stale-1",
			Payload: taskPayload(t),
		}},
		heartbeatExists: true,
	}
	engine := NewEngine(engineConfig(), queue, &fakeTaskExecutor{})

	engine.reclaimStale(context.Background(), 1)

	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.results) != 0 || len(queue.acks) != 0 {
		t.Fatal("live task must remain owned by the original consumer")
	}
}
