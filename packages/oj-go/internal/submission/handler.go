// Package submission 负责提交受理、幂等、快照、列表与详情。
package submission

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/acm-oj/oj-go/internal/auth"
	"github.com/acm-oj/oj-go/internal/config"
	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/idgen"
	"github.com/acm-oj/oj-go/internal/queue"
	"github.com/acm-oj/oj-go/internal/ratelimit"
	"github.com/acm-oj/oj-go/internal/repository"
)

// Handler 提供提交受理、详情与列表。
type Handler struct {
	store     *repository.Store
	publisher *queue.Publisher
	limiter   *ratelimit.Limiter
	snowflake *idgen.Snowflake
	cfg       config.Config
}

// NewHandler 构造 submission 模块。
func NewHandler(
	store *repository.Store,
	publisher *queue.Publisher,
	limiter *ratelimit.Limiter,
	snowflake *idgen.Snowflake,
	cfg config.Config,
) *Handler {
	return &Handler{store: store, publisher: publisher, limiter: limiter, snowflake: snowflake, cfg: cfg}
}

type submitRequest struct {
	ProblemID      int64  `json:"problemId"`
	Language       string `json:"language"`
	Code           string `json:"code"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// Create 处理 POST /submissions。
func (h *Handler) Create(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	var request submitRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	key := strings.TrimSpace(request.IdempotencyKey)
	if key == "" || len(key) > 64 {
		httpx.Failed(c, constants.CodeIdempotencyMissing)
		return
	}
	if request.ProblemID < 1 || request.Code == "" {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if len(request.Code) > h.cfg.CodeMaxBytes {
		httpx.Failed(c, constants.CodeCodeTooLong)
		return
	}
	if !httpx.ValidLanguage(request.Language) {
		httpx.Failed(c, constants.CodeUnsupportedLang)
		return
	}

	// 幂等优先于限流：重试同一请求不因限流被拒，也不会产生第二条任务。
	if existing, err := h.store.FindByIdempotencyKey(c.Request.Context(), key); err == nil {
		h.replayIdempotent(c, user.ID, existing)
		return
	} else if !errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeInternal)
		return
	}

	allowed, retryAfterMs, err := h.limiter.Allow(c.Request.Context(), user.ID)
	if err != nil {
		log.Printf("submit rate limit unavailable: user=%d err=%v", user.ID, err)
	} else if !allowed {
		httpx.FailedData(c, constants.CodeTooManyRequests, gin.H{"retryAfterMs": retryAfterMs})
		return
	}

	problem, err := h.store.GetProblem(c.Request.Context(), request.ProblemID)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	if problem.Status != constants.ProblemPublished {
		httpx.Failed(c, constants.CodeStateConflict)
		return
	}

	internalID, err := h.snowflake.Next()
	if err != nil {
		log.Printf("snowflake error: %v", err)
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	publicID, err := idgen.NewULID()
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	createdAt := time.Now()
	record := repository.Submission{
		ID:             internalID,
		PublicID:       publicID,
		UserID:         user.ID,
		ProblemID:      problem.ID,
		ProblemTitle:   problem.Title,
		Language:       request.Language,
		Code:           request.Code,
		CodeLength:     int64(len([]rune(request.Code))),
		Status:         constants.SubmitPending,
		TimeLimitMs:    problem.TimeLimitMs,
		MemoryLimitMb:  problem.MemoryLimitMb,
		CaseVersion:    problem.CaseVersion,
		CaseCount:      problem.CaseCount,
		IdempotencyKey: key,
		CreatedAt:      createdAt,
	}
	if err := h.store.CreateSubmission(c.Request.Context(), record); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			existing, findErr := h.store.FindByIdempotencyKey(c.Request.Context(), key)
			if findErr == nil {
				h.replayIdempotent(c, user.ID, existing)
				return
			}
		}
		log.Printf("create submission failed: user=%d problem=%d err=%v", user.ID, problem.ID, err)
		httpx.Failed(c, constants.CodeInternal)
		return
	}

	h.publishTask(c.Request.Context(), record, httpx.Trace(c))
	httpx.Accepted(c, dto.SubmissionAccepted{
		PublicID:  record.PublicID,
		Status:    constants.SubmissionStatusName(record.Status),
		CreatedAt: httpx.FormatTime(record.CreatedAt),
	})
}

func (h *Handler) replayIdempotent(c *gin.Context, userID int64, existing repository.Submission) {
	if existing.UserID != userID {
		httpx.Failed(c, constants.CodeIdemOwnedByOther)
		return
	}
	httpx.Accepted(c, dto.SubmissionAccepted{
		PublicID:  existing.PublicID,
		Status:    constants.SubmissionStatusName(existing.Status),
		CreatedAt: httpx.FormatTime(existing.CreatedAt),
	})
}

func (h *Handler) publishTask(ctx context.Context, record repository.Submission, traceID string) {
	message := queue.TaskMessage{
		SchemaVersion: 1,
		SubmissionID:  record.ID,
		PublicID:      record.PublicID,
		ProblemID:     record.ProblemID,
		UserID:        record.UserID,
		Owner:         h.cfg.Owner,
		Language:      record.Language,
		Code:          record.Code,
		TimeLimitMs:   record.TimeLimitMs,
		MemoryLimitMb: record.MemoryLimitMb,
		CaseVersion:   record.CaseVersion,
		CaseCount:     record.CaseCount,
		TraceID:       traceID,
		EnqueuedAt:    httpx.FormatTime(time.Now()),
	}
	if err := h.publisher.Publish(ctx, message); err != nil {
		// 投递失败不回滚受理记录，留给巡检补投；请求仍返回 202。
		log.Printf("publish judge task failed: public_id=%s err=%v", record.PublicID, err)
	}
}

// Detail 处理 GET /submissions/{publicId}。
func (h *Handler) Detail(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	publicID := c.Param("publicId")
	submission, err := h.store.GetSubmissionByPublicID(c.Request.Context(), publicID)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	if submission.UserID != user.ID && user.Role != constants.RoleAdmin {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if submission.UserID != user.ID {
		log.Printf("audit admin_submission_view actor=%d target_user=%d public_id=%s", user.ID, submission.UserID, publicID)
	}

	detail := dto.SubmissionDetail{
		SubmissionSummary: dto.FromSubmissionSummary(submission),
		Code:              submission.Code,
		CodeLength:        submission.CodeLength,
		TimeLimitMs:       submission.TimeLimitMs,
		MemoryLimitMb:     submission.MemoryLimitMb,
		CaseVersion:       submission.CaseVersion,
		CaseCount:         submission.CaseCount,
	}
	if constants.IsTerminalSubmission(submission.Status) {
		if submission.ErrorMessage.Valid {
			message := submission.ErrorMessage.String
			detail.ErrorMessage = &message
		}
		detail.JudgeStartedAt = httpx.FormatTimePtr(nullTimePtr(submission.JudgeStartedAt))
		detail.JudgeFinishedAt = httpx.FormatTimePtr(nullTimePtr(submission.JudgeFinishedAt))
		if submission.DetailJSON.Valid && submission.DetailJSON.String != "" {
			var details []dto.CaseResult
			if err := json.Unmarshal([]byte(submission.DetailJSON.String), &details); err == nil {
				if len(details) > h.cfg.JudgeDetailMax {
					details = details[:h.cfg.JudgeDetailMax]
					detail.DetailsTruncated = true
				}
				if submission.Status != constants.SubmitCompileError && submission.CaseCount > int64(len(details)) {
					detail.DetailsTruncated = true
				}
				detail.Details = details
			}
		}
	}
	httpx.OK(c, detail)
}

// List 处理 GET /submissions 与 GET /admin/submissions。
func (h *Handler) List(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	filter := repository.SubmissionListFilter{}
	isAdmin := user.Role == constants.RoleAdmin

	pageSize := parsePageSize(c, h.cfg)
	filter.PageSize = pageSize
	if isAdmin {
		if raw := c.Query("userId"); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value < 1 {
				httpx.Failed(c, constants.CodeInvalidParam)
				return
			}
			filter.UserID = &value
		}
	} else {
		current := user.ID
		filter.UserID = &current
	}
	if raw := c.Query("problemId"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 1 {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.ProblemID = &value
	}
	if raw := c.Query("status"); raw != "" {
		value, valid := constants.SubmissionStatusDB(raw)
		if !valid {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Status = &value
	}
	if raw := c.Query("language"); raw != "" {
		if !httpx.ValidLanguage(raw) {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Language = raw
	}
	from, err := httpx.ParseTimeQuery(c, "from")
	if err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	to, err := httpx.ParseTimeQuery(c, "to")
	if err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	filter.From = from
	filter.To = to
	if raw := c.Query("cursor"); raw != "" {
		cursor, err := decodeCursor(raw)
		if err != nil {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Cursor = cursor
	}

	items, next, err := h.store.ListSubmissions(c.Request.Context(), filter)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	summaries := make([]dto.SubmissionSummary, 0, len(items))
	for _, item := range items {
		summaries = append(summaries, dto.FromSubmissionSummary(item))
	}
	var nextCursor *string
	if next != nil {
		value := encodeCursor(*next)
		nextCursor = &value
	}
	httpx.OK(c, gin.H{"items": summaries, "nextCursor": nextCursor})
}

func parsePageSize(c *gin.Context, cfg config.Config) int {
	raw := c.Query("pageSize")
	if raw == "" {
		return cfg.PageSizeDefault
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return cfg.PageSizeDefault
	}
	if value > cfg.PageSizeMax {
		return cfg.PageSizeMax
	}
	return value
}

func encodeCursor(cursor repository.SubmissionCursor) string {
	raw := cursor.CreatedAt.In(httpx.TimeLocation).Format(time.RFC3339Nano) + "|" + strconv.FormatInt(cursor.ID, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(value string) (*repository.SubmissionCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return nil, errors.New("invalid cursor")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, err
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id < 1 {
		return nil, errors.New("invalid cursor")
	}
	return &repository.SubmissionCursor{CreatedAt: createdAt, ID: id}, nil
}

func nullTimePtr(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	copied := value.Time
	return &copied
}
