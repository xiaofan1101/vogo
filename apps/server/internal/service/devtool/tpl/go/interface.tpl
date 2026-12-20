// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package {{.ShortTable}}

import (
	"context"

	"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
)

type I{{.ControllerName}}V1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error){{if .HasStatus}}
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error){{end}}
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
