// Package sandbox 负责 Docker 沙箱生命周期、cgroup v2 度量与安全约束。
package sandbox

import (
	"context"
	"errors"
)

// Container 代表一个独占的沙箱容器。
type Container struct {
	ID       string
	Language string
}

// File 是要注入容器工作目录的文件；Docker 实现以 root:root 0444 写入。
type File struct {
	Name string
	Data []byte
}

// Limits 是单任务资源上限；cgroup v2 按此设置 cpu.max/memory.max/pids.max。
type Limits struct {
	MemoryBytes int64
	NanoCPUs    int64
	PidsLimit   int64
}

// ExecRequest 描述一次容器内执行。
type ExecRequest struct {
	Shell      string
	MaxStdout  int64
	MaxStderr  int64
	WorkingDir string
}

// ExecResult 是执行结果；OOMKilled 由 cgroup memory.events 或容器状态确认。
type ExecResult struct {
	ExitCode        int
	Stdout          []byte
	Stderr          []byte
	StdoutTruncated bool
	StderrTruncated bool
	OOMKilled       bool
}

// Metrics 是 cgroup v2 计数快照。
type Metrics struct {
	CPUUsageUsec int64
	MemoryBytes  int64
	MemoryPeak   int64
	OOMKills     int64
}

// Sandbox 抽象容器运行时；测试用假实现替换 Docker。
type Sandbox interface {
	Create(ctx context.Context, language string) (Container, error)
	Configure(ctx context.Context, c Container, limits Limits) error
	WriteFiles(ctx context.Context, c Container, files []File) error
	Exec(ctx context.Context, c Container, req ExecRequest) (ExecResult, error)
	Kill(ctx context.Context, c Container) error
	Metrics(ctx context.Context, c Container) (Metrics, error)
	Destroy(ctx context.Context, c Container) error
	Close() error
}

// ErrExecTimeout 表示执行因最后期限被主动终止。
var ErrExecTimeout = errors.New("execution deadline exceeded")
