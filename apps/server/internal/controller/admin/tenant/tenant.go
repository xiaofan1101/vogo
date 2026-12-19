package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/library/listfilter"
	tenantservice "vogo/internal/service/tenant"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

var Tenant = cTenant{}

type cTenant struct{}

// List 获取租户列表
func (c *cTenant) List(ctx context.Context, req *v1.TenantListReq) (res *v1.TenantListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenant", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := tenantservice.Tenant().List(ctx, tenantListInput(req))
	if err != nil {
		return nil, err
	}
	return tenantListResponse(output), nil
}

// Detail 获取租户详情
func (c *cTenant) Detail(ctx context.Context, req *v1.TenantDetailReq) (res *v1.TenantDetailRes, err error) {
	output, err := tenantservice.Tenant().Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantDetailResponse(output), nil
}

// Edit 创建或更新租户
func (c *cTenant) Edit(ctx context.Context, req *v1.TenantEditReq) (res *v1.TenantEditRes, err error) {
	output, err := tenantservice.Tenant().Edit(ctx, tenantEditInput(req))
	if err != nil {
		return nil, err
	}
	return tenantEditResponse(output), nil
}

// Delete 删除租户
func (c *cTenant) Delete(ctx context.Context, req *v1.TenantDeleteReq) (res *v1.TenantDeleteRes, err error) {
	err = tenantservice.Tenant().Delete(ctx, req.Ids)
	return &v1.TenantDeleteRes{}, err
}

// Archive 删除前归档
func (c *cTenant) Archive(ctx context.Context, req *v1.TenantArchiveReq) (res *v1.TenantArchiveRes, err error) {
	backupId, err := tenantservice.Tenant().Archive(ctx, req.Id)
	return &v1.TenantArchiveRes{BackupId: backupId}, err
}

// SetPlatformMaintenance 平台整体维护或解除
func (c *cTenant) SetPlatformMaintenance(ctx context.Context, req *v1.TenantPlatformMaintenanceReq) (res *v1.TenantPlatformMaintenanceRes, err error) {
	err = tenantservice.Tenant().SetPlatformMaintenance(ctx, req.Maintenance)
	return &v1.TenantPlatformMaintenanceRes{}, err
}

// SetMaintenance 设为维护或解除维护
func (c *cTenant) SetMaintenance(ctx context.Context, req *v1.TenantMaintenanceReq) (res *v1.TenantMaintenanceRes, err error) {
	err = tenantservice.Tenant().SetMaintenance(ctx, req.Id, req.Maintenance)
	return &v1.TenantMaintenanceRes{}, err
}

// SetStatus 修改租户状态
func (c *cTenant) SetStatus(ctx context.Context, req *v1.TenantStatusReq) (res *v1.TenantStatusRes, err error) {
	err = tenantservice.Tenant().SetStatus(ctx, req.Id, req.Status)
	return &v1.TenantStatusRes{}, err
}

// QuotaEdit 更新租户配额覆盖
func (c *cTenant) QuotaEdit(ctx context.Context, req *v1.TenantQuotaEditReq) (res *v1.TenantQuotaEditRes, err error) {
	err = tenantservice.Tenant().QuotaEdit(ctx, tenantQuotaEditInput(req))
	return &v1.TenantQuotaEditRes{}, err
}

// Stats 获取租户统计
func (c *cTenant) Stats(ctx context.Context, req *v1.TenantStatsReq) (res *v1.TenantStatsRes, err error) {
	output, err := tenantruntime.Service().Stats(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantStatsResponse(output), nil
}

// Renew 租户续费
func (c *cTenant) Renew(ctx context.Context, req *v1.TenantRenewReq) (res *v1.TenantRenewRes, err error) {
	output, err := tenantservice.Tenant().Renew(ctx, tenantRenewInput(req))
	if err != nil {
		return nil, err
	}
	return tenantRenewResponse(output), nil
}

// RenewRecords 获取租户续费记录
func (c *cTenant) RenewRecords(ctx context.Context, req *v1.TenantRenewRecordListReq) (res *v1.TenantRenewRecordListRes, err error) {
	output, err := tenantservice.Tenant().RenewRecords(ctx, tenantRenewRecordListInput(req))
	if err != nil {
		return nil, err
	}
	return tenantRenewRecordListResponse(output), nil
}

func (c *cTenant) BatchStatus(ctx context.Context, req *v1.TenantBatchStatusReq) (*v1.TenantBatchStatusRes, error) {
	return &v1.TenantBatchStatusRes{}, tenantservice.Tenant().BatchStatus(ctx, req.Ids, req.Status)
}
