// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

type IIdentitysourceV1 interface {
	Accounts(ctx context.Context, req *v1.AccountsReq) (res *v1.AccountsRes, err error)
	Apply(ctx context.Context, req *v1.ApplyReq) (res *v1.ApplyRes, err error)
	Bind(ctx context.Context, req *v1.BindReq) (res *v1.BindRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Items(ctx context.Context, req *v1.ItemsReq) (res *v1.ItemsRes, err error)
	Metadata(ctx context.Context, req *v1.MetadataReq) (res *v1.MetadataRes, err error)
	OrganizationUnits(ctx context.Context, req *v1.OrganizationUnitsReq) (res *v1.OrganizationUnitsRes, err error)
	Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error)
	Revoke(ctx context.Context, req *v1.RevokeReq) (res *v1.RevokeRes, err error)
	Runs(ctx context.Context, req *v1.RunsReq) (res *v1.RunsRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	TestConnection(ctx context.Context, req *v1.TestConnectionReq) (res *v1.TestConnectionRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
