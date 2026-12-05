// Package server exposes the local configuration API, overlay WebSocket and embedded UI.
package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/config"
)

type Server struct {
	app       *app.App
	logger    *slog.Logger
	handler   http.Handler
	http      *http.Server
	listener  net.Listener
	tlsConfig *tls.Config
	proxy     proxyResolver
	assets    fs.FS
	demoIndex atomic.Uint64
}

// New builds the HTTP server. assets must be rooted at the built web UI
// directory (index.html, assets/, favicon.svg).
func New(application *app.App, logger *slog.Logger, assets fs.FS) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		app:    application,
		logger: logger,
		proxy:  newProxyResolver(application.Config().Server.TrustedProxies),
		assets: assets,
	}
	s.handler = s.routes()
	return s
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/config", s.handleGetConfig)
	mux.HandleFunc("PUT /api/config", s.handlePutConfig)
	mux.HandleFunc("GET /api/diagnostics", s.handleDiagnostics)
	mux.HandleFunc("GET /api/mappings", s.handleListMappings)
	mux.HandleFunc("PATCH /api/mappings/{id}", s.handleUpdateMapping)
	mux.HandleFunc("DELETE /api/mappings/{id}", s.handleDeleteMapping)
	mux.HandleFunc("POST /api/sources/{id}/restart", s.handleRestartSource)
	mux.HandleFunc("POST /api/sources/kuaishou/companion/open", s.handleOpenKuaishouCompanion)
	mux.HandleFunc("POST /api/consumers/osc/test", s.handleOSCTest)
	mux.HandleFunc("POST /api/consumers/webhook/test", s.handleWebhookTest)
	mux.HandleFunc("POST /api/demo/event", s.handleDemoEvent)
	mux.HandleFunc("POST /api/browser/login", s.handleBrowserLogin)
	mux.HandleFunc("POST /api/gifts/refresh", s.handleRefreshGiftCatalog)
	mux.HandleFunc("GET /ws", s.handleWebSocket)
	mux.HandleFunc("GET /overlay/", s.serveIndex)
	mux.HandleFunc("GET /overlay", s.serveIndex)
	mux.HandleFunc("GET /assets/", s.serveAsset)
	mux.HandleFunc("GET /favicon.svg", s.serveAsset)
	mux.HandleFunc("GET /{$}", s.serveIndex)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "接口不存在")
	})
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &accessWriter{ResponseWriter: w}
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("HTTP 处理异常", "error", recovered, "path", r.URL.Path)
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeError(recorder, http.StatusInternalServerError, "internal", "服务暂时不可用，请稍后重试")
				}
			}
			s.logAccess(r, recorder, time.Since(start))
		}()
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" && !sameOriginHost(origin, r.Host) {
				writeError(recorder, http.StatusForbidden, "origin_rejected", "请求来源未被允许")
				return
			}
		}
		recorder.Header().Set("X-Content-Type-Options", "nosniff")
		recorder.Header().Set("Referrer-Policy", "same-origin")
		// 弹幕层会被第三方页面通过 iframe 嵌入，因此不限制来源；控制台仍只允许同源嵌入。
		if !isOverlayPath(r.URL.Path) {
			recorder.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" {
			recorder.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(recorder, r)
	})
}

// logAccess writes one info record per request. The direct peer address is
// always reported; when that peer is a configured trusted reverse proxy, the
// forwarded address from a common header is reported as client_ip and via.
// These values are informational only and never affect access control.
func (s *Server) logAccess(r *http.Request, recorder *accessWriter, elapsed time.Duration) {
	direct := remoteIP(r)
	client := direct
	via := ""
	if forwarded, header := s.proxy.clientIP(r); forwarded != nil {
		client = forwarded
		via = header
	}
	args := []any{
		"method", r.Method,
		"path", r.URL.Path,
		"status", recorder.statusCode(),
		"bytes", recorder.bytes,
		"duration_ms", elapsed.Milliseconds(),
		"host", r.Host,
		"remote_ip", ipText(direct),
		"client_ip", ipText(client),
	}
	if via != "" {
		args = append(args, "via", via)
	}
	s.logger.Info("HTTP 访问", args...)
}

func ipText(ip net.IP) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}

func (s *Server) Listen() (string, error) {
	cfg := s.app.Config()
	var tlsConfig *tls.Config
	if cfg.Server.HTTPS {
		certificate, err := tls.X509KeyPair([]byte(cfg.Server.TLSCertPEM), []byte(cfg.Server.TLSKeyPEM))
		if err != nil {
			return "", fmt.Errorf("无法启用 HTTPS：证书和私钥无法读取；请重新导入 PEM 格式、未加密的证书和私钥后重启")
		}
		tlsConfig = &tls.Config{
			Certificates: []tls.Certificate{certificate},
			MinVersion:   tls.VersionTLS12,
		}
	}
	address := net.JoinHostPort(cfg.Server.Host, fmt.Sprintf("%d", cfg.Server.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return "", fmt.Errorf("无法监听 %s：%v；请关闭占用该端口的程序，或修改网页端口", address, err)
	}
	s.listener = listener
	s.proxy = newProxyResolver(cfg.Server.TrustedProxies)
	s.http = &http.Server{
		Handler:           s.handler,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      3 * time.Minute,
		IdleTimeout:       70 * time.Second,
	}
	s.tlsConfig = tlsConfig
	baseURL := cfg.BaseURL()
	args := []any{"url", baseURL, "listen", listener.Addr().String(), "https", cfg.Server.HTTPS}
	if cfg.Server.HTTPS {
		if domains := config.CertificateDomains(cfg.Server.TLSCertPEM); len(domains) > 0 {
			args = append(args, "certificate_domains", strings.Join(domains, ","))
		}
	}
	s.logger.Info("HTTP 服务已启动", args...)
	return baseURL, nil
}

func (s *Server) Serve() error {
	if s.listener == nil {
		return errors.New("服务器尚未监听")
	}
	var err error
	if s.tlsConfig != nil {
		err = s.http.ServeTLS(s.listener, "", "")
	} else {
		err = s.http.Serve(s.listener)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.http == nil {
		return nil
	}
	return s.http.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now()})
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	s.app.WebConsumer().ServeWS(w, r)
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	entry := "index.html"
	if isOverlayPath(r.URL.Path) {
		entry = "overlay.html"
	}
	data, err := fs.ReadFile(s.assets, entry)
	if err != nil {
		writePlain(w, http.StatusServiceUnavailable, "前端资源尚未构建，请运行构建脚本后重启。")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' ws: wss:; font-src 'self' data:")
	_, _ = w.Write(data)
}

func (s *Server) serveAsset(w http.ResponseWriter, r *http.Request) {
	http.FileServer(http.FS(s.assets)).ServeHTTP(w, r)
}

// isOverlayPath reports whether path is served by the overlay entry, which is
// meant to be embedded in frames owned by other origins.
func isOverlayPath(path string) bool {
	return path == "/overlay" || strings.HasPrefix(path, "/overlay/")
}

func sameOriginHost(origin, host string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	for _, prefix := range []string{"http://", "https://"} {
		origin = strings.TrimPrefix(origin, prefix)
	}
	origin = strings.TrimSuffix(origin, "/")
	return strings.EqualFold(origin, host)
}

func readJSON(w http.ResponseWriter, r *http.Request, target any, limit int64) error {
	if limit <= 0 {
		limit = 2 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求包含多余内容")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writePlain(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(message))
}
