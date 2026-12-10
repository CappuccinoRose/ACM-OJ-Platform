package sandbox

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDockerCreateAppliesSandboxConstraints(t *testing.T) {
	var created containerCreate
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/containers/create"):
			if err := json.NewDecoder(r.Body).Decode(&created); err != nil {
				t.Errorf("decode create body: %v", err)
			}
			_, _ = w.Write([]byte(`{"Id":"c1"}`))
		case r.URL.Path == "/containers/c1/start":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	runtime, err := NewDocker(DockerConfig{
		Host:               server.URL,
		Images:             map[string]string{"cpp": "oj-judge-cpp@sha256:abc"},
		TmpfsBytes:         256 << 20,
		DefaultMemoryBytes: 256 << 20,
		PidsLimit:          256,
		NoFileLimit:        256,
		NProcLimit:         256,
		FsizeLimit:         64 << 20,
		IODevice:           "/dev/sda",
	})
	if err != nil {
		t.Fatal(err)
	}
	container, err := runtime.Create(context.Background(), "cpp")
	if err != nil {
		t.Fatal(err)
	}
	if container.ID != "c1" {
		t.Fatalf("unexpected container id %q", container.ID)
	}
	if created.User != "65534:65534" {
		t.Errorf("sandbox must run as nobody, got %q", created.User)
	}
	if !created.HostConfig.ReadonlyRootfs {
		t.Error("root filesystem must be read-only")
	}
	if created.HostConfig.NetworkMode != "none" {
		t.Errorf("network must be none, got %q", created.HostConfig.NetworkMode)
	}
	if len(created.HostConfig.CapDrop) != 1 || created.HostConfig.CapDrop[0] != "ALL" {
		t.Errorf("cap-drop must be ALL, got %v", created.HostConfig.CapDrop)
	}
	if !contains(created.HostConfig.SecurityOpt, "no-new-privileges") {
		t.Error("no-new-privileges missing")
	}
	if created.HostConfig.MemorySwap != created.HostConfig.Memory {
		t.Error("memory.swap.max must be zero (MemorySwap == Memory)")
	}
	if created.HostConfig.PidsLimit == nil || *created.HostConfig.PidsLimit != 256 {
		t.Error("pids.max limit missing")
	}
	if len(created.HostConfig.Binds) != 0 {
		t.Errorf("sandbox must not bind host paths, got %v", created.HostConfig.Binds)
	}
	for _, path := range []string{"/tmp", "/workspace"} {
		if _, ok := created.HostConfig.Tmpfs[path]; !ok {
			t.Errorf("missing tmpfs for %s", path)
		}
	}
	if created.HostConfig.LogConfig.Type != "none" {
		t.Error("container logs must be disabled to avoid leaking output")
	}
	limits := map[string]bool{}
	for _, item := range created.HostConfig.Ulimits {
		limits[item.Name] = true
	}
	for _, name := range []string{"nofile", "nproc", "fsize", "core"} {
		if !limits[name] {
			t.Errorf("missing rlimit %s", name)
		}
	}
	if len(created.HostConfig.BlkioDeviceReadBps) != 1 ||
		created.HostConfig.BlkioDeviceReadBps[0].Path != "/dev/sda" {
		t.Errorf("io.max read limit missing: %+v", created.HostConfig.BlkioDeviceReadBps)
	}
	if len(created.HostConfig.BlkioDeviceWriteBps) != 1 ||
		created.HostConfig.BlkioDeviceWriteBps[0].Path != "/dev/sda" {
		t.Errorf("io.max write limit missing: %+v", created.HostConfig.BlkioDeviceWriteBps)
	}
}

func TestDockerConfigureAppliesPerTaskCgroupLimits(t *testing.T) {
	var update map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/containers/c1/update" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			t.Errorf("decode update: %v", err)
		}
		_, _ = w.Write([]byte(`{"Warnings":null}`))
	}))
	defer server.Close()

	runtime, _ := NewDocker(DockerConfig{Host: server.URL})
	err := runtime.Configure(context.Background(), Container{ID: "c1"}, Limits{
		MemoryBytes: 128 << 20,
		NanoCPUs:    1_000_000_000,
		PidsLimit:   128,
	})
	if err != nil {
		t.Fatal(err)
	}
	if update["Memory"] != float64(128<<20) || update["MemorySwap"] != float64(128<<20) {
		t.Errorf("memory.max / swap.max not applied: %+v", update)
	}
	if update["NanoCpus"] != float64(1_000_000_000) {
		t.Errorf("cpu.max not applied: %+v", update)
	}
	if update["PidsLimit"] != float64(128) {
		t.Errorf("pids.max not applied: %+v", update)
	}
}

func TestDockerWriteFilesStreamsViaRootExec(t *testing.T) {
	var (
		mu       sync.Mutex
		nextID   int
		commands = map[string][]string{}
		inputs   = map[string]string{}
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/containers/c1/exec":
			var body struct {
				User string   `json:"User"`
				Cmd  []string `json:"Cmd"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.User != "0:0" {
				t.Errorf("workspace injection must run as root, got %q", body.User)
			}
			mu.Lock()
			nextID++
			id := fmt.Sprintf("e%d", nextID)
			commands[id] = body.Cmd
			mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"Id":%q}`, id)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/json"):
			_, _ = w.Write([]byte(`{"ExitCode":0,"Running":false}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/exec/"), "/start")
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				t.Error("server does not support hijack")
				return
			}
			conn, buffered, err := hijacker.Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			length, _ := strconv.Atoi(r.Header.Get("Content-Length"))
			_, _ = io.CopyN(io.Discard, buffered, int64(length))
			_, _ = io.WriteString(conn, "HTTP/1.1 101 UPGRADED\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
			stdin, _ := io.ReadAll(buffered)
			mu.Lock()
			inputs[id] = string(stdin)
			mu.Unlock()
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	runtime, _ := NewDocker(DockerConfig{Host: "tcp://" + strings.TrimPrefix(server.URL, "http://")})
	err := runtime.WriteFiles(context.Background(), Container{ID: "c1"}, []File{
		{Name: "main.cpp", Data: []byte("int main(){}")},
		{Name: "input-1.txt", Data: []byte("1 2")},
	})
	if err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(commands) != 3 {
		t.Fatalf("expected 2 file writes + directory lock, got %d", len(commands))
	}
	var sawSource, sawInput, sawLock bool
	for id, cmd := range commands {
		script := strings.Join(cmd, " ")
		switch {
		case strings.Contains(script, "/workspace/main.cpp"):
			sawSource = inputs[id] == "int main(){}"
			if !strings.Contains(script, "chmod 0444 /workspace/main.cpp") {
				t.Errorf("source must be 0444: %s", script)
			}
		case strings.Contains(script, "/workspace/input-1.txt"):
			sawInput = inputs[id] == "1 2"
			if !strings.Contains(script, "chmod 0444 /workspace/input-1.txt") {
				t.Errorf("input must be 0444: %s", script)
			}
		case strings.Contains(script, "chmod 0555 /workspace"):
			sawLock = true
		}
	}
	if !sawSource || !sawInput || !sawLock {
		t.Errorf("missing injection step: source=%v input=%v lock=%v", sawSource, sawInput, sawLock)
	}
}

func TestDockerExecParsesFramesAndTruncates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/c1/exec":
			_, _ = w.Write([]byte(`{"Id":"e1"}`))
		case "/exec/e1/start":
			writeFrame(w, 1, strings.Repeat("x", 10))
			writeFrame(w, 2, "err")
		case "/exec/e1/json":
			_, _ = w.Write([]byte(`{"ExitCode":0,"Running":false}`))
		case "/containers/c1/json":
			_, _ = w.Write([]byte(`{"State":{"OOMKilled":false}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	runtime, _ := NewDocker(DockerConfig{Host: server.URL})
	result, err := runtime.Exec(context.Background(), Container{ID: "c1"}, ExecRequest{
		Shell:     "run",
		MaxStdout: 5,
		MaxStderr: 16,
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(result.Stdout) != "xxxxx" || !result.StdoutTruncated {
		t.Errorf("stdout truncation mismatch: %q truncated=%v", result.Stdout, result.StdoutTruncated)
	}
	if string(result.Stderr) != "err" || result.StderrTruncated {
		t.Errorf("stderr mismatch: %q", result.Stderr)
	}
}

func TestDockerExecTimeoutKillsContainer(t *testing.T) {
	var killed atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/c1/exec":
			_, _ = w.Write([]byte(`{"Id":"e1"}`))
		case "/exec/e1/start":
			// 模拟长时间运行：客户端按 30ms 截止时间主动放弃并 kill 容器。
			time.Sleep(150 * time.Millisecond)
		case "/containers/c1/kill":
			killed.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	runtime, _ := NewDocker(DockerConfig{Host: server.URL})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := runtime.Exec(ctx, Container{ID: "c1"}, ExecRequest{Shell: "sleep", MaxStdout: 1024})
	if err != ErrExecTimeout {
		t.Fatalf("expected ErrExecTimeout, got %v", err)
	}
	if killed.Load() == 0 {
		t.Error("timed out container must be killed")
	}
}

func writeFrame(w io.Writer, stream byte, payload string) {
	header := make([]byte, 8)
	header[0] = stream
	binary.BigEndian.PutUint32(header[4:], uint32(len(payload)))
	_, _ = w.Write(header)
	_, _ = w.Write([]byte(payload))
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
