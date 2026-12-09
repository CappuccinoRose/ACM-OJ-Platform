package auth

import (
	"errors"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

// Handler 提供注册、登录、刷新、登出。
type Handler struct {
	store  *repository.Store
	tokens *Manager
}

// NewHandler 构造 auth 模块。
func NewHandler(store *repository.Store, tokens *Manager) *Handler {
	return &Handler{store: store, tokens: tokens}
}

type registerRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// Register 处理 POST /auth/register。
func (h *Handler) Register(c *gin.Context) {
	var request registerRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	username := httpx.Trim(request.Username)
	if !usernamePattern.MatchString(username) || len(request.Password) < 8 || len(request.Password) > 64 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(request.Password), 12)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	id, err := h.store.CreateUser(c.Request.Context(), username, string(hash))
	if errors.Is(err, repository.ErrDuplicate) {
		httpx.Failed(c, constants.CodeNameExists)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	user, err := h.store.GetUserByID(c.Request.Context(), id)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.FromUser(user))
}

// Login 处理 POST /auth/login。
func (h *Handler) Login(c *gin.Context) {
	var request loginRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	username := httpx.Trim(request.Username)
	if username == "" || len(username) > 32 || request.Password == "" || len(request.Password) > 64 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	user, err := h.store.GetUserByUsername(c.Request.Context(), username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(request.Password)) != nil {
		httpx.Failed(c, constants.CodeBadCredentials)
		return
	}
	if user.Status == constants.UserDisabled {
		httpx.Failed(c, constants.CodeAccountDisabled)
		return
	}
	pair, err := h.tokens.Issue(user)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	now := time.Now()
	_ = h.store.TouchLogin(c.Request.Context(), user.ID)
	user.LastLoginAt = &now
	httpx.OK(c, dto.LoginResult{
		AuthTokens: dto.AuthTokens{
			AccessToken:  pair.AccessToken,
			RefreshToken: pair.RefreshToken,
			ExpiresIn:    pair.ExpiresIn,
		},
		User: dto.FromUser(user),
	})
}

// Refresh 处理 POST /auth/refresh；刷新令牌只用于本接口。
func (h *Handler) Refresh(c *gin.Context) {
	var request refreshRequest
	if err := httpx.DecodeJSON(c, &request); err != nil || len(request.RefreshToken) < 16 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	claims, err := h.tokens.Parse(request.RefreshToken, TokenTypeRefresh)
	if err != nil {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	user, err := h.store.GetUserByID(c.Request.Context(), claims.UserID)
	if err != nil {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	if user.TokenVersion != claims.TokenVersion {
		httpx.Failed(c, constants.CodeTokenVersionStale)
		return
	}
	if user.Status == constants.UserDisabled {
		httpx.Failed(c, constants.CodeAccountDisabled)
		return
	}
	pair, err := h.tokens.Issue(user)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.AuthTokens{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    pair.ExpiresIn,
	})
}

// Logout 处理 POST /auth/logout，把当前 jti 写入黑名单。
func (h *Handler) Logout(c *gin.Context) {
	claims, ok := CurrentClaims(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	if err := h.tokens.Logout(c.Request.Context(), claims); err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

// HashPassword 供用户模块改密复用。
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(hash), err
}

// VerifyPassword 校验旧密码。
func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
