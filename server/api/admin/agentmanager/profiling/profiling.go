// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package profiling

import (
	"context"

	"vogo/api/admin/agentmanager/profiling/v1"
)

type IProfilingV1 interface {
	Analysis(ctx context.Context, req *v1.AnalysisReq) (res *v1.AnalysisRes, err error)
	Collect(ctx context.Context, req *v1.CollectReq) (res *v1.CollectRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Targets(ctx context.Context, req *v1.TargetsReq) (res *v1.TargetsRes, err error)
}
