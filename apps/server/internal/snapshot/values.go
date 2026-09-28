package snapshot

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func RestoreJSONObject(value interface{}) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{}
	}
	if object, ok := value.(map[string]interface{}); ok && object != nil {
		return object
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return map[string]interface{}{}
	}
	var object map[string]interface{}
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return map[string]interface{}{}
	}
	return object
}

func RestoreStringSlice(value interface{}) []string {
	raw, _ := json.Marshal(value)
	var values []string
	_ = json.Unmarshal(raw, &values)
	return values
}

func RestoreInt64(value interface{}) int64 {
	key, ok := RestoreRefKey(value)
	if !ok {
		return 0
	}
	parsed, _ := strconv.ParseInt(key, 10, 64)
	return parsed
}

func DecodeRestoreRows(rawRows json.RawMessage) ([]map[string]interface{}, error) {
	if len(rawRows) == 0 || string(rawRows) == "[]" {
		return []map[string]interface{}{}, nil
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal(rawRows, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []map[string]interface{}{}
	}
	return rows, nil
}

func RestoreRefKey(value interface{}) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return "", false
		}
		return v, true
	case float64:
		return strconv.FormatInt(int64(v), 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int:
		return strconv.Itoa(v), true
	case json.Number:
		return v.String(), true
	default:
		text := strings.TrimSpace(fmt.Sprint(v))
		return text, text != ""
	}
}

func IsZeroRestoreRef(value interface{}) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		v = strings.TrimSpace(v)
		return v == "" || v == "0"
	case float64:
		return v == 0
	case int64:
		return v == 0
	case int:
		return v == 0
	case json.Number:
		return v.String() == "0"
	default:
		return false
	}
}

func StringFromJSON(value interface{}) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}
