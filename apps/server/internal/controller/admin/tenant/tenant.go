package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/service"
)

var Tenant = cTenant{}

type cTenant struct{}

// List 获取租户列表
func (c *cTenant) List(ctx context.Context, req *v1.TenantListReq) (res *v1.TenantListRes, err error) {
	output, err := service.Tenant().List(ctx, tenantListInput(req))
	if err != nil {
		return nil, err
	}
	return tenantListResponse(output), nil
}

// Detail 获取租户详情
func (c *cTenant) Detail(ctx context.Context, req *v1.TenantDetailReq) (res *v1.TenantDetailRes, err error) {
	output, err := service.Tenant().Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantDetailResponse(output), nil
}

// Edit 创建或更新租户
func (c *cTenant) Edit(ctx context.Context, req *v1.TenantEditReq) (res *v1.TenantEditRes, err error) {
	output, err := service.Tenant().Edit(ctx, tenantEditInput(req))
	if err != nil {
		return nil, err
	}
	return tenantEditResponse(output), nil
}

// Delete 删除租户
func (c *cTenant) Delete(ctx context.Context, req *v1.TenantDeleteReq) (res *v1.TenantDeleteRes, err error) {
	err = service.Tenant().Delete(ctx, req.Ids)
	return &v1.TenantDeleteRes{}, err
}

// SetStatus 修改租户状态
func (c *cTenant) SetStatus(ctx context.Context, req *v1.TenantStatusReq) (res *v1.TenantStatusRes, err error) {
	err = service.Tenant().SetStatus(ctx, req.Id, req.Status)
	return &v1.TenantStatusRes{}, err
}

// QuotaEdit 更新租户配额覆盖
func (c *cTenant) QuotaEdit(ctx context.Context, req *v1.TenantQuotaEditReq) (res *v1.TenantQuotaEditRes, err error) {
	err = service.Tenant().QuotaEdit(ctx, tenantQuotaEditInput(req))
	return &v1.TenantQuotaEditRes{}, err
}

// Stats 获取租户统计
func (c *cTenant) Stats(ctx context.Context, req *v1.TenantStatsReq) (res *v1.TenantStatsRes, err error) {
	output, err := service.Tenant().Stats(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantStatsResponse(output), nil
}

// Renew 租户续费
func (c *cTenant) Renew(ctx context.Context, req *v1.TenantRenewReq) (res *v1.TenantRenewRes, err error) {
	output, err := service.Tenant().Renew(ctx, tenantRenewInput(req))
	if err != nil {
		return nil, err
	}
	return tenantRenewResponse(output), nil
}

// RenewRecords 获取租户续费记录
func (c *cTenant) RenewRecords(ctx context.Context, req *v1.TenantRenewRecordListReq) (res *v1.TenantRenewRecordListRes, err error) {
	output, err := service.Tenant().RenewRecords(ctx, tenantRenewRecordListInput(req))
	if err != nil {
		return nil, err
	}
	return tenantRenewRecordListResponse(output), nil
}
