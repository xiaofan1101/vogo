package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/utility/viewtime"
)

func (c *cTenantBackup) RestoreList(ctx context.Context, req *v1.TenantRestoreListReq) (res *v1.TenantRestoreListRes, err error) {
	output, err := tenantbackup.TenantBackup().ListRestores(ctx, &model.TenantRestoreListInput{
		BackupId: req.BackupId, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantRestoreItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = tenantRestoreItem(item)
	}
	return &v1.TenantRestoreListRes{Items: items, Total: output.Total}, nil
}

func tenantRestoreItem(item model.TenantRestoreItem) v1.TenantRestoreItem {
	renamed := make([]v1.TenantRestoreRenamedAdmin, len(item.Renamed))
	for i, admin := range item.Renamed {
		renamed[i] = v1.TenantRestoreRenamedAdmin{Id: admin.Id, From: admin.From, To: admin.To}
	}
	return v1.TenantRestoreItem{
		Id: item.Id, TenantId: item.TenantId, BackupId: item.BackupId, Status: item.Status, Attempts: item.Attempts, Error: item.Error,
		RenamedAdmins: renamed, CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName,
		CreatedAt: viewtime.Format(item.CreatedAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt),
		NextAttemptAt: viewtime.Format(item.NextAttemptAt),
	}
}
