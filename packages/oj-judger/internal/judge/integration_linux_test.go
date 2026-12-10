//go:build linux && integration

// 该文件只在真实 Linux + Docker + cgroup v2 环境执行：
//
//	OJ_INTEGRATION=1 OJ_SECCOMP=/abs/path/oj-judge.json \
//	go test -tags integration ./internal/judge -run Integration -v
//
// 它直接创建真实容器，逐项验证沙箱收紧、cgroup 度量与判定映射。
package judge_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/acm-oj/oj-judger/internal/judge"
	"github.com/acm-oj/oj-judger/internal/protocol"
	"github.com/acm-oj/oj-judger/internal/sandbox"
	"github.com/acm-oj/oj-judger/internal/store"
)

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func integrationSandbox(t *testing.T) *sandbox.Docker {
	t.Helper()
	if os.Getenv("OJ_INTEGRATION") != "1" {
		t.Skip("set OJ_INTEGRATION=1 to run real Docker integration tests")
	}
	images := map[string]string{}
	for _, language := range []string{"c", "cpp", "java", "python", "go"} {
		images[language] = envOr("OJ_IMAGE_"+strings.ToUpper(language), "oj-judge-"+language+":m3")
	}
	runtime, err := sandbox.NewDocker(sandbox.DockerConfig{
		Host:               envOr("OJ_DOCKER_HOST", "unix:///var/run/docker.sock"),
		Images:             images,
		SeccompProfile:     os.Getenv("OJ_SECCOMP"),
		CgroupRoot:         envOr("OJ_CGROUP_ROOT", "/sys/fs/cgroup"),
		TmpfsBytes:         256 << 20,
		DefaultMemoryBytes: 128 << 20,
		PidsLimit:          256,
		NoFileLimit:        256,
		NProcLimit:         128,
		FsizeLimit:         64 << 20,
	})
	if err != nil {
		t.Fatalf("new docker sandbox: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := runtime.Ping(ctx); err != nil {
		t.Fatalf("docker ping: %v", err)
	}
	if err := runtime.VerifyImages(ctx); err != nil {
		t.Fatalf("images: %v", err)
	}
	return runtime
}

func execShell(t *testing.T, runtime *sandbox.Docker, container sandbox.Container, script string, timeout time.Duration) sandbox.ExecResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	result, err := runtime.Exec(ctx, container, sandbox.ExecRequest{
		Shell:     script,
		MaxStdout: 1 << 20,
		MaxStderr: 64 << 10,
	})
	if err != nil {
		t.Fatalf("exec %q: %v", script, err)
	}
	return result
}

type inspectView struct {
	Config     struct{ User string }
	HostConfig struct {
		ReadonlyRootfs bool
		NetworkMode    string
		CapDrop        []string
		SecurityOpt    []string
		Memory         int64
		MemorySwap     int64
		NanoCpus       int64
		PidsLimit      int64
		Binds          []string
		LogConfig      struct{ Type string }
		Ulimits        []struct {
			Name string
			Soft int64
			Hard int64
		}
		Tmpfs map[string]string
	}
	Mounts []any
}

func inspectContainer(t *testing.T, containerID string) inspectView {
	t.Helper()
	output, err := exec.Command("docker", "inspect", containerID).Output()
	if err != nil {
		t.Fatalf("docker inspect: %v", err)
	}
	var views []inspectView
	if err := json.Unmarshal(output, &views); err != nil || len(views) != 1 {
		t.Fatalf("parse docker inspect: err=%v len=%d", err, len(views))
	}
	return views[0]
}

func TestIntegrationSandboxHardening(t *testing.T) {
	runtime := integrationSandbox(t)
	if err := sandbox.CheckV2(envOr("OJ_CGROUP_ROOT", "/sys/fs/cgroup")); err != nil {
		t.Fatalf("cgroup v2: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	container, err := runtime.Create(ctx, "c")
	if err != nil {
		t.Fatalf("create container: %v", err)
	}
	defer runtime.Destroy(context.Background(), container)

	// 只读根 + archive PUT 被拒，文件通过 root exec 注入；注入后目录收紧为 0555。
	if err := runtime.WriteFiles(ctx, container, []sandbox.File{{Name: "input-1.txt", Data: []byte("secret-case")}}); err != nil {
		t.Fatalf("write files: %v", err)
	}

	view := inspectContainer(t, container.ID)
	if !view.HostConfig.ReadonlyRootfs {
		t.Error("rootfs must be read-only")
	}
	if view.HostConfig.NetworkMode != "none" {
		t.Errorf("network mode=%q want none", view.HostConfig.NetworkMode)
	}
	if len(view.HostConfig.Binds) != 0 || len(view.Mounts) != 0 {
		t.Errorf("host mounts are forbidden: binds=%v mounts=%v", view.HostConfig.Binds, view.Mounts)
	}
	if view.Config.User != "65534:65534" {
		t.Errorf("container user=%q want nobody", view.Config.User)
	}
	if view.HostConfig.Memory != 128<<20 {
		t.Errorf("memory=%d want 128MiB", view.HostConfig.Memory)
	}
	// 内核缺少 swap accounting 时守护进程会把 MemorySwap 归一化为 -1；
	// 这不是引擎漏配，需在支持 memory.swap.max 的内核上复核。
	if view.HostConfig.MemorySwap == -1 {
		t.Logf("WARNING: kernel lacks swap accounting; memory.swap.max=0 cannot be enforced on this host")
	} else if view.HostConfig.MemorySwap != 128<<20 {
		t.Errorf("swap=%d want 128MiB", view.HostConfig.MemorySwap)
	}
	if view.HostConfig.NanoCpus != 1_000_000_000 {
		t.Errorf("nano cpus=%d", view.HostConfig.NanoCpus)
	}
	if view.HostConfig.PidsLimit != 256 {
		t.Errorf("pids limit=%d want 256", view.HostConfig.PidsLimit)
	}
	if view.HostConfig.LogConfig.Type != "none" {
		t.Errorf("log driver=%q want none", view.HostConfig.LogConfig.Type)
	}
	if len(view.HostConfig.CapDrop) != 1 || view.HostConfig.CapDrop[0] != "ALL" {
		t.Errorf("cap drop=%v", view.HostConfig.CapDrop)
	}
	joined := strings.Join(view.HostConfig.SecurityOpt, ",")
	if !strings.Contains(joined, "no-new-privileges") {
		t.Errorf("missing no-new-privileges: %v", view.HostConfig.SecurityOpt)
	}
	if os.Getenv("OJ_SECCOMP") != "" && !strings.Contains(joined, "seccomp=") {
		t.Errorf("missing seccomp profile: %v", view.HostConfig.SecurityOpt)
	}
	tmpWorkspace := view.HostConfig.Tmpfs["/workspace"]
	if !strings.Contains(tmpWorkspace, "size=64m") {
		t.Errorf("workspace tmpfs=%q", tmpWorkspace)
	}
	if !strings.Contains(view.HostConfig.Tmpfs["/tmp"], "mode=1777") {
		t.Errorf("tmp tmpfs=%q", view.HostConfig.Tmpfs["/tmp"])
	}
	wantUlimits := map[string]int64{"nofile": 256, "nproc": 128, "fsize": 64 << 20, "core": 0}
	for _, item := range view.HostConfig.Ulimits {
		if want, ok := wantUlimits[item.Name]; ok && (item.Soft != want || item.Hard != want) {
			t.Errorf("ulimit %s=%d/%d want %d", item.Name, item.Soft, item.Hard, want)
		}
		delete(wantUlimits, item.Name)
	}
	if len(wantUlimits) != 0 {
		t.Errorf("missing ulimits: %v", wantUlimits)
	}

	if result := execShell(t, runtime, container, "id -u", 5*time.Second); strings.TrimSpace(string(result.Stdout)) != "65534" {
		t.Errorf("uid=%q want 65534", result.Stdout)
	}
	if result := execShell(t, runtime, container, "touch /etc/oj-write-test", 5*time.Second); result.ExitCode == 0 {
		t.Error("read-only rootfs allowed write to /etc")
	}
	if result := execShell(t, runtime, container, "touch /workspace/oj-write-test", 5*time.Second); result.ExitCode == 0 {
		t.Error("read-only workspace allowed create")
	}
	status := execShell(t, runtime, container, "cat /proc/self/status", 5*time.Second)
	if !strings.Contains(string(status.Stdout), "CapEff:\t0000000000000000") {
		t.Errorf("capabilities not dropped: %s", firstLine(string(status.Stdout), "CapEff"))
	}
	limits := execShell(t, runtime, container, "ulimit -n; ulimit -u; ulimit -f", 5*time.Second)
	lines := nonEmptyLines(string(limits.Stdout))
	// busybox `ulimit -f` 以 512 字节块计数：64MiB = 131072。
	if len(lines) != 3 || lines[0] != "256" || lines[1] != "128" || lines[2] != "131072" {
		t.Errorf("rlimits=%v want [256 128 131072]", lines)
	}

	// 用例文件以 root:root 0444 注入，工作目录 0555，nobody 不能改写。
	dir := execShell(t, runtime, container, "stat -c '%U %a' /workspace", 5*time.Second)
	if got := strings.TrimSpace(string(dir.Stdout)); got != "root 555" {
		t.Errorf("workspace dir=%q want root 555", got)
	}
	stat := execShell(t, runtime, container, "stat -c '%U %a' /workspace/input-1.txt", 5*time.Second)
	if got := strings.TrimSpace(string(stat.Stdout)); got != "root 444" {
		t.Errorf("workspace file=%q want root 444", got)
	}
	if result := execShell(t, runtime, container, "echo hacked > /workspace/input-1.txt", 5*time.Second); result.ExitCode == 0 {
		t.Error("nobody modified injected case file")
	}

	// 禁网：socket 被 seccomp 拒绝（同时 network=none）。
	network := execShell(t, runtime, container, "wget -T 2 -O- http://1.1.1.1 2>&1", 10*time.Second)
	if network.ExitCode == 0 {
		t.Errorf("network access unexpectedly succeeded: %s", network.Stdout)
	}

	if os.Getenv("OJ_SECCOMP") != "" {
		python, err := runtime.Create(ctx, "python")
		if err != nil {
			t.Fatalf("create python container: %v", err)
		}
		defer runtime.Destroy(context.Background(), python)
		socketResult := execShell(t, runtime, python, `python3 -c "import socket; socket.socket()" 2>&1`, 10*time.Second)
		if socketResult.ExitCode == 0 {
			t.Error("seccomp allowed socket syscall")
		}
		if !strings.Contains(strings.ToLower(string(socketResult.Stderr)+string(socketResult.Stdout)), "permitted") {
			t.Errorf("socket denial not from seccomp: %s", socketResult.Stderr)
		}
	}
}

func TestIntegrationCgroupMetricsTimeoutAndOOM(t *testing.T) {
	runtime := integrationSandbox(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	container, err := runtime.Create(ctx, "python")
	if err != nil {
		t.Fatalf("create container: %v", err)
	}
	defer runtime.Destroy(context.Background(), container)

	if err := runtime.Configure(ctx, container, sandbox.Limits{MemoryBytes: 128 << 20, NanoCPUs: 1_000_000_000, PidsLimit: 128}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	base, err := runtime.Metrics(ctx, container)
	if err != nil {
		t.Fatalf("baseline metrics: %v", err)
	}

	var peak int64
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if current, readErr := runtime.Metrics(context.Background(), container); readErr == nil && current.MemoryBytes > peak {
					peak = current.MemoryBytes
				}
			case <-stop:
				return
			}
		}
	}()
	alloc := execShell(t, runtime, container, `python3 -c "x=b'\x01'*(64*1024*1024); import time; time.sleep(0.5)"`, 20*time.Second)
	close(stop)
	if alloc.ExitCode != 0 {
		t.Fatalf("allocation program failed: exit=%d stderr=%s", alloc.ExitCode, alloc.Stderr)
	}
	final, err := runtime.Metrics(ctx, container)
	if err != nil {
		t.Fatalf("final metrics: %v", err)
	}
	if peak < 32<<20 {
		t.Errorf("memory peak=%d want >=32MiB", peak)
	}
	if final.CPUUsageUsec <= base.CPUUsageUsec {
		t.Errorf("cpu usage did not increase: base=%d final=%d", base.CPUUsageUsec, final.CPUUsageUsec)
	}

	// 内存超限：触发 cgroup OOM killer。
	if err := runtime.Configure(ctx, container, sandbox.Limits{MemoryBytes: 32 << 20, NanoCPUs: 1_000_000_000, PidsLimit: 128}); err != nil {
		t.Fatalf("configure low memory: %v", err)
	}
	before, err := runtime.Metrics(ctx, container)
	if err != nil {
		t.Fatalf("metrics before oom: %v", err)
	}
	oom := execShell(t, runtime, container, `python3 -c "x=b'\x01'*(96*1024*1024); x[0]=1"`, 20*time.Second)
	after, err := runtime.Metrics(ctx, container)
	if err != nil {
		t.Fatalf("metrics after oom: %v", err)
	}
	if oom.ExitCode == 0 || after.OOMKills <= before.OOMKills {
		t.Errorf("oom not observed: exit=%d kills=%d->%d", oom.ExitCode, before.OOMKills, after.OOMKills)
	}

	// 单用例墙钟超时：Exec 必须返回 ErrExecTimeout 并强制结束容器。
	timeoutCtx, timeoutCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	_, timeoutErr := runtime.Exec(timeoutCtx, container, sandbox.ExecRequest{Shell: "sleep 5", MaxStdout: 1024, MaxStderr: 1024})
	timeoutCancel()
	if !errors.Is(timeoutErr, sandbox.ErrExecTimeout) {
		t.Errorf("timeout err=%v want ErrExecTimeout", timeoutErr)
	}
}

type staticLoader struct{ cases []store.TestCase }

func (s staticLoader) Load(context.Context, int64, int64, int) ([]store.TestCase, error) {
	return s.cases, nil
}

func newTask(language, code string, timeLimitMs, memoryMb int64) protocol.Task {
	return protocol.Task{
		SchemaVersion: protocol.SchemaVersion,
		SubmissionID:  1,
		PublicID:      "01INTEGRATION",
		ProblemID:     1,
		UserID:        1,
		Owner:         "go",
		Language:      language,
		Code:          code,
		TimeLimitMs:   timeLimitMs,
		MemoryLimitMb: memoryMb,
		CaseVersion:   1,
		CaseCount:     2,
		TraceID:       "trace-integration",
		EnqueuedAt:    time.Now().Format(time.RFC3339),
	}
}

const sumCasesInput1 = "2 3\n"
const sumCasesOutput1 = "5\n"
const sumCasesInput2 = "10 20\n"
const sumCasesOutput2 = "30\n"

func sumCases() []store.TestCase {
	return []store.TestCase{
		{CaseNo: 1, Input: sumCasesInput1, Output: sumCasesOutput1},
		{CaseNo: 2, Input: sumCasesInput2, Output: sumCasesOutput2},
	}
}

func TestIntegrationExecutorLanguageMappings(t *testing.T) {
	runtime := integrationSandbox(t)
	pool := judge.NewPool(runtime, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool.Start(ctx)
	defer pool.Close(context.Background())

	programs := map[string]string{
		"c":      "#include <stdio.h>\nint main(){int a,b;if(scanf(\"%d %d\",&a,&b)!=2)return 1;printf(\"%d\\n\",a+b);return 0;}\n",
		"cpp":    "#include <iostream>\nint main(){int a,b;std::cin>>a>>b;std::cout<<a+b<<std::endl;return 0;}\n",
		"java":   "import java.util.Scanner;\npublic class Main{public static void main(String[] args){Scanner s=new Scanner(System.in);System.out.println(s.nextInt()+s.nextInt());}}\n",
		"python": "a,b=map(int,input().split())\nprint(a+b)\n",
		"go":     "package main\nimport \"fmt\"\nfunc main(){var a,b int;fmt.Scan(&a,&b);fmt.Println(a+b)}\n",
	}
	memory := map[string]int64{"c": 256, "cpp": 256, "java": 1024, "python": 256, "go": 512}

	for _, language := range []string{"c", "cpp", "java", "python", "go"} {
		task := newTask(language, programs[language], 3000, memory[language])
		caseList := sumCases()
		// 用带用例的 loader：每个语言单独执行，避免并发共享。
		loader := staticLoader{cases: caseList}
		local := judge.NewExecutor(runtime, pool, loader, judge.ExecutorConfig{
			TotalTimeout:        60 * time.Second,
			CompileTimeout:      10 * time.Second,
			PrepareTimeout:      3 * time.Second,
			DetailMax:           protocol.DetailMaxItems,
			ErrorMaxChars:       protocol.ErrorMessageMax,
			CompileLimitBytes:   protocol.CompileOutputMaxBytes,
			RunLimitBytes:       protocol.RunOutputMaxBytes,
			TotalTimeoutMessage: "总时长超限",
		})
		result := local.Execute(context.Background(), task)
		if result.Status != protocol.StatusAccepted {
			t.Fatalf("%s: status=%s error=%v", language, result.Status, deref(result.ErrorMessage))
		}
		if len(result.Details) != 2 {
			t.Fatalf("%s: details=%d", language, len(result.Details))
		}
		for _, detail := range result.Details {
			if detail.Status != protocol.StatusAccepted || detail.TimeMs <= 0 || detail.MemoryKB <= 0 {
				t.Fatalf("%s: bad detail %+v", language, detail)
			}
		}
		if result.JudgeTimeMs <= 0 || result.JudgeMemoryKB <= 0 {
			t.Fatalf("%s: missing summary time=%d memory=%d", language, result.JudgeTimeMs, result.JudgeMemoryKB)
		}
	}
}

func leakCases() []store.TestCase {
	return []store.TestCase{
		{CaseNo: 1, Input: "secret-input-778\n", Output: "secret-output-991\n"},
	}
}

func TestIntegrationExecutorFailureMappings(t *testing.T) {
	runtime := integrationSandbox(t)
	pool := judge.NewPool(runtime, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool.Start(ctx)
	defer pool.Close(context.Background())

	execute := func(task protocol.Task, cases []store.TestCase, config judge.ExecutorConfig) protocol.Result {
		if config.TotalTimeout == 0 {
			config = judge.ExecutorConfig{
				TotalTimeout:        60 * time.Second,
				CompileTimeout:      10 * time.Second,
				PrepareTimeout:      3 * time.Second,
				DetailMax:           protocol.DetailMaxItems,
				ErrorMaxChars:       protocol.ErrorMessageMax,
				CompileLimitBytes:   protocol.CompileOutputMaxBytes,
				RunLimitBytes:       protocol.RunOutputMaxBytes,
				TotalTimeoutMessage: "总时长超限",
			}
		}
		executor := judge.NewExecutor(runtime, pool, staticLoader{cases: cases}, config)
		return executor.Execute(context.Background(), task)
	}

	// 编译错误：错误信息截断且不含用例正文。
	ce := execute(newTask("c", "int main( {", 2000, 256), sumCases(), judge.ExecutorConfig{})
	if ce.Status != protocol.StatusCompileError || ce.ErrorMessage == nil || *ce.ErrorMessage == "" {
		t.Fatalf("compile error mapping: status=%s error=%v", ce.Status, deref(ce.ErrorMessage))
	}
	if len([]rune(*ce.ErrorMessage)) > protocol.ErrorMessageMax {
		t.Fatalf("error message too long: %d", len([]rune(*ce.ErrorMessage)))
	}

	// 答案错误：不得回显输入或期望输出。
	waCode := "#include <stdio.h>\nint main(){printf(\"0\\n\");return 0;}\n"
	waCases := leakCases()
	wa := execute(newTask("c", waCode, 2000, 256), waCases, judge.ExecutorConfig{})
	if wa.Status != protocol.StatusWrongAnswer {
		t.Fatalf("wrong answer mapping: status=%s", wa.Status)
	}
	raw, _ := json.Marshal(wa)
	for _, secret := range []string{"secret-input-778", "secret-output-991"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("result leaked case body %q: %s", secret, raw)
		}
	}

	// 运行时错误。
	re := execute(newTask("c", "#include <stdio.h>\nint main(){return 3;}\n", 2000, 256), sumCases(), judge.ExecutorConfig{})
	if re.Status != protocol.StatusRuntimeError {
		t.Fatalf("runtime error mapping: status=%s", re.Status)
	}

	// 超时：单用例墙钟。
	tle := execute(newTask("c", "int main(){for(;;);}\n", 300, 256), sumCases(), judge.ExecutorConfig{})
	if tle.Status != protocol.StatusTimeLimitExceeded {
		t.Fatalf("tle mapping: status=%s error=%v", tle.Status, deref(tle.ErrorMessage))
	}

	// 内存超限：cgroup OOM。volatile 写保证 -O2 下分配与触碰不被优化掉。
	mleCode := "#include <stdlib.h>\nint main(){volatile char*p=(volatile char*)malloc(128L*1024*1024);if(!p)return 2;for(long i=0;i<128L*1024*1024;i+=4096)p[i]=1;return 0;}\n"
	mle := execute(newTask("c", mleCode, 3000, 32), sumCases(), judge.ExecutorConfig{})
	if mle.Status != protocol.StatusMemoryLimitExceeded {
		t.Fatalf("mle mapping: status=%s error=%v", mle.Status, deref(mle.ErrorMessage))
	}

	// 总时长护栏：总时限先于单用例时限生效。
	guard := judge.ExecutorConfig{
		TotalTimeout:        2 * time.Second,
		CompileTimeout:      10 * time.Second,
		PrepareTimeout:      3 * time.Second,
		DetailMax:           protocol.DetailMaxItems,
		ErrorMaxChars:       protocol.ErrorMessageMax,
		CompileLimitBytes:   protocol.CompileOutputMaxBytes,
		RunLimitBytes:       protocol.RunOutputMaxBytes,
		TotalTimeoutMessage: "总时长超限",
	}
	guarded := execute(newTask("c", "int main(){for(;;);}\n", 5000, 256), sumCases(), guard)
	if guarded.Status != protocol.StatusTimeLimitExceeded || guarded.ErrorMessage == nil || *guarded.ErrorMessage != "总时长超限" {
		t.Fatalf("total guard: status=%s error=%v", guarded.Status, deref(guarded.ErrorMessage))
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func nonEmptyLines(raw string) []string {
	var result []string
	for _, line := range strings.Split(raw, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func firstLine(raw, keyword string) string {
	for _, line := range strings.Split(raw, "\n") {
		if strings.Contains(line, keyword) {
			return line
		}
	}
	return ""
}
