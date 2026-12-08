// oj-server 是 Go + Gin 单体后端骨架。
//
// 模块边界固定为 user、problem、submission、judge、notify、statistic、auth 七个业务模块，
// 数据访问集中在 internal/db 与 internal/repository；不引入 go-zero，不做 RPC 拆分。
// M0/M1 只提供进程骨架，34 个接口在 M2 按 openapi.yaml 实现。
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	port := envOr("PORT", "8081")
	if envOr("GIN_MODE", "") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "oj-go"})
	})

	// 34 个接口统一挂在 /api/v1 下，M2 按模块注册；此处不提前定义任何业务路由。
	api := router.Group("/api/v1")
	_ = api

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("oj-go listening on :%s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("oj-go serve: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("oj-go shutdown: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
