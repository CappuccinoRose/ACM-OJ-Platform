// oj-judger 是判题引擎 M3：调度、容器池、五语言编译执行、cgroup v2 度量、
// 心跳与死信。消息结构以 packages/oj-common/proto/messages.md 为准。
package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/acm-oj/oj-judger/internal/config"
	"github.com/acm-oj/oj-judger/internal/judge"
	"github.com/acm-oj/oj-judger/internal/protocol"
	"github.com/acm-oj/oj-judger/internal/queue"
	"github.com/acm-oj/oj-judger/internal/sandbox"
	"github.com/acm-oj/oj-judger/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("invalid config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// 沙箱硬依赖：cgroup v2 与 Docker 必须同时可用，不做绕过。
	if err := sandbox.CheckV2(cfg.CgroupRoot); err != nil {
		log.Fatalf("sandbox unavailable: %v", err)
	}
	// memory.swap.max 由内核 swap accounting 提供；缺失时只能靠宿主关闭 swap。
	if _, statErr := os.Stat(filepath.Join(cfg.CgroupRoot, "memory.swap.max")); statErr != nil {
		log.Printf("WARNING: cgroup memory.swap.max unavailable; kernel lacks swap accounting, ensure host swap is disabled")
	}
	if cfg.SeccompProfile != "" {
		if err := sandbox.ValidateSeccompProfile(cfg.SeccompProfile); err != nil {
			log.Fatalf("invalid seccomp profile: %v", err)
		}
	} else {
		log.Printf("seccomp: using Docker default deny-by-default profile")
	}

	taskQueue := queue.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDBQueue,
		cfg.TaskStreams, cfg.ConsumerGroup, cfg.ConsumerName)
	defer taskQueue.Close()
	redisCtx, redisCancel := context.WithTimeout(ctx, 5*time.Second)
	err = taskQueue.Ping(redisCtx)
	redisCancel()
	if err != nil {
		log.Fatalf("redis unavailable: %v", err)
	}

	primary, err := store.Open(cfg.JudgeDB)
	if err != nil {
		log.Fatalf("open judge db: %v", err)
	}
	defer primary.Close()
	dbCtx, dbCancel := context.WithTimeout(ctx, 5*time.Second)
	if err := primary.PingContext(dbCtx); err != nil {
		dbCancel()
		log.Fatalf("judge db unavailable: %v", err)
	}
	if err := verifyReadOnly(dbCtx, primary); err != nil {
		dbCancel()
		log.Fatalf("judge db account is not read-only: %v", err)
	}
	dbCancel()

	replica := primary
	if cfg.ReadDB.Host != cfg.JudgeDB.Host || cfg.ReadDB.Port != cfg.JudgeDB.Port {
		replica, err = store.Open(cfg.ReadDB)
		if err != nil {
			log.Fatalf("open judge read replica: %v", err)
		}
		defer replica.Close()
		replicaCtx, replicaCancel := context.WithTimeout(ctx, 5*time.Second)
		if err := replica.PingContext(replicaCtx); err != nil {
			replicaCancel()
			log.Fatalf("judge read replica unavailable: %v", err)
		}
		if err := verifyReadOnly(replicaCtx, replica); err != nil {
			replicaCancel()
			log.Fatalf("judge read replica account is not read-only: %v", err)
		}
		replicaCancel()
	}

	sandboxRuntime, err := sandbox.NewDocker(sandbox.DockerConfig{
		Host:               cfg.DockerHost,
		Images:             cfg.Images,
		SeccompProfile:     cfg.SeccompProfile,
		IODevice:           cfg.IODevice,
		CgroupRoot:         cfg.CgroupRoot,
		TmpfsBytes:         cfg.TmpfsBytes,
		DefaultMemoryBytes: cfg.DefaultMemoryBytes,
		PidsLimit:          cfg.PidsLimit,
		NoFileLimit:        cfg.NoFileLimit,
		NProcLimit:         cfg.NProcLimit,
		FsizeLimit:         cfg.FsizeLimit,
	})
	if err != nil {
		log.Fatalf("docker sandbox init: %v", err)
	}
	defer sandboxRuntime.Close()
	dockerCtx, dockerCancel := context.WithTimeout(ctx, 5*time.Second)
	err = sandboxRuntime.Ping(dockerCtx)
	dockerCancel()
	if err != nil {
		log.Fatalf("docker unavailable: %v", err)
	}
	imageCtx, imageCancel := context.WithTimeout(ctx, 30*time.Second)
	err = sandboxRuntime.VerifyImages(imageCtx)
	imageCancel()
	if err != nil {
		log.Fatalf("judge images unavailable: %v", err)
	}

	caseReader := &store.Reader{
		Replica:    store.NewMySQLSource(replica),
		Primary:    store.NewMySQLSource(primary),
		RetryDelay: cfg.CaseRetryDelay,
	}

	pool := judge.NewPool(sandboxRuntime, cfg.Slots)
	pool.Start(ctx)
	executor := judge.NewExecutor(sandboxRuntime, pool, caseReader, judge.ExecutorConfig{
		TotalTimeout:        cfg.TotalTimeout,
		CompileTimeout:      cfg.CompileTimeout,
		PrepareTimeout:      cfg.PrepareTimeout,
		DetailMax:           protocol.DetailMaxItems,
		ErrorMaxChars:       protocol.ErrorMessageMax,
		CompileLimitBytes:   protocol.CompileOutputMaxBytes,
		RunLimitBytes:       protocol.RunOutputMaxBytes,
		TotalTimeoutMessage: "总时长超限",
	})
	engine := judge.NewEngine(cfg, taskQueue, executor)

	log.Printf("judge engine boot: owner=%s slots=%d streams=%v images=%v cgroup=%s go=%s kernel=%s",
		cfg.Owner, cfg.Slots, cfg.TaskStreams, cfg.Images, cfg.CgroupRoot,
		runtime.Version(), kernelVersion())
	if err := engine.Run(ctx); err != nil {
		log.Printf("engine stopped with error: %v", err)
		pool.Close(context.Background())
		os.Exit(1)
	}
	pool.Close(context.Background())
}

func verifyReadOnly(ctx context.Context, db *sql.DB) error {
	grants, err := store.QueryGrants(ctx, db)
	if err != nil {
		return err
	}
	return store.VerifyGrants(grants)
}

func kernelVersion() string {
	raw, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return runtime.GOOS
	}
	return strings.TrimSpace(string(raw))
}
