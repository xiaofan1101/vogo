package memberrestore

import (
	memberrestorev1 "vogo/api/admin/tenant/memberrestore/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantMemberRestoreItem(item model.TenantMemberRestoreItem) memberrestorev1.Item {
	return memberrestorev1.Item{
		Id: item.Id, TenantId: item.TenantId, BackupId: item.BackupId, Scope: item.Scope, Status: item.Status,
		MemberCount: item.MemberCount, TotalCount: item.TotalCount, ProcessedCount: item.ProcessedCount,
		RestoredCount: item.RestoredCount, SkippedCount: item.SkippedCount, Attempts: item.Attempts, Error: item.Error,
		CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName, CreatedAt: viewtime.Format(item.CreatedAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt),
	}
}
