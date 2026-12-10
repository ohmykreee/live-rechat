package acfun

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// The identifiers below are part of the AcFun live transport, not of this
// program. They are sent to the platform unchanged.
const (
	subBiz               = "mainApp"
	kpn                  = "ACFUN_APP"
	kpf                  = "PC_WEB"
	clientLiveSdkVersion = "kwai-acfun-live-link"
	linkVersion          = "2.13.8"
	h5PlatformType       = 9 // DeviceInfo.PlatformType.H5_WINDOWS
	presenceOnline       = 1
	appInForeground      = 1
	retryCount           = 1
	serviceTokenType     = 1
)

// Command names used by the transport.
const (
	commandRegister    = "Basic.Register"
	commandKeepAlive   = "Basic.KeepAlive"
	commandUnregister  = "Basic.Unregister"
	commandCsCmd       = "Global.ZtLiveInteractive.CsCmd"
	commandPushMessage = "Push.ZtLiveInteractive.Message"
)

// Room command names.
const (
	csCmdEnterRoom = "ZtLiveCsEnterRoom"
	csCmdHeartbeat = "ZtLiveCsHeartbeat"
	csCmdUserExit  = "ZtLiveCsUserExit"

	csAckEnterRoom = "ZtLiveCsEnterRoomAck"
)

// Push message types.
const (
	scMessageAction        = "ZtLiveScActionSignal"
	scMessageState         = "ZtLiveScStateSignal"
	scMessageNotify        = "ZtLiveScNotifySignal"
	scMessageStatusChanged = "ZtLiveScStatusChanged"
	scMessageTicketInvalid = "ZtLiveScTicketInvalid"
)

// Signal names. Action signals carry room activity, state signals carry room
// counters, notify signals carry account notifications.
const (
	signalComment     = "CommonActionSignalComment"
	signalGift        = "CommonActionSignalGift"
	signalLike        = "CommonActionSignalLike"
	signalEnterRoom   = "CommonActionSignalUserEnterRoom"
	signalFollow      = "CommonActionSignalUserFollowAuthor"
	signalShareLive   = "CommonActionSignalUserShareLive"
	signalRichText    = "CommonActionSignalRichText"
	signalThrowBanana = "AcfunActionSignalThrowBanana"
	signalJoinClub    = "AcfunActionSignalJoinClub"

	signalDisplayInfo   = "CommonStateSignalDisplayInfo"
	signalBananaInfo    = "AcfunStateSignalDisplayInfo"
	signalRecentComment = "CommonStateSignalRecentComment"
	signalTopUsers      = "CommonStateSignalTopUsers"

	notifyKickedOut   = "CommonNotifySignalKickedOut"
	notifyViolation   = "CommonNotifySignalViolationAlert"
	notifyLiveManager = "CommonNotifySignalLiveManagerState"
)

const maxSignalPayload = 8 << 20

// packetHeader is the plaintext frame header.
type packetHeader struct {
	appID        int64
	uid          int64
	instanceID   int64
	decodedLen   int
	encryption   int
	serviceToken string
	seqID        int64
}

func encodePacketHeader(h packetHeader) []byte {
	out := make([]byte, 0, 64)
	if h.appID != 0 {
		out = appendVarintField(out, 1, h.appID)
	}
	if h.uid != 0 {
		out = appendVarintField(out, 2, h.uid)
	}
	if h.instanceID != 0 {
		out = appendVarintField(out, 3, h.instanceID)
	}
	if h.decodedLen != 0 {
		out = appendVarintField(out, 7, int64(h.decodedLen))
	}
	if h.encryption != encryptionNone {
		out = appendVarintField(out, 8, int64(h.encryption))
	}
	if h.encryption == encryptionServiceToken && h.serviceToken != "" {
		token := appendVarintField(nil, 1, serviceTokenType)
		token = appendStringField(token, 2, h.serviceToken)
		out = appendBytesField(out, 9, token)
	}
	if h.seqID != 0 {
		out = appendVarintField(out, 10, h.seqID)
	}
	out = appendStringField(out, 12, kpn)
	return out
}

func decodePacketHeader(data []byte) (packetHeader, error) {
	var header packetHeader
	err := walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			header.appID = int64(field.varint)
		case 2:
			header.uid = int64(field.varint)
		case 3:
			header.instanceID = int64(field.varint)
		case 7:
			header.decodedLen = int(field.varint)
		case 8:
			header.encryption = int(field.varint)
		case 10:
			header.seqID = int64(field.varint)
		}
		return nil
	})
	return header, err
}

// encodeUpstream builds an UpstreamPayload.
func encodeUpstream(command string, seqID int64, payload []byte) []byte {
	out := make([]byte, 0, len(payload)+48)
	out = appendStringField(out, 1, command)
	if seqID != 0 {
		out = appendVarintField(out, 2, seqID)
	}
	out = appendVarintField(out, 3, retryCount)
	if len(payload) > 0 {
		out = appendBytesField(out, 4, payload)
	}
	out = appendStringField(out, 9, subBiz)
	return out
}

// downstream is the decoded DownstreamPayload envelope.
type downstream struct {
	command   string
	seqID     int64
	errorCode int
	payload   []byte
	errorMsg  string
	errorData string
}

func decodeDownstream(data []byte) (downstream, error) {
	var envelope downstream
	err := walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			envelope.command = string(field.raw)
		case 2:
			envelope.seqID = int64(field.varint)
		case 3:
			envelope.errorCode = int(field.varint)
		case 4:
			envelope.payload = append([]byte(nil), field.raw...)
		case 5:
			envelope.errorMsg = string(field.raw)
		case 6:
			envelope.errorData = string(field.raw)
		}
		return nil
	})
	return envelope, err
}

// buildRegisterRequest returns the payload of Basic.Register.
func buildRegisterRequest(instanceID, uid int64) []byte {
	appInfo := appendStringField(nil, 4, clientLiveSdkVersion)
	appInfo = appendStringField(appInfo, 5, linkVersion)
	deviceInfo := appendVarintField(nil, 1, h5PlatformType)
	deviceInfo = appendStringField(deviceInfo, 3, "h5")
	common := appendStringField(nil, 1, kpn)
	common = appendStringField(common, 2, kpf)
	if uid != 0 {
		common = appendVarintField(common, 4, uid)
	}

	out := appendBytesField(nil, 1, appInfo)
	out = appendBytesField(out, 2, deviceInfo)
	out = appendVarintField(out, 4, presenceOnline)
	out = appendVarintField(out, 5, appInForeground)
	if instanceID != 0 {
		out = appendVarintField(out, 8, instanceID)
	}
	out = appendBytesField(out, 11, common)
	return out
}

// buildKeepAliveRequest returns the payload of Basic.KeepAlive.
func buildKeepAliveRequest() []byte {
	out := appendVarintField(nil, 1, presenceOnline)
	return appendVarintField(out, 2, appInForeground)
}

// buildEnterRoomRequest returns the payload of the enter-room command.
func buildEnterRoomRequest(enterRoomAttach string) []byte {
	out := appendStringField(nil, 4, enterRoomAttach)
	return appendStringField(out, 5, clientLiveSdkVersion)
}

// buildHeartbeatRequest returns the payload of the heartbeat command.
func buildHeartbeatRequest(now time.Time, sequence int64) []byte {
	out := appendVarintField(nil, 1, now.UnixMilli())
	return appendVarintField(out, 2, sequence)
}

// buildCsCmd wraps a room command.
func buildCsCmd(cmdType string, payload []byte, ticket, liveID string) []byte {
	out := appendStringField(nil, 1, cmdType)
	if len(payload) > 0 {
		out = appendBytesField(out, 2, payload)
	}
	out = appendStringField(out, 3, ticket)
	return appendStringField(out, 4, liveID)
}

// registerResponse carries the per-session key and instance id.
type registerResponse struct {
	sessionKey []byte
	instanceID int64
}

func decodeRegisterResponse(data []byte) registerResponse {
	var response registerResponse
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 2:
			response.sessionKey = append([]byte(nil), field.raw...)
		case 3:
			response.instanceID = int64(field.varint)
		}
		return nil
	})
	return response
}

// csCmdAck acknowledges one room command.
type csCmdAck struct {
	cmdType   string
	errorCode int
	errorMsg  string
	payload   []byte
}

func decodeCsCmdAck(data []byte) csCmdAck {
	var ack csCmdAck
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			ack.cmdType = string(field.raw)
		case 2:
			ack.errorCode = int(field.varint)
		case 3:
			ack.errorMsg = string(field.raw)
		case 4:
			ack.payload = append([]byte(nil), field.raw...)
		}
		return nil
	})
	return ack
}

// heartbeatInterval returns the server-requested heartbeat interval.
func heartbeatInterval(payload []byte) time.Duration {
	interval := int64(0)
	_ = walkFrameFields(payload, func(field frameField) error {
		if field.number == 1 {
			interval = int64(field.varint)
		}
		return nil
	})
	if interval <= 0 {
		interval = 10000
	}
	// Guard against a server value that would hammer the connection.
	if interval < 2000 {
		interval = 2000
	}
	if interval > 60000 {
		interval = 60000
	}
	return time.Duration(interval) * time.Millisecond
}

// scMessage is one pushed room message.
type scMessage struct {
	messageType     string
	compressionType int
	payload         []byte
}

func decodeScMessage(data []byte) scMessage {
	var message scMessage
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			message.messageType = string(field.raw)
		case 2:
			message.compressionType = int(field.varint)
		case 3:
			message.payload = append([]byte(nil), field.raw...)
		}
		return nil
	})
	return message
}

// statusChanged reports whether the room ended or was banned.
func statusChanged(data []byte) (closed bool, banned bool) {
	value := int64(-1)
	_ = walkFrameFields(data, func(field frameField) error {
		if field.number == 1 {
			value = int64(field.varint)
		}
		return nil
	})
	switch value {
	case 1:
		return true, false
	case 4:
		return true, true
	}
	return false, false
}

// signalItem is one entry of an action, state, or notify signal list.
type signalItem struct {
	signalType string
	payloads   [][]byte
}

// decodeSignalList reads the repeated item list shared by the three signal
// envelopes. Action items may carry several payloads of the same type.
func decodeSignalList(data []byte, repeatedPayload bool) []signalItem {
	items := []signalItem{}
	_ = walkFrameFields(data, func(field frameField) error {
		if field.number != 1 || field.typ != protowire.BytesType {
			return nil
		}
		item := signalItem{}
		_ = walkFrameFields(field.raw, func(inner frameField) error {
			switch inner.number {
			case 1:
				item.signalType = string(inner.raw)
			case 2:
				item.payloads = append(item.payloads, append([]byte(nil), inner.raw...))
			}
			return nil
		})
		if item.signalType != "" {
			items = append(items, item)
		}
		return nil
	})
	return items
}

// liveUser is the sender or subject of a room signal.
type liveUser struct {
	ID         string
	Name       string
	Avatar     string
	Badge      string
	IsManager  bool
	MedalName  string
	MedalLevel int
}

// decodeLiveUser reads a ZtLiveUserInfo message.
func decodeLiveUser(data []byte) liveUser {
	var user liveUser
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			user.ID = strconv.FormatInt(int64(field.varint), 10)
		case 2:
			user.Name = string(field.raw)
		case 3:
			if user.Avatar == "" && field.typ == protowire.BytesType {
				user.Avatar = imageNodeURL(field.raw)
			}
		case 4:
			user.Badge = string(field.raw)
		case 5:
			_ = walkFrameFields(field.raw, func(inner frameField) error {
				if inner.number == 1 {
					user.IsManager = int64(inner.varint) == 1
				}
				return nil
			})
		}
		return nil
	})
	if user.Badge != "" {
		name, level := decodeMedal(user.Badge)
		user.MedalName = name
		user.MedalLevel = level
	}
	return user
}

// imageNodeURL reads the url of one ImageCdnNode message.
func imageNodeURL(data []byte) string {
	url := ""
	_ = walkFrameFields(data, func(field frameField) error {
		if field.number == 2 && field.typ == protowire.BytesType && url == "" {
			url = string(field.raw)
		}
		return nil
	})
	return url
}

// decodeMedal reads the fan medal carried in the badge field. AcFun sends it
// as a JSON string, and only when the viewer wears a medal.
func decodeMedal(badge string) (string, int) {
	var payload struct {
		MedalInfo struct {
			ClubName string `json:"clubName"`
			Level    int    `json:"level"`
		} `json:"medalInfo"`
	}
	if err := json.Unmarshal([]byte(badge), &payload); err != nil {
		return "", 0
	}
	return strings.TrimSpace(payload.MedalInfo.ClubName), payload.MedalInfo.Level
}
