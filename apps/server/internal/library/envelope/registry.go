package envelope

import (
	"sort"
	"sync"
)

// Field 是一个存信封的数据库字段。换主密钥后的重新加密任务和「各主密钥还剩多少信封」的统计按登记逐个扫描。
type Field struct {
	// Table 是带 schema 的表名，如 shared.sms_send_log。
	Table string
	// Column 是列名。
	Column string
	// JSON 表示列里可能是 JSON（jsonb 或存 JSON 文本的 text 列）：信封是 JSON 里任意位置的字符串，
	// 通常在 {"$vogoEncrypted": ...} 里；整列就是信封字符串的行也照常处理。同一列有两种存法时登记 JSON。
	JSON bool
	// Key 是逐行更新用的主键列，默认 id。
	Key string
	// Platform 表示表不按租户隔离，只在平台租户下扫一遍；否则逐个租户扫描。
	Platform bool
}

var (
	fieldsMu sync.Mutex
	fields   = map[string]Field{}
)

// RegisterField 登记一个存信封的字段；在各模块的 init 里调用，同一字段登记多次只算一次。
func RegisterField(field Field) {
	if field.Key == "" {
		field.Key = "id"
	}
	fieldsMu.Lock()
	defer fieldsMu.Unlock()
	fields[field.Table+"."+field.Column] = field
}

// Fields 返回已登记的字段，按表名和列名排序。
func Fields() []Field {
	fieldsMu.Lock()
	defer fieldsMu.Unlock()
	result := make([]Field, 0, len(fields))
	for _, field := range fields {
		result = append(result, field)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Table != result[j].Table {
			return result[i].Table < result[j].Table
		}
		return result[i].Column < result[j].Column
	})
	return result
}
