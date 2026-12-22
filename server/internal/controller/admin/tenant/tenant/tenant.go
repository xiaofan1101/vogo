package tenant

import (
	tenantv1 "vogo/api/admin/tenant/tenant/v1"
	commonController "vogo/internal/controller/admin/common"
	admintenantctrl "vogo/internal/controller/admin/tenant"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantListInput(req *tenantv1.GetListReq) *model.TenantListInput {
	return &model.TenantListInput{
		Page: req.Page, PageSize: req.PageSize, Name: req.Name, Id: req.Id,
		PackageId: req.PackageId, Status: req.Status, ContactName: req.ContactName,
	}
}

func TenantListResponse(output *model.TenantListOutput) *tenantv1.GetListRes {
	items := make([]tenantv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = tenantv1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Name: item.Name,
			PackageId: item.PackageId, PackageName: item.PackageName,
			ContactName: item.ContactName, ContactPhone: item.ContactPhone,
			Domain: item.Domain, ExpireAt: viewtime.Format(item.ExpireAt),
			Status:      item.Status,
			Maintenance: item.Maintenance, MaintenanceStartedAt: viewtime.Format(item.MaintenanceStartedAt),
			MaintenanceStartedByName: item.MaintenanceStartedByName,
			ArchiveState:             item.ArchiveState, ArchiveError: item.ArchiveError, TaskRunning: item.TaskRunning,
		}
	}
	res := &tenantv1.GetListRes{Items: items, Total: output.Total}
	if platform := output.PlatformMaintenance; platform != nil {
		res.PlatformMaintenance, res.PlatformMaintenanceStartedAt = true, viewtime.Format(platform.StartedAt)
		res.PlatformMaintenanceStartedByName = platform.StartedByName
	}
	return res
}

func tenantDetailResponse(output *model.TenantDetailOutput) *tenantv1.GetOneRes {
	quotas := make([]tenantv1.QuotaInfo, len(output.Quotas))
	for i, quota := range output.Quotas {
		quotas[i] = tenantv1.QuotaInfo{
			Key: quota.Key, PackageValue: quota.PackageValue, OverrideVal: quota.OverrideVal,
			CurrentUsage: quota.CurrentUsage, Limit: quota.Limit,
			Percent: quota.Percent, WarnLevel: quota.WarnLevel,
		}
	}
	return &tenantv1.GetOneRes{
		Id: output.Id, Name: output.Name,
		PackageId: output.PackageId, PackageName: output.PackageName,
		ContactName: output.ContactName, ContactPhone: output.ContactPhone,
		ContactEmail: output.ContactEmail, Domain: output.Domain,
		ExpireAt: viewtime.Format(output.ExpireAt), GraceDays: output.GraceDays,
		Status: output.Status, Remark: output.Remark,
		CreatedAt: viewtime.Format(output.CreatedAt), Quotas: quotas,
	}
}

func tenantCreateInput(req *tenantv1.CreateReq) *model.TenantCreateInput {
	return &model.TenantCreateInput{
		Name: req.Name, PackageId: req.PackageId,
		ContactName: req.ContactName, ContactPhone: req.ContactPhone,
		ContactEmail: req.ContactEmail, Domain: req.Domain,
		ExpireAt: req.ExpireAt, GraceDays: req.GraceDays, Status: req.Status,
		Remark: req.Remark, Quotas: admintenantctrl.TenantQuotaParams(req.Quotas), Reprovision: req.Reprovision,
	}
}

func tenantUpdateInput(req *tenantv1.UpdateReq) *model.TenantUpdateInput {
	return &model.TenantUpdateInput{Id: req.Id, TenantCreateInput: model.TenantCreateInput{Name: req.Name, PackageId: req.PackageId, ContactName: req.ContactName, ContactPhone: req.ContactPhone, ContactEmail: req.ContactEmail, Domain: req.Domain, ExpireAt: req.ExpireAt, GraceDays: req.GraceDays, Status: req.Status, Remark: req.Remark, Quotas: admintenantctrl.TenantQuotaParams(req.Quotas), Reprovision: req.Reprovision}}
}

func tenantCreateResponse(output *model.TenantWriteOutput) *tenantv1.CreateRes {
	return &tenantv1.CreateRes{Id: output.Id, AdminPassword: output.AdminPassword, Provisioning: output.Provisioning}
}

func tenantUpdateResponse(output *model.TenantWriteOutput) *tenantv1.UpdateRes {
	return &tenantv1.UpdateRes{Id: output.Id, AdminPassword: output.AdminPassword, Provisioning: output.Provisioning}
}

func tenantStatsResponse(output *model.TenantStatsOutput) *tenantv1.StatsRes {
	return &tenantv1.StatsRes{UserCount: output.UserCount, StorageUsage: output.StorageUsage}
}

func tenantRenewInput(req *tenantv1.RenewReq) *model.TenantRenewInput {
	return &model.TenantRenewInput{Id: req.Id, ExpireAt: req.ExpireAt, Remark: req.Remark}
}

func tenantRenewResponse(output *model.TenantRenewOutput) *tenantv1.RenewRes {
	return &tenantv1.RenewRes{ExpireAt: output.ExpireAt}
}
