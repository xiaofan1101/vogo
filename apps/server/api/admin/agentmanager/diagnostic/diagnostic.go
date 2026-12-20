// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package diagnostic

import (
	"context"

	"vogo/api/admin/agentmanager/diagnostic/v1"
)

type IDiagnosticV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
