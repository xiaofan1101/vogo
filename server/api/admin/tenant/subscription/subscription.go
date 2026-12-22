// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package subscription

import (
	"context"

	"vogo/api/admin/tenant/subscription/v1"
)

type ISubscriptionV1 interface {
	Overview(ctx context.Context, req *v1.OverviewReq) (res *v1.OverviewRes, err error)
	Renew(ctx context.Context, req *v1.RenewReq) (res *v1.RenewRes, err error)
}
