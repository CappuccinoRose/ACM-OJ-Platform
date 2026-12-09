// Package statistic 提供平台概览与健康摘要。
package statistic

import (
	"github.com/gin-gonic/gin"

	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

// Handler 提供统计接口。
type Handler struct {
	store *repository.Store
}

// NewHandler 构造 statistic 模块。
func NewHandler(store *repository.Store) *Handler { return &Handler{store: store} }

// Overview 处理 GET /stats/overview。
func (h *Handler) Overview(c *gin.Context) {
	stats, err := h.store.Overview(c.Request.Context())
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	rate := 0.0
	if stats.SubmissionCount > 0 {
		rate = float64(stats.AcceptedSubmissionCount) / float64(stats.SubmissionCount)
	}
	httpx.OK(c, gin.H{
		"userCount":               stats.UserCount,
		"problemCount":            stats.ProblemCount,
		"submissionCount":         stats.SubmissionCount,
		"acceptedSubmissionCount": stats.AcceptedSubmissionCount,
		"acceptanceRate":          rate,
		"difficultyDistribution": gin.H{
			"EASY":   stats.EasyCount,
			"MEDIUM": stats.MediumCount,
			"HARD":   stats.HardCount,
		},
	})
}
