package backup

import (
	backupv1 "vogo/api/admin/tenant/backup/v1"
	"vogo/internal/model"
)

func tenantBackupListInput(req *backupv1.GetListReq) *model.TenantBackupListInput {
	return &model.TenantBackupListInput{Filters: req.Filters,
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId,
		Status: req.Status, Type: req.Type,
	}
}

func TenantBackupListResponse(output *model.TenantBackupListOutput) *backupv1.GetListRes {
	items := make([]backupv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = backupv1.Item{
			Id: item.Id, TenantId: item.TenantId, TenantName: item.TenantName, Type: item.Type, Status: item.Status,
			Driver: item.Driver, FileName: item.FileName, Size: item.Size,
			Error: item.Error, Remark: item.Remark, CreatedBy: item.CreatedBy, CreatedAt: item.CreatedAt,
			Attempts: item.Attempts, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt, NextAttemptAt: item.NextAttemptAt,
			Restorable: item.Restorable,
		}
	}
	return &backupv1.GetListRes{Items: items, Total: output.Total}
}

func tenantBackupExportInput(req *backupv1.ExportReq) *model.TenantBackupExportInput {
	return &model.TenantBackupExportInput{TenantId: req.TenantId, Remark: req.Remark}
}

func tenantBackupExportResponse(output *model.TenantBackupExportOutput) *backupv1.ExportRes {
	return &backupv1.ExportRes{Id: output.Id, Size: output.Size, Status: output.Status}
}

func tenantBackupRestoreInput(req *backupv1.RestoreReq) *model.TenantBackupRestoreInput {
	return &model.TenantBackupRestoreInput{Id: req.Id}
}

func tenantBackupRestoreResponse(output *model.TenantBackupRestoreOutput) *backupv1.RestoreRes {
	return &backupv1.RestoreRes{Id: output.Id, TenantId: output.TenantId, Status: output.Status}
}
