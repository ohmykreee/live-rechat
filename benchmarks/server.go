package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/server"
)

type benchServer struct {
	spec     runSpec
	app      *app.App
	gen      *generatorState
	started  time.Time
	shutdown chan struct{}
}

func runChildServer(specPath string) error {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return err
	}
	var spec runSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return err
	}
	if spec.GoMaxProcs > 0 {
		runtime.GOMAXPROCS(spec.GoMaxProcs)
	}
	cfg := buildConfig(spec)
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid benchmark config: %w", err)
	}
	logger := discardLogger()
	application, err := app.New(cfg, config.Runtime{
		ConfigPath: spec.WorkDir + "/bench-config.toml", ConfigDir: spec.WorkDir,
		DataDir: spec.WorkDir, DatabasePath: spec.DBPath,
	}, logger)
	if err != nil {
		return fmt.Errorf("app.New: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	application.Start(ctx)
	service := server.New(application, logger, os.DirFS(spec.WorkDir))
	if _, err := service.Listen(); err != nil {
		application.Stop()
		return fmt.Errorf("listen: %w", err)
	}
	go func() {
		_ = service.Serve()
	}()
	bs := &benchServer{
		spec: spec, app: application, gen: &generatorState{}, started: time.Now(),
	}
	controlListener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", spec.ControlPort))
	if err != nil {
		application.Stop()
		return fmt.Errorf("control listen: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/info", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"web_url":      fmt.Sprintf("http://127.0.0.1:%d", spec.WebPort),
			"dglab_target": application.DGLab().TargetID(),
			"name":         spec.Name,
			"mappings":     spec.MappingsTotal,
			"profile":      spec.Profile,
		})
	})
	mux.HandleFunc("/state", bs.handleState)
	mux.HandleFunc("/generate", bs.handleGenerate)
	mux.HandleFunc("/web-enabled", bs.handleWebEnabled)
	mux.HandleFunc("/shutdown", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"ok": true})
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		go func() {
			time.Sleep(20 * time.Millisecond)
			bs.shutdown <- struct{}{}
		}()
	})
	bs.shutdown = make(chan struct{}, 1)
	control := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		_ = control.Serve(controlListener)
	}()
	// This is the only stdout emitted by the child. All application log output
	// is discarded, so the readiness line is unambiguous.
	fmt.Println(jsonLine("LRBENCH_READY", map[string]any{
		"pid": os.Getpid(), "name": spec.Name, "control_port": spec.ControlPort,
		"web_port": spec.WebPort, "dglab_target": application.DGLab().TargetID(),
		"mappings": spec.MappingsTotal, "gomaxprocs": runtime.GOMAXPROCS(0),
	}))
	<-bs.shutdown
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	_ = control.Shutdown(shutdownCtx)
	_ = service.Shutdown(shutdownCtx)
	shutdownCancel()
	cancel()
	application.Stop()
	return nil
}

func (bs *benchServer) handleState(w http.ResponseWriter, r *http.Request) {
	full := r.URL.Query().Get("full") == "1"
	writeJSON(w, bs.state(full))
}

func (bs *benchServer) state(full bool) state {
	running, offered, last := bs.gen.snapshot()
	out := state{
		Now:        time.Now(),
		UptimeMS:   time.Since(bs.started).Milliseconds(),
		Running:    running,
		Offered:    offered,
		LastResult: last,
		Engine:     bs.app.EngineStats(),
		OSC:        bs.app.OSC().Snapshot(),
		DGLab:      bs.app.DGLab().Snapshot(),
		Webhook:    bs.app.Webhook().Snapshot(),
		Memory:     readMemory(),
	}
	if full {
		status := bs.app.WebConsumer().Status()
		out.Web = &status
	}
	return out
}

func (bs *benchServer) handleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request genRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if request.Profile == "" {
		request.Profile = bs.spec.Profile
	}
	if err := bs.gen.start(bs.app, request); err != nil {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"ok": true})
}

func (bs *benchServer) handleWebEnabled(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	webConfig := bs.app.Config().Consumers.Web
	webConfig.Enabled = body.Enabled
	bs.app.WebConsumer().Apply(webConfig)
	writeJSON(w, map[string]any{"ok": true, "enabled": body.Enabled})
}

func writeJSON(w http.ResponseWriter, value any) {
	writeJSONStatus(w, http.StatusOK, value)
}

func writeJSONStatus(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func isConnectionRefused(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr)
}
