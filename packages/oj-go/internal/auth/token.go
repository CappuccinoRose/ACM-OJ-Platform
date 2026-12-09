// Package auth 负责 JWT、密码摘要与登录态拦截。
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/repository"
)

// TokenType 区分访问令牌与刷新令牌。
const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

// Claims 是 JWT 载荷，携带 userId、role、tokenVersion、jti、exp。
type Claims struct {
	UserID       int64  `json:"userId"`
	Role         uint8  `json:"role"`
	TokenVersion int64  `json:"tokenVersion"`
	Type         string `json:"type"`
	JTI          string `json:"jti"`
	jwt.RegisteredClaims
}

// Manager 负责签发、校验与登出黑名单。
type Manager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	cache      *redis.Client
}

// NewManager 构造令牌管理器；cache 可为 nil，此时跳过黑名单检查。
func NewManager(secret string, accessTTL, refreshTTL time.Duration, cache *redis.Client) *Manager {
	return &Manager{secret: []byte(secret), accessTTL: accessTTL, refreshTTL: refreshTTL, cache: cache}
}

// TokenPair 是登录/刷新返回的双令牌。
type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

// Issue 为用户签发访问令牌与刷新令牌。
func (m *Manager) Issue(user repository.User) (TokenPair, error) {
	access, err := m.sign(user, TokenTypeAccess, m.accessTTL)
	if err != nil {
		return TokenPair{}, err
	}
	refresh, err := m.sign(user, TokenTypeRefresh, m.refreshTTL)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int64(m.accessTTL.Seconds()),
	}, nil
}

func (m *Manager) sign(user repository.User, tokenType string, ttl time.Duration) (string, error) {
	jti, err := randomID()
	if err != nil {
		return "", err
	}
	now := time.Now()
	claims := Claims{
		UserID:       user.ID,
		Role:         user.Role,
		TokenVersion: user.TokenVersion,
		Type:         tokenType,
		JTI:          jti,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(user.ID, 10),
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Parse 校验签名、有效期与令牌类型。
func (m *Manager) Parse(raw, expectedType string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(raw, &Claims{}, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.Type != expectedType {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// Logout 将访问令牌 jti 写入黑名单，TTL 等于剩余有效期。
func (m *Manager) Logout(ctx context.Context, claims *Claims) error {
	if m.cache == nil || claims.JTI == "" {
		return nil
	}
	ttl := time.Until(claims.ExpiresAt.Time)
	if ttl <= 0 {
		return nil
	}
	return m.cache.Set(ctx, "auth:blacklist:"+claims.JTI, "1", ttl).Err()
}

// Blacklisted 判断 jti 是否已登出。
func (m *Manager) Blacklisted(ctx context.Context, jti string) bool {
	if m.cache == nil || jti == "" {
		return false
	}
	value, err := m.cache.Exists(ctx, "auth:blacklist:"+jti).Result()
	return err == nil && value > 0
}

func randomID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}
