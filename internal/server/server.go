// Package server exposes the local configuration API, overlay WebSocket and embedded UI.
package server

import (
	"context"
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

	"ohmykreee/live-rechat/internal/app"
	"ohmykreee/live-rechat/internal/config"
)

type Server struct {
	app       *app.App
	logger    *slog.Logger
	handler   http.Handler
	http      *http.Server
	listener  net.Listener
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
	mux.HandleFunc("POST /api/consumers/osc/test", s.handleOSCTest)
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
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("HTTP 处理异常", "error", recovered, "path", r.URL.Path)
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeError(w, http.StatusInternalServerError, "internal", "服务暂时不可用，请稍后重试")
				}
			}
		}()
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" && !sameOriginHost(origin, r.Host) {
				writeError(w, http.StatusForbidden, "origin_rejected", "请求来源未被允许")
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Listen() (string, error) {
	cfg := s.app.Config()
	address := net.JoinHostPort(cfg.Server.Host, fmt.Sprintf("%d", cfg.Server.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return "", fmt.Errorf("无法监听 %s：%v；请关闭占用该端口的程序，或修改网页端口", address, err)
	}
	s.listener = listener
	s.http = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      3 * time.Minute,
		IdleTimeout:       70 * time.Second,
	}
	urlHost := cfg.Server.Host
	if urlHost == "0.0.0.0" || urlHost == "::" || urlHost == "" {
		urlHost = "127.0.0.1"
	}
	if strings.Contains(urlHost, ":") {
		urlHost = "[" + urlHost + "]"
	}
	return fmt.Sprintf("http://%s:%d", urlHost, cfg.Server.Port), nil
}

func (s *Server) Serve() error {
	if s.listener == nil {
		return errors.New("服务器尚未监听")
	}
	err := s.http.Serve(s.listener)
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
	data, err := fs.ReadFile(s.assets, "index.html")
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

func (s *Server) configRestartRequired(next config.Config) []string {
	current := s.app.Config()
	fields := []string{}
	if current.Server.Host != next.Server.Host {
		fields = append(fields, "server.host")
	}
	if current.Server.Port != next.Server.Port {
		fields = append(fields, "server.port")
	}
	return fields
}
