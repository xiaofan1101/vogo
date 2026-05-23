package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/service"
)

var TenantPackage = cTenantPackage{}

type cTenantPackage struct{}

// List 获取套餐列表
func (c *cTenantPackage) List(ctx context.Context, req *v1.TenantPackageListReq) (res *v1.TenantPackageListRes, err error) {
	return service.TenantPackage().List(ctx, req)
}

// Detail 获取套餐详情
func (c *cTenantPackage) Detail(ctx context.Context, req *v1.TenantPackageDetailReq) (res *v1.TenantPackageDetailRes, err error) {
	return service.TenantPackage().Detail(ctx, req.Id)
}

// Edit 创建或更新套餐
func (c *cTenantPackage) Edit(ctx context.Context, req *v1.TenantPackageEditReq) (res *v1.TenantPackageEditRes, err error) {
	err = service.TenantPackage().Edit(ctx, req)
	return &v1.TenantPackageEditRes{}, err
}

// Delete 删除套餐
func (c *cTenantPackage) Delete(ctx context.Context, req *v1.TenantPackageDeleteReq) (res *v1.TenantPackageDeleteRes, err error) {
	err = service.TenantPackage().Delete(ctx, req.Ids)
	return &v1.TenantPackageDeleteRes{}, err
}

// SetStatus 修改套餐状态
func (c *cTenantPackage) SetStatus(ctx context.Context, req *v1.TenantPackageStatusReq) (res *v1.TenantPackageStatusRes, err error) {
	err = service.TenantPackage().SetStatus(ctx, req.Id, req.Status)
	return &v1.TenantPackageStatusRes{}, err
}

// SyncPreview 预览套餐同步影响
func (c *cTenantPackage) SyncPreview(ctx context.Context, req *v1.TenantPackageSyncPreviewReq) (res *v1.TenantPackageSyncPreviewRes, err error) {
	return service.TenantPackage().SyncPreview(ctx, req.Id)
}

// Sync 同步套餐菜单到关联租户
func (c *cTenantPackage) Sync(ctx context.Context, req *v1.TenantPackageSyncReq) (res *v1.TenantPackageSyncRes, err error) {
	return service.TenantPackage().Sync(ctx, req)
}
