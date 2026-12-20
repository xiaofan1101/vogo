// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package configuration

import (
	"context"

	"vogo/api/admin/agentmanager/configuration/v1"
)

type IConfigurationV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Package(ctx context.Context, req *v1.PackageReq) (res *v1.PackageRes, err error)
	PackageReadiness(ctx context.Context, req *v1.PackageReadinessReq) (res *v1.PackageReadinessRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
