package sandbox

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ErrCgroupV2Unavailable 表示宿主/运行时未提供 cgroup v2，M3 沙箱无法按设计度量。
var ErrCgroupV2Unavailable = errors.New("cgroup v2 is not available")

// CgroupReader 从 cgroup v2 文件读取容器 CPU/内存计数，并缓存容器 cgroup 路径。
type CgroupReader struct {
	Root string

	mu    sync.Mutex
	cache map[string]string
}

// NewCgroupReader 创建读取器。
func NewCgroupReader(root string) *CgroupReader {
	return &CgroupReader{Root: root, cache: map[string]string{}}
}

// CheckV2 检查 cgroup v2 统一层级与必需控制器。
func CheckV2(root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "cgroup.controllers"))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCgroupV2Unavailable, err)
	}
	controllers := strings.Fields(string(raw))
	required := []string{"cpu", "io", "memory", "pids"}
	for _, want := range required {
		found := false
		for _, item := range controllers {
			if item == want {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: controller %s missing", ErrCgroupV2Unavailable, want)
		}
	}
	return nil
}

// Metrics 读取容器的 cgroup v2 计数。
func (r *CgroupReader) Metrics(containerID string) (Metrics, error) {
	path, err := r.locate(containerID)
	if err != nil {
		return Metrics{}, err
	}
	var metrics Metrics
	metrics.CPUUsageUsec, err = readKeyedValue(filepath.Join(path, "cpu.stat"), "usage_usec")
	if err != nil {
		return Metrics{}, err
	}
	metrics.MemoryBytes, err = readInt(filepath.Join(path, "memory.current"))
	if err != nil {
		return Metrics{}, err
	}
	// memory.peak 在内核 5.19+ 提供；缺失时退回 current。
	if peak, peakErr := readInt(filepath.Join(path, "memory.peak")); peakErr == nil {
		metrics.MemoryPeak = peak
	} else {
		metrics.MemoryPeak = metrics.MemoryBytes
	}
	if kills, killErr := readKeyedValue(filepath.Join(path, "memory.events"), "oom_kill"); killErr == nil {
		metrics.OOMKills = kills
	}
	return metrics, nil
}

func (r *CgroupReader) locate(containerID string) (string, error) {
	if containerID == "" || strings.ContainsAny(containerID, `/\`) {
		return "", errors.New("invalid container id")
	}
	r.mu.Lock()
	if path, ok := r.cache[containerID]; ok {
		r.mu.Unlock()
		if isCgroupDir(path) {
			return path, nil
		}
		r.mu.Lock()
		delete(r.cache, containerID)
	}
	r.mu.Unlock()

	candidates := []string{
		filepath.Join(r.Root, "docker", containerID),
		filepath.Join(r.Root, "system.slice", "docker-"+containerID+".scope"),
		filepath.Join(r.Root, containerID),
	}
	for _, candidate := range candidates {
		if isCgroupDir(candidate) {
			r.remember(containerID, candidate)
			return candidate, nil
		}
	}

	var found string
	_ = filepath.WalkDir(r.Root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		if strings.Count(path, string(os.PathSeparator))-strings.Count(r.Root, string(os.PathSeparator)) > 3 {
			return filepath.SkipDir
		}
		base := entry.Name()
		if base == containerID || base == "docker-"+containerID+".scope" {
			if isCgroupDir(path) {
				found = path
				return fs.SkipAll
			}
		}
		return nil
	})
	if found != "" {
		r.remember(containerID, found)
		return found, nil
	}
	return "", fmt.Errorf("cgroup path for container %s not found", containerID)
}

func (r *CgroupReader) remember(containerID, path string) {
	r.mu.Lock()
	r.cache[containerID] = path
	r.mu.Unlock()
}

func isCgroupDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func readInt(path string) (int64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	value := strings.TrimSpace(string(raw))
	if value == "max" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", path, err)
	}
	return parsed, nil
}

func readKeyedValue(path, key string) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[0] == key {
			return strconv.ParseInt(fields[1], 10, 64)
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("key %s not found in %s", key, path)
}
