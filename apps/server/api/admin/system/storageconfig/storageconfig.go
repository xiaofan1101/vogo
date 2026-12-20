// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package storageconfig

import (
	"context"

	"vogo/api/admin/system/storageconfig/v1"
)

type IStorageconfigV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Default(ctx context.Context, req *v1.DefaultReq) (res *v1.DefaultRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Migrate(ctx context.Context, req *v1.MigrateReq) (res *v1.MigrateRes, err error)
	TestConnection(ctx context.Context, req *v1.TestConnectionReq) (res *v1.TestConnectionRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	Usage(ctx context.Context, req *v1.UsageReq) (res *v1.UsageRes, err error)
}
