package restore

import (
	restorev1 "vogo/api/admin/tenant/restore/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantRestoreItem(item model.TenantRestoreItem) restorev1.Item {
	renamed := make([]restorev1.RenamedAdmin, len(item.Renamed))
	for i, admin := range item.Renamed {
		renamed[i] = restorev1.RenamedAdmin{Id: admin.Id, From: admin.From, To: admin.To}
	}
	return restorev1.Item{
		Id: item.Id, TenantId: item.TenantId, BackupId: item.BackupId, Status: item.Status, Attempts: item.Attempts, Error: item.Error,
		RenamedAdmins: renamed, CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName,
		CreatedAt: viewtime.Format(item.CreatedAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt),
		NextAttemptAt: viewtime.Format(item.NextAttemptAt),
	}
}
