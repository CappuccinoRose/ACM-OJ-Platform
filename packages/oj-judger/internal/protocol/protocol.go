// Package protocol 固定判题引擎与业务后端之间的消息结构。
// 字段逐项对齐 packages/oj-common/proto/messages.md，不新增契约外字段。
package protocol

import (
	"errors"
	"fmt"
)

// SchemaVersion 是当前任务/结果消息版本，固定 1。
const SchemaVersion = 1

// 六个终态；引擎不允许发布 PENDING/JUDGING。
const (
	StatusAccepted            = "ACCEPTED"
	StatusWrongAnswer         = "WRONG_ANSWER"
	StatusTimeLimitExceeded   = "TIME_LIMIT_EXCEEDED"
	StatusMemoryLimitExceeded = "MEMORY_LIMIT_EXCEEDED"
	StatusRuntimeError        = "RUNTIME_ERROR"
	StatusCompileError        = "COMPILE_ERROR"
)

// Task 是任务消息，与 messages.md「任务消息」一致。
type Task struct {
	SchemaVersion int    `json:"schemaVersion"`
	SubmissionID  int64  `json:"submissionId"`
	PublicID      string `json:"publicId"`
	ProblemID     int64  `json:"problemId"`
	UserID        int64  `json:"userId"`
	Owner         string `json:"owner"`
	Language      string `json:"language"`
	Code          string `json:"code"`
	TimeLimitMs   int64  `json:"timeLimitMs"`
	MemoryLimitMb int64  `json:"memoryLimitMb"`
	CaseVersion   int64  `json:"caseVersion"`
	CaseCount     int64  `json:"caseCount"`
	TraceID       string `json:"traceId"`
	EnqueuedAt    string `json:"enqueuedAt"`
}

// StartEvent 是开始事件，与 messages.md「开始事件」一致。
type StartEvent struct {
	SchemaVersion int    `json:"schemaVersion"`
	SubmissionID  int64  `json:"submissionId"`
	PublicID      string `json:"publicId"`
	Owner         string `json:"owner"`
	StartedAt     string `json:"startedAt"`
	TraceID       string `json:"traceId"`
}

// CaseResult 是逐用例摘要，只含 caseNo/status/timeMs/memoryKb。
type CaseResult struct {
	CaseNo   int64  `json:"caseNo"`
	Status   string `json:"status"`
	TimeMs   int64  `json:"timeMs"`
	MemoryKB int64  `json:"memoryKb"`
}

// Result 是结果消息，与 messages.md「结果消息」一致。
type Result struct {
	SchemaVersion int          `json:"schemaVersion"`
	SubmissionID  int64        `json:"submissionId"`
	PublicID      string       `json:"publicId"`
	Owner         string       `json:"owner"`
	Status        string       `json:"status"`
	JudgeTimeMs   int64        `json:"judgeTimeMs"`
	JudgeMemoryKB int64        `json:"judgeMemoryKb"`
	ErrorMessage  *string      `json:"errorMessage"`
	Details       []CaseResult `json:"details"`
	TraceID       string       `json:"traceId"`
	FinishedAt    string       `json:"finishedAt"`
}

// 任务消息校验口径；上限取自 design.md §3.7。
const (
	CodeMaxBytes          = 65536
	CaseMaxCount          = 100
	DetailMaxItems        = 50
	ErrorMessageMax       = 512
	CompileOutputMaxBytes = 8192
	RunOutputMaxBytes     = 1048576
)

// LanguageWhitelist 是 V1 固定五种语言。
var LanguageWhitelist = map[string]bool{
	"c": true, "cpp": true, "java": true, "python": true, "go": true,
}

// Validate 检查任务是否可进入判题；任何契约外取值都拒绝执行。
func (t Task) Validate(allowedOwners map[string]bool) error {
	if t.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schemaVersion %d", t.SchemaVersion)
	}
	if t.SubmissionID <= 0 || t.PublicID == "" || t.ProblemID <= 0 || t.UserID <= 0 {
		return errors.New("missing identity fields")
	}
	if !allowedOwners[t.Owner] {
		return fmt.Errorf("unsupported owner %q", t.Owner)
	}
	if !LanguageWhitelist[t.Language] {
		return fmt.Errorf("unsupported language %q", t.Language)
	}
	if len(t.Code) == 0 || len(t.Code) > CodeMaxBytes {
		return fmt.Errorf("invalid code length %d", len(t.Code))
	}
	if t.TimeLimitMs <= 0 || t.MemoryLimitMb <= 0 {
		return errors.New("invalid time or memory limit")
	}
	if t.CaseVersion < 0 {
		return errors.New("invalid case version")
	}
	if t.CaseCount <= 0 || t.CaseCount > CaseMaxCount {
		return fmt.Errorf("invalid case count %d", t.CaseCount)
	}
	if t.TraceID == "" {
		return errors.New("missing traceId")
	}
	return nil
}

// IsTerminal 判断状态是否六个终态之一。
func IsTerminal(status string) bool {
	switch status {
	case StatusAccepted, StatusWrongAnswer, StatusTimeLimitExceeded,
		StatusMemoryLimitExceeded, StatusRuntimeError, StatusCompileError:
		return true
	default:
		return false
	}
}
