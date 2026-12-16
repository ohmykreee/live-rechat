package acfun

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/source"
)

// liveWebSocketHosts are the Kuaishou live hosts AcFun's web player uses. The
// address carries no ticket, so any of them can be dialled directly.
var liveWebSocketHosts = []string{
	"wss://klink-newproduct-ws3.kwaizt.com/",
	"wss://klink-newproduct-ws2.kwaizt.com/",
	"wss://klink-newproduct-ws1.kwaizt.com/",
	"wss://klink-newproduct-ws3.kuaishouzt.com/",
	"wss://klink-newproduct-ws2.kuaishouzt.com/",
}

const (
	liveWriteTimeout = 10 * time.Second
	liveReadTimeout  = 150 * time.Second
)

// Downstream payload error codes the transport uses for a dead session.
const (
	errorLoggedOut    = 10018
	errorTokenExpired = 10026
)

// session owns one live WebSocket connection.
type session struct {
	conn   *websocket.Conn
	cred   credential
	play   playInfo
	parser *parser
	logger *slog.Logger

	// ctx is canceled when this session ends. The heartbeat goroutine stops on
	// it instead of waiting for the next tick.
	ctx context.Context

	writeMu      sync.Mutex
	seqMu        sync.Mutex
	seq          int64
	headerSeq    int64
	heartbeatSeq int64
	ticketIndex  int

	appID      int64
	instanceID int64
	sessionKey []byte

	heartbeatOnce sync.Once
	heartbeatDone chan struct{} // closed when the heartbeat goroutine exits
}

// runSession dials the live host and serves messages until the room ends.
func (s *Source) runSession(ctx context.Context, rt source.Runtime, cred credential, play playInfo, parser *parser) error {
	conn, err := dialLiveSocket(ctx, s.logger)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetReadLimit(maxFramePayload)

	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()

	current := &session{ctx: sessionCtx, conn: conn, cred: cred, play: play, parser: parser, logger: s.logger}

	closeDone := make(chan struct{})
	defer close(closeDone)
	go func() {
		select {
		case <-ctx.Done():
			// Leave the room cleanly so the platform does not keep a stale
			// session for this room. This watches the run context, not the
			// session context, so a normal session end sends nothing.
			_ = current.write(commandCsCmd, buildCsCmd(csCmdUserExit, nil, current.ticket(), play.liveID), encryptionSessionKey, 0)
			_ = current.write(commandUnregister, nil, encryptionSessionKey, 0)
			_ = conn.Close()
		case <-closeDone:
		}
	}()

	if err := current.write(commandRegister, buildRegisterRequest(0, cred.userID), encryptionServiceToken, 0); err != nil {
		return errors.New("cannot register with the AcFun live connection, try again later")
	}

	for {
		_ = conn.SetReadDeadline(time.Now().Add(liveReadTimeout))
		messageType, raw, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.logger.Warn("acfun websocket lost", "error", err)
			return errors.New("the AcFun live connection was lost, reconnecting")
		}
		if messageType != websocket.BinaryMessage && messageType != websocket.TextMessage {
			continue
		}
		finished, err := current.handleFrame(raw, rt)
		if err != nil {
			return err
		}
		if finished {
			return errors.New("the AcFun stream ended, waiting for it to start again")
		}
	}
}

// dialLiveSocket tries each known host in order.
func dialLiveSocket(ctx context.Context, logger *slog.Logger) (*websocket.Conn, error) {
	header := http.Header{}
	header.Set("User-Agent", defaultUserAgent)
	header.Set("Origin", "https://live.acfun.cn")
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment}
	lastErr := error(nil)
	for _, host := range liveWebSocketHosts {
		conn, response, err := dialer.DialContext(ctx, host, header)
		if err == nil {
			return conn, nil
		}
		if response != nil {
			lastErr = fmt.Errorf("%s returned status %d", host, response.StatusCode)
		} else {
			lastErr = err
		}
		logger.Debug("acfun live host unavailable", "host", host, "error", err)
	}
	if lastErr == nil {
		lastErr = errors.New("no host answered")
	}
	return nil, fmt.Errorf("cannot reach the AcFun live connection, check the network and try again: %w", lastErr)
}

// handleFrame decodes one frame and reports whether the session is over.
func (s *session) handleFrame(raw []byte, rt source.Runtime) (bool, error) {
	headerBytes, payload, err := unpackFrame(raw)
	if err != nil {
		s.logger.Warn("acfun frame unreadable", "error", err)
		return false, nil
	}
	header, err := decodePacketHeader(headerBytes)
	if err != nil {
		s.logger.Warn("acfun frame header unreadable", "error", err)
		return false, nil
	}
	if header.appID != 0 && s.appID == 0 {
		s.appID = header.appID
	}
	if header.seqID != 0 {
		s.seqMu.Lock()
		s.headerSeq = header.seqID
		s.seqMu.Unlock()
	}
	plain := payload
	if header.encryption != encryptionNone {
		key := s.cred.securityKey
		if header.encryption == encryptionSessionKey {
			key = s.sessionKey
		}
		plain, err = decryptPayload(key, payload)
		if err != nil {
			s.logger.Warn("acfun frame could not be decrypted", "error", err)
			return false, nil
		}
	}
	if header.decodedLen > 0 && len(plain) != header.decodedLen {
		s.logger.Debug("acfun frame length mismatch", "declared", header.decodedLen, "actual", len(plain))
	}
	envelope, err := decodeDownstream(plain)
	if err != nil {
		s.logger.Warn("acfun payload unreadable", "error", err)
		return false, nil
	}
	if envelope.errorCode != 0 {
		return s.handleSessionError(envelope)
	}
	switch envelope.command {
	case commandRegister:
		response := decodeRegisterResponse(envelope.payload)
		if len(response.sessionKey) != 16 {
			return false, errors.New("AcFun did not return a usable session key, try again later")
		}
		s.sessionKey = response.sessionKey
		s.instanceID = response.instanceID
		if err := s.write(commandKeepAlive, buildKeepAliveRequest(), encryptionSessionKey, 0); err != nil {
			return false, errors.New("the AcFun live connection dropped before the room was joined")
		}
		if err := s.enterRoom(); err != nil {
			return false, errors.New("cannot join the AcFun room, try again later")
		}
	case commandCsCmd:
		ack := decodeCsCmdAck(envelope.payload)
		if ack.errorCode != 0 {
			s.logger.Warn("acfun room command rejected", "command", ack.cmdType, "code", ack.errorCode, "message", ack.errorMsg)
			if ack.cmdType == csAckEnterRoom {
				return false, fmt.Errorf("AcFun refused the room entry (%d %s), the room may have just closed, try again", ack.errorCode, strings.TrimSpace(ack.errorMsg))
			}
			return false, nil
		}
		if ack.cmdType == csAckEnterRoom {
			interval := heartbeatInterval(ack.payload)
			s.startHeartbeat(interval)
			rt.Connected(fmt.Sprintf("connected to AcFun room %s (%s)", s.parserAuthorID(), s.cred.methodName()))
			s.logger.Info("acfun connected", "room", s.parserAuthorID(), "live", s.play.liveID, "heartbeat", interval)
		}
	case commandPushMessage:
		if err := s.write(commandPushMessage, nil, encryptionSessionKey, s.currentHeaderSeq()); err != nil {
			return false, errors.New("the AcFun live connection stopped accepting acknowledgements, reconnecting")
		}
		return s.handlePush(envelope.payload, rt)
	case commandUnregister:
		return true, nil
	default:
		if envelope.errorCode != 0 {
			s.logger.Warn("acfun command failed", "command", envelope.command, "code", envelope.errorCode)
		}
	}
	return false, nil
}

// handlePush decodes one pushed message.
func (s *session) handlePush(payload []byte, rt source.Runtime) (bool, error) {
	message := decodeScMessage(payload)
	body := message.payload
	if message.compressionType == 2 {
		expanded, err := gunzipPayload(body)
		if err != nil {
			s.logger.Warn("acfun push payload could not be expanded", "error", err)
			return false, nil
		}
		body = expanded
	}
	switch message.messageType {
	case scMessageStatusChanged:
		if closed, _ := statusChanged(body); closed {
			return true, nil
		}
	case scMessageTicketInvalid:
		if err := s.rotateTicket(); err != nil {
			return false, errors.New("the AcFun room ticket expired, reconnecting")
		}
	case scMessageAction, scMessageState, scMessageNotify:
		s.parser.handlePush(message.messageType, body, rt)
	default:
		s.logger.Debug("acfun push type unmapped", "type", message.messageType)
	}
	return false, nil
}

// handleSessionError turns a payload error code into a next step.
func (s *session) handleSessionError(envelope downstream) (bool, error) {
	s.logger.Warn("acfun session error", "command", envelope.command, "code", envelope.errorCode,
		"message", envelope.errorMsg, "detail", envelope.errorData)
	switch envelope.errorCode {
	case errorTokenExpired, errorLoggedOut:
		return false, errors.New("AcFun rejected the session, log in again or switch to the anonymous method")
	}
	return false, nil
}

// enterRoom sends the room entry command with the current ticket.
func (s *session) enterRoom() error {
	return s.write(commandCsCmd, buildCsCmd(csCmdEnterRoom, buildEnterRoomRequest(s.play.attach), s.ticket(), s.play.liveID), encryptionSessionKey, 0)
}

// rotateTicket advances to the next available ticket and re-joins the room.
func (s *session) rotateTicket() error {
	s.seqMu.Lock()
	if len(s.play.tickets) > 0 {
		s.ticketIndex = (s.ticketIndex + 1) % len(s.play.tickets)
	}
	s.seqMu.Unlock()
	s.logger.Debug("acfun rotated the room ticket", "index", s.ticketIndex)
	return s.enterRoom()
}

func (s *session) ticket() string {
	s.seqMu.Lock()
	defer s.seqMu.Unlock()
	if len(s.play.tickets) == 0 {
		return ""
	}
	return s.play.tickets[s.ticketIndex]
}

func (s *session) currentHeaderSeq() int64 {
	s.seqMu.Lock()
	defer s.seqMu.Unlock()
	return s.headerSeq
}

// startHeartbeat sends the platform heartbeat and the periodic keepalive until
// the session context ends.
func (s *session) startHeartbeat(interval time.Duration) {
	s.heartbeatOnce.Do(func() {
		done := make(chan struct{})
		s.heartbeatDone = done
		go func() {
			defer close(done)
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-s.ctx.Done():
					return
				case <-ticker.C:
				}
				s.seqMu.Lock()
				sequence := s.heartbeatSeq
				s.heartbeatSeq++
				s.seqMu.Unlock()
				if err := s.write(commandCsCmd, buildCsCmd(csCmdHeartbeat, buildHeartbeatRequest(time.Now(), sequence), s.ticket(), s.play.liveID), encryptionSessionKey, 0); err != nil {
					return
				}
				if sequence%5 == 4 {
					_ = s.write(commandKeepAlive, buildKeepAliveRequest(), encryptionSessionKey, 0)
				}
			}
		}()
	})
}

// write packs and sends one upstream message.
func (s *session) write(command string, payload []byte, encryption int, headerSeq int64) error {
	s.seqMu.Lock()
	seq := s.seq
	s.seq++
	s.seqMu.Unlock()

	body := encodeUpstream(command, seq, payload)
	header := packetHeader{
		appID:      s.appID,
		uid:        s.cred.userID,
		instanceID: s.instanceID,
		decodedLen: len(body),
		encryption: encryption,
		seqID:      seq,
	}
	if headerSeq != 0 {
		header.seqID = headerSeq
	}
	if encryption == encryptionServiceToken {
		header.serviceToken = s.cred.serviceToken
	}
	key := s.keyFor(encryption)
	if encryption != encryptionNone && len(key) != 16 {
		return errors.New("the AcFun session has no usable key")
	}
	frame, err := packFrame(encodePacketHeader(header), body, key, encryption != encryptionNone)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(liveWriteTimeout))
	return s.conn.WriteMessage(websocket.BinaryMessage, frame)
}

func (s *session) keyFor(encryption int) []byte {
	switch encryption {
	case encryptionServiceToken:
		return s.cred.securityKey
	case encryptionSessionKey:
		return s.sessionKey
	}
	return nil
}

// parserAuthorID returns the room id for status messages.
func (s *session) parserAuthorID() string {
	return s.play.authorID
}

// methodName describes the identity used for this connection.
func (c credential) methodName() string {
	if c.tokenParam == tokenParamMidground {
		return "login"
	}
	return "anonymous"
}
