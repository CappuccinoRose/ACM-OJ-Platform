// oj-gateway 是独立接入层：静态资源、路由、traceId、开发/测试后端分流、
// 基础设施级限流与 WebSocket 协议升级转发。
//
// 网关只做令牌签名/有效期预检与 IP 级限流，不访问业务库，不做角色与业务权限判断；
// 后端仍必须独立校验 JWT、token_version 与用户状态。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var traceIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type config struct {
	port        string
	env         string
	defaultName string
	upstreams   map[string]*url.URL
	webDist     string
	jwtSecret   string
	rateRPS     float64
	rateBurst   float64
}

type traceContextKey struct{}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("gateway config: %v", err)
	}

	gateway := &gateway{
		cfg:     cfg,
		proxies: make(map[string]*httputil.ReverseProxy, len(cfg.upstreams)),
		limiter: newIPLimiter(cfg.rateRPS, cfg.rateBurst),
	}
	for name, target := range cfg.upstreams {
		gateway.proxies[name] = newProxy(target)
	}

	server := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           gateway.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("oj-gateway listening on :%s (env=%s, default=%s, rate=%.0f/s)", cfg.port, cfg.env, cfg.defaultName, cfg.rateRPS)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("gateway serve: %v", err)
	}
}

func loadConfig() (config, error) {
	cfg := config{
		port:        envOr("PORT", "8080"),
		env:         envOr("OJ_ENV", "dev"),
		defaultName: envOr("BACKEND_TARGET", "go"),
		upstreams:   map[string]*url.URL{},
		webDist:     envOr("OJ_WEB_DIST", ""),
		jwtSecret:   envOr("JWT_SECRET", ""),
		rateRPS:     envFloat("GATEWAY_RATE_LIMIT_RPS", 200),
		rateBurst:   envFloat("GATEWAY_RATE_LIMIT_BURST", 400),
	}

	targets := map[string]string{
		"go":      envOr("OJ_BACKEND_GO_URL", "http://127.0.0.1:8081"),
		"spring":  envOr("OJ_BACKEND_SPRING_URL", "http://127.0.0.1:8082"),
		"fastapi": envOr("OJ_BACKEND_FASTAPI_URL", "http://127.0.0.1:8083"),
	}
	for name, raw := range targets {
		parsed, err := url.Parse(raw)
		if err != nil {
			return config{}, err
		}
		cfg.upstreams[name] = parsed
	}
	if _, ok := cfg.upstreams[cfg.defaultName]; !ok {
		return config{}, &configError{"BACKEND_TARGET 必须是 go/spring/fastapi 之一"}
	}
	if cfg.rateRPS <= 0 {
		cfg.rateRPS = 200
	}
	if cfg.rateBurst < cfg.rateRPS {
		cfg.rateBurst = cfg.rateRPS * 2
	}
	return cfg, nil
}

type configError struct{ message string }

func (e *configError) Error() string { return e.message }

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envFloat(key string, fallback float64) float64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return value
}

type gateway struct {
	cfg     config
	proxies map[string]*httputil.ReverseProxy
	limiter *ipLimiter
}

func (g *gateway) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "oj-gateway"})
	})
	mux.HandleFunc("/api/", g.handleAPI)
	if g.cfg.webDist != "" {
		mux.Handle("/", spaHandler(g.cfg.webDist))
	}
	return g.withTraceID(mux)
}

// withTraceID 生成或透传 32 位十六进制 traceId，供后端与日志贯穿。
func (g *gateway) withTraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Trace-Id")
		if !traceIDPattern.MatchString(traceID) {
			traceID = newTraceID()
		}
		r.Header.Set("X-Trace-Id", traceID)
		w.Header().Set("X-Trace-Id", traceID)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), traceContextKey{}, traceID)))
	})
}

func (g *gateway) handleAPI(w http.ResponseWriter, r *http.Request) {
	// 不信任客户端身份头；网关只负责剥离，后端仍必须独立校验 JWT。
	r.Header.Del("X-User-Id")
	r.Header.Del("X-User-Role")

	if !g.limiter.Allow(clientIP(r)) {
		writeAPIError(w, r, http.StatusTooManyRequests, 10004, "请求过于频繁", map[string]any{"retryAfterMs": 1000})
		return
	}
	if !g.precheckToken(w, r) {
		return
	}

	targetName := g.cfg.defaultName
	if g.cfg.env != "prod" {
		if requested := r.Header.Get("X-OJ-Backend"); requested != "" {
			if _, ok := g.proxies[requested]; ok {
				targetName = requested
			}
		}
	}
	r.Header.Del("X-OJ-Backend")

	proxy, ok := g.proxies[targetName]
	if !ok {
		writeAPIError(w, r, http.StatusServiceUnavailable, 40001, "未配置后端目标", nil)
		return
	}
	proxy.ServeHTTP(w, r)
}

// precheckToken 只校验签名与 exp；没有 Authorization 时交由后端按接口鉴权处理。
func (g *gateway) precheckToken(w http.ResponseWriter, r *http.Request) bool {
	if g.cfg.jwtSecret == "" || isAnonymousEndpoint(r) {
		return true
	}
	header := r.Header.Get("Authorization")
	if header == "" {
		return true
	}
	if !strings.HasPrefix(header, "Bearer ") {
		writeAPIError(w, r, http.StatusUnauthorized, 20001, "未登录或令牌过期", nil)
		return false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	token, err := jwt.Parse(raw, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(g.cfg.jwtSecret), nil
	}, jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		writeAPIError(w, r, http.StatusUnauthorized, 20001, "未登录或令牌过期", nil)
		return false
	}
	return true
}

func isAnonymousEndpoint(r *http.Request) bool {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/register":
		return true
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
		return true
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/refresh":
		return true
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/ws":
		return true
	default:
		return false
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

type ipBucket struct {
	tokens float64
	last   time.Time
}

type ipLimiter struct {
	mu      sync.Mutex
	entries map[string]*ipBucket
	rate    float64
	burst   float64
	calls   uint64
}

func newIPLimiter(rate, burst float64) *ipLimiter {
	return &ipLimiter{entries: make(map[string]*ipBucket), rate: rate, burst: burst}
}

// Allow 使用令牌桶做 IP 级基础设施限流；与业务提交限流相互独立。
func (l *ipLimiter) Allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.calls%4096 == 0 {
		for key, entry := range l.entries {
			if now.Sub(entry.last) > 10*time.Minute {
				delete(l.entries, key)
			}
		}
	}
	entry, ok := l.entries[ip]
	if !ok {
		entry = &ipBucket{tokens: l.burst, last: now}
		l.entries[ip] = entry
	}
	entry.tokens += now.Sub(entry.last).Seconds() * l.rate
	if entry.tokens > l.burst {
		entry.tokens = l.burst
	}
	entry.last = now
	if entry.tokens < 1 {
		return false
	}
	entry.tokens--
	return true
}

func newProxy(target *url.URL) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		originalDirector(r)
		r.Host = target.Host
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("gateway upstream error: target=%s err=%v", target, err)
		writeAPIError(w, r, http.StatusServiceUnavailable, 40001, "后端服务暂不可用", nil)
	}
	return proxy
}

func writeAPIError(w http.ResponseWriter, r *http.Request, status, code int, message string, data any) {
	traceID, _ := r.Context().Value(traceContextKey{}).(string)
	writeJSON(w, status, map[string]any{
		"code":    code,
		"message": message,
		"data":    data,
		"traceId": traceID,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func newTraceID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return strings.Repeat("0", 32)
	}
	return hex.EncodeToString(buffer)
}

// spaHandler 托管前端 dist；非静态资源路径回退 index.html，支持 SPA 路由。
func spaHandler(root string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleaned := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleaned == "." || cleaned == "" {
			cleaned = "index.html"
		}
		candidate := filepath.Join(root, cleaned)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			http.ServeFile(w, r, candidate)
			return
		}
		http.ServeFile(w, r, filepath.Join(root, "index.html"))
	})
}
