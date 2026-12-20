package fieldpolicy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// DuplicateParamKeyError 表示以 JSON 字符串提交的参数里，同一个对象出现了重复的键。
type DuplicateParamKeyError struct {
	Key string
}

func (e DuplicateParamKeyError) Error() string {
	return fmt.Sprintf("参数中的键 %s 重复", e.Key)
}

// ExpandParams 返回 params 的副本：路由声明了下级路径的参数（例如 deliverySettings.channels 里的 deliverySettings）
// 以合法的 JSON 字符串提交时，换成解码后的对象或数组，逐层继续。GoFrame 绑定时把合法的 JSON 字符串直接反序列化进
// 结构体字段，键名按大小写折叠匹配，字段守卫只有在同样的嵌套结构上检查别名键和受限字段，才能与绑定结果一致。
// 叶子参数不展开：字符串类型的字段（如内容、备注）恰好是 JSON 时，GoFrame 按原字符串绑定，守卫也按原值比较。
//
// 反序列化进结构体时，同一对象里重复的键会把 map 和结构体的内容合并在一起，按 map 解码却只剩最后一次，
// 因此展开的 JSON 里任何一层出现重复的键都返回 DuplicateParamKeyError。
func ExpandParams(route Route, params map[string]any) (map[string]any, error) {
	return routeKeyTree(route).expandObject(params)
}

func (tree keyTree) expandObject(object map[string]any) (map[string]any, error) {
	result := make(map[string]any, len(object))
	for key, value := range object {
		result[key] = value
	}
	for segment, child := range tree {
		name := strings.TrimSuffix(segment, "[]")
		value, present := result[name]
		isArray := strings.HasSuffix(segment, "[]")
		if !present || (len(child) == 0 && !isArray) {
			continue
		}
		expanded, err := child.expandValue(value, isArray)
		if err != nil {
			return nil, err
		}
		result[name] = expanded
	}
	return result, nil
}

// expandValue 展开声明为对象（isArray 为 false）或对象数组的参数值；解码结果不是对应的结构时保留原值。
func (tree keyTree) expandValue(value any, isArray bool) (any, error) {
	if text, ok := value.(string); ok {
		decoded, err := decodeJSONParam(text)
		if err != nil {
			return nil, err
		}
		if _, isObject := decoded.(map[string]any); isObject && !isArray {
			value = decoded
		}
		if _, isRows := decoded.([]any); isRows && isArray {
			value = decoded
		}
	}
	if isArray {
		rows, ok := value.([]any)
		if !ok {
			return value, nil
		}
		expanded := make([]any, len(rows))
		for index, row := range rows {
			item, err := tree.expandValue(row, false)
			if err != nil {
				return nil, err
			}
			expanded[index] = item
		}
		return expanded, nil
	}
	object, ok := value.(map[string]any)
	if !ok {
		return value, nil
	}
	return tree.expandObject(object)
}

// decodeJSONParam 按 GoFrame 判断 JSON 字符串的规则（json.Valid）解码 text，数字保留为 json.Number；
// text 不是合法 JSON 时返回 nil。
func decodeJSONParam(text string) (any, error) {
	data := []byte(text)
	if !json.Valid(data) {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decodeJSONValue(decoder)
}

// decodeJSONValue 逐个读取 JSON 记号构造值，同一对象里出现重复的键时返回 DuplicateParamKeyError。
func decodeJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return token, nil
	}
	switch delimiter {
	case '{':
		object := map[string]any{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, _ := keyToken.(string)
			if _, exists := object[key]; exists {
				return nil, DuplicateParamKeyError{Key: key}
			}
			if object[key], err = decodeJSONValue(decoder); err != nil {
				return nil, err
			}
		}
		_, err = decoder.Token()
		return object, err
	case '[':
		rows := []any{}
		for decoder.More() {
			row, err := decodeJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
		_, err = decoder.Token()
		return rows, err
	}
	return nil, gerror.Newf("unexpected JSON delimiter %v", delimiter)
}
