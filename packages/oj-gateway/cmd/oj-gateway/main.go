// oj-gateway 是独立接入层：静态资源、路由、traceId、开发/测试后端分流、
// 基础设施级限流与 WebSocket 协议升级转发的骨架。
//
// M0 只实现路由与 traceId；令牌签名预检、限流在 M2 接入。
// 网关不访问业务库，不做角色/业务权限判断。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var traceIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type config struct {
	port        string
	env         string
	defaultName string
	upstreams   map[string]*url.URL
	webDist     string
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
	}
	for name, target := range cfg.upstreams {
		gateway.proxies[name] = newProxy(target)
	}

	server := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           gateway.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("oj-gateway listening on :%s (env=%s, default=%s)", cfg.port, cfg.env, cfg.defaultName)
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

type gateway struct {
	cfg     config
	proxies map[string]*httputil.ReverseProxy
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
		writeGatewayError(w, r, "未配置后端目标")
		return
	}
	proxy.ServeHTTP(w, r)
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
		writeGatewayError(w, r, "后端服务暂不可用")
	}
	return proxy
}

func writeGatewayError(w http.ResponseWriter, r *http.Request, message string) {
	traceID, _ := r.Context().Value(traceContextKey{}).(string)
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"code":    90001,
		"message": message,
		"data":    nil,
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
		cleaned := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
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
