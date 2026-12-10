// Package statistic 提供平台概览与健康摘要。
package statistic

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

// Handler 提供统计接口。
type Handler struct {
	store *repository.Store
	queue *redis.Client
	owner string
}

// NewHandler 构造 statistic 模块。
func NewHandler(store *repository.Store, queue *redis.Client, owner string) *Handler {
	return &Handler{store: store, queue: queue, owner: owner}
}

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

// Health 处理 GET /admin/health。
func (h *Handler) Health(c *gin.Context) {
	ctx := c.Request.Context()
	status := "UP"
	backlog := int64(0)
	if h.queue == nil || h.queue.Ping(ctx).Err() != nil {
		status = "DOWN"
	} else {
		if value, err := h.queue.XLen(ctx, constants.TaskStream(h.owner)).Result(); err == nil {
			backlog = value
		}
	}

	pelOldest := int64(0)
	if h.queue != nil {
		pending, err := h.queue.XPendingExt(ctx, &redis.XPendingExtArgs{
			Stream: constants.ResultStream(h.owner),
			Group:  constants.ResultGroup(h.owner),
			Start:  "-",
			End:    "+",
			Count:  1,
		}).Result()
		if err == nil && len(pending) > 0 && pending[0].Idle > 0 {
			pelOldest = int64(pending[0].Idle.Seconds())
		}
	}

	heartbeatMissing := int64(0)
	if ids, err := h.store.ListJudgingIDs(ctx); err == nil && h.queue != nil && len(ids) > 0 {
		pipe := h.queue.Pipeline()
		commands := make([]*redis.IntCmd, 0, len(ids))
		for _, id := range ids {
			commands = append(commands, pipe.Exists(ctx, "judge:heartbeat:"+strconv.FormatInt(id, 10)))
		}
		if _, err := pipe.Exec(ctx); err == nil {
			for _, command := range commands {
				if command.Val() == 0 {
					heartbeatMissing++
				}
			}
		}
	}

	dlqCount := int64(0)
	if h.queue != nil {
		if value, err := h.queue.XLen(ctx, "judge:results:dlq:"+h.owner).Result(); err == nil {
			dlqCount = value
		}
	}

	httpx.OK(c, dto.Health{
		Status:           status,
		QueueBacklog:     backlog,
		PelOldestSeconds: pelOldest,
		HeartbeatMissing: heartbeatMissing,
		DlqCount:         dlqCount,
		CheckedAt:        httpx.FormatTime(time.Now()),
	})
}

// Dlq 处理 GET /admin/dlq。
func (h *Handler) Dlq(c *gin.Context) {
	page, pageSize := httpx.ParsePage(c, constants.PageSizeDefault, constants.PageSizeMax)
	stream := "judge:results:dlq:" + h.owner

	total := int64(0)
	items := make([]dto.DlqEntry, 0, pageSize)
	if h.queue != nil {
		value, err := h.queue.XLen(c.Request.Context(), stream).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			httpx.Failed(c, constants.CodeInternal)
			return
		}
		total = value
		// XREVRANGE 返回最新在前；取到当前页末尾，再切片。
		end := int64(page * pageSize)
		if end > 0 {
			messages, err := h.queue.XRevRangeN(c.Request.Context(), stream, "+", "-", end).Result()
			if err != nil && !errors.Is(err, redis.Nil) {
				httpx.Failed(c, constants.CodeInternal)
				return
			}
			start := (page - 1) * pageSize
			if start < len(messages) {
				if endIndex := start + pageSize; endIndex < len(messages) {
					messages = messages[start:endIndex]
				} else {
					messages = messages[start:]
				}
				for _, message := range messages {
					items = append(items, dto.DlqEntry{
						MessageID: message.ID,
						Owner:     h.owner,
						Stream:    stringValue(message.Values["source"]),
						Reason:    stringValue(message.Values["reason"]),
						FailedAt:  formatFailedAt(stringValue(message.Values["failedAt"])),
					})
				}
			}
		}
	}
	httpx.OK(c, gin.H{"items": items, "total": total})
}

func stringValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func formatFailedAt(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return httpx.FormatTime(parsed)
		}
	}
	return raw
}
