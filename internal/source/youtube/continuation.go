package youtube

import (
	"encoding/base64"
	"strings"
	"time"
)

// The live chat continuation is a hand-built protobuf. YouTube's web client
// builds the same structure in the browser; deriving it locally avoids scraping
// the watch page and keeps polling independent of page markup.

func pbVarint(field int, value uint64) []byte {
	out := make([]byte, 0, 20)
	out = appendUvarint(out, uint64(field)<<3)
	out = appendUvarint(out, value)
	return out
}

func pbBytes(field int, value []byte) []byte {
	out := make([]byte, 0, len(value)+20)
	out = appendUvarint(out, uint64(field)<<3|2)
	out = appendUvarint(out, uint64(len(value)))
	out = append(out, value...)
	return out
}

func pbString(field int, value string) []byte {
	return pbBytes(field, []byte(value))
}

func appendUvarint(dst []byte, value uint64) []byte {
	for value >= 0x80 {
		dst = append(dst, byte(value)|0x80)
		value >>= 7
	}
	return append(dst, byte(value))
}

func join(parts ...[]byte) []byte {
	size := 0
	for _, part := range parts {
		size += len(part)
	}
	out := make([]byte, 0, size)
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// buildLiveContinuation returns the percent-encoded continuation for an active
// broadcast. chatType 1 is the full chat; top chat uses 4.
func buildLiveContinuation(videoID, channelID string, now time.Time) string {
	chatType := uint64(1)
	header := join(
		pbBytes(1, join(
			pbBytes(3, pbString(1, videoID)),
			pbBytes(5, join(pbString(1, channelID), pbString(2, videoID))),
		)),
		pbBytes(3, pbBytes(48687757, pbString(1, videoID))),
		pbVarint(4, 1),
	)
	body := join(
		pbVarint(1, 0),
		pbVarint(2, 0),
		pbVarint(3, 0),
		pbVarint(4, 0),
		pbString(7, ""),
		pbVarint(8, 0),
		pbString(9, ""),
		pbVarint(10, micros(now)),
		pbVarint(11, 3),
		pbVarint(15, 0),
	)
	entity := join(
		pbString(3, base64.URLEncoding.EncodeToString(header)),
		pbVarint(5, micros(now)),
		pbVarint(6, 0),
		pbVarint(7, 0),
		pbVarint(8, 1),
		pbString(9, string(body)),
		pbVarint(10, micros(now)-3_000_000),
		pbVarint(11, micros(now)-600_000_000),
		pbVarint(13, chatType),
		pbString(16, string(pbVarint(1, chatType))),
		pbVarint(17, 0),
		pbString(19, string(pbVarint(1, 0))),
		pbVarint(20, micros(now)),
	)
	encoded := base64.URLEncoding.EncodeToString(pbBytes(119693434, entity))
	// The web client percent-encodes the base64 padding inside the JSON body.
	return strings.ReplaceAll(encoded, "=", "%3D")
}

func micros(t time.Time) uint64 {
	return uint64(t.UnixMicro())
}
