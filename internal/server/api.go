package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/consumer/dglab"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/firewall"
	"github.com/ohmykreee/live-rechat/internal/source/demo"
	"github.com/ohmykreee/live-rechat/internal/store"
	"github.com/ohmykreee/live-rechat/internal/version"
)

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	cfg := s.app.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"time":            time.Now(),
		"version":         version.Version,
		"version_display": version.Display(),
		"channel":         version.Channel,
		"commit":          version.Commit,
		"uptime_seconds":  int64(s.app.Uptime().Seconds()),
		"sources":         s.app.SourceStatuses(),
		"engine":          s.app.EngineStats(),
		"web":             s.app.WebConsumer().Status(),
		"osc":             s.app.OSC().Snapshot(),
		"vts":             s.app.VTS().Snapshot(),
		"dglab":           s.app.DGLab().Snapshot(),
		"webhook":         s.app.Webhook().Snapshot(),
		"update":          s.app.UpdateStatus(),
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
			"firewall_fix":   firewall.Available(),
		},
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"config":  s.app.Config().MaskSecrets(),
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
		s.logger.Warn("config save failed: bad json", args...)
		writeError(w, http.StatusBadRequest, "bad_json", message)
		return
	}
	applied, restart, err := s.app.UpdateConfigWithSnapshot(body.Config)
	if err != nil {
		s.logger.Warn("config save failed: validation", "error", err)
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": restart,
		"config":           applied.MaskSecrets(),
	})
}

func (s *Server) handlePatchConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config json.RawMessage `json:"config"`
	}
	if err := readJSON(w, r, &body, 2<<20); err != nil {
		field, message := describeConfigDecodeError(err)
		args := []any{"error", err}
		if field != "" {
			args = append(args, "field", field)
		}
		s.logger.Warn("config patch failed: bad json", args...)
		writeError(w, http.StatusBadRequest, "bad_json", message)
		return
	}
	trimmed := strings.TrimSpace(string(body.Config))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		s.logger.Warn("config patch failed: config is not an object")
		writeError(w, http.StatusBadRequest, "bad_json", "config must be a JSON object, refresh the page and try again")
		return
	}
	applied, restart, err := s.app.PatchConfig([]byte(trimmed))
	if err != nil && isConfigDecodeError(err) {
		field, message := describeConfigDecodeError(err)
		args := []any{"error", err}
		if field != "" {
			args = append(args, "field", field)
		}
		s.logger.Warn("config patch failed: bad json", args...)
		writeError(w, http.StatusBadRequest, "bad_json", message)
		return
	}
	if err != nil {
		s.logger.Warn("config patch failed: validation", "error", err)
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": restart,
		"config":           applied.MaskSecrets(),
	})
}

func isConfigDecodeError(err error) bool {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return true
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return true
	}
	return err.Error() == "config patch must be a JSON object" ||
		strings.HasPrefix(err.Error(), "json: unknown field ")
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, _ *http.Request) {
	response := struct {
		app.Diagnostics
		AvatarCache avatarCacheStats `json:"avatar_cache"`
	}{Diagnostics: s.app.Diagnostics()}
	if s.avatars != nil && s.avatars.cache != nil {
		response.AvatarCache = s.avatars.cache.stats()
	}
	writeJSON(w, http.StatusOK, response)
}

// handleCheckUpdate refreshes the newest GitHub release status on demand.
func (s *Server) handleCheckUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.app.RefreshUpdate(r.Context()))
}

func (s *Server) handleListMappings(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	platform := strings.TrimSpace(query.Get("platform"))
	if platform != "" && !validPlatform(platform) {
		writeError(w, http.StatusBadRequest, "invalid_platform", "invalid platform parameter")
		return
	}
	kind := strings.TrimSpace(query.Get("kind"))
	if kind != "" && !domain.Kind(kind).Valid() {
		writeError(w, http.StatusBadRequest, "invalid_kind", "invalid message kind parameter")
		return
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	if limit <= 0 || limit > 500 {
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
		s.logger.Error("mapping list failed", "error", err)
		writeError(w, http.StatusInternalServerError, "mapping_list_failed", "cannot list message styles right now, try again later")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": limit, "offset": offset,
	})
}

func (s *Server) handleMappingStats(w http.ResponseWriter, r *http.Request) {
	kinds, total, err := s.app.Repo().KindStats(r.Context())
	if err != nil {
		s.logger.Error("mapping stats failed", "error", err)
		writeError(w, http.StatusInternalServerError, "mapping_stats_failed", "cannot read message style counts right now, try again later")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kinds": kinds, "total": total})
}

// handleClearQueue empties the matched message queue right away and notifies
// consumers to drop their pending queues. The web consumer also resets its
// history, present list and room metrics, and refreshes connected overlays with
// the same reset frame that a filter change uses plus an empty presence frame.
func (s *Server) handleClearQueue(w http.ResponseWriter, _ *http.Request) {
	cleared := s.app.ClearQueue()
	s.logger.Info("message queue cleared", "entries", cleared)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleared": cleared})
}

func (s *Server) handleUpdateMapping(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "missing message style id")
		return
	}
	var body struct {
		Name         string `json:"name"`
		Color        string `json:"color"`
		TextTemplate string `json:"text_template"`
	}
	if err := readJSON(w, r, &body, 64<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid message style body")
		return
	}
	updated, token, err := s.app.UpdateMapping(r.Context(), id, body.Name, body.Color, body.TextTemplate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mapping_update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mapping": updated, "undo": token})
}

func (s *Server) handleDeleteMapping(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "missing message style id")
		return
	}
	token, err := s.app.DeleteMapping(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mapping_delete_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "undo": token})
}

func (s *Server) handleBatchUpdateMappings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs   []string `json:"ids"`
		Name  *string  `json:"name"`
		Color *string  `json:"color"`
	}
	if err := readJSON(w, r, &body, 256<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid message style body")
		return
	}
	ids, err := uniqueMappingIDs(body.IDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ids", err.Error())
		return
	}
	updated, token, err := s.app.UpdateMappings(r.Context(), ids, body.Name, body.Color)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mapping_update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": updated, "undo": token})
}

func (s *Server) handleBatchDeleteMappings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := readJSON(w, r, &body, 256<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid message style body")
		return
	}
	ids, err := uniqueMappingIDs(body.IDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ids", err.Error())
		return
	}
	deleted, token, err := s.app.DeleteMappings(r.Context(), ids)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mapping_delete_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted, "undo": token})
}

func (s *Server) handleImportMappings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mappings []domain.Mapping `json:"mappings"`
	}
	if err := readJSON(w, r, &body, 16<<20); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid message style import body")
		return
	}
	created, updated, token, err := s.app.ImportMappings(r.Context(), body.Mappings)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mapping_import_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "created": created, "updated": updated, "undo": token})
}

// handleUndo reverts the newest mapping write. The token proves that the toast
// asking for the undo belongs to the current slot; an older token is rejected
// instead of undoing a different, newer change.
func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid undo request body")
		return
	}
	body.Token = strings.TrimSpace(body.Token)
	if body.Token == "" {
		writeError(w, http.StatusBadRequest, "missing_token", "missing undo token")
		return
	}
	result, err := s.app.UndoLast(r.Context(), body.Token)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrUndoExpired):
			writeError(w, http.StatusGone, "undo_expired", "the 5-second undo window has passed; the change is kept")
		case errors.Is(err, app.ErrUndoUnavailable):
			writeError(w, http.StatusGone, "undo_unavailable", "there is nothing to undo; the change may already be undone or the program restarted")
		case errors.Is(err, app.ErrUndoSuperseded):
			writeError(w, http.StatusConflict, "undo_superseded", "a newer database change replaced this undo; only the latest change can be undone")
		case errors.Is(err, app.ErrUndoConflict):
			writeError(w, http.StatusConflict, "undo_conflict", "the data changed after this action, so undo was skipped to protect the database; reload and edit again")
		default:
			s.logger.Error("undo failed", "error", err)
			writeError(w, http.StatusInternalServerError, "undo_failed", "cannot undo right now; try again later")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"operation": result.Operation,
		"restored":  result.Restored,
		"deleted":   result.Deleted,
	})
}

func uniqueMappingIDs(raw []string) ([]string, error) {
	ids := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, errors.New("message style id is empty")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New("select at least one message style")
	}
	return ids, nil
}

func (s *Server) handleRestartSource(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !validPlatform(id) {
		writeError(w, http.StatusNotFound, "source_not_found", "platform not found")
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
		writeError(w, http.StatusBadRequest, "bad_json", "invalid test request body")
		return
	}
	if strings.TrimSpace(body.RuleID) == "" {
		writeError(w, http.StatusBadRequest, "missing_rule", "select a rule to test")
		return
	}
	if err := s.app.OSC().Test(body.RuleID); err != nil {
		writeError(w, http.StatusBadRequest, "osc_test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
}

// handleOSCParameters refreshes VRChat's avatar parameter list for the rule
// editor. The consumer decides from the saved configuration whether the list
// applies; an unavailable OSCQuery service still returns an empty list.
func (s *Server) handleOSCParameters(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	list := s.app.OSC().RefreshParameterList(ctx)
	if list.Names == nil {
		list.Names = []string{}
	}
	if list.ValueTypes == nil {
		list.ValueTypes = map[string]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"parameters":      list.Names,
		"parameter_types": list.ValueTypes,
	})
}

func (s *Server) handleVTSConnect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	cfg, err := s.app.ConnectVTS(ctx)
	if err != nil {
		writeError(w, http.StatusBadRequest, "vts_connect_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verified": true, "config": cfg.MaskSecrets()})
}

func (s *Server) handleVTSForget(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.app.ForgetVTSVerification()
	if err != nil {
		writeError(w, http.StatusBadRequest, "vts_forget_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": cfg.MaskSecrets()})
}

func (s *Server) handleVTSRefresh(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.app.VTS().Refresh(ctx); err != nil {
		writeError(w, http.StatusBadRequest, "vts_refresh_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleVTSTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleID string `json:"rule_id"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid test request body")
		return
	}
	if strings.TrimSpace(body.RuleID) == "" {
		writeError(w, http.StatusBadRequest, "missing_rule", "select a rule to test")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.app.VTS().Test(ctx, body.RuleID); err != nil {
		writeError(w, http.StatusBadRequest, "vts_test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
}

func (s *Server) handleDGLabRefresh(w http.ResponseWriter, r *http.Request) {
	clients := s.app.DGLab().RefreshDevices()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "clients": clients})
}

func (s *Server) handleDGLabTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleID string `json:"rule_id"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid test request body")
		return
	}
	if strings.TrimSpace(body.RuleID) == "" {
		writeError(w, http.StatusBadRequest, "missing_rule", "select a rule to test")
		return
	}
	if err := s.app.DGLab().Test(body.RuleID); err != nil {
		writeError(w, http.StatusBadRequest, "dglab_test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
}

// handleDGLabWaveformPreview parses one uploaded .pulse text with the same
// code used to compile rules, so the dialog and the device output cannot
// disagree about the waveform.
func (s *Server) handleDGLabWaveformPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text     string `json:"text"`
		Waveform string `json:"waveform"`
	}
	limit := int64(dglab.MaxBytes) + (64 << 10)
	if err := readJSON(w, r, &body, limit); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid waveform preview request body")
		return
	}
	if id := strings.ToLower(strings.TrimSpace(body.Waveform)); id != "" {
		preview, ok := dglab.PreviewPreset(id)
		if !ok {
			writeError(w, http.StatusBadRequest, "dglab_waveform_unknown", "unknown built-in waveform")
			return
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, "missing_waveform", "choose a built-in waveform or paste a .pulse file first")
		return
	}
	waveform, err := dglab.ParseWaveform(text)
	if err != nil {
		writeError(w, http.StatusBadRequest, "dglab_waveform_invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, waveform.Preview())
}

// handleDGLabPairing returns pairing links the phone can reach. The address
// uses the current listener, so a saved port change is visible only after the
// restart that applies it.
func (s *Server) handleDGLabPairing(w http.ResponseWriter, _ *http.Request) {
	cfg := s.app.Config()
	port := cfg.Server.Port
	loopback := config.HostIsLoopback(cfg.Server.Host)
	if current, currentLoopback, err := s.listenPort(); err == nil {
		port = current
		loopback = currentLoopback
	}
	scheme := "ws"
	if cfg.Server.HTTPS {
		scheme = "wss"
	}
	targetID := s.app.DGLab().TargetID()
	hosts := pairingHosts(cfg, loopback)
	urls := make([]string, 0, len(hosts))
	for _, host := range hosts {
		urls = append(urls, fmt.Sprintf("%s://%s/dglab?tid=%s", scheme, net.JoinHostPort(host, strconv.Itoa(port)), targetID))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"target_id": targetID,
		"urls":      urls,
		"loopback":  loopback,
		"https":     cfg.Server.HTTPS,
	})
}

// pairingHosts lists addresses a phone on the same network can dial. It only
// uses hosts the backend already knows: the DNS names in the active HTTPS
// certificate, then the configured IPv4 listener or the machine's interface
// IPv4 addresses. The request Host is never used, so a reverse proxy domain
// cannot leak into a pairing link that would not reach this listener. IPv6 is
// intentionally omitted: the link is meant for a plain home network.
func pairingHosts(cfg config.Config, loopback bool) []string {
	seen := map[string]bool{}
	hosts := make([]string, 0, 4)
	add := func(host string) {
		host = strings.TrimSpace(host)
		key := strings.ToLower(host)
		if host == "" || seen[key] {
			return
		}
		seen[key] = true
		hosts = append(hosts, host)
	}
	if loopback {
		add("127.0.0.1")
		return hosts
	}
	if cfg.Server.HTTPS {
		if certPEM, _, err := cfg.TLSMaterial(); err == nil && len(certPEM) > 0 {
			for _, domain := range config.CertificateDomains(string(certPEM)) {
				add(domain)
			}
		}
	}
	for _, host := range boundIPv4Hosts(cfg.Server.Host) {
		add(host)
	}
	if len(hosts) == 0 {
		add("127.0.0.1")
	}
	return hosts
}

// boundIPv4Hosts returns the IPv4 addresses the server can be reached on
// without asking the browser: a specific IPv4 listener is used as-is, while a
// wildcard listener enumerates the machine's interface addresses.
func boundIPv4Hosts(bindHost string) []string {
	host := strings.TrimSpace(bindHost)
	if host != "" && !strings.EqualFold(host, "localhost") {
		if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
			if v4 := ip.To4(); v4 != nil {
				return []string{v4.String()}
			}
			return nil
		}
	}
	return interfaceIPv4Hosts()
}

func interfaceIPv4Hosts() []string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	hosts := make([]string, 0, len(addresses))
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		ip := network.IP.To4()
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		hosts = append(hosts, ip.String())
	}
	sort.Strings(hosts)
	return hosts
}

func (s *Server) handleWebhookTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleID string `json:"rule_id"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid test request body")
		return
	}
	if strings.TrimSpace(body.RuleID) == "" {
		writeError(w, http.StatusBadRequest, "missing_rule", "select a rule to test")
		return
	}
	if err := s.app.Webhook().Test(body.RuleID); err != nil {
		writeError(w, http.StatusBadRequest, "webhook_test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
}

// handleFirewallFix opens the port the server is currently listening on
// through a temporary, session-scoped firewall rule. It refuses to run when the
// listener is loopback-only, where opening a firewall port would have no effect.
func (s *Server) handleFirewallFix(w http.ResponseWriter, r *http.Request) {
	if !requestIsLocal(r) {
		writeError(w, http.StatusForbidden, "firewall_local_only", "start the firewall fix from this computer; open the console on the host and try again")
		return
	}
	port, loopback, err := s.listenPort()
	if err != nil {
		writeError(w, http.StatusBadRequest, "not_listening", "the web server is not listening yet; wait a moment and try again")
		return
	}
	if loopback {
		writeError(w, http.StatusBadRequest, "loopback_only", "the web server is only listening on this computer; change the web listen address to 0.0.0.0 or a LAN address, restart, and try again")
		return
	}
	result, err := s.app.OpenFirewallPort(r.Context(), port)
	if err != nil {
		switch {
		case errors.Is(err, firewall.ErrCancelled):
			writeError(w, http.StatusBadRequest, "firewall_cancelled", "administrator permission was not granted; approve the prompt and try again")
		case errors.Is(err, firewall.ErrUnsupported):
			writeError(w, http.StatusBadRequest, "firewall_unsupported", "temporary firewall rules are not available on this system; open the port manually in the system firewall")
		default:
			s.logger.Warn("firewall fix failed", "port", port, "error", err)
			writeError(w, http.StatusInternalServerError, "firewall_fix_failed", fmt.Sprintf("cannot open the firewall port: %v; allow live-rechat manually in Windows Firewall if the problem continues", err))
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "port": result.Port})
}

func (s *Server) handleRefreshGiftCatalog(w http.ResponseWriter, r *http.Request) {
	result, err := s.app.RefreshGiftCatalog(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, "gift_refresh_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        len(result.Failures) == 0,
		"platforms": result.Platforms,
		"failures":  result.Failures,
	})
}

func (s *Server) handleDemoEvent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index *int `json:"index"`
	}
	if r.Body != nil {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				writeError(w, http.StatusBadRequest, "bad_json", "invalid test message body")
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
		writeError(w, http.StatusBadRequest, "bad_json", "invalid login request body")
		return
	}
	body.Platform = strings.TrimSpace(body.Platform)
	if body.Platform != "bilibili" && body.Platform != "kuaishou" && body.Platform != "acfun" {
		writeError(w, http.StatusBadRequest, "invalid_platform", "select a platform to log in to")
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
			return "", "invalid config body, refresh the page and try again"
		}
		return field, fmt.Sprintf("config field %s has the wrong type: expected %s, got %s", field, typeErr.Type, typeErr.Value)
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return "", "config body is not valid json, refresh the page and try again"
	}
	if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		name = strings.Trim(name, `"`)
		return name, fmt.Sprintf("config contains an unrecognized field \"%s\", refresh the page and try again", name)
	}
	return "", "invalid config body, refresh the page and try again"
}
