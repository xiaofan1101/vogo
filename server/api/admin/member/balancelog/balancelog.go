// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package balancelog

import (
	"context"

	"vogo/api/admin/member/balancelog/v1"
)

type IBalancelogV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
