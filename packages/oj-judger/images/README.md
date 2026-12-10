# 判题镜像（M3）

V1 固定五个语言镜像，均以 `alpine:3.20` 作为共享最小基础层；镜像按摘要锁定并写入发布清单。

| 语言 | 镜像 | 编译/运行 |
|---|---|---|
| c | `oj-judge-c` | `gcc -O2 -std=c17 -o /tmp/build/main /workspace/main.c -lm`；`/tmp/build/main` |
| cpp | `oj-judge-cpp` | `g++ -O2 -std=c++17 -o /tmp/build/main /workspace/main.cpp`；`/tmp/build/main` |
| java | `oj-judge-java` | `javac Main.java`；`java -Xmx<memory>m Main` |
| python | `oj-judge-python` | `python3 -m py_compile main.py`；`python3 main.py` |
| go | `oj-judge-go` | `go build -o main main.go`；`./main` |

## 构建并锁定摘要

```bash
sh packages/oj-judger/images/build.sh m3
```

脚本构建五个镜像，并把 `JUDGE_IMAGE_*` 写成 `sha256:<image-id>` 的
`images/digests.env`，供引擎启动时强校验（本地镜像 ID 可精确解析，不会漂移到标签）。
生产发布应改为仓库 manifest 摘要 `repo@sha256:<manifest>`；引擎两种形式都接受。
`digests.env` 是本地产物，不提交仓库。

## 沙箱运行约束

- 容器 `User=65534:65534`（nobody）、`no-new-privileges`、`cap-drop ALL`；
- 根文件系统只读；`/tmp` 为受限 tmpfs；`/workspace` 为独立 tmpfs，写入完成后
  目录收紧为 0555，源码与用例以 root:root 0444 注入，沙箱内不可修改；
- 只读根文件系统下 Docker 拒绝 archive PUT，因此文件通过 root 的 hijacked exec
  以 stdin 注入，用户代码运行前即完成收紧；
- `network=none`；不挂载宿主目录与 Docker socket；
- cgroup v2：`cpu.max=1 CPU`、`memory.max=题目限制`、`memory.swap.max=0`、
  `pids.max=256`；文件大小/打开文件数/进程数受 rlimit 约束；
- 默认启用 Docker 的 deny-by-default seccomp；生产可把
  `internal/sandbox/seccomp/oj-judge.json` 放到宿主固定路径，并设置
  `JUDGE_SECCOMP_PROFILE` 让引擎加载（Engine API 需要 JSON 内容，客户端会读文件后内联）。

镜像摘要、Docker 版本与内核版本需写入发布清单；内核补丁窗口固定。

## 真实环境集成验证

在 Linux + Docker + cgroup v2 主机（或 WSL2 自建 Docker Engine）上：

```bash
cd packages/oj-judger
go test -c -tags integration -o /tmp/judge-integration.test ./internal/judge
OJ_INTEGRATION=1 \
OJ_SECCOMP=$PWD/internal/sandbox/seccomp/oj-judge.json \
OJ_CGROUP_ROOT=/sys/fs/cgroup \
/tmp/judge-integration.test -test.v -test.timeout 600s
```

覆盖：只读根/非 root/禁网/cap-drop/no-new-privileges/seccomp/rlimit/无宿主挂载、
cgroup 内存与 CPU 度量、OOM、单用例超时、五语言 AC、CE/WA/RE/TLE/MLE、
60 秒护栏与用例正文不泄露。

注意：若内核缺少 swap accounting（`/sys/fs/cgroup/memory.swap.max` 不存在），
容器内存可被换出而绕过 `memory.max`；此时必须关闭宿主 swap（WSL2 在
`.wslconfig` 设 `[wsl2] swap=0`），生产环境应启用 `CONFIG_MEMCG_SWAP`。
