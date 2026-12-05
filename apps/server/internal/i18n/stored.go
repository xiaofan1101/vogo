package i18n

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/encoding/gjson"
)

// 写进表里的系统文字：文字列存编码，参数存在同一行的 jsonb 列里，读出时按查看人的语言渲染。
// 参数里的 Message 存成 {"key": 编码, "params": 参数}，读出时还原，按同一语言翻译。

// EncodeParams 把参数转成可写进 jsonb 列的值。没有参数时返回空对象。
func EncodeParams(params Params) map[string]any {
	encoded := make(map[string]any, len(params))
	for name, value := range params {
		encoded[name] = encodeValue(value)
	}
	return encoded
}

func encodeValue(value any) any {
	switch typed := value.(type) {
	case Message:
		encoded := map[string]any{"key": typed.Key}
		if len(typed.Params) > 0 {
			encoded["params"] = EncodeParams(typed.Params)
		}
		return encoded
	case List:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = encodeValue(item)
		}
		return items
	case error:
		// 报错要先经 safelog.PublicMessage 转成编码和参数再存；漏转时不把原始报错（可能带 SQL、地址）写进表。
		return encodeValue(M("common.internal_error"))
	default:
		return value
	}
}

// ParamsJSON 把参数转成写进 jsonb 参数列的值。
func ParamsJSON(params Params) *gjson.Json {
	return gjson.New(EncodeParams(params))
}

// DecodeParams 从 jsonb 列读出的 JSON 还原参数。数字按原样文字保留，不丢精度；空值或无法解析时返回 nil。
func DecodeParams(raw string) Params {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var values map[string]any
	if err := decoder.Decode(&values); err != nil {
		return nil
	}
	return decodeParams(values)
}

func decodeParams(values map[string]any) Params {
	if len(values) == 0 {
		return nil
	}
	params := make(Params, len(values))
	for name, value := range values {
		params[name] = decodeValue(value)
	}
	return params
}

func decodeValue(value any) any {
	if items, ok := value.([]any); ok {
		list := make(List, len(items))
		for index, item := range items {
			list[index] = decodeValue(item)
		}
		return list
	}
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	key, ok := object["key"].(string)
	if !ok {
		return value
	}
	nested, _ := object["params"].(map[string]any)
	return Message{Key: key, Params: decodeParams(nested)}
}

// Stored 按请求语言渲染写进表里的文字：key 是文字列里存的编码，rawParams 是参数列的 JSON。
func Stored(ctx context.Context, key, rawParams string) string {
	return Text(FromContext(ctx), key, DecodeParams(rawParams))
}

// KeysWithPrefix 返回翻译表里以 prefix 开头的编码，按编码排序。
func KeysWithPrefix(prefix string) []string {
	return Keys(func(key string) bool { return strings.HasPrefix(key, prefix) })
}

// Keys 返回翻译表里满足 match 的编码，按编码排序；match 为 nil 时返回全部编码。
func Keys(match func(key string) bool) []string {
	keys := make([]string, 0)
	for key := range currentCatalog()[Default] {
		if match == nil || match(key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// MatchingKeys 返回 keys 里在指定语言下文案包含 keyword 的编码（不区分大小写，占位符不参与匹配）。
// 用于按页面上看到的文字搜索存编码的列：先找出匹配的编码，再按编码查表。
func MatchingKeys(lang Lang, keys []string, keyword string) []string {
	needle := strings.ToLower(strings.TrimSpace(keyword))
	matched := make([]string, 0)
	if needle == "" {
		return matched
	}
	templates := currentCatalog()[normalize(lang)]
	for _, key := range keys {
		text := placeholderPattern.ReplaceAllString(templates[key], "\x00")
		if strings.Contains(strings.ToLower(text), needle) {
			matched = append(matched, key)
		}
	}
	return matched
}
