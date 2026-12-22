package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// decodeRestoreJSON 解析备份里的 JSON，数字保留成 json.Number。备份里的编号多是大于 2^53 的雪花编号，解成 float64 会丢精度，
// 写回时编号被改掉，相近的编号还会撞成同一个。和 json.Unmarshal 一样，值后面不能再有别的内容。
func decodeRestoreJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("备份 JSON 的值后面还有多余内容")
	}
	return nil
}

func restoreInt64(value interface{}) int64 {
	key, ok := restoreRefKey(value)
	if !ok {
		return 0
	}
	parsed, _ := strconv.ParseInt(key, 10, 64)
	return parsed
}

func decodeRestoreRows(rawRows json.RawMessage) ([]map[string]interface{}, error) {
	if len(rawRows) == 0 || string(rawRows) == "[]" {
		return []map[string]interface{}{}, nil
	}
	var rows []map[string]interface{}
	if err := decodeRestoreJSON(rawRows, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []map[string]interface{}{}
	}
	return rows, nil
}

func restoreRefKey(value interface{}) (string, bool) {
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

func stringFromJSON(value interface{}) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}
