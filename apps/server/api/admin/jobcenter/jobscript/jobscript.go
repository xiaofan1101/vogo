// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package jobscript

import (
	"context"

	"vogo/api/admin/jobcenter/jobscript/v1"
)

type IJobscriptV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
