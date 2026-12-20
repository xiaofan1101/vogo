package common

import (
	commonapi "vogo/api/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

// MapAuditInfo maps internal audit metadata to the public admin API contract.
// 时间统一转成 UTC 的 RFC 3339，前端按界面时区显示。
func MapAuditInfo(info model.AuditInfo) commonapi.AuditInfo {
	return commonapi.AuditInfo{
		CreatedBy:     info.CreatedBy,
		CreatedByName: info.CreatedByName,
		CreatedAt:     viewtime.Format(info.CreatedAt),
		UpdatedBy:     info.UpdatedBy,
		UpdatedByName: info.UpdatedByName,
		UpdatedAt:     viewtime.Format(info.UpdatedAt),
	}
}
