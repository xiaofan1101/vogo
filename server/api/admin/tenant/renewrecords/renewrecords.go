// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package renewrecords

import (
	"context"

	"vogo/api/admin/tenant/renewrecords/v1"
)

type IRenewrecordsV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
