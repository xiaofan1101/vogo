// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package apptokens

import (
	"context"

	"vogo/api/admin/system/apptokens/v1"
)

type IApptokensV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Rotate(ctx context.Context, req *v1.RotateReq) (res *v1.RotateRes, err error)
}
