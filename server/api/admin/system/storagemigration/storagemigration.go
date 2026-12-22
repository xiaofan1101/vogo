// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package storagemigration

import (
	"context"

	"vogo/api/admin/system/storagemigration/v1"
)

type IStoragemigrationV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Stop(ctx context.Context, req *v1.StopReq) (res *v1.StopRes, err error)
}
