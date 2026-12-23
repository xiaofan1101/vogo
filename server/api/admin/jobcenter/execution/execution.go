// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
)

type IExecutionV1 interface {
	Cancel(ctx context.Context, req *v1.CancelReq) (res *v1.CancelRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	LogStream(ctx context.Context, req *v1.LogStreamReq) (res *v1.LogStreamRes, err error)
	Logs(ctx context.Context, req *v1.LogsReq) (res *v1.LogsRes, err error)
	Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error)
	Running(ctx context.Context, req *v1.RunningReq) (res *v1.RunningRes, err error)
	ShardAttempts(ctx context.Context, req *v1.ShardAttemptsReq) (res *v1.ShardAttemptsRes, err error)
	ShardResult(ctx context.Context, req *v1.ShardResultReq) (res *v1.ShardResultRes, err error)
}
