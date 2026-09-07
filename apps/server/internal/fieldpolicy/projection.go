package fieldpolicy

import (
	"context"
	"encoding/json"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"
	"strings"
)

// Readers are registered by the owning service at initialization. A projection
// supplies the same logical values its edit form uses (including decrypted job
// payloads and relationships); it is never serialized by the permission guard.
type RecordReader func(context.Context, gdb.TX, string) (map[string]any, error)

var readers = map[string]RecordReader{}

func RegisterRecordReader(resource string, reader RecordReader) {
	if _, exists := readers[resource]; exists {
		panic("duplicate field projection")
	}
	readers[resource] = reader
}
func ReadProjection(ctx context.Context, tx gdb.TX, resource, id string) (map[string]any, error) {
	if reader := readers[resource]; reader != nil {
		return reader(ctx, tx, id)
	}
	return nil, nil
}
func Object(value any) map[string]any {
	if result, ok := value.(map[string]any); ok {
		return result
	}
	var result map[string]any
	decoder := json.NewDecoder(strings.NewReader(gconv.String(value)))
	decoder.UseNumber()
	if decoder.Decode(&result) == nil {
		return result
	}
	return nil
}
func GetPath(value any, path []string) (any, bool) {
	if len(path) == 0 {
		return value, true
	}
	key := strings.TrimSuffix(path[0], "[]")
	obj := Object(value)
	child, ok := obj[key]
	if !ok {
		return nil, false
	}
	if strings.HasSuffix(path[0], "[]") {
		rows, ok := child.([]any)
		if !ok {
			return nil, false
		}
		values := []any{}
		for _, row := range rows {
			v, exists := GetPath(row, path[1:])
			if !exists {
				return nil, false
			}
			values = append(values, v)
		}
		return values, true
	}
	return GetPath(child, path[1:])
}
func MergeObject(stored, submitted any) any {
	a, b := Object(stored), Object(submitted)
	if a == nil || b == nil {
		if submitted == nil {
			return stored
		}
		return submitted
	}
	result := map[string]any{}
	for k, v := range a {
		result[k] = v
	}
	for k, v := range b {
		if a[k] != nil {
			result[k] = MergeObject(a[k], v)
		} else {
			result[k] = v
		}
	}
	return result
}
