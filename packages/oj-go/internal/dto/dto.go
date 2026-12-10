// Package dto 定义严格对外字段集合；字段与 openapi.yaml 一一对应。
package dto

import (
	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

// UserProfile 对应 UserProfile。
type UserProfile struct {
	ID          int64   `json:"id"`
	Username    string  `json:"username"`
	Role        string  `json:"role"`
	Status      string  `json:"status"`
	SubmitCount int64   `json:"submitCount"`
	SolvedCount int64   `json:"solvedCount"`
	LastLoginAt *string `json:"lastLoginAt"`
	CreatedAt   string  `json:"createdAt"`
}

// FromUser 映射用户资料。
func FromUser(user repository.User) UserProfile {
	return UserProfile{
		ID:          user.ID,
		Username:    user.Username,
		Role:        constants.UserRoleName(user.Role),
		Status:      constants.UserStatusName(user.Status),
		SubmitCount: user.SubmitCount,
		SolvedCount: user.SolvedCount,
		LastLoginAt: httpx.FormatTimePtr(user.LastLoginAt),
		CreatedAt:   httpx.FormatTime(user.CreatedAt),
	}
}

// AuthTokens 对应 AuthTokens。
type AuthTokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
}

// LoginResult 对应 LoginResult。
type LoginResult struct {
	AuthTokens
	User UserProfile `json:"user"`
}

// Tag 对应 Tag。
type Tag struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

// FromTag 映射标签。
func FromTag(tag repository.Tag) Tag {
	return Tag{ID: tag.ID, Name: tag.Name, CreatedAt: httpx.FormatTime(tag.CreatedAt)}
}

// ProblemSummary 对应 ProblemSummary。
type ProblemSummary struct {
	ID             int64   `json:"id"`
	Title          string  `json:"title"`
	Difficulty     string  `json:"difficulty"`
	Status         string  `json:"status"`
	Tags           []Tag   `json:"tags"`
	SubmitCount    int64   `json:"submitCount"`
	AcceptedCount  int64   `json:"acceptedCount"`
	AcceptanceRate float64 `json:"acceptanceRate"`
	Favorited      bool    `json:"favorited"`
	UpdatedAt      string  `json:"updatedAt"`
}

// ProblemDetail 对应 ProblemDetail。
type ProblemDetail struct {
	ProblemSummary
	Description   string  `json:"description"`
	InputDesc     *string `json:"inputDesc"`
	OutputDesc    *string `json:"outputDesc"`
	SampleInput   *string `json:"sampleInput"`
	SampleOutput  *string `json:"sampleOutput"`
	Hint          *string `json:"hint"`
	TimeLimitMs   int64   `json:"timeLimitMs"`
	MemoryLimitMb int64   `json:"memoryLimitMb"`
	Version       int64   `json:"version"`
	CreatedAt     string  `json:"createdAt"`
}

// FromProblemSummary 映射题目摘要，tags 需外部注入。
func FromProblemSummary(problem repository.Problem) ProblemSummary {
	tags := make([]Tag, 0, len(problem.Tags))
	for _, tag := range problem.Tags {
		tags = append(tags, FromTag(tag))
	}
	rate := 0.0
	if problem.SubmitCount > 0 {
		rate = float64(problem.AcceptedCount) / float64(problem.SubmitCount)
	}
	return ProblemSummary{
		ID:             problem.ID,
		Title:          problem.Title,
		Difficulty:     constants.DifficultyName(problem.Difficulty),
		Status:         constants.ProblemStatusName(problem.Status),
		Tags:           tags,
		SubmitCount:    problem.SubmitCount,
		AcceptedCount:  problem.AcceptedCount,
		AcceptanceRate: rate,
		Favorited:      problem.Favorited,
		UpdatedAt:      httpx.FormatTime(problem.UpdatedAt),
	}
}

// FromProblemDetail 映射题目详情。
func FromProblemDetail(problem repository.Problem) ProblemDetail {
	return ProblemDetail{
		ProblemSummary: FromProblemSummary(problem),
		Description:    problem.Description,
		InputDesc:      problem.InputDesc,
		OutputDesc:     problem.OutputDesc,
		SampleInput:    problem.SampleInput,
		SampleOutput:   problem.SampleOutput,
		Hint:           problem.Hint,
		TimeLimitMs:    problem.TimeLimitMs,
		MemoryLimitMb:  problem.MemoryLimitMb,
		Version:        problem.Version,
		CreatedAt:      httpx.FormatTime(problem.CreatedAt),
	}
}

// SubmissionAccepted 对应 SubmissionAccepted。
type SubmissionAccepted struct {
	PublicID  string `json:"publicId"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

// CaseResult 对应 CaseResult。
type CaseResult struct {
	CaseNo   int64  `json:"caseNo"`
	Status   string `json:"status"`
	TimeMs   int64  `json:"timeMs"`
	MemoryKB int64  `json:"memoryKb"`
}

// SubmissionSummary 对应 SubmissionSummary。
type SubmissionSummary struct {
	PublicID      string `json:"publicId"`
	ProblemID     int64  `json:"problemId"`
	ProblemTitle  string `json:"problemTitle"`
	Language      string `json:"language"`
	Status        string `json:"status"`
	JudgeTimeMs   *int64 `json:"judgeTimeMs,omitempty"`
	JudgeMemoryKB *int64 `json:"judgeMemoryKb,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

// SubmissionDetail 对应 SubmissionDetail；非终态不填判题结果字段。
type SubmissionDetail struct {
	SubmissionSummary
	Code             string       `json:"code"`
	CodeLength       int64        `json:"codeLength"`
	TimeLimitMs      int64        `json:"timeLimitMs"`
	MemoryLimitMb    int64        `json:"memoryLimitMb"`
	CaseVersion      int64        `json:"caseVersion"`
	CaseCount        int64        `json:"caseCount"`
	ErrorMessage     *string      `json:"errorMessage,omitempty"`
	Details          []CaseResult `json:"details,omitempty"`
	DetailsTruncated bool         `json:"detailsTruncated,omitempty"`
	JudgeStartedAt   *string      `json:"judgeStartedAt,omitempty"`
	JudgeFinishedAt  *string      `json:"judgeFinishedAt,omitempty"`
}

// FromSubmissionSummary 映射提交摘要。
func FromSubmissionSummary(submission repository.Submission) SubmissionSummary {
	summary := SubmissionSummary{
		PublicID:     submission.PublicID,
		ProblemID:    submission.ProblemID,
		ProblemTitle: submission.ProblemTitle,
		Language:     submission.Language,
		Status:       constants.SubmissionStatusName(submission.Status),
		CreatedAt:    httpx.FormatTime(submission.CreatedAt),
	}
	if submission.JudgeTimeMs.Valid {
		value := submission.JudgeTimeMs.Int64
		summary.JudgeTimeMs = &value
	}
	if submission.JudgeMemoryKB.Valid {
		value := submission.JudgeMemoryKB.Int64
		summary.JudgeMemoryKB = &value
	}
	return summary
}

// PageMeta 对应 PageMeta。
type PageMeta struct {
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
	Total    int64 `json:"total"`
}

// UserStats 对应 UserStats。
type UserStats struct {
	SubmitCount int64 `json:"submitCount"`
	SolvedCount int64 `json:"solvedCount"`
}

// TestCaseMeta 对应 TestCaseMeta。
type TestCaseMeta struct {
	CaseVersion int64   `json:"caseVersion"`
	CaseCount   int64   `json:"caseCount"`
	CaseBytes   int64   `json:"caseBytes"`
	UpdatedAt   *string `json:"updatedAt"`
}

// Ticket 对应 Ticket。
type Ticket struct {
	Ticket    string `json:"ticket"`
	ExpiresIn int64  `json:"expiresIn"`
}

// Health 对应 Health。
type Health struct {
	Status           string `json:"status"`
	QueueBacklog     int64  `json:"queueBacklog"`
	PelOldestSeconds int64  `json:"pelOldestSeconds"`
	HeartbeatMissing int64  `json:"heartbeatMissing"`
	DlqCount         int64  `json:"dlqCount"`
	CheckedAt        string `json:"checkedAt"`
}

// DlqEntry 对应 DlqEntry。
type DlqEntry struct {
	MessageID string `json:"messageId"`
	Owner     string `json:"owner"`
	Stream    string `json:"stream"`
	Reason    string `json:"reason"`
	FailedAt  string `json:"failedAt"`
}
