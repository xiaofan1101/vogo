package contract

import (
	"reflect"
	"strconv"
	"strings"
)

func lowerFirst(value string) string {
	if value == "" {
		return ""
	}
	return strings.ToLower(value[:1]) + value[1:]
}

func hasTagOption(parts []string, option string) bool {
	for _, item := range parts[1:] {
		if item == option {
			return true
		}
	}
	return false
}

func validationRequired(value string) bool {
	rules := strings.Split(strings.SplitN(value, "#", 2)[0], "|")
	for _, rule := range rules {
		if rule == "required" {
			return true
		}
	}
	return false
}

// applyFieldTags 把字段的说明、默认值和校验规则写进 schema。校验规则按 GoFrame 的写法：foreach 让紧跟它的下一条规则
// 逐个校验切片元素（bail、ci 这类开关不算规则），其余规则校验整个字段。所以 max-length:100|foreach|length:0,32 是
// 最多 100 条（maxItems）、每条 0～32 个字符（items 的 minLength、maxLength）。
func applyFieldTags(schema map[string]interface{}, tag reflect.StructTag) {
	if description := tag.Get("dc"); description != "" {
		schema["description"] = description
	}
	if value := tag.Get("d"); value != "" {
		schema["default"] = typedTagValue(value, schema)
	}
	validation := strings.SplitN(tag.Get("v"), "#", 2)[0]
	pendingForeach := false
	for _, rule := range strings.Split(validation, "|") {
		name, _, _ := strings.Cut(rule, ":")
		if validationFlags[name] {
			pendingForeach = pendingForeach || name == "foreach"
			continue
		}
		target := schema
		if pendingForeach {
			pendingForeach = false
			items, ok := schema["items"].(map[string]interface{})
			if schema["type"] != "array" || !ok || items["$ref"] != nil {
				continue
			}
			items = cloneSchema(items)
			schema["items"] = items
			target = items
		}
		applyValidationRule(target, rule)
	}
}

// validationFlags 是 GoFrame 校验标签里的开关，不是规则。
var validationFlags = map[string]bool{"foreach": true, "bail": true, "ci": true}

// applyValidationRule 把一条校验规则写进 schema。
func applyValidationRule(schema map[string]interface{}, rule string) {
	name, value, found := strings.Cut(rule, ":")
	if !found {
		if rule == "email" {
			schema["format"] = "email"
		}
		return
	}
	switch name {
	case "in":
		parts := strings.Split(value, ",")
		enum := make([]interface{}, 0, len(parts))
		for _, part := range parts {
			enum = append(enum, typedTagValue(part, schema))
		}
		schema["enum"] = enum
	case "min":
		schema["minimum"] = typedNumber(value)
	case "max":
		schema["maximum"] = typedNumber(value)
	case "length":
		parts := strings.SplitN(value, ",", 2)
		if len(parts) == 2 {
			applyLength(schema, parts[0], parts[1])
		}
	case "min-length":
		applyLength(schema, value, "")
	case "max-length":
		applyLength(schema, "", value)
	case "regex":
		schema["pattern"] = value
	}
}

func typedTagValue(value string, schema map[string]interface{}) interface{} {
	switch schema["type"] {
	case "integer":
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
			return parsed
		}
	case "number":
		if parsed, err := strconv.ParseFloat(value, 64); err == nil {
			return parsed
		}
	case "boolean":
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return value
}

func typedNumber(value string) interface{} {
	if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
		return parsed
	}
	if parsed, err := strconv.ParseFloat(value, 64); err == nil {
		return parsed
	}
	return value
}

func applyLength(schema map[string]interface{}, minValue, maxValue string) {
	minKey, maxKey := "minLength", "maxLength"
	if schema["type"] == "array" {
		minKey, maxKey = "minItems", "maxItems"
	}
	if minValue != "" {
		schema[minKey] = typedNumber(minValue)
	}
	if maxValue != "" {
		schema[maxKey] = typedNumber(maxValue)
	}
}
