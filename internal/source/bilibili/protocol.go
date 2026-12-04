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

func readPacket(r io.Reader) (packet, error) {
	header := make([]byte, headerLen)
	if _, err := io.ReadFull(r, header); err != nil {
		return packet{}, err
	}
	length := int(binary.BigEndian.Uint32(header[0:4]))
	if length < headerLen || length > maxPacketSize {
		return packet{}, fmt.Errorf("invalid packet length %d", length)
	}
	ver := binary.BigEndian.Uint16(header[6:8])
	op := int32(binary.BigEndian.Uint32(header[8:12]))
	body := make([]byte, length-headerLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return packet{}, err
	}
	return packet{version: ver, op: op, body: body}, nil
}

// decodeFrame expands every packet in one transport frame, including nested
// packets produced by zlib/brotli compression.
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
		ver := binary.BigEndian.Uint16(data[4+2 : 4+4])
		op := int32(binary.BigEndian.Uint32(data[8:12]))
		body := data[headerLen:length]
		data = data[length:]
		switch ver {
		case 2:
			raw, err := zlib.NewReader(bytes.NewReader(body))
			if err != nil {
				return fmt.Errorf("decompress zlib packet: %w", err)
			}
			expanded, readErr := io.ReadAll(io.LimitReader(raw, maxPacketSize))
			closeErr := raw.Close()
			if readErr != nil {
				return fmt.Errorf("read zlib packet: %w", readErr)
			}
			if closeErr != nil {
				return fmt.Errorf("close zlib packet: %w", closeErr)
			}
			if err := decodeInto(expanded, out, depth+1); err != nil {
				return err
			}
		case 3:
			raw := brotli.NewReader(bytes.NewReader(body))
			expanded, err := io.ReadAll(io.LimitReader(raw, maxPacketSize))
			if err != nil {
				return fmt.Errorf("decompress brotli packet: %w", err)
			}
			if err := decodeInto(expanded, out, depth+1); err != nil {
				return err
			}
		default:
			*out = append(*out, packet{version: ver, op: op, body: body})
		}
	}
	if len(data) != 0 {
		return errors.New("truncated packet frame")
	}
	return nil
}
