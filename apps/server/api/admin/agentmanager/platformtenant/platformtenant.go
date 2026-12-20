// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package platformtenant

import (
	"context"

	"vogo/api/admin/agentmanager/platformtenant/v1"
)

type IPlatformtenantV1 interface {
	Options(ctx context.Context, req *v1.OptionsReq) (res *v1.OptionsRes, err error)
}
