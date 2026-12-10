package acfun

import (
	"bytes"
	"compress/gzip"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func testKey() []byte {
	return []byte("0123456789abcdef")
}

func TestFrameRoundTrip(t *testing.T) {
	header := encodePacketHeader(packetHeader{
		appID:        13,
		uid:          1000000287053538,
		instanceID:   7,
		decodedLen:   11,
		encryption:   encryptionServiceToken,
		serviceToken: "acfun.api.visitor_st",
		seqID:        42,
	})
	plaintext := []byte("hello world")
	frame, err := packFrame(header, plaintext, testKey(), true)
	if err != nil {
		t.Fatalf("packFrame returned an error: %v", err)
	}
	if len(frame) < frameHeaderSize+len(header)+blockSize {
		t.Fatalf("frame is too short: %d bytes", len(frame))
	}
	gotHeader, gotPayload, err := unpackFrame(frame)
	if err != nil {
		t.Fatalf("unpackFrame returned an error: %v", err)
	}
	if !bytes.Equal(gotHeader, header) {
		t.Fatal("header did not survive the round trip")
	}
	decoded, err := decryptPayload(testKey(), gotPayload)
	if err != nil {
		t.Fatalf("decryptPayload returned an error: %v", err)
	}
	if !bytes.Equal(decoded, plaintext) {
		t.Fatalf("payload mismatch: %q", decoded)
	}
}

func TestFrameRejectsBadMagic(t *testing.T) {
	frame := make([]byte, frameHeaderSize)
	frame[0] = 0xAB
	if _, _, err := unpackFrame(frame); err == nil {
		t.Fatal("expected a magic number error")
	}
}

func TestUnpadRejectsCorruptPadding(t *testing.T) {
	if _, err := unpadPKCS7([]byte{1, 2, 3, 9}); err == nil {
		t.Fatal("expected a padding error")
	}
	if _, err := unpadPKCS7(nil); err == nil {
		t.Fatal("expected an empty payload error")
	}
}

func TestPacketHeaderDecode(t *testing.T) {
	data := appendVarintField(nil, 1, 13)
	data = appendVarintField(data, 7, 64)
	data = appendVarintField(data, 8, encryptionSessionKey)
	data = appendVarintField(data, 10, 99)
	header, err := decodePacketHeader(data)
	if err != nil {
		t.Fatalf("decodePacketHeader returned an error: %v", err)
	}
	if header.appID != 13 || header.decodedLen != 64 || header.encryption != encryptionSessionKey || header.seqID != 99 {
		t.Fatalf("unexpected header: %+v", header)
	}
}

func TestEncodeUpstreamKeepsSubBiz(t *testing.T) {
	body := encodeUpstream(commandRegister, 5, []byte("payload"))
	fields := map[protowire.Number]frameField{}
	if err := walkFrameFields(body, func(field frameField) error {
		fields[field.number] = field
		return nil
	}); err != nil {
		t.Fatalf("walkFrameFields returned an error: %v", err)
	}
	if string(fields[1].raw) != commandRegister {
		t.Fatalf("unexpected command %q", fields[1].raw)
	}
	if fields[2].varint != 5 {
		t.Fatalf("unexpected sequence %d", fields[2].varint)
	}
	if fields[3].varint != retryCount {
		t.Fatalf("unexpected retry count %d", fields[3].varint)
	}
	if string(fields[4].raw) != "payload" {
		t.Fatalf("unexpected payload %q", fields[4].raw)
	}
	if string(fields[9].raw) != subBiz {
		t.Fatalf("unexpected subBiz %q", fields[9].raw)
	}
}

func TestRegisterRequestCarriesDeviceAndUser(t *testing.T) {
	body := buildRegisterRequest(0, 1234)
	fields := map[protowire.Number]frameField{}
	if err := walkFrameFields(body, func(field frameField) error {
		fields[field.number] = field
		return nil
	}); err != nil {
		t.Fatalf("walkFrameFields returned an error: %v", err)
	}
	if fields[4].varint != presenceOnline || fields[5].varint != appInForeground {
		t.Fatal("register request lost its presence flags")
	}
	common := fields[11].raw
	seen := map[protowire.Number]frameField{}
	if err := walkFrameFields(common, func(field frameField) error {
		seen[field.number] = field
		return nil
	}); err != nil {
		t.Fatalf("walkFrameFields returned an error: %v", err)
	}
	if string(seen[1].raw) != kpn || string(seen[2].raw) != kpf || seen[4].varint != 1234 {
		t.Fatalf("unexpected common info: %+v", seen)
	}
}

func TestHeartbeatIntervalDefaults(t *testing.T) {
	if got := heartbeatInterval(nil); got.Milliseconds() != 10000 {
		t.Fatalf("unexpected default interval %v", got)
	}
	payload := appendVarintField(nil, 1, 25000)
	if got := heartbeatInterval(payload); got.Milliseconds() != 25000 {
		t.Fatalf("unexpected interval %v", got)
	}
	tiny := appendVarintField(nil, 1, 10)
	if got := heartbeatInterval(tiny); got.Milliseconds() != 2000 {
		t.Fatalf("interval was not clamped: %v", got)
	}
}

func TestDecodeGiftSignal(t *testing.T) {
	user := appendVarintField(nil, 1, 509259)
	user = appendStringField(user, 2, "观众")
	body := appendBytesField(nil, 1, user)
	body = appendVarintField(body, 2, 1700000000000)
	body = appendVarintField(body, 3, 17)
	body = appendVarintField(body, 4, 6)
	body = appendVarintField(body, 5, 3)
	body = appendStringField(body, 7, "combo-1")

	gift, err := decodeGift(body)
	if err != nil {
		t.Fatalf("decodeGift returned an error: %v", err)
	}
	if gift.giftID != 17 || gift.batchSize != 6 || gift.comboCount != 3 || gift.comboKey != "combo-1" {
		t.Fatalf("unexpected gift: %+v", gift)
	}
	if gift.user.Name != "观众" || gift.user.ID != "509259" {
		t.Fatalf("unexpected sender: %+v", gift.user)
	}
	if gift.total() != 18 {
		t.Fatalf("unexpected total %d", gift.total())
	}
}

func TestDecodeCommentAndMedal(t *testing.T) {
	badge := `{"medalInfo":{"uperId":1,"userId":2,"clubName":"糖芯蛋","level":16}}`
	user := appendVarintField(nil, 1, 7)
	user = appendStringField(user, 2, "弹幕用户")
	user = appendStringField(user, 4, badge)
	avatar := appendStringField(nil, 2, "https://example.invalid/a.png")
	user = appendBytesField(user, 3, avatar)
	identity := appendVarintField(nil, 1, 1)
	user = appendBytesField(user, 5, identity)

	body := appendStringField(nil, 1, "晚上好")
	body = appendVarintField(body, 2, 1700000000123)
	body = appendBytesField(body, 3, user)

	content, sentAt, decoded := decodeComment(body)
	if content != "晚上好" || decoded.Name != "弹幕用户" {
		t.Fatalf("unexpected comment: %q %q", content, decoded.Name)
	}
	if sentAt.UnixMilli() != 1700000000123 {
		t.Fatalf("unexpected send time %v", sentAt)
	}
	if decoded.MedalName != "糖芯蛋" || decoded.MedalLevel != 16 {
		t.Fatalf("medal was not decoded: %+v", decoded)
	}
	if !decoded.IsManager {
		t.Fatal("manager flag was not decoded")
	}
	if decoded.Avatar != "https://example.invalid/a.png" {
		t.Fatalf("unexpected avatar %q", decoded.Avatar)
	}
}

func TestDecodeDisplayInfoUsesStrings(t *testing.T) {
	body := appendStringField(nil, 1, "109")
	body = appendStringField(body, 2, "2122")
	watching, likes := decodeDisplayInfo(body)
	if watching != "109" || likes != "2122" {
		t.Fatalf("unexpected display info %q %q", watching, likes)
	}
}

func TestDecodeActionSignalRepeatedPayloads(t *testing.T) {
	item := appendStringField(nil, 1, signalComment)
	item = appendBytesField(item, 2, []byte("first"))
	item = appendBytesField(item, 2, []byte("second"))
	body := appendBytesField(nil, 1, item)
	items := decodeSignalList(body, true)
	if len(items) != 1 {
		t.Fatalf("expected one item, got %d", len(items))
	}
	if len(items[0].payloads) != 2 {
		t.Fatalf("expected two payloads, got %d", len(items[0].payloads))
	}
}

func TestDecodeScMessageAndGzip(t *testing.T) {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write([]byte("compressed")); err != nil {
		t.Fatalf("cannot build the gzip sample: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("cannot close the gzip sample: %v", err)
	}
	body := appendStringField(nil, 1, scMessageAction)
	body = appendVarintField(body, 2, 2)
	body = appendBytesField(body, 3, buffer.Bytes())

	message := decodeScMessage(body)
	if message.messageType != scMessageAction || message.compressionType != 2 {
		t.Fatalf("unexpected message: %+v", message)
	}
	expanded, err := gunzipPayload(message.payload)
	if err != nil {
		t.Fatalf("gunzipPayload returned an error: %v", err)
	}
	if string(expanded) != "compressed" {
		t.Fatalf("unexpected payload %q", expanded)
	}
}

func TestStatusChanged(t *testing.T) {
	closed := appendVarintField(nil, 1, 1)
	if isClosed, _ := statusChanged(closed); !isClosed {
		t.Fatal("LIVE_CLOSED was not recognised")
	}
	banned := appendVarintField(nil, 1, 4)
	if isClosed, isBanned := statusChanged(banned); !isClosed || !isBanned {
		t.Fatal("LIVE_BANNED was not recognised")
	}
	other := appendVarintField(nil, 1, 2)
	if isClosed, _ := statusChanged(other); isClosed {
		t.Fatal("NEW_LIVE_OPENED must not close the session")
	}
}

func TestComboTrackerReportsDeltas(t *testing.T) {
	tracker := newComboTracker()
	if delta := tracker.delta("key", 1); delta != 1 {
		t.Fatalf("unexpected first delta %d", delta)
	}
	if delta := tracker.delta("key", 1); delta != 0 {
		t.Fatalf("a repeated total must not repeat the gift: %d", delta)
	}
	if delta := tracker.delta("key", 6); delta != 5 {
		t.Fatalf("unexpected delta %d", delta)
	}
	if delta := tracker.delta("", 4); delta != 4 {
		t.Fatalf("a keyless gift must pass through: %d", delta)
	}
	// A restarted combo reports a smaller total and must not lose gifts.
	if delta := tracker.delta("key", 2); delta != 2 {
		t.Fatalf("a restarted combo must report its full total: %d", delta)
	}
}
