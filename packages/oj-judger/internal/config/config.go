// Package config 读取判题引擎的启动配置。
// 环境变量命名对齐 design.md §3.6；未在契约中出现的项均为引擎内部实现参数。
package config

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// 语言集合固定五种，与 packages/oj-common/constants 保持一致。
var languages = []string{"c", "cpp", "java", "python", "go"}

// DBConfig 描述只读判题库连接。
type DBConfig struct {
	Host     string
	Port     int
	Name     string
	User     string
	Password string
	MaxOpen  int
}

// Config 是引擎全量运行参数。
type Config struct {
	Owner         string
	Slots         int
	TaskStreams   []string
	ConsumerGroup string
	ConsumerName  string
	AllowedOwners map[string]bool

	RedisAddr     string
	RedisPassword string
	RedisDBQueue  int

	JudgeDB DBConfig
	ReadDB  DBConfig

	DockerHost     string
	CgroupRoot     string
	Images         map[string]string
	AllowTagImages bool
	SeccompProfile string
	IODevice       string

	TmpfsBytes         int64
	DefaultMemoryBytes int64
	PidsLimit          int64
	NoFileLimit        uint64
	NProcLimit         uint64
	FsizeLimit         uint64

	HeartbeatInterval time.Duration
	HeartbeatTTL      time.Duration
	TotalTimeout      time.Duration
	CompileTimeout    time.Duration
	PrepareTimeout    time.Duration
	PublishTimeout    time.Duration
	PublishRetries    int
	CaseRetryDelay    time.Duration
}

// Load 从环境变量读取配置并做启动前校验。
func Load() (Config, error) {
	owner := envString("ENGINE_OWNER", "go")
	slots := envInt("ENGINE_SLOTS", defaultSlots())
	if slots < 1 {
		slots = 1
	}
	streams := splitList(envString("ENGINE_TASK_STREAMS", "judge:tasks:"+owner))
	if len(streams) == 0 {
		return Config{}, errors.New("ENGINE_TASK_STREAMS is empty")
	}

	allowed := map[string]bool{}
	for _, value := range splitList(envString("ENGINE_ALLOWED_OWNERS", "go,spring,fastapi")) {
		allowed[value] = true
	}
	if len(allowed) == 0 {
		return Config{}, errors.New("ENGINE_ALLOWED_OWNERS is empty")
	}

	primary := DBConfig{
		Host:     envString("JUDGE_DB_HOST", "127.0.0.1"),
		Port:     envInt("JUDGE_DB_PORT", 3306),
		Name:     envString("JUDGE_DB_NAME", "oj_judge"),
		User:     envString("JUDGE_DB_USER", "oj_engine_ro"),
		Password: envString("JUDGE_DB_PASSWORD", ""),
		MaxOpen:  envInt("JUDGE_DB_MAX_OPEN", 8),
	}
	read := DBConfig{
		Host:     envString("JUDGE_DB_READ_HOST", primary.Host),
		Port:     envInt("JUDGE_DB_READ_PORT", primary.Port),
		Name:     primary.Name,
		User:     primary.User,
		Password: primary.Password,
		MaxOpen:  primary.MaxOpen,
	}

	images := map[string]string{}
	for _, lang := range languages {
		envKey := "JUDGE_IMAGE_" + strings.ToUpper(lang)
		images[lang] = envString(envKey, "oj-judge-"+lang+":latest")
	}

	hostName, _ := os.Hostname()
	cfg := Config{
		Owner:         owner,
		Slots:         slots,
		TaskStreams:   streams,
		ConsumerGroup: envString("ENGINE_CONSUMER_GROUP", defaultConsumerGroup(owner)),
		ConsumerName:  envString("ENGINE_CONSUMER_NAME", fmt.Sprintf("%s-%d", hostName, os.Getpid())),
		AllowedOwners: allowed,

		RedisAddr:     envString("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword: envString("REDIS_PASSWORD", ""),
		RedisDBQueue:  envInt("REDIS_DB_QUEUE", 1),

		JudgeDB: primary,
		ReadDB:  read,

		DockerHost:     envString("ENGINE_DOCKER_HOST", envString("DOCKER_HOST", "unix:///var/run/docker.sock")),
		CgroupRoot:     envString("JUDGE_CGROUP_ROOT", "/sys/fs/cgroup"),
		Images:         images,
		AllowTagImages: envBool("ENGINE_ALLOW_UNPINNED_IMAGES", false),
		SeccompProfile: envString("JUDGE_SECCOMP_PROFILE", ""),
		IODevice:       envString("JUDGE_IO_DEVICE", ""),

		TmpfsBytes:         int64(envInt("JUDGE_TMPFS_MB", 256)) << 20,
		DefaultMemoryBytes: int64(envInt("JUDGE_DEFAULT_MEMORY_MB", 256)) << 20,
		PidsLimit:          int64(envInt("JUDGE_PIDS_LIMIT", 256)),
		NoFileLimit:        uint64(envInt("JUDGE_NOFILE_LIMIT", 256)),
		NProcLimit:         uint64(envInt("JUDGE_NPROC_LIMIT", 256)),
		FsizeLimit:         uint64(envInt("JUDGE_FSIZE_MB", 64)) << 20,

		HeartbeatInterval: time.Duration(envInt("ENGINE_HEARTBEAT_INTERVAL_SECONDS", 30)) * time.Second,
		HeartbeatTTL:      time.Duration(envInt("ENGINE_HEARTBEAT_TTL_SECONDS", 90)) * time.Second,
		TotalTimeout:      time.Duration(envInt("ENGINE_TOTAL_TIMEOUT_MS", 60000)) * time.Millisecond,
		CompileTimeout:    time.Duration(envInt("ENGINE_COMPILE_TIMEOUT_MS", 10000)) * time.Millisecond,
		PrepareTimeout:    time.Duration(envInt("ENGINE_PREPARE_TIMEOUT_MS", 3000)) * time.Millisecond,
		PublishTimeout:    time.Duration(envInt("ENGINE_PUBLISH_TIMEOUT_MS", 3000)) * time.Millisecond,
		PublishRetries:    envInt("ENGINE_PUBLISH_RETRIES", 3),
		CaseRetryDelay:    time.Duration(envInt("ENGINE_CASE_RETRY_MS", 300)) * time.Millisecond,
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate 固化启动红线：镜像摘要、只读库账号、cgroup v2 等工作模式检查。
func (c Config) Validate() error {
	if c.Slots < 1 {
		return errors.New("slots must be positive")
	}
	if len(c.TaskStreams) == 0 {
		return errors.New("task streams are required")
	}
	if !c.AllowedOwners[c.Owner] {
		return fmt.Errorf("ENGINE_OWNER %q is not in allowed owners", c.Owner)
	}
	// 引擎只允许连接 oj_judge 且使用只读账号，结构上切断业务库写权限。
	if c.JudgeDB.Name != "oj_judge" {
		return fmt.Errorf("engine may only read oj_judge, got %q", c.JudgeDB.Name)
	}
	if c.JudgeDB.User != "oj_engine_ro" {
		return fmt.Errorf("engine must use oj_engine_ro, got %q", c.JudgeDB.User)
	}
	if c.ReadDB.Name != "oj_judge" || c.ReadDB.User != "oj_engine_ro" {
		return errors.New("read replica must also use oj_engine_ro on oj_judge")
	}
	if c.JudgeDB.Port <= 0 || c.ReadDB.Port <= 0 {
		return errors.New("database port must be positive")
	}
	for _, lang := range languages {
		image := c.Images[lang]
		if image == "" {
			return fmt.Errorf("missing image for language %s", lang)
		}
		if !c.AllowTagImages && !isDigestPinned(image) {
			return fmt.Errorf("image for %s must be pinned by digest: %s", lang, image)
		}
	}
	if c.TotalTimeout <= 0 || c.CompileTimeout <= 0 || c.PrepareTimeout <= 0 {
		return errors.New("timeouts must be positive")
	}
	if c.HeartbeatTTL <= c.HeartbeatInterval {
		return errors.New("heartbeat ttl must exceed interval")
	}
	if c.PublishRetries < 0 {
		return errors.New("publish retries must not be negative")
	}
	if c.CaseRetryDelay < 0 || c.CaseRetryDelay > 300*time.Millisecond {
		return errors.New("case retry delay must be within 300ms")
	}
	return nil
}

func defaultSlots() int {
	slots := runtime.NumCPU() / 2
	if slots < 1 {
		slots = 1
	}
	return slots
}

// defaultConsumerGroup 与 constants.yaml taskConsumerGroups 对齐。
func defaultConsumerGroup(owner string) string {
	if owner == "fastapi" {
		return "result-workers-fastapi"
	}
	return "judge-workers-" + owner
}

// isDigestPinned 接受发布清单中的 repo@sha256:<manifest>，也接受本地构建的
// sha256:<image-id>；两者都不会漂移到可变标签。
func isDigestPinned(image string) bool {
	return strings.Contains(image, "@sha256:") || strings.HasPrefix(image, "sha256:")
}

func envString(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func envBool(key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}
