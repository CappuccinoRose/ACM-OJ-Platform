// Package user 提供当前用户、改密、收藏、统计与后台用户管理。
package user

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/acm-oj/oj-go/internal/auth"
	"github.com/acm-oj/oj-go/internal/config"
	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

// Handler 提供 user 模块接口。
type Handler struct {
	store *repository.Store
	cfg   config.Config
}

// NewHandler 构造 user 模块。
func NewHandler(store *repository.Store, cfg config.Config) *Handler {
	return &Handler{store: store, cfg: cfg}
}

// Me 处理 GET /users/me。
func (h *Handler) Me(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	fresh, err := h.store.GetUserByID(c.Request.Context(), user.ID)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.FromUser(fresh))
}

type changePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

// ChangePassword 处理 PUT /users/me/password。
func (h *Handler) ChangePassword(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	var request changePasswordRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if request.OldPassword == "" || len(request.NewPassword) < 8 || len(request.NewPassword) > 64 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if !auth.VerifyPassword(user.PasswordHash, request.OldPassword) {
		httpx.Failed(c, constants.CodeBadCredentials)
		return
	}
	hash, err := auth.HashPassword(request.NewPassword)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	if err := h.store.ChangePassword(c.Request.Context(), user.ID, hash); err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

// Favorite 处理 POST /problems/{id}/favorite。
func (h *Handler) Favorite(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	id, valid := parseID(c)
	if !valid {
		return
	}
	problem, err := h.store.GetProblem(c.Request.Context(), id)
	if err != nil || problem.Status != constants.ProblemPublished {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err := h.store.AddFavorite(c.Request.Context(), user.ID, id); err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

// Unfavorite 处理 DELETE /problems/{id}/favorite。
func (h *Handler) Unfavorite(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	id, valid := parseID(c)
	if !valid {
		return
	}
	if _, err := h.store.GetProblem(c.Request.Context(), id); err != nil {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err := h.store.RemoveFavorite(c.Request.Context(), user.ID, id); err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

// Favorites 处理 GET /users/me/favorites。
func (h *Handler) Favorites(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	page, pageSize := httpx.ParsePage(c, h.cfg.PageSizeDefault, h.cfg.PageSizeMax)
	items, total, err := h.store.ListFavorites(c.Request.Context(), user.ID, page, pageSize)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	summaries := make([]dto.ProblemSummary, 0, len(items))
	for _, item := range items {
		summary := dto.FromProblemSummary(item)
		summary.Favorited = true
		summaries = append(summaries, summary)
	}
	httpx.OK(c, gin.H{"page": page, "pageSize": pageSize, "total": total, "items": summaries})
}

// Stats 处理 GET /users/me/stats。
func (h *Handler) Stats(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	fresh, err := h.store.GetUserByID(c.Request.Context(), user.ID)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.UserStats{SubmitCount: fresh.SubmitCount, SolvedCount: fresh.SolvedCount})
}

// AdminList 处理 GET /admin/users。
func (h *Handler) AdminList(c *gin.Context) {
	page, pageSize := httpx.ParsePage(c, h.cfg.PageSizeDefault, h.cfg.PageSizeMax)
	filter := repository.UserListFilter{
		Keyword:  strings.TrimSpace(c.Query("keyword")),
		Page:     page,
		PageSize: pageSize,
	}
	if len(filter.Keyword) > 100 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if raw := c.Query("status"); raw != "" {
		value, valid := constants.UserStatusDB(raw)
		if !valid {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Status = &value
	}
	if raw := c.Query("role"); raw != "" {
		var value uint8
		switch raw {
		case "USER":
			value = constants.RoleUser
		case "ADMIN":
			value = constants.RoleAdmin
		default:
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Role = &value
	}
	users, total, err := h.store.ListUsers(c.Request.Context(), filter)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	items := make([]dto.UserProfile, 0, len(users))
	for _, item := range users {
		items = append(items, dto.FromUser(item))
	}
	httpx.OK(c, gin.H{"page": page, "pageSize": pageSize, "total": total, "items": items})
}

type updateStatusRequest struct {
	Status string `json:"status"`
}

// AdminUpdateStatus 处理 PUT /admin/users/{id}/status。
func (h *Handler) AdminUpdateStatus(c *gin.Context) {
	actor, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	id, valid := parseID(c)
	if !valid {
		return
	}
	if id == actor.ID {
		httpx.Failed(c, constants.CodeStateConflict)
		return
	}
	var request updateStatusRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	status, valid := constants.UserStatusDB(request.Status)
	if !valid {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if err := h.store.UpdateUserStatus(c.Request.Context(), id, status); err != nil {
		if err == repository.ErrNotFound {
			httpx.Failed(c, constants.CodeNotFound)
			return
		}
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return 0, false
	}
	return id, true
}
