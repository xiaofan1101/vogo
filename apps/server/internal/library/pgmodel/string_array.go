package pgmodel

import "strings"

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
