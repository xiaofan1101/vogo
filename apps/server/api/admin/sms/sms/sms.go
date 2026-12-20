// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package sms

import (
	"context"

	"vogo/api/admin/sms/sms/v1"
)

type ISmsV1 interface {
	Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error)
	Send(ctx context.Context, req *v1.SendReq) (res *v1.SendRes, err error)
}
