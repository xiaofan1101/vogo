package remoteconfig

import (
	"encoding/json"
	"math"
	"strings"
)

// 以下函数从远程配置（JSON 解码后的 map）里按类型取值，类型不符时第二个返回值为 false。

func Object(value any) (map[string]any, bool) {
	result, ok := value.(map[string]any)
	return result, ok
}

// StringSlice 取字符串数组，含空白项时视为不合格。
func StringSlice(value any) ([]string, bool) {
	switch items := value.(type) {
	case []string:
		result := append([]string(nil), items...)
		for _, item := range result {
			if strings.TrimSpace(item) == "" {
				return nil, false
			}
		}
		return result, true
	case []any:
		result := make([]string, 0, len(items))
		for _, item := range items {
			text, ok := item.(string)
			if !ok || strings.TrimSpace(text) == "" {
				return nil, false
			}
			result = append(result, text)
		}
		return result, true
	default:
		return nil, false
	}
}

func Integer(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		if typed >= math.MinInt64 && typed <= math.MaxInt64 && typed == math.Trunc(typed) {
			return int64(typed), true
		}
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	}
	return 0, false
}

func PositiveInt(value any) (int, bool) {
	parsed, ok := Integer(value)
	if !ok || parsed <= 0 || int64(int(parsed)) != parsed {
		return 0, false
	}
	return int(parsed), true
}

// HasOnlyKeys 判断 values 里是否只有 allowed 列出的键。
func HasOnlyKeys(values map[string]any, allowed ...string) bool {
	set := make(map[string]struct{}, len(allowed))
	for _, item := range allowed {
		set[item] = struct{}{}
	}
	for key := range values {
		if _, ok := set[key]; !ok {
			return false
		}
	}
	return true
}
