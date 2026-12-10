package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCgroupV2Metrics(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "cgroup.controllers"), []byte("cpu io memory pids\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckV2(root); err != nil {
		t.Fatalf("expected cgroup v2, got %v", err)
	}

	containerID := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	dir := filepath.Join(root, "system.slice", "docker-"+containerID+".scope")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cpu.stat", "usage_usec 150000\nuser_usec 100000\n")
	write("memory.current", "20480\n")
	write("memory.peak", "40960\n")
	write("memory.events", "low 0\nhigh 0\nmax 0\noom 1\noom_kill 2\n")
	write("pids.current", "3\n")

	reader := NewCgroupReader(root)
	metrics, err := reader.Metrics(containerID)
	if err != nil {
		t.Fatal(err)
	}
	if metrics.CPUUsageUsec != 150000 || metrics.MemoryBytes != 20480 ||
		metrics.MemoryPeak != 40960 || metrics.OOMKills != 2 {
		t.Fatalf("unexpected metrics: %+v", metrics)
	}

	// 二次读取命中路径缓存。
	if _, err := reader.Metrics(containerID); err != nil {
		t.Fatalf("cached locate failed: %v", err)
	}
}

func TestCgroupV2MissingControllers(t *testing.T) {
	root := t.TempDir()
	if err := CheckV2(root); !errors.Is(err, ErrCgroupV2Unavailable) {
		t.Fatalf("expected ErrCgroupV2Unavailable, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "cgroup.controllers"), []byte("cpu memory\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckV2(root); !errors.Is(err, ErrCgroupV2Unavailable) {
		t.Fatalf("missing pids controller must fail, got %v", err)
	}
}

func TestCgroupMetricsFallsBackToCurrentWithoutPeak(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docker", "abc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cpu.stat"), []byte("usage_usec 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "memory.current"), []byte("1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader := NewCgroupReader(root)
	metrics, err := reader.Metrics("abc")
	if err != nil {
		t.Fatal(err)
	}
	if metrics.MemoryPeak != 1234 || metrics.OOMKills != 0 {
		t.Fatalf("unexpected fallback metrics: %+v", metrics)
	}
}
