// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package nodes

import (
	"context"

	"vogo/api/admin/servercenter/nodes/v1"
)

type INodesV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Metrics(ctx context.Context, req *v1.MetricsReq) (res *v1.MetricsRes, err error)
	SyncMasterKeys(ctx context.Context, req *v1.SyncMasterKeysReq) (res *v1.SyncMasterKeysRes, err error)
}
