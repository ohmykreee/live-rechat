package acfun

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

// AcFun live runs on the Kuaishou link transport. Every frame is a 12-byte
// prefix followed by a plaintext protobuf header and an AES-128-CBC payload
// whose 16-byte IV is the first block of that payload.
const (
	frameMagic      = 0xABCD0001
	frameHeaderSize = 12
	maxFramePayload = 8 << 20
	blockSize       = aes.BlockSize
)

// PacketHeader.EncryptionMode values.
const (
	encryptionNone         = 0
	encryptionServiceToken = 1
	encryptionSessionKey   = 2
)

// packFrame serialises one upstream frame. The header is never encrypted.
func packFrame(header, plaintext, key []byte, encrypted bool) ([]byte, error) {
	payload := plaintext
	if encrypted {
		encryptedPayload, err := encryptPayload(key, plaintext)
		if err != nil {
			return nil, err
		}
		payload = encryptedPayload
	}
	out := make([]byte, frameHeaderSize, frameHeaderSize+len(header)+len(payload))
	binary.BigEndian.PutUint32(out[0:4], frameMagic)
	binary.BigEndian.PutUint32(out[4:8], uint32(len(header)))
	binary.BigEndian.PutUint32(out[8:12], uint32(len(payload)))
	out = append(out, header...)
	out = append(out, payload...)
	return out, nil
}

// unpackFrame splits one downstream frame into its header and sealed payload.
func unpackFrame(raw []byte) ([]byte, []byte, error) {
	if len(raw) < frameHeaderSize {
		return nil, nil, fmt.Errorf("frame is %d bytes, shorter than the %d-byte header", len(raw), frameHeaderSize)
	}
	if binary.BigEndian.Uint32(raw[0:4]) != frameMagic {
		return nil, nil, errors.New("frame does not start with the live frame magic")
	}
	headerLength := int(binary.BigEndian.Uint32(raw[4:8]))
	payloadLength := int(binary.BigEndian.Uint32(raw[8:12]))
	if headerLength < 0 || payloadLength < 0 || headerLength+payloadLength > maxFramePayload {
		return nil, nil, errors.New("frame length is out of range")
	}
	if len(raw) < frameHeaderSize+headerLength+payloadLength {
		return nil, nil, errors.New("frame is shorter than its declared length")
	}
	header := raw[frameHeaderSize : frameHeaderSize+headerLength]
	payload := raw[frameHeaderSize+headerLength : frameHeaderSize+headerLength+payloadLength]
	return header, payload, nil
}

// encryptPayload returns IV followed by the AES-128-CBC ciphertext.
func encryptPayload(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("cannot create the live cipher: %w", err)
	}
	padded := padPKCS7(plaintext, blockSize)
	iv := make([]byte, blockSize)
	if _, err := rand.Read(iv); err != nil {
		return nil, fmt.Errorf("cannot generate the live frame iv: %w", err)
	}
	out := make([]byte, blockSize+len(padded))
	copy(out, iv)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out[blockSize:], padded)
	return out, nil
}

// decryptPayload reverses encryptPayload.
func decryptPayload(key, payload []byte) ([]byte, error) {
	if len(payload) < blockSize {
		return nil, errors.New("encrypted payload is shorter than one block")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("cannot create the live cipher: %w", err)
	}
	ciphertext := payload[blockSize:]
	if len(ciphertext) == 0 || len(ciphertext)%blockSize != 0 {
		return nil, errors.New("encrypted payload is not a whole number of blocks")
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, payload[:blockSize]).CryptBlocks(plain, ciphertext)
	return unpadPKCS7(plain)
}

func padPKCS7(data []byte, size int) []byte {
	padding := size - len(data)%size
	out := make([]byte, len(data)+padding)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(padding)
	}
	return out
}

func unpadPKCS7(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("decrypted payload is empty")
	}
	padding := int(data[len(data)-1])
	if padding == 0 || padding > blockSize || padding > len(data) {
		return nil, errors.New("decrypted payload has invalid padding")
	}
	for _, b := range data[len(data)-padding:] {
		if int(b) != padding {
			return nil, errors.New("decrypted payload has inconsistent padding")
		}
	}
	return data[:len(data)-padding], nil
}

// frameField is one decoded protobuf field. raw is set for length-delimited
// fields, varint for numeric ones.
type frameField struct {
	number protowire.Number
	typ    protowire.Type
	varint uint64
	raw    []byte
}

// walkFrameFields iterates the top-level fields of a protobuf message. The
// callback may ignore fields it does not know.
func walkFrameFields(data []byte, fn func(frameField) error) error {
	for len(data) > 0 {
		number, typ, tagLength := protowire.ConsumeTag(data)
		if tagLength < 0 {
			return protowire.ParseError(tagLength)
		}
		data = data[tagLength:]
		field := frameField{number: number, typ: typ}
		var consumed int
		switch typ {
		case protowire.VarintType:
			field.varint, consumed = protowire.ConsumeVarint(data)
		case protowire.BytesType:
			field.raw, consumed = protowire.ConsumeBytes(data)
		case protowire.Fixed32Type:
			_, consumed = protowire.ConsumeFixed32(data)
		case protowire.Fixed64Type:
			_, consumed = protowire.ConsumeFixed64(data)
		case protowire.StartGroupType:
			_, consumed = protowire.ConsumeGroup(number, data)
		default:
			return fmt.Errorf("unsupported wire type %d", typ)
		}
		if consumed < 0 {
			return protowire.ParseError(consumed)
		}
		data = data[consumed:]
		if err := fn(field); err != nil {
			return err
		}
	}
	return nil
}

// appendVarintField appends one numeric field.
func appendVarintField(dst []byte, number protowire.Number, value int64) []byte {
	dst = protowire.AppendTag(dst, number, protowire.VarintType)
	return protowire.AppendVarint(dst, uint64(value))
}

// appendBytesField appends one length-delimited field.
func appendBytesField(dst []byte, number protowire.Number, value []byte) []byte {
	dst = protowire.AppendTag(dst, number, protowire.BytesType)
	return protowire.AppendBytes(dst, value)
}

// appendStringField appends one string field.
func appendStringField(dst []byte, number protowire.Number, value string) []byte {
	dst = protowire.AppendTag(dst, number, protowire.BytesType)
	return protowire.AppendString(dst, value)
}
