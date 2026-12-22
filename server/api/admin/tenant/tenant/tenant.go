// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

type ITenantV1 interface {
	Archive(ctx context.Context, req *v1.ArchiveReq) (res *v1.ArchiveRes, err error)
	BatchStatus(ctx context.Context, req *v1.BatchStatusReq) (res *v1.BatchStatusRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Maintenance(ctx context.Context, req *v1.MaintenanceReq) (res *v1.MaintenanceRes, err error)
	PlatformMaintenance(ctx context.Context, req *v1.PlatformMaintenanceReq) (res *v1.PlatformMaintenanceRes, err error)
	Renew(ctx context.Context, req *v1.RenewReq) (res *v1.RenewRes, err error)
	Stats(ctx context.Context, req *v1.StatsReq) (res *v1.StatsRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
