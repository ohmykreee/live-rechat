package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source/demo"
	"github.com/ohmykreee/live-rechat/internal/store"
	"github.com/ohmykreee/live-rechat/internal/version"
)

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	cfg := s.app.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"time":           time.Now(),
		"version":        version.Version,
		"commit":         version.Commit,
		"uptime_seconds": int64(s.app.Uptime().Seconds()),
		"sources":        s.app.SourceStatuses(),
		"engine":         s.app.EngineStats(),
		"web":            s.app.WebConsumer().Status(),
		"osc":            s.app.OSC().Snapshot(),
		"webhook":        s.app.Webhook().Snapshot(),
		"server": map[string]any{
			"host":           cfg.Server.Host,
			"port":           cfg.Server.Port,
			"https":          cfg.Server.HTTPS,
			"loglevel":       cfg.App.LogLevel,
			"config_path":    s.app.RuntimeInfo().ConfigPath,
			"database_path":  s.app.RuntimeInfo().DatabasePath,
			"data_dir":       s.app.RuntimeInfo().DataDir,
			"overrides":      s.app.RuntimeInfo().Overrides,
			"started_config": cfg.SchemaVersion,
		},
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"config":  s.app.Config(),
		"runtime": s.app.RuntimeInfo(),
	})
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config config.Config `json:"config"`
	}
	if err := readJSON(w, r, &body, 2<<20); err != nil {
		field, message := describeConfigDecodeError(err)
		args := []any{"error", err}
		if field != "" {
			args = append(args, "field", field)
		}
		s.logger.Warn("保存配置失败：内容无法解析", args...)
		writeError(w, http.StatusBadRequest, "bad_json", message)
		return
	}
	restart, err := s.app.UpdateConfig(body.Config)
	if err != nil {
		s.logger.Warn("保存配置失败：配置校验未通过", "error", err)
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": restart,
		"config":           s.app.Config(),
	})
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.app.Diagnostics())
}

func (s *Server) handleListMappings(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	platform := strings.TrimSpace(query.Get("platform"))
	if platform != "" && !validPlatform(platform) {
		writeError(w, http.StatusBadRequest, "invalid_platform", "平台参数无效")
		return
	}
	kind := strings.TrimSpace(query.Get("kind"))
	if kind != "" && !domain.Kind(kind).Valid() {
		writeError(w, http.StatusBadRequest, "invalid_kind", "消息类型参数无效")
		return
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	filter := storeFilter(platform, kind, query.Get("q"), limit, offset)
	if query.Get("include_demo") != "true" && platform == "" {
		filter.ExcludePlatforms = []string{domain.PlatformDemo}
	}
	items, total, err := s.app.Repo().List(r.Context(), filter)
	if err != nil {
		s.logger.Error("读取映射失败", "error", err)
		writeError(w, http.StatusInternalServerError, "mapping_list_failed", "暂时无法读取消息样式，请稍后重试")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": limit, "offset": offset,
	})
}

func (s *Server) handleUpdateMapping(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "缺少消息样式编号")
		return
	}
	var body struct {
		Name         string `json:"name"`
		Color        string `json:"color"`
		TextTemplate string `json:"text_template"`
	}
	if err := readJSON(w, r, &body, 64<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "消息样式格式不正确")
		return
	}
	updated, err := s.app.Repo().UpdateMapping(r.Context(), id, body.Name, body.Color, body.TextTemplate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mapping_update_failed", err.Error())
		return
	}
	s.app.InvalidateMappings()
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteMapping(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "缺少消息样式编号")
		return
	}
	if err := s.app.Repo().DeleteMapping(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, "mapping_delete_failed", err.Error())
		return
	}
	s.app.InvalidateMappings()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRestartSource(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	switch id {
	case "bilibili", "kuaishou", "demo":
	default:
		writeError(w, http.StatusNotFound, "source_not_found", "平台不存在")
		return
	}
	s.app.RestartSource(id)
	time.Sleep(80 * time.Millisecond)
	statuses := s.app.SourceStatuses()
	for _, status := range statuses {
		if status.ID == id {
			writeJSON(w, http.StatusOK, status)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOpenKuaishouCompanion(w http.ResponseWriter, _ *http.Request) {
	executable, started, err := s.app.OpenKuaishouCompanion()
	if err != nil {
		writeError(w, http.StatusBadRequest, "companion_open_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"executable": executable,
		"started":    started,
	})
}

func (s *Server) handleOSCTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleID string `json:"rule_id"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "测试请求格式不正确")
		return
	}
	if strings.TrimSpace(body.RuleID) == "" {
		writeError(w, http.StatusBadRequest, "missing_rule", "请选择要测试的规则")
		return
	}
	if err := s.app.OSC().Test(body.RuleID); err != nil {
		writeError(w, http.StatusBadRequest, "osc_test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
}

func (s *Server) handleWebhookTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleID string `json:"rule_id"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "测试请求格式不正确")
		return
	}
	if strings.TrimSpace(body.RuleID) == "" {
		writeError(w, http.StatusBadRequest, "missing_rule", "请选择要测试的规则")
		return
	}
	if err := s.app.Webhook().Test(body.RuleID); err != nil {
		writeError(w, http.StatusBadRequest, "webhook_test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
}

func (s *Server) handleRefreshGiftCatalog(w http.ResponseWriter, r *http.Request) {
	platforms, err := s.app.RefreshGiftCatalog(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, "gift_refresh_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platforms": platforms})
}

func (s *Server) handleDemoEvent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index *int `json:"index"`
	}
	if r.Body != nil {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				writeError(w, http.StatusBadRequest, "bad_json", "测试消息参数格式不正确")
				return
			}
		}
	}
	index := int(s.demoIndex.Add(1) - 1)
	if body.Index != nil {
		index = *body.Index
	}
	if index < 0 {
		index = 0
	}
	event := demo.Sample(index)
	s.app.EmitEvent(event)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "kind": event.Kind, "platform": event.Platform})
}

func (s *Server) handleBrowserLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Platform string `json:"platform"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "登录请求格式不正确")
		return
	}
	body.Platform = strings.TrimSpace(body.Platform)
	if body.Platform != "bilibili" && body.Platform != "kuaishou" {
		writeError(w, http.StatusBadRequest, "invalid_platform", "请选择要登录的平台")
		return
	}
	if err := s.app.CaptureLogin(r.Context(), body.Platform); err != nil {
		writeError(w, http.StatusBadRequest, "login_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func validPlatform(platform string) bool {
	for _, candidate := range domain.AllPlatforms {
		if platform == candidate {
			return true
		}
	}
	return false
}

func storeFilter(platform, kind, query string, limit, offset int) store.ListFilter {
	return store.ListFilter{Platform: platform, Kind: kind, Query: query, Limit: limit, Offset: offset}
}

// describeConfigDecodeError names the config field a decode failure came from so
// the response tells the user which value to fix instead of a generic message.
func describeConfigDecodeError(err error) (field, message string) {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		field = strings.TrimPrefix(typeErr.Field, "config.")
		if field == "" {
			return "", "配置内容格式不正确，请刷新页面后重试"
		}
		return field, fmt.Sprintf("配置项 %s 的值类型不正确：需要 %s，收到 %s", field, typeErr.Type, typeErr.Value)
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return "", "配置内容不是合法的 JSON，请刷新页面后重试"
	}
	if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		name = strings.Trim(name, `"`)
		return name, fmt.Sprintf("配置里包含无法识别的字段「%s」，请刷新页面后重试", name)
	}
	return "", "配置内容格式不正确，请刷新页面后重试"
}
