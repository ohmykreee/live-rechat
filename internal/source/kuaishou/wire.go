package kuaishou

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"io"

	"google.golang.org/protobuf/encoding/protowire"
)

const maxKuaishouPayload = 32 << 20

// Kuaishou's web client decrypts rare AES-compressed frames with fixed keys.
// These are protocol constants published in its bundle, not user secrets.
var kuaishouAESKey = []byte("PPbzKKL7NB15leYy")
var kuaishouAESIV = []byte("JRODKJiolJ9xqso0")

type socketMessage struct {
	payloadType uint64
	compression uint64
	payload     []byte
}

func decodeSocketMessage(data []byte) (socketMessage, error) {
	var message socketMessage
	err := walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.VarintType {
				message.payloadType = varint
			}
		case 2:
			if typ == protowire.VarintType {
				message.compression = varint
			}
		case 3:
			if typ == protowire.BytesType {
				message.payload = append([]byte(nil), raw...)
			}
		}
		return nil
	})
	if err != nil {
		return socketMessage{}, err
	}
	return message, nil
}

func decompressPayload(compression uint64, payload []byte) ([]byte, error) {
	switch compression {
	case 0, 1:
		return payload, nil
	case 2:
		reader, err := gzip.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("decompress gzip: %w", err)
		}
		defer reader.Close()
		data, err := io.ReadAll(io.LimitReader(reader, maxKuaishouPayload))
		if err != nil {
			return nil, fmt.Errorf("read gzip payload: %w", err)
		}
		return data, nil
	case 3:
		block, err := aes.NewCipher(kuaishouAESKey)
		if err != nil {
			return nil, err
		}
		if len(payload) == 0 || len(payload)%aes.BlockSize != 0 {
			return nil, errors.New("invalid AES payload length")
		}
		plain := make([]byte, len(payload))
		cipher.NewCBCDecrypter(block, kuaishouAESIV).CryptBlocks(plain, payload)
		plain = unpadPKCS7(plain)
		return plain, nil
	default:
		return nil, fmt.Errorf("unsupported compression type %d", compression)
	}
}

func unpadPKCS7(data []byte) []byte {
	if len(data) == 0 {
		return data
	}
	padding := int(data[len(data)-1])
	if padding <= 0 || padding > aes.BlockSize || padding > len(data) {
		return data
	}
	for _, b := range data[len(data)-padding:] {
		if int(b) != padding {
			return data
		}
	}
	return data[:len(data)-padding]
}

type userInfo struct {
	PrincipalID string
	UserName    string
	HeadURL     string
}

func decodeUserInfo(data []byte) userInfo {
	var user userInfo
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			user.PrincipalID = string(raw)
		case 2:
			user.UserName = string(raw)
		case 3:
			user.HeadURL = string(raw)
		}
		return nil
	})
	return user
}

type commentFeed struct {
	ID      string
	User    userInfo
	Content string
	Color   string
}

type likeFeed struct {
	ID   string
	User userInfo
}

type shareFeed struct {
	ID                 string
	User               userInfo
	ThirdPartyPlatform uint64
}

type giftFeed struct {
	ID         string
	User       userInfo
	Time       uint64
	GiftID     uint64
	BatchSize  uint64
	ComboCount uint64
	MergeKey   string
}

type feedPush struct {
	DisplayWatchingCount string
	DisplayLikeCount     string
	Comments             []commentFeed
	Likes                []likeFeed
	Shares               []shareFeed
	Gifts                []giftFeed
	SystemNotices        []systemNotice
}

type systemNotice struct {
	ID      string
	User    userInfo
	Content string
}

func decodeFeedPush(data []byte) (feedPush, error) {
	var feed feedPush
	err := walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			feed.DisplayWatchingCount = string(raw)
		case 2:
			feed.DisplayLikeCount = string(raw)
		case 5:
			feed.Comments = append(feed.Comments, decodeComment(raw))
		case 8:
			feed.Likes = append(feed.Likes, decodeLike(raw))
		case 9:
			feed.Gifts = append(feed.Gifts, decodeGift(raw))
		case 11:
			feed.SystemNotices = append(feed.SystemNotices, decodeSystemNotice(raw))
		case 12:
			feed.Shares = append(feed.Shares, decodeShare(raw))
		}
		return nil
	})
	return feed, err
}

func decodeComment(data []byte) commentFeed {
	var item commentFeed
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			item.ID = string(raw)
		case 2:
			item.User = decodeUserInfo(raw)
		case 3:
			item.Content = string(raw)
		case 6:
			item.Color = string(raw)
		}
		return nil
	})
	return item
}

func decodeLike(data []byte) likeFeed {
	var item likeFeed
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			item.ID = string(raw)
		case 2:
			item.User = decodeUserInfo(raw)
		}
		return nil
	})
	return item
}

func decodeShare(data []byte) shareFeed {
	var item shareFeed
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				item.ID = string(raw)
			}
		case 2:
			if typ == protowire.BytesType {
				item.User = decodeUserInfo(raw)
			}
		case 4:
			if typ == protowire.VarintType {
				item.ThirdPartyPlatform = varint
			}
		}
		return nil
	})
	return item
}

func decodeGift(data []byte) giftFeed {
	var item giftFeed
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				item.ID = string(raw)
			}
		case 2:
			if typ == protowire.BytesType {
				item.User = decodeUserInfo(raw)
			}
		case 3:
			if typ == protowire.VarintType {
				item.Time = varint
			}
		case 4:
			if typ == protowire.VarintType {
				item.GiftID = varint
			}
		case 6:
			if typ == protowire.BytesType {
				item.MergeKey = string(raw)
			}
		case 7:
			if typ == protowire.VarintType {
				item.BatchSize = varint
			}
		case 8:
			if typ == protowire.VarintType {
				item.ComboCount = varint
			}
		}
		return nil
	})
	return item
}

func decodeSystemNotice(data []byte) systemNotice {
	var item systemNotice
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			item.ID = string(raw)
		case 2:
			item.User = decodeUserInfo(raw)
		case 4:
			item.Content = string(raw)
		}
		return nil
	})
	return item
}

type watchingUser struct {
	User    userInfo
	Offline bool
	Tuhao   bool
}

type watchingList struct {
	Users                []watchingUser
	DisplayWatchingCount string
}

func decodeWatchingList(data []byte) watchingList {
	var list watchingList
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				list.Users = append(list.Users, decodeWatchingUser(raw))
			}
		case 2:
			if typ == protowire.BytesType {
				list.DisplayWatchingCount = string(raw)
			}
		}
		return nil
	})
	return list
}

func decodeWatchingUser(data []byte) watchingUser {
	var user watchingUser
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				user.User = decodeUserInfo(raw)
			}
		case 2:
			if typ == protowire.VarintType {
				user.Offline = varint != 0
			}
		case 3:
			if typ == protowire.VarintType {
				user.Tuhao = varint != 0
			}
		}
		return nil
	})
	return user
}

// decodeError extracts SCWebError code/message.
func decodeError(data []byte) (uint64, string) {
	var code uint64
	var message string
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		if number == 1 && typ == protowire.VarintType {
			code = varint
		}
		if number == 2 && typ == protowire.BytesType {
			message = string(raw)
		}
		return nil
	})
	return code, message
}

func walkFields(data []byte, fn func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error) error {
	for len(data) > 0 {
		number, typ, tagLength := protowire.ConsumeTag(data)
		if tagLength < 0 {
			return protowire.ParseError(tagLength)
		}
		data = data[tagLength:]
		var varint uint64
		var raw []byte
		var consumed int
		switch typ {
		case protowire.VarintType:
			varint, consumed = protowire.ConsumeVarint(data)
			if consumed < 0 {
				return protowire.ParseError(consumed)
			}
			data = data[consumed:]
		case protowire.BytesType:
			raw, consumed = protowire.ConsumeBytes(data)
			if consumed < 0 {
				return protowire.ParseError(consumed)
			}
			data = data[consumed:]
		case protowire.Fixed32Type:
			_, consumed = protowire.ConsumeFixed32(data)
			if consumed < 0 {
				return protowire.ParseError(consumed)
			}
			data = data[consumed:]
		case protowire.Fixed64Type:
			_, consumed = protowire.ConsumeFixed64(data)
			if consumed < 0 {
				return protowire.ParseError(consumed)
			}
			data = data[consumed:]
		case protowire.StartGroupType:
			_, consumed = protowire.ConsumeGroup(number, data)
			if consumed < 0 {
				return protowire.ParseError(consumed)
			}
			data = data[consumed:]
		default:
			return fmt.Errorf("unsupported wire type %d", typ)
		}
		if err := fn(number, typ, varint, raw); err != nil {
			return err
		}
	}
	return nil
}

func appendStringField(dst []byte, number protowire.Number, value string) []byte {
	dst = protowire.AppendTag(dst, number, protowire.BytesType)
	return protowire.AppendString(dst, value)
}

func buildEnterRoom(token, liveStreamID, pageID string) []byte {
	inner := make([]byte, 0, len(token)+len(liveStreamID)+len(pageID)+24)
	inner = appendStringField(inner, 1, token)
	inner = appendStringField(inner, 2, liveStreamID)
	if pageID != "" {
		inner = appendStringField(inner, 7, pageID)
	}
	inner = appendStringField(inner, 8, "KUAISHOU_H5")
	inner = appendStringField(inner, 9, "OUTSIDE_IOS_H5")
	outer := protowire.AppendTag(nil, 1, protowire.VarintType)
	outer = protowire.AppendVarint(outer, 200)
	outer = protowire.AppendTag(outer, 3, protowire.BytesType)
	outer = protowire.AppendBytes(outer, inner)
	return outer
}

func buildHeartbeat(timestampMillis uint64) []byte {
	inner := protowire.AppendTag(nil, 1, protowire.VarintType)
	inner = protowire.AppendVarint(inner, timestampMillis)
	outer := protowire.AppendTag(nil, 1, protowire.VarintType)
	outer = protowire.AppendVarint(outer, 1)
	outer = protowire.AppendTag(outer, 3, protowire.BytesType)
	outer = protowire.AppendBytes(outer, inner)
	return outer
}
