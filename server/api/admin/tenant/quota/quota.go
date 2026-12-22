// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package quota

import (
	"context"

	"vogo/api/admin/tenant/quota/v1"
)

type IQuotaV1 interface {
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
