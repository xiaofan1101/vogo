// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package diagnostic

import (
	"context"

	"vogo/api/admin/agentmanager/diagnostic/v1"
)

type IDiagnosticV1 interface {
	GetAnalysis(ctx context.Context, req *v1.GetAnalysisReq) (res *v1.GetAnalysisRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
