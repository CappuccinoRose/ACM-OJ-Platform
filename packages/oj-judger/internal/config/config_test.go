package config

import (
	"strings"
	"testing"
	"time"
)

func baseEnv(t *testing.T) {
	t.Helper()
	values := map[string]string{
		"ENGINE_OWNER":                      "go",
		"ENGINE_SLOTS":                      "4",
		"ENGINE_TASK_STREAMS":               "judge:tasks:go",
		"ENGINE_ALLOWED_OWNERS":             "go,spring,fastapi",
		"ENGINE_CONSUMER_GROUP":             "judge-workers-go",
		"ENGINE_CONSUMER_NAME":              "test-1",
		"REDIS_ADDR":                        "127.0.0.1:6379",
		"JUDGE_DB_HOST":                     "127.0.0.1",
		"JUDGE_DB_PORT":                     "3306",
		"JUDGE_DB_NAME":                     "oj_judge",
		"JUDGE_DB_USER":                     "oj_engine_ro",
		"JUDGE_DB_PASSWORD":                 "secret",
		"JUDGE_DB_READ_HOST":                "replica.local",
		"JUDGE_IMAGE_C":                     "oj-judge-c@sha256:aaa",
		"JUDGE_IMAGE_CPP":                   "oj-judge-cpp@sha256:bbb",
		"JUDGE_IMAGE_JAVA":                  "oj-judge-java@sha256:ccc",
		"JUDGE_IMAGE_PYTHON":                "oj-judge-python@sha256:ddd",
		"JUDGE_IMAGE_GO":                    "oj-judge-go@sha256:eee",
		"ENGINE_ALLOW_UNPINNED_IMAGES":      "false",
		"ENGINE_HEARTBEAT_INTERVAL_SECONDS": "30",
		"ENGINE_HEARTBEAT_TTL_SECONDS":      "90",
		"ENGINE_TOTAL_TIMEOUT_MS":           "60000",
		"ENGINE_COMPILE_TIMEOUT_MS":         "10000",
		"ENGINE_PREPARE_TIMEOUT_MS":         "3000",
		"ENGINE_PUBLISH_TIMEOUT_MS":         "3000",
		"ENGINE_PUBLISH_RETRIES":            "3",
		"ENGINE_CASE_RETRY_MS":              "300",
	}
	for key, value := range values {
		t.Setenv(key, value)
	}
}

func TestLoadAcceptsPinnedReadOnlyConfig(t *testing.T) {
	baseEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Slots != 4 || cfg.JudgeDB.User != "oj_engine_ro" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.ReadDB.Host != "replica.local" {
		t.Fatalf("read replica not applied: %+v", cfg.ReadDB)
	}
	if !strings.Contains(cfg.Images["cpp"], "@sha256:") {
		t.Fatal("image digest missing")
	}
}

func TestLoadRejectsUnpinnedImagesByDefault(t *testing.T) {
	baseEnv(t)
	t.Setenv("JUDGE_IMAGE_CPP", "oj-judge-cpp:latest")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("expected digest error, got %v", err)
	}
	t.Setenv("ENGINE_ALLOW_UNPINNED_IMAGES", "true")
	if _, err := Load(); err != nil {
		t.Fatalf("dev override should allow tags: %v", err)
	}
}

func TestLoadRejectsBusinessDatabase(t *testing.T) {
	baseEnv(t)
	t.Setenv("JUDGE_DB_NAME", "oj")
	if _, err := Load(); err == nil {
		t.Fatal("engine must not connect to business database")
	}
}

func TestLoadRejectsWritableAccount(t *testing.T) {
	baseEnv(t)
	t.Setenv("JUDGE_DB_USER", "oj_app")
	if _, err := Load(); err == nil {
		t.Fatal("engine must use oj_engine_ro")
	}
}

func TestDefaultConsumerGroupMatchesSharedConstants(t *testing.T) {
	if got := defaultConsumerGroup("go"); got != "judge-workers-go" {
		t.Fatalf("go group mismatch: %s", got)
	}
	if got := defaultConsumerGroup("spring"); got != "judge-workers-spring" {
		t.Fatalf("spring group mismatch: %s", got)
	}
	if got := defaultConsumerGroup("fastapi"); got != "result-workers-fastapi" {
		t.Fatalf("fastapi group mismatch: %s", got)
	}
}

func TestLoadRejectsBadHeartbeatWindow(t *testing.T) {
	cfg := Config{
		Slots:         1,
		TaskStreams:   []string{"judge:tasks:go"},
		Owner:         "go",
		AllowedOwners: map[string]bool{"go": true},
		JudgeDB:       DBConfig{Name: "oj_judge", User: "oj_engine_ro", Port: 3306},
		ReadDB:        DBConfig{Name: "oj_judge", User: "oj_engine_ro", Port: 3306},
		Images: map[string]string{
			"c": "c@sha256:a", "cpp": "cpp@sha256:b", "java": "java@sha256:c",
			"python": "python@sha256:d", "go": "go@sha256:e",
		},
		TotalTimeout:      time.Second,
		CompileTimeout:    time.Second,
		PrepareTimeout:    time.Second,
		HeartbeatInterval: 90 * time.Second,
		HeartbeatTTL:      30 * time.Second,
		CaseRetryDelay:    300 * time.Millisecond,
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("heartbeat ttl must exceed interval")
	}
}
