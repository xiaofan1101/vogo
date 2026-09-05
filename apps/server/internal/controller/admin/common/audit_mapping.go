package common

import (
	commonApi "vogo/api/admin/common"
	"vogo/internal/model"
)

// MapAuditInfo maps internal audit metadata to the public admin API contract.
func MapAuditInfo(info model.AuditInfo) commonApi.AuditInfo {
	return commonApi.AuditInfo{
		CreatedBy:     info.CreatedBy,
		CreatedByName: info.CreatedByName,
		CreatedAt:     info.CreatedAt,
		UpdatedBy:     info.UpdatedBy,
		UpdatedByName: info.UpdatedByName,
		UpdatedAt:     info.UpdatedAt,
	}
}
