package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/model"
	tenantservice "vogo/internal/service/tenant"
)

// ProvisionList 获取创建中和创建失败的租户
func (c *cTenant) ProvisionList(ctx context.Context, _ *v1.TenantProvisionListReq) (res *v1.TenantProvisionListRes, err error) {
	output, err := tenantservice.Tenant().ListProvisions(ctx)
	if err != nil {
		return nil, err
	}
	return tenantProvisionListResponse(output), nil
}

// PurgedList 获取数据已清除的租户
func (c *cTenant) PurgedList(ctx context.Context, req *v1.TenantPurgedListReq) (res *v1.TenantPurgedListRes, err error) {
	output, err := tenantservice.Tenant().ListPurged(ctx, &model.TenantPurgedListInput{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword})
	if err != nil {
		return nil, err
	}
	return tenantPurgedListResponse(output), nil
}

// ProvisionRetry 重试创建失败的租户
func (c *cTenant) ProvisionRetry(ctx context.Context, req *v1.TenantProvisionRetryReq) (res *v1.TenantProvisionRetryRes, err error) {
	err = tenantservice.Tenant().RetryProvision(ctx, req.Id)
	return &v1.TenantProvisionRetryRes{}, err
}

// ProvisionCancel 取消创建租户
func (c *cTenant) ProvisionCancel(ctx context.Context, req *v1.TenantProvisionCancelReq) (res *v1.TenantProvisionCancelRes, err error) {
	err = tenantservice.Tenant().CancelProvision(ctx, req.Id)
	return &v1.TenantProvisionCancelRes{}, err
}
