// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
)

type IRoleV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	Departments(ctx context.Context, req *v1.DepartmentsReq) (res *v1.DepartmentsRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	MembersAdd(ctx context.Context, req *v1.MembersAddReq) (res *v1.MembersAddRes, err error)
	MembersRemove(ctx context.Context, req *v1.MembersRemoveReq) (res *v1.MembersRemoveRes, err error)
	ScopePreview(ctx context.Context, req *v1.ScopePreviewReq) (res *v1.ScopePreviewRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	Workspace(ctx context.Context, req *v1.WorkspaceReq) (res *v1.WorkspaceRes, err error)
}
