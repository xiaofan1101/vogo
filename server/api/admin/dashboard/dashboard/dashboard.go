// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package dashboard

import (
	"context"

	"vogo/api/admin/dashboard/dashboard/v1"
)

type IDashboardV1 interface {
	Stats(ctx context.Context, req *v1.StatsReq) (res *v1.StatsRes, err error)
}
