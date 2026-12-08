package fieldpolicy

import (
	"context"
	"encoding/json"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"
	"strconv"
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

// RecordAccess 是资源写入时服务层对单条已有记录的数据范围检查：记录在操作人的数据范围外时返回服务层自己的错误。
// 由拥有资源的服务注册，直接调用它写入时使用的检查函数，字段守卫不另写一份范围条件；没有行级数据范围的资源不注册。
// 检查不能对记录加锁，服务写入时自己加锁并复查。
type RecordAccess func(ctx context.Context, tx gdb.TX, id string) error

var recordAccess = map[string]RecordAccess{}

func RegisterRecordAccess(resource string, access RecordAccess) {
	if _, exists := recordAccess[resource]; exists {
		panic("duplicate field record access")
	}
	recordAccess[resource] = access
}

// CheckRecordAccess 按资源注册的服务层检查判断操作人能否操作记录 id；资源没有行级数据范围时返回 nil。
func CheckRecordAccess(ctx context.Context, tx gdb.TX, resource, id string) error {
	if access := recordAccess[resource]; access != nil {
		return access(ctx, tx, id)
	}
	return nil
}

// HasRecordAccess 报告资源是否注册了数据范围检查，供“每个按记录比对的资源都已决定范围口径”的不变量测试使用。
func HasRecordAccess(resource string) bool {
	return recordAccess[resource] != nil
}

// Int64RecordAccess 把按 bigint 主键检查的服务函数包装成 RecordAccess；不是整数的 ID 按无权访问处理。
func Int64RecordAccess(check func(context.Context, gdb.TX, int64) error) RecordAccess {
	return func(ctx context.Context, tx gdb.TX, id string) error {
		value, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return Denied()
		}
		return check(ctx, tx, value)
	}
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
