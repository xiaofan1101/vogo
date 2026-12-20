// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package balance

import (
	"context"

	"vogo/api/admin/member/balance/v1"
)

type IBalanceV1 interface {
	Adjust(ctx context.Context, req *v1.AdjustReq) (res *v1.AdjustRes, err error)
}
