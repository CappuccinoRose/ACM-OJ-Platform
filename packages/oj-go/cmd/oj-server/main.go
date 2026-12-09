// oj-server 是 Go + Gin 单体后端。
//
// M2 已实现 auth、user、problem、submission 四个业务模块，以及 judge 结果回写、
// notify WebSocket 推送；其余管理接口按 openapi.yaml 逐轮补齐。
package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/acm-oj/oj-go/internal/app"
	"github.com/acm-oj/oj-go/internal/config"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	application, err := app.New(ctx, cfg)
	if err != nil {
		log.Fatalf("oj-go init: %v", err)
	}
	defer application.Close()
	application.LogStartup()
	application.StartWorkers(ctx)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           application.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("oj-go listening on :%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("oj-go serve: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("oj-go shutdown: %v", err)
	}
}
