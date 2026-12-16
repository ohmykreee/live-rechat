package acfun

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// testHeartbeatIntervalMS is the server-requested heartbeat interval used by
// the fake live host. It is far longer than any test deadline, so a heartbeat
// goroutine that waits for its next tick outlives the session under test.
const testHeartbeatIntervalMS = 60000

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testLiveCredential() credential {
	return credential{
		userID:       17,
		securityKey:  testKey(),
		serviceToken: "visitor-token",
		tokenParam:   tokenParamVisitor,
		deviceID:     "device",
	}
}

func testLivePlay() playInfo {
	return playInfo{authorID: "123", liveID: "live-1", tickets: []string{"ticket-1"}, attach: "attach"}
}

// encodeServerFrame wraps one downstream payload into a plaintext frame.
func encodeServerFrame(t *testing.T, command string, payload []byte) []byte {
	t.Helper()
	body := appendStringField(nil, 1, command)
	if len(payload) > 0 {
		body = appendBytesField(body, 4, payload)
	}
	header := encodePacketHeader(packetHeader{decodedLen: len(body)})
	frame, err := packFrame(header, body, nil, false)
	if err != nil {
		t.Fatalf("cannot build the %s server frame: %v", command, err)
	}
	return frame
}

func registerAckPayload(key []byte) []byte {
	response := appendBytesField(nil, 2, key)
	return appendVarintField(response, 3, 7)
}

func enterRoomAckPayload(intervalMS int64) []byte {
	ack := appendStringField(nil, 1, csAckEnterRoom)
	ack = appendVarintField(ack, 2, 0)
	return appendBytesField(ack, 4, appendVarintField(nil, 1, intervalMS))
}

func statusChangedPayload(status int64) []byte {
	message := appendStringField(nil, 1, scMessageStatusChanged)
	return appendBytesField(message, 3, appendVarintField(nil, 1, status))
}

// liveTestSession is a local websocket host for one runSession call. It
// answers the register and room-entry handshake, runs afterAck, and records
// every client frame received after the handshake.
type liveTestSession struct {
	server *httptest.Server
	frames chan []byte
	done   chan struct{}
}

func startLiveTestSession(t *testing.T, afterAck func(*websocket.Conn)) *liveTestSession {
	t.Helper()
	registerAck := encodeServerFrame(t, commandRegister, registerAckPayload(testKey()))
	enterAck := encodeServerFrame(t, commandCsCmd, enterRoomAckPayload(testHeartbeatIntervalMS))
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	session := &liveTestSession{
		frames: make(chan []byte, 16),
		done:   make(chan struct{}),
	}
	session.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		defer close(session.done)
		defer close(session.frames)
		_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		if _, _, err := conn.ReadMessage(); err != nil { // Basic.Register
			return
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, registerAck); err != nil {
			return
		}
		for i := 0; i < 2; i++ { // Basic.KeepAlive and the enter-room command
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, enterAck); err != nil {
			return
		}
		afterAck(conn)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			session.frames <- raw
		}
	}))
	t.Cleanup(session.server.Close)
	return session
}

func useLocalLiveHost(t *testing.T, session *liveTestSession) {
	t.Helper()
	oldHosts := liveWebSocketHosts
	liveWebSocketHosts = []string{"ws" + strings.TrimPrefix(session.server.URL, "http")}
	t.Cleanup(func() { liveWebSocketHosts = oldHosts })
}

// connectedRuntime signals when runSession reports a joined room.
type connectedRuntime struct {
	*fakeRuntime
	connected chan struct{}
	once      sync.Once
}

func (r *connectedRuntime) Connected(detail string) {
	r.fakeRuntime.Connected(detail)
	r.once.Do(func() { close(r.connected) })
}

type clientMessage struct {
	command string
	payload []byte
}

func decodeClientMessage(t *testing.T, raw, key []byte) clientMessage {
	t.Helper()
	headerBytes, payload, err := unpackFrame(raw)
	if err != nil {
		t.Fatalf("cannot unpack a client frame: %v", err)
	}
	header, err := decodePacketHeader(headerBytes)
	if err != nil {
		t.Fatalf("cannot decode a client frame header: %v", err)
	}
	plain := payload
	if header.encryption != encryptionNone {
		plain, err = decryptPayload(key, payload)
		if err != nil {
			t.Fatalf("cannot decrypt a client frame: %v", err)
		}
	}
	envelope, err := decodeDownstream(plain)
	if err != nil {
		t.Fatalf("cannot decode a client frame payload: %v", err)
	}
	return clientMessage{command: envelope.command, payload: envelope.payload}
}

// collectClientMessages decodes every frame the fake host received. The host
// closes its frame channel after the connection ends.
func collectClientMessages(t *testing.T, session *liveTestSession) []clientMessage {
	t.Helper()
	messages := []clientMessage{}
	for raw := range session.frames {
		messages = append(messages, decodeClientMessage(t, raw, testKey()))
	}
	return messages
}

func hasCommand(messages []clientMessage, want string) bool {
	for _, message := range messages {
		if message.command == want {
			return true
		}
	}
	return false
}

func hasRoomCommand(messages []clientMessage, cmdType string) bool {
	for _, message := range messages {
		if message.command == commandCsCmd && decodeCsCmdAck(message.payload).cmdType == cmdType {
			return true
		}
	}
	return false
}

// heartbeatGoroutineRunning reports whether a session heartbeat goroutine is
// still among the live goroutines.
func heartbeatGoroutineRunning() bool {
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return strings.Contains(string(buf[:n]), "acfun.(*session).startHeartbeat")
		}
		buf = make([]byte, len(buf)*2)
	}
}

// waitForHeartbeatExit waits briefly for the heartbeat goroutine to finish.
// The server requests a 60 second heartbeat interval, so a goroutine that is
// still waiting for its next tick is caught here instead of exiting naturally.
func waitForHeartbeatExit(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for heartbeatGoroutineRunning() {
		if time.Now().After(deadline) {
			t.Fatal("the heartbeat goroutine is still running after the session ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// dialTestSocket returns a real websocket connection backed by a local server
// for tests that drive a session directly.
func dialTestSocket(t *testing.T) *websocket.Conn {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("cannot dial the local websocket: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestHeartbeatStopsWhenSessionContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	current := &session{
		ctx:        ctx,
		conn:       dialTestSocket(t),
		cred:       testLiveCredential(),
		play:       testLivePlay(),
		parser:     testParser(),
		logger:     testLogger(),
		sessionKey: testKey(),
	}
	current.startHeartbeat(time.Hour)
	if current.heartbeatDone == nil {
		t.Fatal("the heartbeat goroutine did not start")
	}

	select {
	case <-current.heartbeatDone:
		t.Fatal("the heartbeat goroutine exited before the session context was canceled")
	default:
	}

	cancel()
	select {
	case <-current.heartbeatDone:
	case <-time.After(2 * time.Second):
		t.Fatal("the heartbeat goroutine did not exit after the session context was canceled")
	}
}

func TestRunSessionContextCancelStopsHeartbeatAndLeavesRoom(t *testing.T) {
	live := startLiveTestSession(t, func(*websocket.Conn) {})
	useLocalLiveHost(t, live)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	runtime := &connectedRuntime{fakeRuntime: &fakeRuntime{}, connected: make(chan struct{})}
	source := New(Config{Method: methodAnonymous, Room: "123"}, testLogger())
	done := make(chan error, 1)
	go func() {
		done <- source.runSession(ctx, runtime, testLiveCredential(), testLivePlay(), testParser())
	}()

	select {
	case <-runtime.connected:
	case <-time.After(5 * time.Second):
		t.Fatal("the session did not connect")
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("runSession returned %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runSession did not return after the context was canceled")
	}
	waitForHeartbeatExit(t)

	select {
	case <-live.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the local host did not observe the connection close")
	}
	messages := collectClientMessages(t, live)
	if !hasRoomCommand(messages, csCmdUserExit) || !hasCommand(messages, commandUnregister) {
		t.Fatalf("clean exit frames missing after context cancellation: %v", messages)
	}
}

func TestRunSessionStreamEndStopsHeartbeat(t *testing.T) {
	statusFrame := encodeServerFrame(t, commandPushMessage, statusChangedPayload(1))
	live := startLiveTestSession(t, func(conn *websocket.Conn) {
		_ = conn.WriteMessage(websocket.BinaryMessage, statusFrame)
	})
	useLocalLiveHost(t, live)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	runtime := &connectedRuntime{fakeRuntime: &fakeRuntime{}, connected: make(chan struct{})}
	source := New(Config{Method: methodAnonymous, Room: "123"}, testLogger())
	done := make(chan error, 1)
	go func() {
		done <- source.runSession(ctx, runtime, testLiveCredential(), testLivePlay(), testParser())
	}()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "stream ended") {
			t.Fatalf("runSession returned %v, want the stream-ended error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runSession did not return after the stream ended")
	}
	waitForHeartbeatExit(t)

	if len(runtime.details) != 1 || !strings.Contains(runtime.details[0], "connected to AcFun room") {
		t.Fatalf("unexpected connection details: %v", runtime.details)
	}
	select {
	case <-live.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the local host did not observe the connection close")
	}
	messages := collectClientMessages(t, live)
	if hasRoomCommand(messages, csCmdUserExit) || hasCommand(messages, commandUnregister) {
		t.Fatalf("a normal stream end sent clean exit frames: %v", messages)
	}
}
