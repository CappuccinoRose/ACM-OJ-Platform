// Package app 组装 oj-go 各模块与路由。
package app

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/auth"
	"github.com/acm-oj/oj-go/internal/config"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/idgen"
	"github.com/acm-oj/oj-go/internal/judge"
	"github.com/acm-oj/oj-go/internal/notify"
	"github.com/acm-oj/oj-go/internal/problem"
	"github.com/acm-oj/oj-go/internal/queue"
	"github.com/acm-oj/oj-go/internal/ratelimit"
	"github.com/acm-oj/oj-go/internal/repository"
	"github.com/acm-oj/oj-go/internal/statistic"
	"github.com/acm-oj/oj-go/internal/submission"
	"github.com/acm-oj/oj-go/internal/user"
)

// App 持有进程级依赖。
type App struct {
	cfg       config.Config
	db        *sql.DB
	store     *repository.Store
	redis     []*redis.Client
	snowflake *idgen.Snowflake
	tokens    *auth.Manager
	hub       *notify.Hub
	consumer  *judge.Consumer
	subClient *redis.Client
}

// New 建立数据库、Redis 与各模块依赖。
func New(ctx context.Context, cfg config.Config) (*App, error) {
	db, err := repository.Open(ctx, cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBUser, cfg.DBPassword, cfg.DBMaxOpen, cfg.DBMaxIdle)
	if err != nil {
		return nil, err
	}
	store := repository.New(db)

	cacheClient := newRedis(cfg, cfg.RedisDBCache)
	queueClient := newRedis(cfg, cfg.RedisDBQueue)
	limitClient := newRedis(cfg, cfg.RedisDBLimit)
	pubsubClient := newRedis(cfg, cfg.RedisDBPubSub)
	clients := []*redis.Client{cacheClient, queueClient, limitClient, pubsubClient}
	for _, client := range clients {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := client.Ping(pingCtx).Err()
		cancel()
		if err != nil {
			closeRedis(clients)
			_ = db.Close()
			return nil, err
		}
	}

	snowflake, err := idgen.NewSnowflake(cfg.SnowflakeWorkerID)
	if err != nil {
		closeRedis(clients)
		_ = db.Close()
		return nil, err
	}
	tokens := auth.NewManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL, cacheClient)
	hub := notify.NewHub()
	consumer := judge.NewConsumer(store, notify.NewPublisher(pubsubClient), queueClient, cfg.Owner, cfg)

	return &App{
		cfg:       cfg,
		db:        db,
		store:     store,
		redis:     clients,
		snowflake: snowflake,
		tokens:    tokens,
		hub:       hub,
		consumer:  consumer,
		subClient: pubsubClient,
	}, nil
}

func newRedis(cfg config.Config, db int) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       db,
	})
}

func closeRedis(clients []*redis.Client) {
	for _, client := range clients {
		_ = client.Close()
	}
}

// StartWorkers 启动结果消费者与 WS Pub/Sub 订阅。
func (a *App) StartWorkers(ctx context.Context) {
	go a.consumer.Run(ctx)
	go notify.RunSubscriber(ctx, a.subClient, a.hub)
}

// Close 释放连接。
func (a *App) Close() {
	closeRedis(a.redis)
	_ = a.db.Close()
}

// Router 按 openapi.yaml 注册路由。
func (a *App) Router() *gin.Engine {
	gin.SetMode(a.cfg.GinMode)
	router := gin.New()
	router.Use(gin.Logger(), httpx.Recovery(), httpx.TraceID())
	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "oj-go", "wsConnections": a.hub.Count()})
	})

	store := a.store
	tokens := a.tokens
	middleware := auth.NewMiddleware(store, tokens)
	authHandler := auth.NewHandler(store, tokens)
	userHandler := user.NewHandler(store, a.cfg)
	problemHandler := problem.NewHandler(store, a.cfg)
	queuePublisher := queue.NewPublisher(a.redis[1], a.cfg.Owner)
	limiter := ratelimit.New(a.redis[2])
	submissionHandler := submission.NewHandler(store, queuePublisher, limiter, a.snowflake, a.cfg)
	ticketStore := notify.NewTicketStore(a.redis[0])
	notifyHandler := notify.NewHandler(ticketStore, a.hub, store)
	statisticHandler := statistic.NewHandler(store, a.redis[1], a.cfg.Owner)

	api := router.Group("/api/v1")
	api.POST("/auth/register", authHandler.Register)
	api.POST("/auth/login", authHandler.Login)
	api.POST("/auth/refresh", authHandler.Refresh)

	authed := api.Group("")
	authed.Use(middleware.Require)
	authed.POST("/auth/logout", authHandler.Logout)
	authed.GET("/users/me", userHandler.Me)
	authed.PUT("/users/me/password", userHandler.ChangePassword)
	authed.GET("/users/me/favorites", userHandler.Favorites)
	authed.GET("/users/me/stats", userHandler.Stats)
	authed.POST("/problems/:id/favorite", userHandler.Favorite)
	authed.DELETE("/problems/:id/favorite", userHandler.Unfavorite)
	authed.POST("/submissions", submissionHandler.Create)
	authed.GET("/submissions", submissionHandler.List)
	authed.GET("/submissions/:publicId", submissionHandler.Detail)
	authed.POST("/ws/ticket", notifyHandler.Ticket)

	public := api.Group("")
	public.Use(middleware.Optional)
	public.GET("/problems", problemHandler.List)
	public.GET("/problems/:id", problemHandler.Detail)
	public.GET("/tags", problemHandler.Tags)
	public.GET("/stats/overview", statisticHandler.Overview)

	api.GET("/ws", notifyHandler.Connect)

	admin := api.Group("/admin")
	admin.Use(middleware.Require, middleware.RequireAdmin)
	admin.POST("/problems", problemHandler.AdminCreate)
	admin.PUT("/problems/:id", problemHandler.AdminUpdate)
	admin.DELETE("/problems/:id", problemHandler.AdminDelete)
	admin.POST("/problems/:id/publish", problemHandler.AdminPublish)
	admin.POST("/problems/:id/unpublish", problemHandler.AdminUnpublish)
	admin.PUT("/problems/:id/testcases", problemHandler.AdminReplaceTestCases)
	admin.GET("/problems/:id/testcases/meta", problemHandler.AdminTestCaseMeta)
	admin.GET("/users", userHandler.AdminList)
	admin.PUT("/users/:id/status", userHandler.AdminUpdateStatus)
	admin.POST("/tags", problemHandler.AdminCreateTag)
	admin.PUT("/tags/:id", problemHandler.AdminRenameTag)
	admin.DELETE("/tags/:id", problemHandler.AdminDeleteTag)
	admin.GET("/submissions", submissionHandler.List)
	admin.GET("/health", statisticHandler.Health)
	admin.GET("/dlq", statisticHandler.Dlq)

	return router
}

// LogStartup 输出不含密钥的启动摘要。
func (a *App) LogStartup() {
	log.Printf("oj-go config: owner=%s db=%s:%s/%s redis=%s",
		a.cfg.Owner, a.cfg.DBHost, a.cfg.DBPort, a.cfg.DBName, a.cfg.RedisAddr)
}
