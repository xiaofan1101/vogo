// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package session

import (
	"context"

	"vogo/api/admin/common/session/v1"
)

type ISessionV1 interface {
	FieldAccess(ctx context.Context, req *v1.FieldAccessReq) (res *v1.FieldAccessRes, err error)
	GetAccessCodes(ctx context.Context, req *v1.GetAccessCodesReq) (res *v1.GetAccessCodesRes, err error)
	UnlockScreen(ctx context.Context, req *v1.UnlockScreenReq) (res *v1.UnlockScreenRes, err error)
}
