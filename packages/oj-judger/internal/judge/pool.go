package judge

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/acm-oj/oj-judger/internal/sandbox"
)

var errPoolClosed = errors.New("sandbox pool closed")

// Pool 维护“预热数=槽位数”的容器池。
// 容器按语言轮转预热；任务独占一个容器，用完销毁重建，绝不跨任务复用。
type Pool struct {
	sandbox   sandbox.Sandbox
	size      int
	languages []string
	idle      map[string]chan sandbox.Container

	mu       sync.Mutex
	next     int
	creating int
	total    int
	closed   bool

	ctx context.Context
	wg  sync.WaitGroup
}

// NewPool 创建容器池。
func NewPool(runtime sandbox.Sandbox, size int) *Pool {
	if size < 1 {
		size = 1
	}
	languages := []string{"c", "cpp", "java", "python", "go"}
	idle := map[string]chan sandbox.Container{}
	for _, language := range languages {
		idle[language] = make(chan sandbox.Container, size)
	}
	return &Pool{
		sandbox:   runtime,
		size:      size,
		languages: languages,
		idle:      idle,
		ctx:       context.Background(),
	}
}

// Start 预热与槽位数相同数量的容器；单个语言预热失败只记录日志，任务时会按需创建。
func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	p.ctx = ctx
	p.mu.Unlock()
	for index := 0; index < p.size; index++ {
		language := p.nextLanguage()
		container, err := p.sandbox.Create(ctx, language)
		if err != nil {
			log.Printf("pool prewarm failed: language=%s err=%v", language, err)
			continue
		}
		p.mu.Lock()
		p.total++
		p.mu.Unlock()
		p.idle[language] <- container
	}
}

// Acquire 取出指定语言的空闲容器；没有匹配项时按需创建。
func (p *Pool) Acquire(ctx context.Context, language string) (sandbox.Container, error) {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return sandbox.Container{}, errPoolClosed
	}
	queue, ok := p.idle[language]
	if !ok {
		return sandbox.Container{}, errors.New("unsupported sandbox language")
	}
	select {
	case container := <-queue:
		p.mu.Lock()
		p.total--
		p.mu.Unlock()
		return container, nil
	default:
		return p.sandbox.Create(ctx, language)
	}
}

// Release 销毁任务容器，并异步补回一个预热容器。
func (p *Pool) Release(container sandbox.Container) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := p.sandbox.Destroy(ctx, container); err != nil {
		log.Printf("sandbox destroy failed: container=%s err=%v", container.ID, err)
	}
	p.replenish()
}

// Close 销毁所有空闲容器并等待补池协程退出。
func (p *Pool) Close(ctx context.Context) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.mu.Unlock()

	p.wg.Wait()
	for _, queue := range p.idle {
		for {
			select {
			case container := <-queue:
				_ = p.sandbox.Destroy(ctx, container)
			default:
				goto next
			}
		}
	next:
	}
}

func (p *Pool) replenish() {
	p.mu.Lock()
	if p.closed || p.total+p.creating >= p.size {
		p.mu.Unlock()
		return
	}
	p.creating++
	language := p.nextLanguageLocked()
	p.mu.Unlock()

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		container, err := p.sandbox.Create(p.ctx, language)
		p.mu.Lock()
		p.creating--
		if err != nil {
			p.mu.Unlock()
			log.Printf("pool replenish failed: language=%s err=%v", language, err)
			return
		}
		p.total++
		p.mu.Unlock()
		p.idle[language] <- container
	}()
}

func (p *Pool) nextLanguage() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.nextLanguageLocked()
}

func (p *Pool) nextLanguageLocked() string {
	language := p.languages[p.next%len(p.languages)]
	p.next++
	return language
}
