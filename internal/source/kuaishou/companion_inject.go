package kuaishou

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/source"
)

const companionInspectorPort = 9229

const companionInjectionExpression = `(async () => {
  const { webContents } = require("electron");
  const state = globalThis.__liveRechatCompanionInjection || (globalThis.__liveRechatCompanionInjection = { queue: [], installed: false, wcId: null, handler: null });
  const windows = webContents.getAllWebContents().filter((item) => !item.isDestroyed() && item.getType() === "window");
  const wc = windows.find((item) => (item.getURL() || "").includes("/main-window/")) ||
    windows.find((item) => (item.getTitle() || "").includes("快手直播伴侣")) || windows[0];
  if (!wc) return { ok: false, error: "companion window not found" };
  try {
    if (!wc.debugger.isAttached()) wc.debugger.attach("1.3");
    if (!state.installed || state.wcId !== wc.id || !wc.debugger.isAttached()) {
      if (state.handler) {
        try { wc.debugger.removeListener("message", state.handler); } catch (e) {}
        state.handler = null;
      }
      await wc.debugger.sendCommand("Network.enable");
      state.handler = (event, method, params) => {
        if (method !== "Network.webSocketFrameReceived") return;
        const response = params && params.response ? params.response : {};
        const request = params && params.request ? params.request : {};
        if (response.opcode !== 2 || !response.payloadData) return;
        state.queue.push({ url: request.url || "", payload: response.payloadData, ts: Date.now() });
        if (state.queue.length > 200) state.queue.splice(0, state.queue.length - 200);
      };
      wc.debugger.on("message", state.handler);
      state.installed = true;
      state.wcId = wc.id;
    }
  } catch (e) {
    return { ok: false, error: String(e && e.message ? e.message : e) };
  }
  return { ok: true, frames: state.queue.splice(0, state.queue.length) };
})()`

type companionInjectionResult struct {
	OK     bool                      `json:"ok"`
	Error  string                    `json:"error"`
	Frames []companionInjectionFrame `json:"frames"`
}

type companionInjectionFrame struct {
	URL     string `json:"url"`
	Payload string `json:"payload"`
	TS      int64  `json:"ts"`
}

type companionInspector struct {
	conn *websocket.Conn
	mu   sync.Mutex
	next int
}

func runCompanionInspector(ctx context.Context) (*companionInspector, error) {
	target, err := companionInspectorTarget(ctx)
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	header := http.Header{}
	header.Set("Origin", "http://127.0.0.1:9229")
	conn, _, err := dialer.DialContext(ctx, target, header)
	if err != nil {
		return nil, errors.New("cannot connect to the live companion injection endpoint, enable injection mode and reopen the companion")
	}
	conn.SetReadLimit(maxKuaishouPayload)
	return &companionInspector{conn: conn}, nil
}

func companionInspectorTarget(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/json/list", companionInspectorPort), nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", errors.New("live companion injection endpoint not detected, enable injection mode and reopen the companion after quitting it completely")
	}
	defer response.Body.Close()
	var targets []struct {
		Type                 string `json:"type"`
		Title                string `json:"title"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(response.Body).Decode(&targets); err != nil {
		return "", errors.New("the live companion injection endpoint returned an unexpected response")
	}
	for _, target := range targets {
		if target.Type != "node" || target.WebSocketDebuggerURL == "" {
			continue
		}
		parsed, err := url.Parse(target.WebSocketDebuggerURL)
		if err != nil || parsed.Scheme != "ws" || parsed.Port() != fmt.Sprintf("%d", companionInspectorPort) {
			continue
		}
		host := parsed.Hostname()
		if host == "127.0.0.1" || host == "localhost" || host == "::1" {
			return target.WebSocketDebuggerURL, nil
		}
	}
	return "", errors.New("no live companion injection target found, keep the companion window open")
}

func (c *companionInspector) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *companionInspector) evaluate(ctx context.Context, expression string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	id := c.next
	command := map[string]any{
		"id":     id,
		"method": "Runtime.evaluate",
		"params": map[string]any{
			"expression":            expression,
			"returnByValue":         true,
			"awaitPromise":          true,
			"includeCommandLineAPI": true,
		},
	}
	if err := c.conn.WriteJSON(command); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(10 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	for {
		_ = c.conn.SetReadDeadline(deadline)
		var message struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := c.conn.ReadJSON(&message); err != nil {
			return nil, err
		}
		if message.ID != id {
			continue
		}
		if message.Error != nil {
			return nil, errors.New(message.Error.Message)
		}
		var evaluated struct {
			Result struct {
				Value json.RawMessage `json:"value"`
			} `json:"result"`
			ExceptionDetails *struct {
				Text string `json:"text"`
			} `json:"exceptionDetails"`
		}
		if err := json.Unmarshal(message.Result, &evaluated); err != nil {
			return nil, err
		}
		if evaluated.ExceptionDetails != nil {
			return nil, errors.New(evaluated.ExceptionDetails.Text)
		}
		return evaluated.Result.Value, nil
	}
}

func (s *Source) runCompanionInjection(ctx context.Context, rt source.Runtime) error {
	client, err := runCompanionInspector(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	s.loadCompanionGiftCatalog(ctx, rt)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = client.Close()
		case <-done:
		}
	}()
	if s.companionInjectCombos == nil {
		s.companionInjectCombos = map[string]int{}
	}
	rt.Connected("connected to the Kuaishou live companion (injection)")
	rt.Warn("injection depends on the companion version; switch back to the log method after an update")

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		value, err := client.evaluate(ctx, companionInjectionExpression)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("the live companion injection connection was lost: %w", err)
		}
		var result companionInjectionResult
		if err := json.Unmarshal(value, &result); err != nil {
			return fmt.Errorf("the live companion injection returned an unexpected response: %w", err)
		}
		if !result.OK {
			return fmt.Errorf("live companion injection failed: %s", result.Error)
		}
		for _, frame := range result.Frames {
			s.handleCompanionInjectionFrame(frame, rt)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Source) handleCompanionInjectionFrame(frame companionInjectionFrame, rt source.Runtime) {
	payload, err := base64.StdEncoding.DecodeString(frame.Payload)
	if err != nil || len(payload) == 0 || len(payload) > maxKuaishouPayload {
		return
	}
	digest := sha256.Sum256(payload)
	now := time.Now()
	if s.companionInjectSeen == nil {
		s.companionInjectSeen = map[[32]byte]time.Time{}
	}
	if last, ok := s.companionInjectSeen[digest]; ok && now.Sub(last) < 2*time.Second {
		return
	}
	s.companionInjectSeen[digest] = now
	if len(s.companionInjectSeen) > 2000 {
		for key, at := range s.companionInjectSeen {
			if now.Sub(at) > 10*time.Second {
				delete(s.companionInjectSeen, key)
			}
		}
	}
	if err := s.handleCompanionAuthorFrame(payload, rt); err != nil {
		s.logger.Debug("companion frame parse failed", "url", frame.URL, "error", err)
	}
}

func (s *Source) handleCompanionAuthorFrame(payload []byte, rt source.Runtime) error {
	message, err := decodeSocketMessage(payload)
	if err != nil {
		return err
	}
	data := payload
	if message.payloadType == 310 {
		if message.compression == 3 {
			return errors.New("the live companion returned an encrypted frame")
		}
		decoded, err := decompressPayload(message.compression, message.payload)
		if err != nil {
			return err
		}
		data = decoded
	} else if message.payload != nil {
		return nil
	}
	feed, err := decodeCompanionAuthorFeed(data)
	if err != nil {
		return err
	}
	s.emitCompanionAuthorFeed(feed, rt)
	return nil
}
