package osc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

type oscMessage struct {
	Address string
	Tags    string
	Args    []any
}

func decodeOSC(data []byte) (oscMessage, error) {
	address, rest, err := readPaddedString(data)
	if err != nil {
		return oscMessage{}, err
	}
	if address == "#bundle" {
		return oscMessage{Address: address, Tags: "#bundle"}, nil
	}
	tags, rest, err := readPaddedString(rest)
	if err != nil {
		return oscMessage{}, err
	}
	if !strings.HasPrefix(tags, ",") {
		return oscMessage{}, errors.New("OSC type tag string missing")
	}
	message := oscMessage{Address: address, Tags: tags[1:]}
	for _, tag := range []byte(tags[1:]) {
		switch tag {
		case 'i':
			if len(rest) < 4 {
				return oscMessage{}, errors.New("truncated int argument")
			}
			message.Args = append(message.Args, int32(binary.BigEndian.Uint32(rest[:4])))
			rest = rest[4:]
		case 'f':
			if len(rest) < 4 {
				return oscMessage{}, errors.New("truncated float argument")
			}
			message.Args = append(message.Args, math.Float32frombits(binary.BigEndian.Uint32(rest[:4])))
			rest = rest[4:]
		case 's':
			value, remaining, err := readPaddedString(rest)
			if err != nil {
				return oscMessage{}, err
			}
			message.Args = append(message.Args, value)
			rest = remaining
		case 'b':
			if len(rest) < 4 {
				return oscMessage{}, errors.New("truncated blob argument")
			}
			size := int(int32(binary.BigEndian.Uint32(rest[:4])))
			if size < 0 || len(rest) < 4+size {
				return oscMessage{}, errors.New("truncated blob")
			}
			message.Args = append(message.Args, fmt.Sprintf("<blob %d bytes>", size))
			rest = rest[4:]
			padded := size
			for padded%4 != 0 {
				padded++
			}
			if len(rest) >= padded {
				rest = rest[padded:]
			}
		case 'T':
			message.Args = append(message.Args, true)
		case 'F':
			message.Args = append(message.Args, false)
		case 'N':
			message.Args = append(message.Args, nil)
		default:
			return oscMessage{}, fmt.Errorf("unsupported OSC type %q", tag)
		}
	}
	return message, nil
}

func readPaddedString(data []byte) (string, []byte, error) {
	if len(data) == 0 {
		return "", nil, errors.New("empty OSC string")
	}
	index := 0
	for index < len(data) && data[index] != 0 {
		index++
	}
	if index == len(data) {
		return "", nil, errors.New("unterminated OSC string")
	}
	value := string(data[:index])
	next := index + 1
	for next%4 != 0 {
		next++
	}
	if next > len(data) {
		return "", nil, errors.New("truncated OSC padding")
	}
	return value, data[next:], nil
}
