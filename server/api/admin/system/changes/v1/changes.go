package v1

import (
	systemapi "vogo/api/admin/system"
)

// ChangeItem 一次配置变更；oldValue 为 null 表示修改前使用默认值或平台值，newValue 为 null 表示恢复默认
type ChangeItem struct {
	systemapi.AuditInfo
	Id       int64   `json:"id,string"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
	OldValue *string `json:"oldValue"`
	NewValue *string `json:"newValue"`
	// Secret 为 true 时是密文配置：oldValue、newValue 为空串表示「已设置」，不记内容。
	Secret bool `json:"secret"`
}
