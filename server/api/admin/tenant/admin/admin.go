// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package admin

import (
	"context"

	"vogo/api/admin/tenant/admin/v1"
)

type IAdminV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	PasswordReset(ctx context.Context, req *v1.PasswordResetReq) (res *v1.PasswordResetRes, err error)
}
