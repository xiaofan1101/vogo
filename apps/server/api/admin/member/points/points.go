// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package points

import (
	"context"

	"vogo/api/admin/member/points/v1"
)

type IPointsV1 interface {
	Adjust(ctx context.Context, req *v1.AdjustReq) (res *v1.AdjustRes, err error)
}
