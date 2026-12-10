package judge

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/acm-oj/oj-judger/internal/protocol"
	"github.com/acm-oj/oj-judger/internal/sandbox"
	"github.com/acm-oj/oj-judger/internal/store"
)

// CaseLoader 按 problemId+caseVersion 一次取齐用例。
type CaseLoader interface {
	Load(ctx context.Context, problemID, version int64, want int) ([]store.TestCase, error)
}

// ExecutorConfig 固定流水线超时与截断口径。
type ExecutorConfig struct {
	TotalTimeout        time.Duration
	CompileTimeout      time.Duration
	PrepareTimeout      time.Duration
	DetailMax           int
	ErrorMaxChars       int
	TotalTimeoutMessage string
	CompileLimitBytes   int64
	RunLimitBytes       int64
}

// Executor 执行准备、编译、逐用例运行、比对与汇总。
type Executor struct {
	sandbox sandbox.Sandbox
	pool    *Pool
	cases   CaseLoader
	cfg     ExecutorConfig
}

// NewExecutor 构造执行器。
func NewExecutor(runtime sandbox.Sandbox, pool *Pool, cases CaseLoader, cfg ExecutorConfig) *Executor {
	if cfg.TotalTimeout <= 0 {
		cfg.TotalTimeout = 60 * time.Second
	}
	if cfg.CompileTimeout <= 0 {
		cfg.CompileTimeout = 10 * time.Second
	}
	if cfg.PrepareTimeout <= 0 {
		cfg.PrepareTimeout = 3 * time.Second
	}
	if cfg.DetailMax <= 0 {
		cfg.DetailMax = protocol.DetailMaxItems
	}
	if cfg.ErrorMaxChars <= 0 {
		cfg.ErrorMaxChars = protocol.ErrorMessageMax
	}
	if cfg.TotalTimeoutMessage == "" {
		cfg.TotalTimeoutMessage = "总时长超限"
	}
	return &Executor{sandbox: runtime, pool: pool, cases: cases, cfg: cfg}
}

// Execute 返回终态结果；内部异常统一映射为 RUNTIME_ERROR，绝不外泄用例正文。
func (e *Executor) Execute(parent context.Context, task protocol.Task) protocol.Result {
	totalCtx, cancel := context.WithTimeout(parent, e.cfg.TotalTimeout)
	defer cancel()

	language, ok := LookupLanguage(task.Language)
	if !ok {
		return e.result(task, protocol.StatusCompileError, nil, 0, 0, strPtr("unsupported language"))
	}

	cases, err := e.cases.Load(totalCtx, task.ProblemID, task.CaseVersion, int(task.CaseCount))
	if err != nil {
		if totalCtx.Err() != nil {
			return e.totalTimeout(task, nil, 0, 0)
		}
		log.Printf("load cases failed: public_id=%s problem_id=%d version=%d err=%v",
			task.PublicID, task.ProblemID, task.CaseVersion, err)
		return e.systemError(task, "test cases unavailable")
	}

	prepareCtx, prepareCancel := context.WithTimeout(totalCtx, e.cfg.PrepareTimeout)
	container, err := e.pool.Acquire(prepareCtx, task.Language)
	if err != nil {
		prepareCancel()
		if totalCtx.Err() != nil {
			return e.totalTimeout(task, nil, 0, 0)
		}
		log.Printf("acquire sandbox failed: public_id=%s err=%v", task.PublicID, err)
		return e.systemError(task, "sandbox unavailable")
	}
	defer e.pool.Release(container)

	if err := e.sandbox.Configure(prepareCtx, container, sandbox.Limits{
		MemoryBytes: task.MemoryLimitMb << 20,
		NanoCPUs:    1_000_000_000,
	}); err != nil {
		prepareCancel()
		return e.systemError(task, "sandbox configuration failed")
	}

	files := make([]sandbox.File, 0, len(cases)+1)
	files = append(files, sandbox.File{Name: language.SourceFile, Data: []byte(task.Code)})
	for _, item := range cases {
		files = append(files, sandbox.File{
			Name: fmt.Sprintf("input-%d.txt", item.CaseNo),
			Data: []byte(item.Input),
		})
	}
	if err := e.sandbox.WriteFiles(prepareCtx, container, files); err != nil {
		prepareCancel()
		return e.systemError(task, "failed to prepare workspace")
	}
	prepareCancel()

	compileCtx, compileCancel := context.WithTimeout(totalCtx, e.cfg.CompileTimeout)
	compiled, err := e.sandbox.Exec(compileCtx, container, sandbox.ExecRequest{
		Shell:     language.Compile,
		MaxStdout: e.cfg.CompileLimitBytes,
		MaxStderr: e.cfg.CompileLimitBytes,
	})
	compileCancel()
	if err != nil {
		if totalCtx.Err() != nil {
			return e.totalTimeout(task, nil, 0, 0)
		}
		if errors.Is(err, sandbox.ErrExecTimeout) {
			return e.result(task, protocol.StatusCompileError, nil, 0, 0, strPtr("compilation timeout"))
		}
		log.Printf("compile exec failed: public_id=%s err=%v", task.PublicID, err)
		return e.systemError(task, "sandbox execution failed")
	}
	if compiled.OOMKilled {
		return e.result(task, protocol.StatusCompileError, nil, 0, 0, strPtr("compilation error: memory limit exceeded"))
	}
	if compiled.ExitCode != 0 {
		detail := sanitizeMessage(string(compiled.Stderr), e.cfg.ErrorMaxChars)
		if detail == "" {
			detail = sanitizeMessage(string(compiled.Stdout), e.cfg.ErrorMaxChars)
		}
		if detail == "" {
			detail = "compilation failed"
		}
		message := sanitizeMessage("compilation error: "+detail, e.cfg.ErrorMaxChars)
		return e.result(task, protocol.StatusCompileError, nil, 0, 0, strPtr(message))
	}

	var details []protocol.CaseResult
	var maxTimeMs, maxMemoryKB int64
	status := protocol.StatusAccepted
	var failureMessage *string

	for _, testCase := range cases {
		if totalCtx.Err() != nil {
			status = protocol.StatusTimeLimitExceeded
			failureMessage = strPtr(e.cfg.TotalTimeoutMessage)
			break
		}

		caseCtx, caseCancel := context.WithTimeout(totalCtx, language.CaseTimeout(task.TimeLimitMs))
		caseStart := time.Now()
		execResult, metrics, runErr := e.runCase(caseCtx, container, language, task, testCase.CaseNo)
		elapsedMs := time.Since(caseStart).Milliseconds()
		caseExpired := caseCtx.Err() != nil
		caseCancel()

		caseStatus := protocol.StatusAccepted
		switch {
		case runErr != nil && totalCtx.Err() != nil:
			caseStatus = protocol.StatusTimeLimitExceeded
		case runErr != nil && (caseExpired || errors.Is(runErr, sandbox.ErrExecTimeout)):
			caseStatus = protocol.StatusTimeLimitExceeded
		case runErr != nil:
			log.Printf("run case failed: public_id=%s case=%d err=%v", task.PublicID, testCase.CaseNo, runErr)
			caseStatus = protocol.StatusRuntimeError
		case metrics.OOMKills > 0 || execResult.OOMKilled:
			caseStatus = protocol.StatusMemoryLimitExceeded
		case execResult.ExitCode != 0:
			caseStatus = protocol.StatusRuntimeError
		case execResult.StdoutTruncated:
			caseStatus = protocol.StatusWrongAnswer
		case !OutputsEqual(string(execResult.Stdout), testCase.Output):
			caseStatus = protocol.StatusWrongAnswer
		}

		caseMemoryKB := metrics.MemoryBytes / 1024
		if elapsedMs > maxTimeMs {
			maxTimeMs = elapsedMs
		}
		if caseMemoryKB > maxMemoryKB {
			maxMemoryKB = caseMemoryKB
		}
		if len(details) < e.cfg.DetailMax {
			details = append(details, protocol.CaseResult{
				CaseNo:   testCase.CaseNo,
				Status:   caseStatus,
				TimeMs:   elapsedMs,
				MemoryKB: caseMemoryKB,
			})
		}
		if caseStatus == protocol.StatusAccepted {
			continue
		}

		status = caseStatus
		failureMessage = caseFailureMessage(status, testCase.CaseNo, execResult, runErr,
			e.cfg.TotalTimeoutMessage, totalCtx.Err() != nil)
		break
	}

	return e.result(task, status, details, maxTimeMs, maxMemoryKB, failureMessage)
}

type caseMetrics struct {
	MemoryBytes int64
	OOMKills    int64
}

// runCase 在单用例时限内执行，并按 cgroup v2 计数采样峰值内存与 OOM 次数。
func (e *Executor) runCase(
	ctx context.Context,
	container sandbox.Container,
	language Language,
	task protocol.Task,
	caseNo int64,
) (sandbox.ExecResult, caseMetrics, error) {
	base, err := e.sandbox.Metrics(ctx, container)
	if err != nil {
		return sandbox.ExecResult{}, caseMetrics{}, fmt.Errorf("read cgroup metrics: %w", err)
	}

	stop := make(chan struct{})
	sampled := make(chan int64, 1)
	go func() {
		peak := base.MemoryBytes
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if current, readErr := e.sandbox.Metrics(context.Background(), container); readErr == nil &&
					current.MemoryBytes > peak {
					peak = current.MemoryBytes
				}
			case <-stop:
				sampled <- peak
				return
			}
		}
	}()

	execResult, execErr := e.sandbox.Exec(ctx, container, sandbox.ExecRequest{
		Shell:     language.RunScript(task.MemoryLimitMb, caseNo),
		MaxStdout: e.cfg.RunLimitBytes,
		MaxStderr: 64 << 10,
	})
	close(stop)
	peak := <-sampled

	metricsCtx, metricsCancel := context.WithTimeout(context.Background(), 2*time.Second)
	final, metricsErr := e.sandbox.Metrics(metricsCtx, container)
	metricsCancel()
	if execErr != nil {
		return execResult, caseMetrics{}, execErr
	}
	if metricsErr != nil {
		return execResult, caseMetrics{}, fmt.Errorf("read cgroup metrics: %w", metricsErr)
	}
	// memory.peak 是容器生命周期峰值；只有本轮把它抬高时才认为属于当前用例。
	if final.MemoryPeak > base.MemoryPeak && final.MemoryPeak > peak {
		peak = final.MemoryPeak
	}
	return execResult, caseMetrics{
		MemoryBytes: peak,
		OOMKills:    final.OOMKills - base.OOMKills,
	}, nil
}

func caseFailureMessage(
	status string,
	caseNo int64,
	execResult sandbox.ExecResult,
	runErr error,
	totalMessage string,
	totalExpired bool,
) *string {
	switch status {
	case protocol.StatusTimeLimitExceeded:
		if totalExpired {
			return strPtr(totalMessage)
		}
		return strPtr(fmt.Sprintf("case %d: time limit exceeded", caseNo))
	case protocol.StatusMemoryLimitExceeded:
		return strPtr(fmt.Sprintf("case %d: memory limit exceeded", caseNo))
	case protocol.StatusWrongAnswer:
		if execResult.StdoutTruncated {
			return strPtr(fmt.Sprintf("case %d: output truncated", caseNo))
		}
		return strPtr(fmt.Sprintf("case %d: output mismatch", caseNo))
	case protocol.StatusRuntimeError:
		if runErr != nil {
			return strPtr("system error: sandbox execution failed")
		}
		return strPtr(fmt.Sprintf("case %d: runtime error (exit code %d)", caseNo, execResult.ExitCode))
	default:
		return nil
	}
}

func (e *Executor) totalTimeout(
	task protocol.Task,
	details []protocol.CaseResult,
	maxTimeMs, maxMemoryKB int64,
) protocol.Result {
	return e.result(task, protocol.StatusTimeLimitExceeded, details,
		maxTimeMs, maxMemoryKB, strPtr(e.cfg.TotalTimeoutMessage))
}

func (e *Executor) systemError(task protocol.Task, reason string) protocol.Result {
	return e.result(task, protocol.StatusRuntimeError, nil, 0, 0, strPtr("system error: "+reason))
}

func (e *Executor) result(
	task protocol.Task,
	status string,
	details []protocol.CaseResult,
	maxTimeMs, maxMemoryKB int64,
	errorMessage *string,
) protocol.Result {
	if len(details) > e.cfg.DetailMax {
		details = details[:e.cfg.DetailMax]
	}
	if len(details) == 0 {
		details = nil
	}
	return protocol.Result{
		SchemaVersion: protocol.SchemaVersion,
		SubmissionID:  task.SubmissionID,
		PublicID:      task.PublicID,
		Owner:         task.Owner,
		Status:        status,
		JudgeTimeMs:   maxTimeMs,
		JudgeMemoryKB: maxMemoryKB,
		ErrorMessage:  errorMessage,
		Details:       details,
		TraceID:       task.TraceID,
		FinishedAt:    time.Now().Format("2006-01-02T15:04:05.000Z07:00"),
	}
}

// sanitizeMessage 去掉 NUL 与宿主路径、压成单行，并截断到 512 字符。
func sanitizeMessage(raw string, maxChars int) string {
	value := strings.ReplaceAll(raw, "\x00", "")
	for _, prefix := range []string{"/var/lib/oj-judger", "/opt/acm-oj"} {
		value = strings.ReplaceAll(value, prefix, "")
	}
	value = strings.Join(strings.Fields(value), " ")
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > maxChars {
		value = string(runes[:maxChars])
	}
	return value
}

func strPtr(value string) *string {
	return &value
}
