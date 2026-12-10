package judge

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/acm-oj/oj-judger/internal/sandbox"
)

type poolSandbox struct {
	mu      sync.Mutex
	created int
	killed  int
}

func (p *poolSandbox) Create(_ context.Context, language string) (sandbox.Container, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.created++
	return sandbox.Container{ID: fmt.Sprintf("%s-%d", language, p.created), Language: language}, nil
}

func (p *poolSandbox) Configure(context.Context, sandbox.Container, sandbox.Limits) error {
	return nil
}
func (p *poolSandbox) WriteFiles(context.Context, sandbox.Container, []sandbox.File) error {
	return nil
}
func (p *poolSandbox) Exec(context.Context, sandbox.Container, sandbox.ExecRequest) (sandbox.ExecResult, error) {
	return sandbox.ExecResult{}, nil
}
func (p *poolSandbox) Kill(context.Context, sandbox.Container) error { return nil }
func (p *poolSandbox) Metrics(context.Context, sandbox.Container) (sandbox.Metrics, error) {
	return sandbox.Metrics{}, nil
}
func (p *poolSandbox) Destroy(context.Context, sandbox.Container) error {
	p.mu.Lock()
	p.killed++
	p.mu.Unlock()
	return nil
}
func (p *poolSandbox) Close() error { return nil }

func (p *poolSandbox) counts() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.created, p.killed
}

func TestPoolPrewarmsExactlySlotCount(t *testing.T) {
	runtime := &poolSandbox{}
	pool := NewPool(runtime, 3)
	pool.Start(context.Background())

	created, _ := runtime.counts()
	if created != 3 {
		t.Fatalf("prewarm count must equal slots, got %d", created)
	}
	container, err := pool.Acquire(context.Background(), "cpp")
	if err != nil || container.Language != "cpp" {
		t.Fatalf("acquire failed: %v %+v", err, container)
	}
	// 同语言空闲容器用尽后按需创建。
	if _, err := pool.Acquire(context.Background(), "cpp"); err != nil {
		t.Fatal(err)
	}
	pool.Close(context.Background())
}

func TestPoolDestroysUsedContainerAndReplenishes(t *testing.T) {
	runtime := &poolSandbox{}
	pool := NewPool(runtime, 2)
	pool.Start(context.Background())

	first, err := pool.Acquire(context.Background(), "c")
	if err != nil {
		t.Fatal(err)
	}
	second, err := pool.Acquire(context.Background(), "c")
	if err != nil {
		t.Fatal(err)
	}
	pool.Release(first)
	pool.Release(second)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		_, killed := runtime.counts()
		if killed >= 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_, killed := runtime.counts()
	if killed < 2 {
		t.Fatalf("used containers must be destroyed, got %d", killed)
	}
	pool.Close(context.Background())

	pool.mu.Lock()
	closed := pool.closed
	pool.mu.Unlock()
	if !closed {
		t.Fatal("pool must be closed")
	}
	if _, err := pool.Acquire(context.Background(), "c"); err != errPoolClosed {
		t.Fatalf("acquire after close must fail, got %v", err)
	}
}
