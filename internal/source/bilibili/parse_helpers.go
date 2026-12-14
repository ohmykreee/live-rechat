package bilibili

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func mapAt(root map[string]any, keys ...string) map[string]any {
	var current any = root
	for _, key := range keys {
		m, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current = m[key]
	}
	if m, ok := current.(map[string]any); ok {
		return m
	}
	return nil
}

func stringAt(root map[string]any, keys ...string) string {
	if len(keys) == 0 {
		return ""
	}
	m := mapAt(root, keys[:len(keys)-1]...)
	if m == nil {
		return ""
	}
	return stringify(m[keys[len(keys)-1]])
}

func firstString(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		if value, exists := m[key]; exists {
			if s := stringify(value); s != "" {
				return s
			}
		}
	}
	return ""
}

func stringify(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

// avatarURL normalizes a platform avatar URL. The web overlay only allows
// HTTPS images, and Bilibili still returns some avatars over plain HTTP.
func avatarURL(raw string) string {
	value := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(strings.ToLower(value), "http://"):
		return "https://" + value[len("http://"):]
	case strings.HasPrefix(value, "//"):
		return "https:" + value
	default:
		return value
	}
}

// danmuAvatar reads the sender avatar from the extended user payload that
// newer DANMU_MSG frames carry at info[0][15]. Older frames omit it or send
// the payload as a JSON string.
func danmuAvatar(info []any) string {
	if len(info) == 0 {
		return ""
	}
	head, ok := info[0].([]any)
	if !ok || len(head) <= 15 {
		return ""
	}
	var payload map[string]any
	switch value := head[15].(type) {
	case map[string]any:
		payload = value
	case string:
		if json.Unmarshal([]byte(value), &payload) != nil {
			return ""
		}
	}
	return stringAt(payload, "user", "base", "face")
}

func intAt(root map[string]any, keys ...any) int64 {
	if root == nil {
		return 0
	}
	var current any = root
	for _, key := range keys {
		switch k := key.(type) {
		case string:
			m, ok := current.(map[string]any)
			if !ok {
				return 0
			}
			current = m[k]
		case int:
			arr, ok := current.([]any)
			if !ok || k < 0 || k >= len(arr) {
				return 0
			}
			current = arr[k]
		}
	}
	return int64Value(current)
}

func int64Value(value any) int64 {
	switch v := value.(type) {
	case json.Number:
		n, _ := v.Int64()
		return n
	case float64:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	default:
		return 0
	}
}

func floatAt(root map[string]any, keys ...string) float64 {
	if len(keys) == 0 {
		return 0
	}
	m := mapAt(root, keys[:len(keys)-1]...)
	if m == nil {
		return 0
	}
	switch v := m[keys[len(keys)-1]].(type) {
	case json.Number:
		f, _ := v.Float64()
		return f
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	default:
		return 0
	}
}

func boolAt(root []any, index int) (bool, bool) {
	if index < 0 || index >= len(root) {
		return false, false
	}
	value, ok := root[index].(bool)
	return value, ok
}

func fanMedal(info []any, index int) (int, string) {
	if len(info) <= index {
		return 0, ""
	}
	medal, ok := info[index].([]any)
	if !ok || len(medal) < 2 {
		return 0, ""
	}
	return int(int64Value(medal[0])), stringify(medal[1])
}

func extractEntryName(copyWriting string) string {
	start := strings.Index(copyWriting, "<%")
	end := strings.Index(copyWriting, "%>")
	if start >= 0 && end > start {
		return copyWriting[start+2 : end]
	}
	return ""
}

func toInt(value any) int { return int(int64Value(value)) }

func arrayIntAt(array []any, indexes ...int) int64 {
	var current any = array
	for _, index := range indexes {
		arr, ok := current.([]any)
		if !ok || index < 0 || index >= len(arr) {
			return 0
		}
		current = arr[index]
	}
	return int64Value(current)
}

func joinRole(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " · " + b
}
