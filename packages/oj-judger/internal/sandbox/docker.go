package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// DockerConfig 是沙箱运行时的静态配置。
type DockerConfig struct {
	Host               string
	Images             map[string]string
	SeccompProfile     string
	IODevice           string
	CgroupRoot         string
	TmpfsBytes         int64
	DefaultMemoryBytes int64
	PidsLimit          int64
	NoFileLimit        uint64
	NProcLimit         uint64
	FsizeLimit         uint64
}

// Docker 用 Docker Engine API 管理独占沙箱容器。
type Docker struct {
	cfg         DockerConfig
	api         *apiClient
	cgroups     *CgroupReader
	seccompJSON string
}

// NewDocker 创建 Docker 沙箱客户端。
func NewDocker(cfg DockerConfig) (*Docker, error) {
	api, err := newAPIClient(cfg.Host)
	if err != nil {
		return nil, err
	}
	cfg.IODevice = detectIODevice(cfg.IODevice)
	// Engine API 的 SecurityOpt 只接受 seccomp JSON 内容（docker CLI 会先读文件再内联），
	// 因此这里在启动时读入并校验 profile，避免把路径当作 JSON 发给守护进程。
	seccompJSON := ""
	if cfg.SeccompProfile != "" {
		raw, readErr := os.ReadFile(cfg.SeccompProfile)
		if readErr != nil {
			return nil, fmt.Errorf("read seccomp profile: %w", readErr)
		}
		if validateErr := ValidateSeccompProfile(cfg.SeccompProfile); validateErr != nil {
			return nil, validateErr
		}
		seccompJSON = strings.TrimSpace(string(raw))
	}
	return &Docker{
		cfg:         cfg,
		api:         api,
		cgroups:     NewCgroupReader(cfg.CgroupRoot),
		seccompJSON: seccompJSON,
	}, nil
}

// detectIODevice 优先使用显式配置；未配置时从 /sys/block 选择第一块非虚拟设备，
// 供 Docker 的 BlkioDevice* 映射为 cgroup v2 io.max。找不到时由调用方跳过 io.max。
func detectIODevice(explicit string) string {
	if explicit != "" {
		return explicit
	}
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case strings.HasPrefix(name, "loop"),
			strings.HasPrefix(name, "ram"),
			strings.HasPrefix(name, "dm-"),
			strings.HasPrefix(name, "md"),
			strings.HasPrefix(name, "sr"),
			strings.HasPrefix(name, "fd"),
			strings.HasPrefix(name, "zram"):
			continue
		}
		return "/dev/" + name
	}
	return ""
}

// Ping 检查 Docker 守护进程可用性。
func (d *Docker) Ping(ctx context.Context) error {
	return d.api.ping(ctx)
}

// VerifyImages 检查五个语言镜像是否已就绪；镜像缺失时启动直接失败。
func (d *Docker) VerifyImages(ctx context.Context) error {
	for _, language := range []string{"c", "cpp", "java", "python", "go"} {
		image := d.cfg.Images[language]
		if image == "" {
			return fmt.Errorf("image for %s is empty", language)
		}
		if err := d.api.imageExists(ctx, image); err != nil {
			return fmt.Errorf("image %s not available (run packages/oj-judger/images/build.sh): %w", image, err)
		}
	}
	return nil
}

// Create 创建并启动一个语言相关的沙箱容器。
// 根文件系统只读；/workspace 是独立 tmpfs，目录 0555，用例以 root:root 0444 注入。
// 容器不挂载 Docker socket、不挂载宿主目录。
func (d *Docker) Create(ctx context.Context, language string) (Container, error) {
	image := d.cfg.Images[language]
	if image == "" {
		return Container{}, fmt.Errorf("unknown language %q", language)
	}
	name, err := containerName(language)
	if err != nil {
		return Container{}, err
	}

	securityOpt := []string{"no-new-privileges"}
	if d.seccompJSON != "" {
		securityOpt = append(securityOpt, "seccomp="+d.seccompJSON)
	}

	hostCfg := hostConfig{
		Tmpfs: map[string]string{
			"/tmp":       fmt.Sprintf("rw,exec,nosuid,nodev,size=%dm,mode=1777", d.cfg.TmpfsBytes>>20),
			"/workspace": "rw,nosuid,nodev,size=64m,mode=0755",
		},
		ReadonlyRootfs: true,
		NetworkMode:    "none",
		CapDrop:        []string{"ALL"},
		SecurityOpt:    securityOpt,
		Memory:         d.cfg.DefaultMemoryBytes,
		MemorySwap:     d.cfg.DefaultMemoryBytes, // memory.swap.max=0
		NanoCpus:       1_000_000_000,            // cpu.max: 1 CPU per slot
		PidsLimit:      &d.cfg.PidsLimit,
		OomKillDisable: false,
		IpcMode:        "private",
		ShmSize:        64 << 20,
		Init:           true,
		LogConfig:      logConfig{Type: "none"},
		Ulimits: []ulimit{
			{Name: "nofile", Soft: d.cfg.NoFileLimit, Hard: d.cfg.NoFileLimit},
			{Name: "nproc", Soft: d.cfg.NProcLimit, Hard: d.cfg.NProcLimit},
			{Name: "fsize", Soft: d.cfg.FsizeLimit, Hard: d.cfg.FsizeLimit},
			{Name: "core", Soft: 0, Hard: 0},
		},
	}
	if d.cfg.IODevice != "" {
		hostCfg.BlkioDeviceReadBps = []blkioLimit{{Path: d.cfg.IODevice, Rate: 32 << 20}}
		hostCfg.BlkioDeviceWriteBps = []blkioLimit{{Path: d.cfg.IODevice, Rate: 32 << 20}}
	}

	body := containerCreate{
		Image:      image,
		Cmd:        []string{"/bin/sh", "-c", "while :; do sleep 3600; done"},
		WorkingDir: "/workspace",
		User:       "65534:65534",
		Env: []string{
			"HOME=/tmp",
			"TMPDIR=/tmp",
			"GOCACHE=/tmp/go-cache",
			"GOPATH=/tmp/go",
			"GO111MODULE=off",
			"CGO_ENABLED=0",
			"PYTHONPYCACHEPREFIX=/tmp/pycache",
			"PYTHONDONTWRITEBYTECODE=1",
			"PYTHONUNBUFFERED=1",
		},
		HostConfig: hostCfg,
		Labels:     map[string]string{"acm-oj.role": "judge-sandbox", "acm-oj.language": language},
	}

	var created struct {
		ID string `json:"Id"`
	}
	if err := d.api.postJSON(ctx, "/containers/create?name="+url.QueryEscape(name), body, &created); err != nil {
		return Container{}, err
	}
	if err := d.api.postJSON(ctx, "/containers/"+created.ID+"/start", nil, nil); err != nil {
		_ = d.api.delete(ctx, "/containers/"+created.ID+"?force=1&v=1")
		return Container{}, err
	}
	return Container{ID: created.ID, Language: language}, nil
}

// Configure 在任务开始前写入单任务 cgroup 上限。
func (d *Docker) Configure(ctx context.Context, c Container, limits Limits) error {
	if limits.MemoryBytes <= 0 {
		return errors.New("memory limit must be positive")
	}
	pids := limits.PidsLimit
	if pids <= 0 {
		pids = d.cfg.PidsLimit
	}
	body := map[string]any{
		"Memory":     limits.MemoryBytes,
		"MemorySwap": limits.MemoryBytes,
		"NanoCpus":   limits.NanoCPUs,
		"PidsLimit":  pids,
	}
	if err := d.api.postJSON(ctx, "/containers/"+c.ID+"/update", body, nil); err != nil {
		return err
	}
	return nil
}

// WriteFiles 把源码与用例输入注入 /workspace。
// 只读根文件系统下 Docker 拒绝 archive PUT，因此通过 hijacked exec（root:root）
// 以 stdin 写入，写完把工作目录降为 0555、文件 0444；沙箱进程以 nobody 运行，
// 无法修改用例；用例正文不经过宿主目录。
func (d *Docker) WriteFiles(ctx context.Context, c Container, files []File) error {
	for _, file := range files {
		if file.Name == "" || strings.ContainsAny(file.Name, `/\`) {
			return fmt.Errorf("invalid workspace file name %q", file.Name)
		}
		target := "/workspace/" + file.Name
		script := fmt.Sprintf("cat > %s && chmod 0444 %s", target, target)
		exitCode, err := d.api.execInput(ctx, c.ID, []string{"/bin/sh", "-c", script}, file.Data)
		if err != nil {
			return err
		}
		if exitCode != 0 {
			return fmt.Errorf("write workspace file %s failed: exit %d", file.Name, exitCode)
		}
	}
	// 全部写入后再收紧目录权限，避免运行期改写。
	exitCode, err := d.api.execInput(ctx, c.ID, []string{"/bin/sh", "-c", "chmod 0555 /workspace"}, nil)
	if err != nil {
		return err
	}
	if exitCode != 0 {
		return fmt.Errorf("lock workspace failed: exit %d", exitCode)
	}
	return nil
}

// Exec 在容器内运行 shell 命令并采集输出、退出码与 OOM 标记。
func (d *Docker) Exec(ctx context.Context, c Container, req ExecRequest) (ExecResult, error) {
	workingDir := req.WorkingDir
	if workingDir == "" {
		workingDir = "/tmp"
	}
	var created struct {
		ID string `json:"Id"`
	}
	createBody := map[string]any{
		"AttachStdout": true,
		"AttachStderr": true,
		"Tty":          false,
		"Cmd":          []string{"/bin/sh", "-c", req.Shell},
		"WorkingDir":   workingDir,
	}
	if err := d.api.postJSON(ctx, "/containers/"+c.ID+"/exec", createBody, &created); err != nil {
		return ExecResult{}, err
	}

	response, err := d.api.postStream(ctx, "/exec/"+created.ID+"/start", map[string]any{
		"Detach": false,
		"Tty":    false,
	})
	if err != nil {
		if ctx.Err() != nil {
			d.killBestEffort(c)
			return ExecResult{}, ErrExecTimeout
		}
		return ExecResult{}, err
	}

	stdout := newLimitedSink(req.MaxStdout)
	stderr := newLimitedSink(req.MaxStderr)
	streamDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = response.Body.Close()
		case <-streamDone:
		}
	}()
	streamErr := readDockerStream(response.Body, stdout, stderr)
	_ = response.Body.Close()
	close(streamDone)

	if ctx.Err() != nil {
		d.killBestEffort(c)
		return ExecResult{}, ErrExecTimeout
	}
	if streamErr != nil {
		return ExecResult{}, streamErr
	}

	var inspected struct {
		ExitCode *int64 `json:"ExitCode"`
		Running  bool   `json:"Running"`
	}
	if err := d.api.getJSON(ctx, "/exec/"+created.ID+"/json", &inspected); err != nil {
		return ExecResult{}, err
	}
	if inspected.Running {
		return ExecResult{}, errors.New("exec still running after stream closed")
	}
	result := ExecResult{
		Stdout:          stdout.Bytes(),
		Stderr:          stderr.Bytes(),
		StdoutTruncated: stdout.Truncated(),
		StderrTruncated: stderr.Truncated(),
	}
	if inspected.ExitCode != nil {
		result.ExitCode = int(*inspected.ExitCode)
	}
	if oom, err := d.oomKilled(ctx, c); err == nil && oom {
		result.OOMKilled = true
	}
	return result, nil
}

// Kill 强制停止容器内所有进程。
func (d *Docker) Kill(ctx context.Context, c Container) error {
	err := d.api.postJSON(ctx, "/containers/"+c.ID+"/kill?signal=SIGKILL", nil, nil)
	if err != nil && errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

func (d *Docker) killBestEffort(c Container) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = d.Kill(ctx, c)
}

// Metrics 读取 cgroup v2 的 CPU/内存计数。
func (d *Docker) Metrics(_ context.Context, c Container) (Metrics, error) {
	return d.cgroups.Metrics(c.ID)
}

// Destroy 删除容器；容器不跨任务复用。
func (d *Docker) Destroy(ctx context.Context, c Container) error {
	_ = d.api.postJSON(ctx, "/containers/"+c.ID+"/kill?signal=SIGKILL", nil, nil)
	err := d.api.delete(ctx, "/containers/"+c.ID+"?force=1&v=1")
	if errors.Is(err, errNotFound) {
		err = nil
	}
	return err
}

// Close 释放连接资源。
func (d *Docker) Close() error { return nil }

func (d *Docker) oomKilled(ctx context.Context, c Container) (bool, error) {
	var info struct {
		State struct {
			OOMKilled bool `json:"OOMKilled"`
		} `json:"State"`
	}
	if err := d.api.getJSON(ctx, "/containers/"+c.ID+"/json", &info); err != nil {
		return false, err
	}
	return info.State.OOMKilled, nil
}

func containerName(language string) (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "oj-judge-" + language + "-" + hex.EncodeToString(buf), nil
}

func newAPIClient(host string) (*apiClient, error) {
	base := ""
	transport := &http.Transport{Proxy: nil}
	var dial func(ctx context.Context) (net.Conn, error)
	switch {
	case strings.HasPrefix(host, "unix://"):
		socket := strings.TrimPrefix(host, "unix://")
		dial = func(ctx context.Context) (net.Conn, error) {
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			return dialer.DialContext(ctx, "unix", socket)
		}
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dial(ctx)
		}
		base = "http://docker"
	case strings.HasPrefix(host, "tcp://"):
		address := strings.TrimPrefix(host, "tcp://")
		base = "http://" + address
		dial = func(ctx context.Context) (net.Conn, error) {
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			return dialer.DialContext(ctx, "tcp", address)
		}
	case strings.HasPrefix(host, "http://"), strings.HasPrefix(host, "https://"):
		base = host
	default:
		socket := host
		dial = func(ctx context.Context) (net.Conn, error) {
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			return dialer.DialContext(ctx, "unix", socket)
		}
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dial(ctx)
		}
		base = "http://docker"
	}
	return &apiClient{
		client: &http.Client{
			Transport: transport,
			Timeout:   0,
		},
		base: strings.TrimRight(base, "/"),
		dial: dial,
	}, nil
}

type apiClient struct {
	client *http.Client
	base   string
	dial   func(ctx context.Context) (net.Conn, error)
}

var errNotFound = errors.New("docker object not found")

func (c *apiClient) ping(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/_ping", nil)
	if err != nil {
		return err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("docker ping status %d", response.StatusCode)
	}
	return nil
}

func (c *apiClient) imageExists(ctx context.Context, image string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/images/"+url.PathEscape(image)+"/json", nil)
	if err != nil {
		return err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if response.StatusCode >= 400 {
		return c.statusError(response)
	}
	return nil
}

func (c *apiClient) getJSON(ctx context.Context, path string, output any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return c.statusError(response)
	}
	if output == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(output)
}

func (c *apiClient) postJSON(ctx context.Context, path string, body, output any) error {
	response, err := c.post(ctx, path, body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return c.statusError(response)
	}
	if output == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(output)
}

func (c *apiClient) postStream(ctx context.Context, path string, body any) (*http.Response, error) {
	response, err := c.post(ctx, path, body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode >= 400 {
		defer response.Body.Close()
		return nil, c.statusError(response)
	}
	return response, nil
}

func (c *apiClient) post(ctx context.Context, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return c.client.Do(request)
}

func (c *apiClient) delete(ctx context.Context, path string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.base+path, nil)
	if err != nil {
		return err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if response.StatusCode >= 400 {
		return c.statusError(response)
	}
	return nil
}

// execInput 通过 hijacked 连接在容器内以 root 运行命令，并把 input 作为 stdin 写入。
// 只读根文件系统下 archive PUT 会被守护进程拒绝，这是注入工作目录文件的唯一通道。
func (c *apiClient) execInput(ctx context.Context, containerID string, cmd []string, input []byte) (int, error) {
	if c.dial == nil {
		return 0, errors.New("exec stdin requires unix:// or tcp:// docker host")
	}
	var created struct {
		ID string `json:"Id"`
	}
	createBody := map[string]any{
		"AttachStdin":  true,
		"AttachStdout": true,
		"AttachStderr": true,
		"Tty":          false,
		"User":         "0:0",
		"Cmd":          cmd,
		"WorkingDir":   "/",
	}
	if err := c.postJSON(ctx, "/containers/"+containerID+"/exec", createBody, &created); err != nil {
		return 0, err
	}

	conn, err := c.dial(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	startBody, err := json.Marshal(map[string]any{"Detach": false, "Tty": false})
	if err != nil {
		return 0, err
	}
	header := fmt.Sprintf(
		"POST /exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\n"+
			"Content-Length: %d\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n",
		created.ID, len(startBody))
	if _, err := io.WriteString(conn, header); err != nil {
		return 0, err
	}
	if _, err := conn.Write(startBody); err != nil {
		return 0, err
	}

	reader := bufio.NewReader(conn)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(statusLine)
	if len(fields) < 2 {
		return 0, fmt.Errorf("invalid docker exec response %q", strings.TrimSpace(statusLine))
	}
	status, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, err
	}
	if status != http.StatusSwitchingProtocols && status != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(reader, 4096))
		return 0, fmt.Errorf("docker exec start status %d: %s", status, strings.TrimSpace(string(raw)))
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return 0, err
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	if len(input) > 0 {
		if _, err := conn.Write(input); err != nil {
			return 0, err
		}
	}
	if closer, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = closer.CloseWrite()
	}

	stdout := newLimitedSink(64 << 10)
	stderr := newLimitedSink(64 << 10)
	if err := readDockerStream(reader, stdout, stderr); err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}

	var inspected struct {
		ExitCode *int64 `json:"ExitCode"`
	}
	if err := c.getJSON(ctx, "/exec/"+created.ID+"/json", &inspected); err != nil {
		return 0, err
	}
	if inspected.ExitCode == nil {
		return 0, errors.New("docker exec exit code missing")
	}
	return int(*inspected.ExitCode), nil
}

func (c *apiClient) statusError(response *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	message := strings.TrimSpace(string(raw))
	if response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s", errNotFound, message)
	}
	return fmt.Errorf("docker status %d: %s", response.StatusCode, message)
}

type hostConfig struct {
	Binds               []string          `json:"Binds,omitempty"`
	Tmpfs               map[string]string `json:"Tmpfs,omitempty"`
	ReadonlyRootfs      bool              `json:"ReadonlyRootfs"`
	NetworkMode         string            `json:"NetworkMode"`
	CapDrop             []string          `json:"CapDrop"`
	SecurityOpt         []string          `json:"SecurityOpt"`
	Memory              int64             `json:"Memory"`
	MemorySwap          int64             `json:"MemorySwap"`
	NanoCpus            int64             `json:"NanoCpus"`
	PidsLimit           *int64            `json:"PidsLimit,omitempty"`
	OomKillDisable      bool              `json:"OomKillDisable"`
	IpcMode             string            `json:"IpcMode,omitempty"`
	ShmSize             int64             `json:"ShmSize,omitempty"`
	Init                bool              `json:"Init"`
	LogConfig           logConfig         `json:"LogConfig"`
	Ulimits             []ulimit          `json:"Ulimits,omitempty"`
	BlkioDeviceReadBps  []blkioLimit      `json:"BlkioDeviceReadBps,omitempty"`
	BlkioDeviceWriteBps []blkioLimit      `json:"BlkioDeviceWriteBps,omitempty"`
}

type containerCreate struct {
	Image      string            `json:"Image"`
	Cmd        []string          `json:"Cmd"`
	WorkingDir string            `json:"WorkingDir"`
	User       string            `json:"User"`
	Env        []string          `json:"Env"`
	HostConfig hostConfig        `json:"HostConfig"`
	Labels     map[string]string `json:"Labels,omitempty"`
}

type logConfig struct {
	Type string `json:"Type"`
}

type ulimit struct {
	Name string `json:"Name"`
	Soft uint64 `json:"Soft"`
	Hard uint64 `json:"Hard"`
}

type blkioLimit struct {
	Path string `json:"Path"`
	Rate uint64 `json:"Rate"`
}

type limitedSink struct {
	buffer    bytes.Buffer
	limit     int64
	truncated bool
}

func newLimitedSink(limit int64) *limitedSink {
	return &limitedSink{limit: limit}
}

func (s *limitedSink) Write(p []byte) (int, error) {
	if s.limit <= 0 {
		s.buffer.Write(p)
		return len(p), nil
	}
	remaining := s.limit - int64(s.buffer.Len())
	if remaining <= 0 {
		s.truncated = true
		return len(p), nil
	}
	if int64(len(p)) > remaining {
		s.buffer.Write(p[:remaining])
		s.truncated = true
		return len(p), nil
	}
	s.buffer.Write(p)
	return len(p), nil
}

func (s *limitedSink) Bytes() []byte   { return s.buffer.Bytes() }
func (s *limitedSink) Truncated() bool { return s.truncated }

// readDockerStream 解析 Docker 多路复用帧；非帧格式时按原始 stdout 处理。
func readDockerStream(reader io.Reader, stdout, stderr *limitedSink) error {
	buffered := bufio.NewReader(reader)
	header, err := buffered.Peek(8)
	if err == io.EOF {
		return nil
	}
	if err == nil && (header[0] == 1 || header[0] == 2 || header[0] == 3) {
		for {
			frame := make([]byte, 8)
			if _, err := io.ReadFull(buffered, frame); err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			size := int64(binary.BigEndian.Uint32(frame[4:]))
			if size < 0 || size > 64<<20 {
				return errors.New("invalid docker stream frame size")
			}
			var sink *limitedSink
			switch frame[0] {
			case 1:
				sink = stdout
			case 2:
				sink = stderr
			default:
				sink = newLimitedSink(0)
			}
			if _, err := io.CopyN(sink, buffered, size); err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
		}
	}
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	_, err = io.Copy(stdout, buffered)
	return err
}
