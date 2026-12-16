package tenant

import (
	v1 "vogo/api/admin/tenant"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantListInput(req *v1.TenantListReq) *model.TenantListInput {
	return &model.TenantListInput{
		Page: req.Page, PageSize: req.PageSize, Name: req.Name, Id: req.Id,
		PackageId: req.PackageId, Status: req.Status, ContactName: req.ContactName,
	}
}

func tenantListResponse(output *model.TenantListOutput) *v1.TenantListRes {
	items := make([]v1.TenantItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Name: item.Name,
			PackageId: item.PackageId, PackageName: item.PackageName,
			ContactName: item.ContactName, ContactPhone: item.ContactPhone,
			Domain: item.Domain, ExpireAt: viewtime.Format(item.ExpireAt),
			Status: item.Status, Sort: item.Sort,
			Maintenance: item.Maintenance, MaintenanceStartedAt: viewtime.Format(item.MaintenanceStartedAt),
			MaintenanceStartedByName: item.MaintenanceStartedByName,
			ArchiveState:             item.ArchiveState, ArchiveError: item.ArchiveError, TaskRunning: item.TaskRunning,
		}
	}
	res := &v1.TenantListRes{Items: items, Total: output.Total}
	if platform := output.PlatformMaintenance; platform != nil {
		res.PlatformMaintenance, res.PlatformMaintenanceStartedAt = true, viewtime.Format(platform.StartedAt)
		res.PlatformMaintenanceStartedByName = platform.StartedByName
	}
	return res
}

func tenantDetailResponse(output *model.TenantDetailOutput) *v1.TenantDetailRes {
	quotas := make([]v1.TenantQuotaInfo, len(output.Quotas))
	for i, quota := range output.Quotas {
		quotas[i] = v1.TenantQuotaInfo{
			Key: quota.Key, PackageValue: quota.PackageValue, OverrideVal: quota.OverrideVal,
			CurrentUsage: quota.CurrentUsage, Limit: quota.Limit,
			Percent: quota.Percent, WarnLevel: quota.WarnLevel,
		}
	}
	return &v1.TenantDetailRes{
		Id: output.Id, Name: output.Name,
		PackageId: output.PackageId, PackageName: output.PackageName,
		ContactName: output.ContactName, ContactPhone: output.ContactPhone,
		ContactEmail: output.ContactEmail, Domain: output.Domain,
		ExpireAt: viewtime.Format(output.ExpireAt), GraceDays: output.GraceDays,
		Status: output.Status, Sort: output.Sort, Remark: output.Remark,
		CreatedAt: viewtime.Format(output.CreatedAt), Quotas: quotas,
	}
}

func tenantEditInput(req *v1.TenantEditReq) *model.TenantEditInput {
	return &model.TenantEditInput{
		Id: req.Id, Name: req.Name, PackageId: req.PackageId,
		ContactName: req.ContactName, ContactPhone: req.ContactPhone,
		ContactEmail: req.ContactEmail, Domain: req.Domain,
		ExpireAt: req.ExpireAt, GraceDays: req.GraceDays, Status: req.Status,
		Sort: req.Sort, Remark: req.Remark, Quotas: tenantQuotaParams(req.Quotas), Reprovision: req.Reprovision,
	}
}

func tenantEditResponse(output *model.TenantEditOutput) *v1.TenantEditRes {
	return &v1.TenantEditRes{Id: output.Id, AdminPassword: output.AdminPassword, Provisioning: output.Provisioning}
}

func tenantPurgedListResponse(output *model.TenantPurgedListOutput) *v1.TenantPurgedListRes {
	items := make([]v1.TenantPurgedItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantPurgedItem{Id: item.Id, Name: item.Name, ArchivedAt: viewtime.Format(item.ArchivedAt)}
	}
	return &v1.TenantPurgedListRes{Items: items, Total: output.Total}
}

func tenantProvisionListResponse(output *model.TenantProvisionListOutput) *v1.TenantProvisionListRes {
	items := make([]v1.TenantProvisionItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantProvisionItem{
			Id: item.Id, Name: item.Name, State: item.State, Error: item.Error, CreatedAt: viewtime.Format(item.CreatedAt),
		}
	}
	return &v1.TenantProvisionListRes{Items: items}
}

func tenantQuotaEditInput(req *v1.TenantQuotaEditReq) *model.TenantQuotaEditInput {
	return &model.TenantQuotaEditInput{TenantId: req.TenantId, Quotas: tenantQuotaParams(req.Quotas)}
}

func tenantQuotaParams(params []v1.TenantQuotaParam) []model.TenantQuotaParam {
	if params == nil {
		return nil
	}
	quotas := make([]model.TenantQuotaParam, len(params))
	for i, quota := range params {
		quotas[i] = model.TenantQuotaParam{Key: quota.Key, Value: quota.Value}
	}
	return quotas
}

func tenantStatsResponse(output *model.TenantStatsOutput) *v1.TenantStatsRes {
	return &v1.TenantStatsRes{UserCount: output.UserCount, StorageUsage: output.StorageUsage}
}

func tenantRenewInput(req *v1.TenantRenewReq) *model.TenantRenewInput {
	return &model.TenantRenewInput{Id: req.Id, ExpireAt: req.ExpireAt, Remark: req.Remark}
}

func tenantRenewResponse(output *model.TenantRenewOutput) *v1.TenantRenewRes {
	return &v1.TenantRenewRes{ExpireAt: output.ExpireAt}
}

func tenantRenewRecordListInput(req *v1.TenantRenewRecordListReq) *model.TenantRenewRecordListInput {
	return &model.TenantRenewRecordListInput{TenantId: req.TenantId, Page: req.Page, PageSize: req.PageSize}
}

func tenantRenewRecordListResponse(output *model.TenantRenewRecordListOutput) *v1.TenantRenewRecordListRes {
	items := make([]v1.TenantRenewRecordItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantRenewRecordItem{
			Id: item.Id, TenantId: item.TenantId, Source: item.Source, OrderNo: item.OrderNo,
			OldExpireAt: item.OldExpireAt, NewExpireAt: item.NewExpireAt,
			OperatorId: item.OperatorId, OperatorName: item.OperatorName, Remark: item.Remark, CreatedAt: item.CreatedAt,
		}
	}
	return &v1.TenantRenewRecordListRes{Items: items, Total: output.Total}
}

func tenantPublicConfigInput(req *v1.TenantPublicConfigReq) *model.TenantPublicConfigInput {
	return &model.TenantPublicConfigInput{TenantId: req.TenantId, Host: req.Host}
}

func tenantPublicConfigResponse(output *model.TenantPublicConfigOutput) *v1.TenantPublicConfigRes {
	return &v1.TenantPublicConfigRes{
		TenantId: output.TenantId, Name: output.Name, SystemName: output.SystemName,
		Domain: output.Domain, Logo: output.Logo, LogoDark: output.LogoDark, Favicon: output.Favicon,
		PrimaryColor: output.PrimaryColor, DefaultAppearance: output.DefaultAppearance,
		LoginSlogan: output.LoginSlogan, LoginImage: output.LoginImage,
		CopyrightOwner: output.CopyrightOwner, ICP: output.ICP,
		AdminEntryEnabled: output.AdminEntryEnabled, DefaultHomePath: output.DefaultHomePath,
		RememberAccountEnabled: output.RememberAccountEnabled,
		LoginCaptchaRequired:   output.LoginCaptchaRequired,
	}
}

func tenantPackageListInput(req *v1.TenantPackageListReq) *model.TenantPackageListInput {
	return &model.TenantPackageListInput{
		Page: req.Page, PageSize: req.PageSize, Name: req.Name, Code: req.Code, Status: req.Status,
	}
}

func tenantPackageListResponse(output *model.TenantPackageListOutput) *v1.TenantPackageListRes {
	items := make([]v1.TenantPackageItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantPackageItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Name: item.Name, Code: item.Code, MaxUsers: item.MaxUsers,
			MaxStorage: item.MaxStorage, MonthlyPriceCents: item.MonthlyPriceCents, AllowCustomBrand: item.AllowCustomBrand,
			Status: item.Status, Sort: item.Sort, Remark: item.Remark,
			TenantCount: item.TenantCount,
		}
	}
	return &v1.TenantPackageListRes{Items: items, Total: output.Total}
}

func tenantPackageDetailResponse(output *model.TenantPackageDetailOutput) *v1.TenantPackageDetailRes {
	return &v1.TenantPackageDetailRes{
		Id: output.Id, Name: output.Name, Code: output.Code, Version: output.Version,
		MaxUsers: output.MaxUsers, MaxStorage: output.MaxStorage,
		MonthlyPriceCents: output.MonthlyPriceCents, AllowCustomBrand: output.AllowCustomBrand, MenuIds: output.MenuIds,
		Status: output.Status, Sort: output.Sort, Remark: output.Remark, CreatedAt: viewtime.Format(output.CreatedAt),
	}
}

func tenantPackageEditInput(req *v1.TenantPackageEditReq) *model.TenantPackageEditInput {
	return &model.TenantPackageEditInput{
		Id: req.Id, Name: req.Name, Code: req.Code, MaxUsers: req.MaxUsers,
		MaxStorage: req.MaxStorage, MonthlyPriceCents: req.MonthlyPriceCents, AllowCustomBrand: req.AllowCustomBrand,
		MenuIds: req.MenuIds, Status: req.Status, Sort: req.Sort, Remark: req.Remark,
	}
}

func tenantPackageSyncPreviewResponse(output *model.TenantPackageSyncPreviewOutput) *v1.TenantPackageSyncPreviewRes {
	return &v1.TenantPackageSyncPreviewRes{
		PackageId: output.PackageId, PackageVersion: output.PackageVersion,
		TenantCount: output.TenantCount, MenuCount: output.MenuCount, MenuIds: output.MenuIds,
	}
}

func tenantPackageSyncInput(req *v1.TenantPackageSyncReq) *model.TenantPackageSyncInput {
	return &model.TenantPackageSyncInput{Id: req.Id, RemoveMissing: req.RemoveMissing}
}

func tenantPackageSyncResponse(output *model.TenantPackageSyncOutput) *v1.TenantPackageSyncRes {
	return &v1.TenantPackageSyncRes{TenantCount: output.TenantCount}
}

func tenantBackupListInput(req *v1.TenantBackupListReq) *model.TenantBackupListInput {
	return &model.TenantBackupListInput{Filters: req.Filters,
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId,
		Status: req.Status, Type: req.Type,
	}
}

func tenantBackupListResponse(output *model.TenantBackupListOutput) *v1.TenantBackupListRes {
	items := make([]v1.TenantBackupItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantBackupItem{
			Id: item.Id, TenantId: item.TenantId, Type: item.Type, Status: item.Status,
			Driver: item.Driver, FileName: item.FileName, Size: item.Size,
			Error: item.Error, Remark: item.Remark, CreatedBy: item.CreatedBy, CreatedAt: item.CreatedAt,
			Attempts: item.Attempts, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt, NextAttemptAt: item.NextAttemptAt,
			Restorable: item.Restorable,
		}
	}
	return &v1.TenantBackupListRes{Items: items, Total: output.Total}
}

func tenantBackupExportInput(req *v1.TenantBackupExportReq) *model.TenantBackupExportInput {
	return &model.TenantBackupExportInput{TenantId: req.TenantId, Remark: req.Remark}
}

func tenantBackupExportResponse(output *model.TenantBackupExportOutput) *v1.TenantBackupExportRes {
	return &v1.TenantBackupExportRes{Id: output.Id, Size: output.Size, Status: output.Status}
}

func tenantBackupRestoreInput(req *v1.TenantBackupRestoreReq) *model.TenantBackupRestoreInput {
	return &model.TenantBackupRestoreInput{Id: req.Id}
}

func tenantBackupRestoreResponse(output *model.TenantBackupRestoreOutput) *v1.TenantBackupRestoreRes {
	return &v1.TenantBackupRestoreRes{Id: output.Id, TenantId: output.TenantId, Status: output.Status}
}
