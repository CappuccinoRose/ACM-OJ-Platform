// Package config 从环境变量读取 oj-go 运行配置。
// 口径与 design.md §3.6 一致；未配置时使用开发默认值，生产必须显式注入密钥。
package config

import (
	"os"
	"strconv"
	"time"
)

// Config 是单体后端运行期配置。
type Config struct {
	Port    string
	GinMode string
	Owner   string

	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string
	DBMaxOpen  int
	DBMaxIdle  int

	RedisAddr     string
	RedisPassword string
	RedisDBCache  int
	RedisDBQueue  int
	RedisDBLimit  int
	RedisDBPubSub int

	JWTSecret         string
	JWTAccessTTL      time.Duration
	JWTRefreshTTL     time.Duration
	SnowflakeWorkerID int64

	PageSizeDefault int
	PageSizeMax     int
	JudgeDetailMax  int
	CodeMaxBytes    int
}

// Load 读取环境变量并给出开发默认值。
func Load() Config {
	return Config{
		Port:    env("PORT", "8081"),
		GinMode: env("GIN_MODE", "release"),
		Owner:   env("BACKEND_TARGET", "go"),

		DBHost:     env("DB_HOST", "127.0.0.1"),
		DBPort:     env("DB_PORT", "3306"),
		DBName:     env("DB_NAME", "oj"),
		DBUser:     env("DB_USER", "oj_app"),
		DBPassword: env("DB_PASSWORD", "dev_app_password"),
		DBMaxOpen:  envInt("DB_MAX_OPEN", 30),
		DBMaxIdle:  envInt("DB_MAX_IDLE", 10),

		RedisAddr:     env("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword: env("REDIS_PASSWORD", ""),
		RedisDBCache:  envInt("REDIS_DB_CACHE", 0),
		RedisDBQueue:  envInt("REDIS_DB_QUEUE", 1),
		RedisDBLimit:  envInt("REDIS_DB_LIMIT", 2),
		RedisDBPubSub: envInt("REDIS_DB_PUBSUB", 3),

		JWTSecret:         env("JWT_SECRET", "dev-only-change-me"),
		JWTAccessTTL:      time.Duration(envInt("JWT_ACCESS_TTL", 900)) * time.Second,
		JWTRefreshTTL:     time.Duration(envInt("JWT_REFRESH_TTL", 604800)) * time.Second,
		SnowflakeWorkerID: int64(envInt("SNOWFLAKE_WORKER_ID", 1)),

		PageSizeDefault: envInt("PAGE_SIZE_DEFAULT", 20),
		PageSizeMax:     envInt("PAGE_SIZE_MAX", 100),
		JudgeDetailMax:  envInt("JUDGE_DETAIL_MAX_ITEMS", 50),
		CodeMaxBytes:    envInt("CODE_MAX_BYTES", 65536),
	}
}

func env(key, fallback string) string {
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
	if err != nil {
		return fallback
	}
	return value
}
