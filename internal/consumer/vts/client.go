package vts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/assets"
	"github.com/ohmykreee/live-rechat/internal/config"
)

const (
	vtsAPIName      = "VTubeStudioPublicAPI"
	vtsAPIVersion   = "1.0"
	pluginName      = "ReChat"
	pluginDeveloper = "github.com/ohmykreee"

	writeTimeout     = 5 * time.Second
	requestTimeout   = 5 * time.Second
	maxMessageBytes  = 4 << 20
	maxStoredHotkeys = 1000
	maxStoredParams  = 1000
)

// envelope is the common request and response shape of the VTube Studio
// public API. Unknown fields are intentionally ignored because the API keeps
// version 1.0 while adding fields.
type envelope struct {
	APIName     string          `json:"apiName,omitempty"`
	APIVersion  string          `json:"apiVersion,omitempty"`
	Timestamp   int64           `json:"timestamp,omitempty"`
	RequestID   string          `json:"requestID,omitempty"`
	MessageType string          `json:"messageType"`
	Data        json.RawMessage `json:"data,omitempty"`
}

type outboundEnvelope struct {
	APIName     string `json:"apiName"`
	APIVersion  string `json:"apiVersion"`
	RequestID   string `json:"requestID"`
	MessageType string `json:"messageType"`
	Data        any    `json:"data,omitempty"`
}

type apiError struct {
	ID      int
	Message string
}

func (e *apiError) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = "request failed"
	}
	return fmt.Sprintf("VTube Studio API error: %s (code %d)", message, e.ID)
}

// vtsClient owns one WebSocket connection. One goroutine reads all messages;
// requests may be sent concurrently because writes and request correlation are
// serialized here.
type vtsClient struct {
	conn *websocket.Conn

	writeMu sync.Mutex

	pendingMu sync.Mutex
	pending   map[string]chan envelope

	done      chan struct{}
	closeOnce sync.Once
	errMu     sync.RWMutex
	readErr   error

	counter atomic.Uint64
	eventMu sync.RWMutex
	onEvent func(envelope)
}

func newVTSClient(conn *websocket.Conn) *vtsClient {
	client := &vtsClient{
		conn:    conn,
		pending: make(map[string]chan envelope),
		done:    make(chan struct{}),
	}
	conn.SetReadLimit(maxMessageBytes)
	go client.readLoop()
	return client
}

func (c *vtsClient) setOnEvent(callback func(envelope)) {
	c.eventMu.Lock()
	c.onEvent = callback
	c.eventMu.Unlock()
}

func (c *vtsClient) readLoop() {
	defer c.finish(errors.New("VTube Studio connection closed"))
	for {
		_, payload, err := c.conn.ReadMessage()
		if err != nil {
			c.finish(err)
			return
		}
		var message envelope
		if err := json.Unmarshal(payload, &message); err != nil {
			continue
		}
		if message.RequestID != "" {
			c.pendingMu.Lock()
			wait := c.pending[message.RequestID]
			c.pendingMu.Unlock()
			if wait != nil {
				select {
				case wait <- message:
				default:
				}
				continue
			}
		}
		c.eventMu.RLock()
		callback := c.onEvent
		c.eventMu.RUnlock()
		if callback != nil && message.MessageType == "ModelLoadedEvent" {
			callback(message)
		}
	}
}

func (c *vtsClient) finish(err error) {
	c.closeOnce.Do(func() {
		if err == nil {
			err = errors.New("VTube Studio connection closed")
		}
		c.errMu.Lock()
		c.readErr = err
		c.errMu.Unlock()
		close(c.done)
		_ = c.conn.Close()
	})
}

func (c *vtsClient) close() {
	c.finish(errors.New("VTube Studio connection closed"))
}

func (c *vtsClient) error() error {
	c.errMu.RLock()
	defer c.errMu.RUnlock()
	return c.readErr
}

func (c *vtsClient) call(ctx context.Context, messageType string, data any) (envelope, error) {
	if err := ctx.Err(); err != nil {
		return envelope{}, err
	}
	requestID := fmt.Sprintf("lr-%d", c.counter.Add(1))
	responseCh := make(chan envelope, 1)
	c.pendingMu.Lock()
	c.pending[requestID] = responseCh
	c.pendingMu.Unlock()
	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, requestID)
		c.pendingMu.Unlock()
	}()

	payload, err := json.Marshal(outboundEnvelope{
		APIName:     vtsAPIName,
		APIVersion:  vtsAPIVersion,
		RequestID:   requestID,
		MessageType: messageType,
		Data:        data,
	})
	if err != nil {
		return envelope{}, err
	}
	c.writeMu.Lock()
	if err := ctx.Err(); err != nil {
		c.writeMu.Unlock()
		return envelope{}, err
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	err = c.conn.WriteMessage(websocket.TextMessage, payload)
	c.writeMu.Unlock()
	if err != nil {
		return envelope{}, err
	}

	select {
	case response := <-responseCh:
		if response.MessageType == "APIError" {
			return envelope{}, decodeAPIError(response.Data)
		}
		return response, nil
	case <-c.done:
		return envelope{}, c.error()
	case <-ctx.Done():
		return envelope{}, ctx.Err()
	}
}

func decodeAPIError(data json.RawMessage) error {
	var body struct {
		ErrorID int    `json:"errorID"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return &apiError{Message: "request failed"}
	}
	return &apiError{ID: body.ErrorID, Message: body.Message}
}

func dialVTS(ctx context.Context, host string, port int) (*vtsClient, error) {
	target := net.JoinHostPort(strings.Trim(strings.TrimSpace(host), "[]"), strconv.Itoa(port))
	url := "ws://" + target
	dialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		Proxy:            nil,
	}
	conn, response, err := dialer.DialContext(ctx, url, nil)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("cannot connect to VTube Studio at %s; check that VTube Studio is running, the port is correct and plugin API access is allowed: %w", target, err)
	}
	return newVTSClient(conn), nil
}

type apiStateData struct {
	Active         bool   `json:"active"`
	VTubeStudioVer string `json:"vTubeStudioVersion"`
	SessionAuthed  bool   `json:"currentSessionAuthenticated"`
}

func requestAPIState(ctx context.Context, client *vtsClient) (apiStateData, error) {
	response, err := client.call(ctx, "APIStateRequest", nil)
	if err != nil {
		return apiStateData{}, err
	}
	var data apiStateData
	if err := json.Unmarshal(response.Data, &data); err != nil {
		return apiStateData{}, fmt.Errorf("invalid API state response: %w", err)
	}
	if !data.Active {
		return data, errors.New("VTube Studio plugin API is turned off; enable plugin API access in VTube Studio and try again")
	}
	return data, nil
}

func requestAuthenticationToken(ctx context.Context, client *vtsClient) (string, error) {
	response, err := client.call(ctx, "AuthenticationTokenRequest", map[string]string{
		"pluginName":      pluginName,
		"pluginDeveloper": pluginDeveloper,
		"pluginIcon":      base64.StdEncoding.EncodeToString(assets.VTSPluginIcon),
	})
	if err != nil {
		return "", err
	}
	var data struct {
		Token string `json:"authenticationToken"`
	}
	if err := json.Unmarshal(response.Data, &data); err != nil {
		return "", fmt.Errorf("invalid authentication token response: %w", err)
	}
	token := data.Token
	valid := len(token) > 0 && len(token) <= 64 && utf8.ValidString(token)
	for i := 0; valid && i < len(token); i++ {
		valid = token[i] >= 0x21 && token[i] <= 0x7e
	}
	if !valid {
		return "", errors.New("VTube Studio returned an invalid authentication token")
	}
	return token, nil
}

func authenticate(ctx context.Context, client *vtsClient, token string) error {
	response, err := client.call(ctx, "AuthenticationRequest", map[string]string{
		"pluginName":          pluginName,
		"pluginDeveloper":     pluginDeveloper,
		"authenticationToken": token,
	})
	if err != nil {
		return redactToken(err, token)
	}
	var data struct {
		Authenticated bool   `json:"authenticated"`
		Reason        string `json:"reason"`
	}
	if err := json.Unmarshal(response.Data, &data); err != nil {
		return fmt.Errorf("invalid authentication response: %w", err)
	}
	if !data.Authenticated {
		reason := strings.TrimSpace(data.Reason)
		reason = strings.ReplaceAll(reason, token, "[redacted]")
		if reason == "" {
			reason = "the token was rejected"
		}
		return fmt.Errorf("VTube Studio did not accept the verification: %s; forget the verification and connect again", reason)
	}
	return nil
}

func redactToken(err error, token string) error {
	if err == nil || token == "" {
		return err
	}
	message := err.Error()
	redacted := strings.ReplaceAll(message, token, "[redacted]")
	if redacted == message {
		return err
	}
	return errors.New(redacted)
}

func subscribeModelLoaded(ctx context.Context, client *vtsClient) error {
	_, err := client.call(ctx, "EventSubscriptionRequest", map[string]any{
		"eventName": "ModelLoadedEvent",
		"subscribe": true,
		"config":    map[string]any{},
	})
	return err
}

func boundedText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 || utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return string(runes[:maxRunes])
}

func fetchHotkeys(ctx context.Context, client *vtsClient) (hotkeysData, []Hotkey, error) {
	response, err := client.call(ctx, "HotkeysInCurrentModelRequest", map[string]any{})
	if err != nil {
		return hotkeysData{}, nil, err
	}
	var data hotkeysData
	if err := json.Unmarshal(response.Data, &data); err != nil {
		return hotkeysData{}, nil, fmt.Errorf("invalid hotkey list response: %w", err)
	}
	hotkeys := make([]Hotkey, 0, min(len(data.AvailableHotkeys), maxStoredHotkeys))
	for _, raw := range data.AvailableHotkeys {
		if len(hotkeys) >= maxStoredHotkeys {
			break
		}
		id := strings.TrimSpace(raw.HotkeyID)
		if id == "" || len(id) > 256 || !utf8.ValidString(id) || strings.IndexFunc(id, unicode.IsControl) >= 0 {
			continue
		}
		hotkeys = append(hotkeys, Hotkey{
			ID:          id,
			Name:        boundedText(raw.Name, 256),
			Type:        boundedText(raw.Type, 64),
			Description: boundedText(raw.Description, 512),
			File:        boundedText(raw.File, 256),
		})
	}
	return data, hotkeys, nil
}

type hotkeysData struct {
	ModelLoaded      bool           `json:"modelLoaded"`
	ModelName        string         `json:"modelName"`
	ModelID          string         `json:"modelID"`
	AvailableHotkeys []hotkeyRecord `json:"availableHotkeys"`
}

type hotkeyRecord struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	File        string `json:"file"`
	HotkeyID    string `json:"hotkeyID"`
}

type parameterRecord struct {
	Name         string  `json:"name"`
	AddedBy      string  `json:"addedBy"`
	Value        float64 `json:"value"`
	Min          float64 `json:"min"`
	Max          float64 `json:"max"`
	DefaultValue float64 `json:"defaultValue"`
}

func fetchParameters(ctx context.Context, client *vtsClient) ([]Parameter, error) {
	response, err := client.call(ctx, "InputParameterListRequest", nil)
	if err != nil {
		return nil, err
	}
	var data struct {
		CustomParameters  []parameterRecord `json:"customParameters"`
		DefaultParameters []parameterRecord `json:"defaultParameters"`
	}
	if err := json.Unmarshal(response.Data, &data); err != nil {
		return nil, fmt.Errorf("invalid parameter list response: %w", err)
	}
	parameters := make([]Parameter, 0, min(len(data.DefaultParameters)+len(data.CustomParameters), maxStoredParams))
	add := func(records []parameterRecord, custom bool) {
		for _, raw := range records {
			if len(parameters) >= maxStoredParams {
				return
			}
			name := strings.TrimSpace(raw.Name)
			if name == "" || len(name) > 64 || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				continue
			}
			parameters = append(parameters, Parameter{
				Name:         name,
				AddedBy:      boundedText(raw.AddedBy, 128),
				Value:        raw.Value,
				Min:          raw.Min,
				Max:          raw.Max,
				DefaultValue: raw.DefaultValue,
				Custom:       custom,
			})
		}
	}
	add(data.DefaultParameters, false)
	add(data.CustomParameters, true)
	return parameters, nil
}

func createParameter(ctx context.Context, client *vtsClient, parameter config.VTSParameter) error {
	_, err := client.call(ctx, "ParameterCreationRequest", map[string]any{
		"parameterName": parameter.Name,
		"explanation":   parameter.Explanation,
		"min":           parameter.Min,
		"max":           parameter.Max,
		"defaultValue":  parameter.DefaultValue,
	})
	return err
}

func triggerHotkey(ctx context.Context, client *vtsClient, hotkeyID string) error {
	_, err := client.call(ctx, "HotkeyTriggerRequest", map[string]any{"hotkeyID": hotkeyID})
	return err
}

func injectParameter(ctx context.Context, client *vtsClient, name string, value float64) error {
	_, err := client.call(ctx, "InjectParameterDataRequest", map[string]any{
		"mode": "set",
		"parameterValues": []map[string]any{{
			"id":    name,
			"value": value,
		}},
	})
	return err
}
