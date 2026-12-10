package judge

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/acm-oj/oj-judger/internal/protocol"
	"github.com/acm-oj/oj-judger/internal/sandbox"
	"github.com/acm-oj/oj-judger/internal/store"
)

type fakeSandbox struct {
	mu       sync.Mutex
	execCall int
	execFn   func(req sandbox.ExecRequest, call int) (sandbox.ExecResult, error)
	metrics  int
	oomAfter int
	files    []sandbox.File
	limits   sandbox.Limits
	destroy  int
	kills    int
}

func (f *fakeSandbox) Create(_ context.Context, language string) (sandbox.Container, error) {
	return sandbox.Container{ID: "fake-" + language, Language: language}, nil
}

func (f *fakeSandbox) Configure(_ context.Context, _ sandbox.Container, limits sandbox.Limits) error {
	f.mu.Lock()
	f.limits = limits
	f.mu.Unlock()
	return nil
}

func (f *fakeSandbox) WriteFiles(_ context.Context, _ sandbox.Container, files []sandbox.File) error {
	f.mu.Lock()
	f.files = append([]sandbox.File(nil), files...)
	f.mu.Unlock()
	return nil
}

func (f *fakeSandbox) Exec(_ context.Context, _ sandbox.Container, req sandbox.ExecRequest) (sandbox.ExecResult, error) {
	f.mu.Lock()
	f.execCall++
	call := f.execCall
	fn := f.execFn
	f.mu.Unlock()
	if fn == nil {
		return sandbox.ExecResult{}, nil
	}
	return fn(req, call)
}

func (f *fakeSandbox) Kill(_ context.Context, _ sandbox.Container) error {
	f.mu.Lock()
	f.kills++
	f.mu.Unlock()
	return nil
}

func (f *fakeSandbox) Metrics(_ context.Context, _ sandbox.Container) (sandbox.Metrics, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.metrics++
	kills := int64(0)
	if f.oomAfter > 0 && f.metrics > f.oomAfter {
		kills = 1
	}
	return sandbox.Metrics{CPUUsageUsec: 1000, MemoryBytes: 4096, MemoryPeak: 8192, OOMKills: kills}, nil
}

func (f *fakeSandbox) Destroy(_ context.Context, _ sandbox.Container) error {
	f.mu.Lock()
	f.destroy++
	f.mu.Unlock()
	return nil
}

func (f *fakeSandbox) Close() error { return nil }

func (f *fakeSandbox) destroyCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.destroy
}

type fakeLoader struct {
	cases   []store.TestCase
	err     error
	version int64
	want    int
}

func (l *fakeLoader) Load(_ context.Context, _ int64, version int64, want int) ([]store.TestCase, error) {
	l.version = version
	l.want = want
	return l.cases, l.err
}

func testCases(outputs ...string) []store.TestCase {
	result := make([]store.TestCase, 0, len(outputs))
	for index, output := range outputs {
		result = append(result, store.TestCase{
			CaseNo: int64(index + 1),
			Input:  "input",
			Output: output,
		})
	}
	return result
}

func newTestExecutor(t *testing.T, loader CaseLoader, runtime *fakeSandbox, cfg ExecutorConfig) *Executor {
	t.Helper()
	if cfg.TotalTimeout == 0 {
		cfg.TotalTimeout = 2 * time.Second
	}
	if cfg.CompileTimeout == 0 {
		cfg.CompileTimeout = 200 * time.Millisecond
	}
	if cfg.PrepareTimeout == 0 {
		cfg.PrepareTimeout = 200 * time.Millisecond
	}
	if cfg.CompileLimitBytes == 0 {
		cfg.CompileLimitBytes = protocol.CompileOutputMaxBytes
	}
	if cfg.RunLimitBytes == 0 {
		cfg.RunLimitBytes = protocol.RunOutputMaxBytes
	}
	pool := NewPool(runtime, 1)
	executor := NewExecutor(runtime, pool, loader, cfg)
	t.Cleanup(func() { pool.Close(context.Background()) })
	return executor
}

func baseTask() protocol.Task {
	return protocol.Task{
		SchemaVersion: 1,
		SubmissionID:  1001,
		PublicID:      "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
		ProblemID:     9,
		UserID:        3,
		Owner:         "go",
		Language:      "cpp",
		Code:          "int main(){}",
		TimeLimitMs:   1000,
		MemoryLimitMb: 256,
		CaseVersion:   7,
		CaseCount:     3,
		TraceID:       "trace",
	}
}

func runner(outputs []string, compile sandbox.ExecResult) func(sandbox.ExecRequest, int) (sandbox.ExecResult, error) {
	index := 0
	return func(req sandbox.ExecRequest, _ int) (sandbox.ExecResult, error) {
		if !strings.Contains(req.Shell, "< /workspace/input-") {
			return compile, nil
		}
		if index >= len(outputs) {
			return sandbox.ExecResult{}, nil
		}
		output := outputs[index]
		index++
		return sandbox.ExecResult{Stdout: []byte(output)}, nil
	}
}

func TestExecuteAccepted(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n", "2\n", "3\n")}
	runtime := &fakeSandbox{execFn: runner([]string{"1", "2", "3"}, sandbox.ExecResult{})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()

	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusAccepted {
		t.Fatalf("status=%s message=%v", result.Status, result.ErrorMessage)
	}
	if len(result.Details) != 3 || result.ErrorMessage != nil {
		t.Fatalf("unexpected details: %+v", result.Details)
	}
	if result.JudgeMemoryKB != 4 {
		t.Fatalf("peak memory must come from cgroup, got %d", result.JudgeMemoryKB)
	}
	runtime.mu.Lock()
	files := runtime.files
	limits := runtime.limits
	runtime.mu.Unlock()
	if limits.MemoryBytes != 256<<20 {
		t.Fatalf("memory.max not applied: %+v", limits)
	}
	names := map[string]bool{}
	for _, file := range files {
		names[file.Name] = true
	}
	if !names["main.cpp"] || !names["input-1.txt"] || !names["input-3.txt"] {
		t.Fatalf("workspace files missing: %v", names)
	}
	if loader.version != 7 || loader.want != 3 {
		t.Fatalf("case version/count not honored: version=%d want=%d", loader.version, loader.want)
	}
}

func TestExecuteWrongAnswerShortCircuits(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n", "2\n", "3\n")}
	runtime := &fakeSandbox{execFn: runner([]string{"1", "bad", "3"}, sandbox.ExecResult{})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	result := executor.Execute(context.Background(), baseTask())
	if result.Status != protocol.StatusWrongAnswer {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "case 2: output mismatch" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
	if len(result.Details) != 2 {
		t.Fatalf("must stop after first failure, got %d details", len(result.Details))
	}
	runtime.mu.Lock()
	calls := runtime.execCall
	runtime.mu.Unlock()
	if calls != 3 {
		t.Fatalf("compile + 2 cases expected, got %d exec calls", calls)
	}
}

func TestExecuteCompileErrorSanitized(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: runner(nil, sandbox.ExecResult{
		ExitCode: 1,
		Stderr:   []byte("/var/lib/oj-judger/work/abc error: expected ';'"),
	})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	result := executor.Execute(context.Background(), baseTask())
	if result.Status != protocol.StatusCompileError {
		t.Fatalf("status=%s", result.Status)
	}
	if result.Details != nil {
		t.Fatal("compile error must not include case details")
	}
	if result.ErrorMessage == nil || !strings.Contains(*result.ErrorMessage, "compilation error") {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
	if strings.Contains(*result.ErrorMessage, "/var/lib/oj-judger") {
		t.Fatalf("host path leaked: %s", *result.ErrorMessage)
	}
	runtime.mu.Lock()
	calls := runtime.execCall
	runtime.mu.Unlock()
	if calls != 1 {
		t.Fatalf("must not run cases after compile error, got %d calls", calls)
	}
}

func TestExecuteCaseTimeout(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: func(req sandbox.ExecRequest, _ int) (sandbox.ExecResult, error) {
		if !strings.Contains(req.Shell, "< /workspace/input-") {
			return sandbox.ExecResult{}, nil
		}
		return sandbox.ExecResult{}, sandbox.ErrExecTimeout
	}}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.TimeLimitMs = 20
	task.CaseCount = 1
	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusTimeLimitExceeded {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "case 1: time limit exceeded" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
}

func TestExecuteTotalTimeGuard(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: func(req sandbox.ExecRequest, _ int) (sandbox.ExecResult, error) {
		if !strings.Contains(req.Shell, "< /workspace/input-") {
			return sandbox.ExecResult{}, nil
		}
		<-time.After(80 * time.Millisecond)
		return sandbox.ExecResult{}, sandbox.ErrExecTimeout
	}}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{TotalTimeout: 40 * time.Millisecond})
	task := baseTask()
	task.TimeLimitMs = 10000
	task.CaseCount = 1
	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusTimeLimitExceeded {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "总时长超限" {
		t.Fatalf("total guard message missing: %v", result.ErrorMessage)
	}
}

func TestExecuteMemoryLimit(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{
		oomAfter: 1,
		execFn:   runner([]string{"1"}, sandbox.ExecResult{}),
	}
	runtime.execFn = func(req sandbox.ExecRequest, call int) (sandbox.ExecResult, error) {
		if !strings.Contains(req.Shell, "< /workspace/input-") {
			return sandbox.ExecResult{}, nil
		}
		return sandbox.ExecResult{ExitCode: 137}, nil
	}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.CaseCount = 1
	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusMemoryLimitExceeded {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "case 1: memory limit exceeded" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
}

func TestExecuteRuntimeError(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: func(req sandbox.ExecRequest, _ int) (sandbox.ExecResult, error) {
		if !strings.Contains(req.Shell, "< /workspace/input-") {
			return sandbox.ExecResult{}, nil
		}
		return sandbox.ExecResult{ExitCode: 2}, nil
	}}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.CaseCount = 1
	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusRuntimeError {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "case 1: runtime error (exit code 2)" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
}

func TestExecuteCasesUnavailableIsSystemError(t *testing.T) {
	loader := &fakeLoader{cases: nil, err: store.ErrCasesUnavailable}
	runtime := &fakeSandbox{}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	result := executor.Execute(context.Background(), baseTask())
	if result.Status != protocol.StatusRuntimeError {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "system error: test cases unavailable" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
}

func TestExecuteNeverLeaksCaseContent(t *testing.T) {
	loader := &fakeLoader{cases: []store.TestCase{
		{CaseNo: 1, Input: "SECRET_INPUT_VALUE", Output: "SECRET_EXPECTED_VALUE"},
	}}
	runtime := &fakeSandbox{execFn: runner([]string{"wrong"}, sandbox.ExecResult{})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.CaseCount = 1
	result := executor.Execute(context.Background(), task)
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw) + " " + deref(result.ErrorMessage)
	if strings.Contains(text, "SECRET_INPUT_VALUE") || strings.Contains(text, "SECRET_EXPECTED_VALUE") {
		t.Fatalf("result leaked case content: %s", text)
	}
}

func TestExecuteDetailsCappedAtFifty(t *testing.T) {
	outputs := make([]string, 60)
	for index := range outputs {
		outputs[index] = "same"
	}
	loader := &fakeLoader{cases: testCases(outputs...)}
	runtime := &fakeSandbox{execFn: runner(outputs, sandbox.ExecResult{})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.CaseCount = 60
	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusAccepted {
		t.Fatalf("status=%s", result.Status)
	}
	if len(result.Details) != 50 {
		t.Fatalf("details must be capped at 50, got %d", len(result.Details))
	}
}

func TestExecuteTruncatedOutputIsWrongAnswer(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: func(req sandbox.ExecRequest, _ int) (sandbox.ExecResult, error) {
		if !strings.Contains(req.Shell, "< /workspace/input-") {
			return sandbox.ExecResult{}, nil
		}
		return sandbox.ExecResult{Stdout: []byte("1"), StdoutTruncated: true}, nil
	}}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.CaseCount = 1
	result := executor.Execute(context.Background(), task)
	if result.Status != protocol.StatusWrongAnswer {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "case 1: output truncated" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
}

func TestExecuteCompileTimeout(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: func(req sandbox.ExecRequest, _ int) (sandbox.ExecResult, error) {
		if strings.Contains(req.Shell, "< /workspace/input.txt") {
			return sandbox.ExecResult{}, nil
		}
		return sandbox.ExecResult{}, sandbox.ErrExecTimeout
	}}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{CompileTimeout: 20 * time.Millisecond})
	result := executor.Execute(context.Background(), baseTask())
	if result.Status != protocol.StatusCompileError {
		t.Fatalf("status=%s", result.Status)
	}
	if result.ErrorMessage == nil || *result.ErrorMessage != "compilation timeout" {
		t.Fatalf("unexpected message: %v", result.ErrorMessage)
	}
}

func TestExecuteCompileErrorIsTruncatedToContract(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: runner(nil, sandbox.ExecResult{
		ExitCode: 1,
		Stderr:   []byte(strings.Repeat("boom ", 1000)),
	})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	result := executor.Execute(context.Background(), baseTask())
	if result.ErrorMessage == nil {
		t.Fatal("missing error message")
	}
	if runes := []rune(*result.ErrorMessage); len(runes) > protocol.ErrorMessageMax {
		t.Fatalf("error message exceeds 512 chars: %d", len(runes))
	}
}

func TestExecuteReleasesContainer(t *testing.T) {
	loader := &fakeLoader{cases: testCases("1\n")}
	runtime := &fakeSandbox{execFn: runner([]string{"1"}, sandbox.ExecResult{})}
	executor := newTestExecutor(t, loader, runtime, ExecutorConfig{})
	task := baseTask()
	task.CaseCount = 1
	_ = executor.Execute(context.Background(), task)
	deadline := time.Now().Add(time.Second)
	for runtime.destroyCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if runtime.destroyCount() == 0 {
		t.Fatal("container must be destroyed after each task")
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
