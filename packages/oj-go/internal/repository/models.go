// Package repository 集中数据访问；对外字段到数据库下划线的转换只在这里发生。
package repository

import (
	"database/sql"
	"time"
)

// User 对应 oj.user。
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         uint8
	Status       uint8
	TokenVersion int64
	SubmitCount  int64
	SolvedCount  int64
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Tag 对应 oj.tag。
type Tag struct {
	ID        int64
	Name      string
	CreatedAt time.Time
}

// Problem 对应 oj.problem；正文与派生元信息一并映射。
type Problem struct {
	ID            int64
	Title         string
	Difficulty    uint8
	Description   string
	InputDesc     *string
	OutputDesc    *string
	SampleInput   *string
	SampleOutput  *string
	Hint          *string
	TimeLimitMs   int64
	MemoryLimitMb int64
	CaseVersion   int64
	CaseCount     int64
	CaseBytes     int64
	CaseUpdatedAt *time.Time
	Status        uint8
	Version       int64
	SubmitCount   int64
	AcceptedCount int64
	IsDeleted     bool
	CreatedBy     int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Tags          []Tag
	Favorited     bool
}

// Submission 对应 oj.submit_record（归档表同构）。
type Submission struct {
	ID              int64
	PublicID        string
	UserID          int64
	ProblemID       int64
	ProblemTitle    string
	Language        string
	Code            string
	CodeLength      int64
	Status          uint8
	TimeLimitMs     int64
	MemoryLimitMb   int64
	CaseVersion     int64
	CaseCount       int64
	JudgeTimeMs     sql.NullInt64
	JudgeMemoryKB   sql.NullInt64
	ErrorMessage    sql.NullString
	DetailJSON      sql.NullString
	IdempotencyKey  string
	JudgeStartedAt  sql.NullTime
	JudgeFinishedAt sql.NullTime
	CreatedAt       time.Time
}

// CaseResult 是逐用例摘要，只含契约允许的四个字段。
type CaseResult struct {
	CaseNo   int64  `json:"caseNo"`
	Status   string `json:"status"`
	TimeMs   int64  `json:"timeMs"`
	MemoryKB int64  `json:"memoryKb"`
}

// ProblemListFilter 是题目列表查询条件。
type ProblemListFilter struct {
	Keyword    string
	Difficulty *uint8
	TagID      *int64
	Status     *uint8
	Page       int
	PageSize   int
	UserID     int64 // 用于 favorited 标记；0 表示匿名
}

// SubmissionListFilter 是提交列表查询条件。
type SubmissionListFilter struct {
	UserID    *int64
	ProblemID *int64
	Status    *uint8
	Language  string
	From      *time.Time
	To        *time.Time
	Cursor    *SubmissionCursor
	PageSize  int
}

// SubmissionCursor 对应 (createdAt, id) 游标。
type SubmissionCursor struct {
	CreatedAt time.Time
	ID        int64
}

// UserListFilter 是后台用户列表查询条件。
type UserListFilter struct {
	Keyword  string
	Status   *uint8
	Role     *uint8
	Page     int
	PageSize int
}

// TestCaseInput 是用例整体覆盖输入；正文只在事务内写库，不进入日志或响应。
type TestCaseInput struct {
	CaseNo int64
	Input  string
	Output string
}
