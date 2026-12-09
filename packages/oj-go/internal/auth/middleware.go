package auth

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

// Middleware 校验访问令牌并从数据库加载最新用户状态。
type Middleware struct {
	store  *repository.Store
	tokens *Manager
}

// NewMiddleware 构造拦截器。
func NewMiddleware(store *repository.Store, tokens *Manager) *Middleware {
	return &Middleware{store: store, tokens: tokens}
}

// Require 强制登录；失败按 20001/20002/20004 返回。
func (m *Middleware) Require(c *gin.Context) {
	user, ok := m.load(c, true)
	if !ok {
		return
	}
	c.Set("currentUser", user)
	c.Next()
}

// Optional 有令牌则尝试解析，失败按匿名处理，不影响公开接口。
func (m *Middleware) Optional(c *gin.Context) {
	user, ok := m.load(c, false)
	if ok {
		c.Set("currentUser", user)
	}
	c.Next()
}

// RequireAdmin 必须在 Require 之后使用。
func (m *Middleware) RequireAdmin(c *gin.Context) {
	user, ok := CurrentUser(c)
	if !ok || user.Role != constants.RoleAdmin {
		httpx.Abort(c, constants.CodeAdminRequired)
		return
	}
	c.Next()
}

func (m *Middleware) load(c *gin.Context, required bool) (repository.User, bool) {
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		if required {
			httpx.Abort(c, constants.CodeUnauthenticated)
		}
		return repository.User{}, false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	claims, err := m.tokens.Parse(raw, TokenTypeAccess)
	if err != nil {
		if required {
			httpx.Abort(c, constants.CodeUnauthenticated)
		}
		return repository.User{}, false
	}
	if m.tokens.Blacklisted(c.Request.Context(), claims.JTI) {
		if required {
			httpx.Abort(c, constants.CodeUnauthenticated)
		}
		return repository.User{}, false
	}
	user, err := m.store.GetUserByID(c.Request.Context(), claims.UserID)
	if err != nil {
		if required {
			httpx.Abort(c, constants.CodeUnauthenticated)
		}
		return repository.User{}, false
	}
	if user.TokenVersion != claims.TokenVersion {
		if required {
			httpx.Abort(c, constants.CodeTokenVersionStale)
		}
		return repository.User{}, false
	}
	if user.Status == constants.UserDisabled {
		if required {
			httpx.Abort(c, constants.CodeAccountDisabled)
		}
		return repository.User{}, false
	}
	c.Set("tokenClaims", claims)
	return user, true
}

// CurrentUser 从上下文读取登录用户。
func CurrentUser(c *gin.Context) (repository.User, bool) {
	value, exists := c.Get("currentUser")
	if !exists {
		return repository.User{}, false
	}
	user, ok := value.(repository.User)
	return user, ok
}

// CurrentClaims 从上下文读取令牌载荷。
func CurrentClaims(c *gin.Context) (*Claims, bool) {
	value, exists := c.Get("tokenClaims")
	if !exists {
		return nil, false
	}
	claims, ok := value.(*Claims)
	return claims, ok
}
