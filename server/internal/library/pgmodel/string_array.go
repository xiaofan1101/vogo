package pgmodel

import (
	"strconv"
	"strings"
)

// NormalizeStringArray 保留选择顺序（附件的第一项用于列表展示），跳过空白并去重。
// 空集合也返回非 nil 切片，写入 jsonb 时为 []。
func NormalizeStringArray(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			result = append(result, value)
			seen[value] = true
		}
	}
	return result
}

// Int64ArrayLiteral 把编号写成 PostgreSQL 数组字面量（如 {1,2}），配合 `= ANY(?::bigint[])` 作为一个参数传入：
// 部门、用户这类编号集合可能有上万个，逐个占位会让参数个数随集合增长。
func Int64ArrayLiteral(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "{" + strings.Join(parts, ",") + "}"
}
