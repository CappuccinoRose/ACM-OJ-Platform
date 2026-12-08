// oj-judger 是独立判题引擎骨架。
//
// M0 只冻结进程边界与配置；调度器、容器池、五语言镜像、心跳、巡检、DLQ 在 M3 实现。
// 硬约束：引擎只允许引入 MySQL 只读驱动，连接串只指向 oj_judge，账号只具备 SELECT；
// 禁止访问业务库 oj，禁止 ORM，禁止任何写权限。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	slots := envInt("ENGINE_SLOTS", 4)
	taskStreams := envOr("ENGINE_TASK_STREAMS", "judge:tasks:go")
	resultStream := envOr("ENGINE_RESULT_STREAM", "judge:results:go")
	consumerGroup := envOr("ENGINE_CONSUMER_GROUP", "judge-workers-go")

	log.Printf(
		"oj-judger starting: slots=%d taskStreams=%s resultStream=%s consumerGroup=%s",
		slots, taskStreams, resultStream, consumerGroup,
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// M0：保持进程存活并等待退出信号。M3 在此启动调度循环与心跳巡检。
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println("oj-judger stopped")
			return
		case <-ticker.C:
			log.Println("oj-judger idle: scheduler not implemented in M0")
		}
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
