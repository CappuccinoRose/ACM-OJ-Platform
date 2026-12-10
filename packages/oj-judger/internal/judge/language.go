package judge

import (
	"fmt"
	"time"
)

// Language 固定五语言镜像、源码文件名与编译/运行命令。
// 命令与 design.md §6.6 对齐；编译产物统一落在可写的 /tmp，工作目录保持只读。
type Language struct {
	Name        string
	ImageKey    string
	SourceFile  string
	Compile     string
	RunTemplate string
	Multiplier  float64
}

var languages = map[string]Language{
	"c": {
		Name:        "c",
		ImageKey:    "c",
		SourceFile:  "main.c",
		Compile:     "mkdir -p /tmp/build && gcc -O2 -std=c17 -o /tmp/build/main /workspace/main.c -lm",
		RunTemplate: "/tmp/build/main",
		Multiplier:  1.0,
	},
	"cpp": {
		Name:        "cpp",
		ImageKey:    "cpp",
		SourceFile:  "main.cpp",
		Compile:     "mkdir -p /tmp/build && g++ -O2 -std=c++17 -o /tmp/build/main /workspace/main.cpp",
		RunTemplate: "/tmp/build/main",
		Multiplier:  1.0,
	},
	"java": {
		Name:        "java",
		ImageKey:    "java",
		SourceFile:  "Main.java",
		Compile:     "mkdir -p /tmp/build && cp /workspace/Main.java /tmp/build/Main.java && cd /tmp/build && javac Main.java",
		RunTemplate: "cd /tmp/build && java -Xmx%dm Main",
		Multiplier:  2.0,
	},
	"python": {
		Name:        "python",
		ImageKey:    "python",
		SourceFile:  "main.py",
		Compile:     "mkdir -p /tmp/pycache && python3 -m py_compile /workspace/main.py",
		RunTemplate: "python3 /workspace/main.py",
		Multiplier:  3.0,
	},
	"go": {
		Name:        "go",
		ImageKey:    "go",
		SourceFile:  "main.go",
		Compile:     "mkdir -p /tmp/build /tmp/go-cache /tmp/go && cp /workspace/main.go /tmp/build/main.go && cd /tmp/build && go build -o main main.go",
		RunTemplate: "/tmp/build/main",
		Multiplier:  1.0,
	},
}

// LookupLanguage 返回语言定义；白名单外直接拒绝。
func LookupLanguage(name string) (Language, bool) {
	language, ok := languages[name]
	return language, ok
}

// CaseTimeout 计算单用例墙钟超时 = 题目时限 × 语言系数。
func (l Language) CaseTimeout(timeLimitMs int64) time.Duration {
	value := float64(timeLimitMs) * l.Multiplier
	if value < 1 {
		value = 1
	}
	return time.Duration(value * float64(time.Millisecond))
}

// RunScript 生成运行命令；按用例号读取只读工作目录中预置的输入文件。
// 用例全部在准备阶段一次写入，运行期不改写工作目录。
func (l Language) RunScript(memoryLimitMB, caseNo int64) string {
	command := l.RunTemplate
	if l.Name == "java" {
		command = fmt.Sprintf(l.RunTemplate, memoryLimitMB)
	}
	return command + fmt.Sprintf(" < /workspace/input-%d.txt", caseNo)
}
