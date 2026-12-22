package packages

import (
	packagesv1 "vogo/api/admin/tenant/packages/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantPackageListInput(req *packagesv1.GetListReq) *model.TenantPackageListInput {
	return &model.TenantPackageListInput{
		Page: req.Page, PageSize: req.PageSize, Name: req.Name, Code: req.Code, Status: req.Status,
	}
}

func TenantPackageListResponse(output *model.TenantPackageListOutput) *packagesv1.GetListRes {
	items := make([]packagesv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = packagesv1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Name: item.Name, Code: item.Code, MaxUsers: item.MaxUsers,
			MaxStorage: item.MaxStorage, MonthlyPriceCents: item.MonthlyPriceCents, AllowCustomBrand: item.AllowCustomBrand,
			Status: item.Status, Sort: item.Sort, Remark: item.Remark,
			TenantCount: item.TenantCount,
		}
	}
	return &packagesv1.GetListRes{Items: items, Total: output.Total}
}

func tenantPackageDetailResponse(output *model.TenantPackageDetailOutput) *packagesv1.GetOneRes {
	return &packagesv1.GetOneRes{
		Id: output.Id, Name: output.Name, Code: output.Code, Version: output.Version,
		MaxUsers: output.MaxUsers, MaxStorage: output.MaxStorage,
		MonthlyPriceCents: output.MonthlyPriceCents, AllowCustomBrand: output.AllowCustomBrand, MenuIds: output.MenuIds,
		Status: output.Status, Sort: output.Sort, Remark: output.Remark, CreatedAt: viewtime.Format(output.CreatedAt),
	}
}

func tenantPackageCreateInput(req *packagesv1.CreateReq) *model.TenantPackageCreateInput {
	return &model.TenantPackageCreateInput{
		Name: req.Name, Code: req.Code, MaxUsers: req.MaxUsers,
		MaxStorage: req.MaxStorage, MonthlyPriceCents: req.MonthlyPriceCents, AllowCustomBrand: req.AllowCustomBrand,
		MenuIds: req.MenuIds, Status: req.Status, Sort: req.Sort, Remark: req.Remark,
	}
}

func tenantPackageUpdateInput(req *packagesv1.UpdateReq) *model.TenantPackageUpdateInput {
	return &model.TenantPackageUpdateInput{Id: req.Id, TenantPackageCreateInput: model.TenantPackageCreateInput{Name: req.Name, Code: req.Code, MaxUsers: req.MaxUsers, MaxStorage: req.MaxStorage, MonthlyPriceCents: req.MonthlyPriceCents, AllowCustomBrand: req.AllowCustomBrand, MenuIds: req.MenuIds, Status: req.Status, Sort: req.Sort, Remark: req.Remark}}
}

func tenantPackageSyncPreviewResponse(output *model.TenantPackageSyncPreviewOutput) *packagesv1.SyncPreviewRes {
	return &packagesv1.SyncPreviewRes{
		PackageId: output.PackageId, PackageVersion: output.PackageVersion,
		TenantCount: output.TenantCount, MenuCount: output.MenuCount, MenuIds: output.MenuIds,
	}
}

func tenantPackageSyncInput(req *packagesv1.SyncReq) *model.TenantPackageSyncInput {
	return &model.TenantPackageSyncInput{Id: req.Id, RemoveMissing: req.RemoveMissing}
}

func tenantPackageSyncResponse(output *model.TenantPackageSyncOutput) *packagesv1.SyncRes {
	return &packagesv1.SyncRes{TenantCount: output.TenantCount}
}
