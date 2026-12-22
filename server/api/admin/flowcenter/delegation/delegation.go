// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package delegation

import (
	"context"

	"vogo/api/admin/flowcenter/delegation/v1"
)

type IDelegationV1 interface {
	Delegation(ctx context.Context, req *v1.DelegationReq) (res *v1.DelegationRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
