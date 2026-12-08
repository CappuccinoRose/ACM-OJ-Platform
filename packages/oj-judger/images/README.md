# 判题镜像（M3 实现）

V1 固定五个语言镜像，共享最小基础层；镜像按摘要锁定并写入发布清单。

| 语言 | 镜像 | 编译/运行 |
|---|---|---|
| c | `oj-judge-c` | `gcc -O2 -std=c17 -o main main.c -lm`；`./main` |
| cpp | `oj-judge-cpp` | `g++ -O2 -std=c++17 -o main main.cpp`；`./main` |
| java | `oj-judge-java` | `javac Main.java`；`java -Xmx<memory>m Main` |
| python | `oj-judge-python` | `python3 -m py_compile main.py`；`python3 main.py` |
| go | `oj-judge-go` | `go build -o main main.go`；`./main` |

沙箱要求：非 root、`no-new-privileges`、`cap-drop ALL`、只读根文件系统、
`network=none`、seccomp 默认拒绝、cgroup v2 限额、单任务独占容器。
