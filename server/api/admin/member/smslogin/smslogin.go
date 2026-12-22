// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package smslogin

import (
	"context"

	"vogo/api/admin/member/smslogin/v1"
)

type ISmsloginV1 interface {
	Config(ctx context.Context, req *v1.ConfigReq) (res *v1.ConfigRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
