// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package message

import (
	"context"

	"vogo/api/admin/bot/message/v1"
)

type IMessageV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error)
}
