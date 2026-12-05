package bilibili

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/andybalholm/brotli"
)

const (
	opHeartbeat      = 2
	opHeartbeatReply = 3
	opCommand        = 5
	opAuth           = 7
	opAuthReply      = 8
	headerLen        = 16
	maxPacketSize    = 16 << 20
)

type packet struct {
	version uint16
	op      int32
	body    []byte
}

func encodePacket(version uint16, op int32, body []byte) []byte {
	buf := make([]byte, headerLen+len(body))
	binary.BigEndian.PutUint32(buf[0:4], uint32(len(buf)))
	binary.BigEndian.PutUint16(buf[4:6], headerLen)
	binary.BigEndian.PutUint16(buf[6:8], version)
	binary.BigEndian.PutUint32(buf[8:12], uint32(op))
	binary.BigEndian.PutUint32(buf[12:16], 1)
	copy(buf[16:], body)
	return buf
}

// readFrame reads one transport frame from a TCP connection. The returned
// bytes still need to be decoded into packets.
func readFrame(r io.Reader) ([]byte, error) {
	header := make([]byte, headerLen)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint32(header[0:4]))
	if length < headerLen || length > maxPacketSize {
		return nil, fmt.Errorf("invalid packet length %d", length)
	}
	frame := make([]byte, length)
	copy(frame, header)
	if _, err := io.ReadFull(r, frame[headerLen:]); err != nil {
		return nil, err
	}
	return frame, nil
}

// decodeFrame expands every packet in one transport frame, including nested
// packets produced by zlib/brotli compression. A malformed compressed body is
// an error, which is what the web channel expects.
func decodeFrame(frame []byte) ([]packet, error) {
	var out []packet
	if err := decodeInto(frame, &out, 0); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeInto(data []byte, out *[]packet, depth int) error {
	if depth > 4 {
		return errors.New("too many nested packets")
	}
	for len(data) >= headerLen {
		length := int(binary.BigEndian.Uint32(data[0:4]))
		if length < headerLen || length > len(data) || length > maxPacketSize {
			if len(data) == 0 {
				return nil
			}
			return fmt.Errorf("invalid packet frame length %d", length)
		}
		version := binary.BigEndian.Uint16(data[6:8])
		op := int32(binary.BigEndian.Uint32(data[8:12]))
		body := data[headerLen:length]
		data = data[length:]
		switch version {
		case 2, 3:
			expanded, err := inflate(version, body)
			if err != nil {
				return fmt.Errorf("decompress packet version %d: %w", version, err)
			}
			if err := decodeInto(expanded, out, depth+1); err != nil {
				return err
			}
		default:
			*out = append(*out, packet{version: version, op: op, body: body})
		}
	}
	if len(data) != 0 {
		return errors.New("truncated packet frame")
	}
	return nil
}

func inflate(version uint16, body []byte) ([]byte, error) {
	switch version {
	case 2:
		reader, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		expanded, readErr := io.ReadAll(io.LimitReader(reader, maxPacketSize))
		closeErr := reader.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return expanded, nil
	case 3:
		return io.ReadAll(io.LimitReader(brotli.NewReader(bytes.NewReader(body)), maxPacketSize))
	default:
		return nil, errors.New("packet is not compressed")
	}
}

// decodeLoose is used by the official channel, which marks some control
// packets as compressed even though their body is a plain count. Only command
// packets are expanded; a failed decompression falls back to the raw body so
// one unusual control frame cannot break the session.
func decodeLoose(frame []byte) []packet {
	return decodeLooseInto(frame, 0)
}

func decodeLooseInto(frame []byte, depth int) []packet {
	if depth > 4 {
		return nil
	}
	var out []packet
	for len(frame) >= headerLen {
		length := int(binary.BigEndian.Uint32(frame[0:4]))
		if length < headerLen || length > len(frame) || length > maxPacketSize {
			return out
		}
		version := binary.BigEndian.Uint16(frame[6:8])
		op := int32(binary.BigEndian.Uint32(frame[8:12]))
		body := frame[headerLen:length]
		frame = frame[length:]
		if op == opCommand && (version == 2 || version == 3) {
			if expanded, err := inflate(version, body); err == nil {
				out = append(out, decodeLooseInto(expanded, depth+1)...)
				continue
			}
		}
		out = append(out, packet{version: version, op: op, body: body})
	}
	return out
}
